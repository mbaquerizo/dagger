package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/pashagolub/pgxmock/v5"
)

const (
	testSupabaseID    = "11111111-1111-1111-1111-111111111111"
	testAllowedOrigin = "https://app.dagger-ai.com"
)

const docsListQueryPattern = `SELECT d\.id, d\.display_id, d\.type, d\.title, d\.status, p\.display_id, d\.project_id, d\.created_at FROM docs d LEFT JOIN docs p ON p\.id = d\.parent_id AND p\.workspace_id = d\.workspace_id`

type testJWKS struct {
	server *httptest.Server
	key    *ecdsa.PrivateKey
	kid    string
	hits   atomic.Int32
}

func newTestJWKS(t *testing.T) *testJWKS {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)

	if err != nil {
		t.Fatalf("generating key: %v", err)
	}

	coord := func(n *big.Int) string {
		buf := make([]byte, 32)
		n.FillBytes(buf)
		return base64.RawURLEncoding.EncodeToString(buf)
	}

	body, _ := json.Marshal(map[string]any{
		"keys": []map[string]any{{
			"kty": "EC",
			"crv": "P-256",
			"kid": "test-key",
			"x":   coord(key.X),
			"y":   coord(key.Y),
		}},
	})

	jwks := &testJWKS{key: key, kid: "test-key"}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/v1/.well-known/jwks.json" {
			http.NotFound(w, r)
			return
		}

		jwks.hits.Add(1)

		w.Header().Set("Content-Type", "application/json")
		w.Write(body)
	}))

	t.Cleanup(server.Close)

	jwks.server = server

	return jwks
}

func (j *testJWKS) token(t *testing.T) string {
	t.Helper()

	now := time.Now()
	claims := jwt.MapClaims{
		"sub":   testSupabaseID,
		"email": "alice@example.com",
		"aud":   "authenticated",
		"iss":   j.server.URL + "/auth/v1",
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
		"user_metadata": map[string]any{
			"full_name": "Alice Example",
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	token.Header["kid"] = j.kid

	signed, err := token.SignedString(j.key)

	if err != nil {
		t.Fatalf("signing token: %v", err)
	}

	return signed
}

func newDiscardLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func newTestPool(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()

	pool, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherRegexp))

	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}

	t.Cleanup(func() { pool.Close() })

	return pool
}

