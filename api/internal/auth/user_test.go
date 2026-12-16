package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pashagolub/pgxmock/v5"
)

const testSupabaseID = "11111111-1111-1111-1111-111111111111"

func newUserPool(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()

	pool, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherRegexp))

	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}

	t.Cleanup(func() { pool.Close() })

	return pool
}

func requestWithIdentity(method, target string, identity *Identity, headers map[string]string) *http.Request {
	req := httptest.NewRequest(method, target, nil)

	if identity != nil {
		ctx := WithIdentity(context.Background(), *identity)
		req = req.WithContext(ctx)
	}

	for k, v := range headers {
		req.Header.Set(k, v)
	}

	return req
}

func TestRequireUser_ResolvesMember(t *testing.T) {
	pool := newUserPool(t)

	pool.ExpectQuery(`SELECT id FROM users WHERE supabase_id = \$1`).
		WithArgs(testSupabaseID).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(5))
	pool.ExpectQuery(`SELECT workspace_id FROM workspace_members WHERE user_id = \$1 ORDER BY workspace_id LIMIT 1`).
		WithArgs(5).
		WillReturnRows(pgxmock.NewRows([]string{"workspace_id"}).AddRow(9))

	var gotUserID, gotWorkspaceID int

	handler := NewRequireUser(pool)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUserID, _ = UserIDFromContext(r.Context())
		gotWorkspaceID, _ = WorkspaceIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := requestWithIdentity(http.MethodGet, "/api/v1/me", &Identity{SupabaseID: testSupabaseID, Email: "a@b.c"}, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	if gotUserID != 5 || gotWorkspaceID != 9 {
		t.Errorf("got user %d workspace %d, want 5 and 9", gotUserID, gotWorkspaceID)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestRequireUser_HeaderSelectsWorkspace(t *testing.T) {
	pool := newUserPool(t)

	pool.ExpectQuery(`SELECT id FROM users WHERE supabase_id = \$1`).
		WithArgs(testSupabaseID).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(5))
	pool.ExpectQuery(`SELECT workspace_id FROM workspace_members WHERE user_id = \$1 AND workspace_id = \$2`).
		WithArgs(5, 12).
		WillReturnRows(pgxmock.NewRows([]string{"workspace_id"}).AddRow(12))

	var gotWorkspaceID int

	handler := NewRequireUser(pool)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotWorkspaceID, _ = WorkspaceIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := requestWithIdentity(http.MethodGet, "/api/v1/me", &Identity{SupabaseID: testSupabaseID}, map[string]string{workspaceHeader: "12"})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	if gotWorkspaceID != 12 {
		t.Errorf("workspace = %d, want 12", gotWorkspaceID)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestRequireUser_HeaderNonMemberReturns404(t *testing.T) {
	pool := newUserPool(t)

	pool.ExpectQuery(`SELECT id FROM users WHERE supabase_id = \$1`).
		WithArgs(testSupabaseID).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(5))
	pool.ExpectQuery(`SELECT workspace_id FROM workspace_members WHERE user_id = \$1 AND workspace_id = \$2`).
		WithArgs(5, 12).
		WillReturnRows(pgxmock.NewRows([]string{"workspace_id"}))

	handler := NewRequireUser(pool)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called")
	}))

	req := requestWithIdentity(http.MethodGet, "/api/v1/me", &Identity{SupabaseID: testSupabaseID}, map[string]string{workspaceHeader: "12"})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}

	if body := rec.Body.String(); body != workspaceNotFoundBody {
		t.Errorf("body = %q, want %q", body, workspaceNotFoundBody)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestRequireUser_InvalidHeaderReturns400(t *testing.T) {
	pool := newUserPool(t)

	pool.ExpectQuery(`SELECT id FROM users WHERE supabase_id = \$1`).
		WithArgs(testSupabaseID).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(5))

	handler := NewRequireUser(pool)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called")
	}))

	req := requestWithIdentity(http.MethodGet, "/api/v1/me", &Identity{SupabaseID: testSupabaseID}, map[string]string{workspaceHeader: "abc"})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}

	if body := rec.Body.String(); body != invalidWorkspaceBody {
		t.Errorf("body = %q, want %q", body, invalidWorkspaceBody)
	}
}

func TestRequireUser_UnknownIdentityReturns404(t *testing.T) {
	pool := newUserPool(t)

	pool.ExpectQuery(`SELECT id FROM users WHERE supabase_id = \$1`).
		WithArgs(testSupabaseID).
		WillReturnRows(pgxmock.NewRows([]string{"id"}))

	handler := NewRequireUser(pool)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called")
	}))

	req := requestWithIdentity(http.MethodGet, "/api/v1/me", &Identity{SupabaseID: testSupabaseID}, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}

	if body := rec.Body.String(); body != notProvisionedBody {
		t.Errorf("body = %q, want %q", body, notProvisionedBody)
	}

	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("content-type = %q, want application/json", ct)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestRequireUser_NoMembershipReturns404(t *testing.T) {
	pool := newUserPool(t)

	pool.ExpectQuery(`SELECT id FROM users WHERE supabase_id = \$1`).
		WithArgs(testSupabaseID).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(5))
	pool.ExpectQuery(`SELECT workspace_id FROM workspace_members WHERE user_id = \$1 ORDER BY workspace_id LIMIT 1`).
		WithArgs(5).
		WillReturnRows(pgxmock.NewRows([]string{"workspace_id"}))

	handler := NewRequireUser(pool)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called")
	}))

	req := requestWithIdentity(http.MethodGet, "/api/v1/me", &Identity{SupabaseID: testSupabaseID}, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}

	if body := rec.Body.String(); body != notProvisionedBody {
		t.Errorf("body = %q, want %q", body, notProvisionedBody)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestRequireUser_ReadOnly(t *testing.T) {
	pool := newUserPool(t)

	// Only SELECT expectations exist. Any INSERT or UPDATE would make
	// pgxmock fail the request because no ExpectExec was registered.
	pool.ExpectQuery(`SELECT id FROM users WHERE supabase_id = \$1`).
		WithArgs(testSupabaseID).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(5))
	pool.ExpectQuery(`SELECT workspace_id FROM workspace_members WHERE user_id = \$1 ORDER BY workspace_id LIMIT 1`).
		WithArgs(5).
		WillReturnRows(pgxmock.NewRows([]string{"workspace_id"}).AddRow(9))

	handler := NewRequireUser(pool)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := requestWithIdentity(http.MethodGet, "/api/v1/me", &Identity{SupabaseID: testSupabaseID}, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestRequireUser_MissingIdentityReturns401(t *testing.T) {
	pool := newUserPool(t)

	handler := NewRequireUser(pool)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called")
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	if !strings.Contains(rec.Body.String(), "Unauthorized") {
		t.Errorf("unexpected body: %q", rec.Body.String())
	}
}