func TestRouter_HealthzRequiresNoAuth(t *testing.T) {
	pool := newTestPool(t)
	jwks := newTestJWKS(t)
	router := newRouter(pool, "http://localhost:8080", jwks.server.URL, testAllowedOrigin, newDiscardLogger())

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestRouter_HealthzSetsRequestID(t *testing.T) {
	pool := newTestPool(t)
	jwks := newTestJWKS(t)
	router := newRouter(pool, "http://localhost:8080", jwks.server.URL, testAllowedOrigin, newDiscardLogger())

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if got := rec.Header().Get("X-Request-ID"); got == "" {
		t.Error("expected X-Request-ID on /healthz response")
	}
}

func TestRouter_PropagatesIncomingRequestID(t *testing.T) {
	pool := newTestPool(t)
	jwks := newTestJWKS(t)
	router := newRouter(pool, "http://localhost:8080", jwks.server.URL, testAllowedOrigin, newDiscardLogger())

	req := httptest.NewRequest(http.MethodGet, "/api/v1/issues", nil)
	req.Header.Set("X-Request-ID", "upstream-trace-1")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if got := rec.Header().Get("X-Request-ID"); got != "upstream-trace-1" {
		t.Errorf("expected propagated request ID, got %q", got)
	}
}

func TestRouter_JWTReachesListIssuesWithProjectScope(t *testing.T) {
	pool := newTestPool(t)
	jwks := newTestJWKS(t)
	router := newRouter(pool, "http://localhost:8080", jwks.server.URL, testAllowedOrigin, newDiscardLogger())

	pool.ExpectQuery(`SELECT id FROM users WHERE supabase_id = \$1`).
		WithArgs(testSupabaseID).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(7))
	pool.ExpectQuery(`SELECT workspace_id FROM workspace_members WHERE user_id = \$1 AND workspace_id = \$2`).
		WithArgs(7, 21).
		WillReturnRows(pgxmock.NewRows([]string{"workspace_id"}).AddRow(21))
	pool.ExpectQuery(`SELECT id FROM projects WHERE workspace_id = \$1 AND slug = \$2`).
		WithArgs(21, "my-first-project").
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(30))
	pool.ExpectQuery(`SELECT i\.id, i\.display_id, it\.name, i\.title, i\.status, p\.display_id`).
		WithArgs("", 21, 30).
		WillReturnRows(pgxmock.NewRows([]string{"id", "display_id", "type_name", "title", "status", "parent_display_id"}).
			AddRow(1, "MFP-1", "story", "First issue", "open", nil))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/my-first-project/issues", nil)
	req.Header.Set("Authorization", "Bearer "+jwks.token(t))
	req.Header.Set("X-Workspace-ID", "21")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	if !strings.Contains(rec.Body.String(), "MFP-1") {
		t.Errorf("expected issued summary in response, got %s", rec.Body.String())
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestRouter_CrossWorkspaceProjectReturns404(t *testing.T) {
	pool := newTestPool(t)
	jwks := newTestJWKS(t)
	router := newRouter(pool, "http://localhost:8080", jwks.server.URL, testAllowedOrigin, newDiscardLogger())

	pool.ExpectQuery(`SELECT id FROM users WHERE supabase_id = \$1`).
		WithArgs(testSupabaseID).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(7))
	pool.ExpectQuery(`SELECT workspace_id FROM workspace_members WHERE user_id = \$1 ORDER BY workspace_id LIMIT 1`).
		WithArgs(7).
		WillReturnRows(pgxmock.NewRows([]string{"workspace_id"}).AddRow(9))
	// Project lives in another workspace: scoped lookup returns no rows.
	pool.ExpectQuery(`SELECT id FROM projects WHERE workspace_id = \$1 AND slug = \$2`).
		WithArgs(9, "other-project").
		WillReturnRows(pgxmock.NewRows([]string{"id"}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/other-project/issues", nil)
	req.Header.Set("Authorization", "Bearer "+jwks.token(t))

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestRouter_MeUnprovisionedReturns404WithoutWrites(t *testing.T) {
	pool := newTestPool(t)
	jwks := newTestJWKS(t)
	router := newRouter(pool, "http://localhost:8080", jwks.server.URL, testAllowedOrigin, newDiscardLogger())

	pool.ExpectQuery(`SELECT id FROM users WHERE supabase_id = \$1`).
		WithArgs(testSupabaseID).
		WillReturnRows(pgxmock.NewRows([]string{"id"}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.Header.Set("Authorization", "Bearer "+jwks.token(t))

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}

	if rec.Body.String() != `{"error":"not_provisioned"}` {
		t.Errorf("unexpected body: %s", rec.Body.String())
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestRouter_AgentRouteRejectsJWT(t *testing.T) {
	pool := newTestPool(t)
	jwks := newTestJWKS(t)
	router := newRouter(pool, "http://localhost:8080", jwks.server.URL, testAllowedOrigin, newDiscardLogger())

	req := httptest.NewRequest(http.MethodGet, "/api/v1/issues", nil)
	req.Header.Set("Authorization", "Bearer "+jwks.token(t))

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", rec.Code, rec.Body.String())
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unexpected database calls: %v", err)
	}
}

func TestRouter_APIKeyReachesSharedDocsList(t *testing.T) {
	pool := newTestPool(t)
	jwks := newTestJWKS(t)
	router := newRouter(pool, "http://localhost:8080", jwks.server.URL, testAllowedOrigin, newDiscardLogger())

	pool.ExpectQuery(`SELECT id, workspace_id, project_id`).
		WithArgs(pgxmock.AnyArg()).
		WillReturnRows(pgxmock.NewRows([]string{"id", "workspace_id", "project_id"}).
			AddRow(1, 5, nil))
	pool.ExpectQuery(docsListQueryPattern).
		WithArgs(5, nil, 50, 0).
		WillReturnRows(pgxmock.NewRows([]string{"id", "display_id", "type", "title", "status", "parent_display_id", "project_id", "created_at"}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/docs", nil)
	req.Header.Set("Authorization", "Bearer dgr_test")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	if body := strings.TrimSpace(rec.Body.String()); body != "[]" {
		t.Errorf("expected body [], got %q", body)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestRouter_JWTReachesSharedDocsList(t *testing.T) {
	pool := newTestPool(t)
	jwks := newTestJWKS(t)
	router := newRouter(pool, "http://localhost:8080", jwks.server.URL, testAllowedOrigin, newDiscardLogger())

	pool.ExpectQuery(`SELECT id FROM users WHERE supabase_id = \$1`).
		WithArgs(testSupabaseID).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(7))
	pool.ExpectQuery(`SELECT workspace_id FROM workspace_members WHERE user_id = \$1 AND workspace_id = \$2`).
		WithArgs(7, 21).
		WillReturnRows(pgxmock.NewRows([]string{"workspace_id"}).AddRow(21))
	pool.ExpectQuery(docsListQueryPattern).
		WithArgs(21, nil, 50, 0).
		WillReturnRows(pgxmock.NewRows([]string{"id", "display_id", "type", "title", "status", "parent_display_id", "project_id", "created_at"}).
			AddRow(1, "MFP-1", "adr", "ADR", "approved", nil, 30, time.Now()))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/docs", nil)
	req.Header.Set("Authorization", "Bearer "+jwks.token(t))
	req.Header.Set("X-Workspace-ID", "21")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	if !strings.Contains(rec.Body.String(), "MFP-1") {
		t.Errorf("expected doc in response, got %s", rec.Body.String())
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestRouter_SharedAndHumanRoutesShareJWKSCache(t *testing.T) {
	pool := newTestPool(t)
	jwks := newTestJWKS(t)
	router := newRouter(pool, "http://localhost:8080", jwks.server.URL, testAllowedOrigin, newDiscardLogger())

	token := jwks.token(t)

	// Shared route via the human chain.
	pool.ExpectQuery(`SELECT id FROM users WHERE supabase_id = \$1`).
		WithArgs(testSupabaseID).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(7))
	pool.ExpectQuery(`SELECT workspace_id FROM workspace_members WHERE user_id = \$1 AND workspace_id = \$2`).
		WithArgs(7, 21).
		WillReturnRows(pgxmock.NewRows([]string{"workspace_id"}).AddRow(21))
	pool.ExpectQuery(docsListQueryPattern).
		WithArgs(21, nil, 50, 0).
		WillReturnRows(pgxmock.NewRows([]string{"id", "display_id", "type", "title", "status", "parent_display_id", "project_id", "created_at"}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/docs", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Workspace-ID", "21")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on shared route, got %d: %s", rec.Code, rec.Body.String())
	}

	// Human-only route with the same token.
	pool.ExpectQuery(`SELECT id FROM users WHERE supabase_id = \$1`).
		WithArgs(testSupabaseID).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(7))
	pool.ExpectQuery(`SELECT workspace_id FROM workspace_members WHERE user_id = \$1 AND workspace_id = \$2`).
		WithArgs(7, 21).
		WillReturnRows(pgxmock.NewRows([]string{"workspace_id"}).AddRow(21))
	pool.ExpectQuery(`SELECT id FROM projects WHERE workspace_id = \$1 AND slug = \$2`).
		WithArgs(21, "my-first-project").
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(30))
	pool.ExpectQuery(`SELECT i\.id, i\.display_id, it\.name, i\.title, i\.status, p\.display_id`).
		WithArgs("", 21, 30).
		WillReturnRows(pgxmock.NewRows([]string{"id", "display_id", "type_name", "title", "status", "parent_display_id"}))

	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/projects/my-first-project/issues", nil)
	req2.Header.Set("Authorization", "Bearer "+token)
	req2.Header.Set("X-Workspace-ID", "21")

	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 on human route, got %d: %s", rec2.Code, rec2.Body.String())
	}

	if hits := jwks.hits.Load(); hits != 1 {
		t.Errorf("expected a single JWKS fetch shared across routes, got %d", hits)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}
