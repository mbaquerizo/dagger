package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type testSigningKey struct {
	kid string
	key *ecdsa.PrivateKey
}

func newTestSigningKey(t *testing.T, kid string) testSigningKey {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)

	if err != nil {
		t.Fatalf("generating key: %v", err)
	}

	return testSigningKey{kid: kid, key: key}
}

func encodeCoordinate(n *big.Int) string {
	buf := make([]byte, 32)
	n.FillBytes(buf)

	return base64.RawURLEncoding.EncodeToString(buf)
}

func jwksBody(t *testing.T, keys ...testSigningKey) []byte {
	t.Helper()

	entries := make([]map[string]any, 0, len(keys))

	for _, k := range keys {
		entries = append(entries, map[string]any{
			"kty": "EC",
			"crv": "P-256",
			"kid": k.kid,
			"x":   encodeCoordinate(k.key.X),
			"y":   encodeCoordinate(k.key.Y),
		})
	}

	body, err := json.Marshal(map[string]any{"keys": entries})

	if err != nil {
		t.Fatalf("encoding JWKS: %v", err)
	}

	return body
}

type jwksServer struct {
	server *httptest.Server
	mu     sync.RWMutex
	keys   []testSigningKey
	hits   atomic.Int32
}

func newJWKSServer(t *testing.T, keys ...testSigningKey) *jwksServer {
	t.Helper()

	s := &jwksServer{keys: keys}

	s.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.hits.Add(1)

		if r.URL.Path != "/auth/v1/.well-known/jwks.json" {
			http.NotFound(w, r)
			return
		}

		s.mu.RLock()
		body := jwksBody(t, s.keys...)
		s.mu.RUnlock()

		w.Header().Set("Content-Type", "application/json")
		w.Write(body)
	}))

	t.Cleanup(s.server.Close)

	return s
}

func (s *jwksServer) setKeys(keys ...testSigningKey) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.keys = keys
}

func (s *jwksServer) middleware() func(http.Handler) http.Handler {
	cache := newJWKSCache(s.server.URL)

	return newJWTMiddleware(cache, s.server.URL+"/auth/v1")
}

func validClaims(issuer string) jwt.MapClaims {
	now := time.Now()

	return jwt.MapClaims{
		"sub":   "11111111-1111-1111-1111-111111111111",
		"email": "alice@example.com",
		"aud":   "authenticated",
		"iss":   issuer,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
		"user_metadata": map[string]any{
			"full_name":  "Alice Example",
			"name":       "alice",
			"user_name":  "alice-gh",
			"avatar_url": "https://example.com/avatar.png",
			"picture":    "https://example.com/picture.png",
		},
	}
}

func signToken(t *testing.T, key testSigningKey, claims jwt.MapClaims) string {
	t.Helper()

	token := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	token.Header["kid"] = key.kid

	signed, err := token.SignedString(key.key)

	if err != nil {
		t.Fatalf("signing token: %v", err)
	}

	return signed
}

func runMiddleware(middleware func(http.Handler) http.Handler, req *http.Request) (*httptest.ResponseRecorder, *Identity) {
	rec := httptest.NewRecorder()
	var captured *Identity

	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if identity, ok := IdentityFromContext(r.Context()); ok {
			captured = &identity
		}

		w.WriteHeader(http.StatusOK)
	}))

	handler.ServeHTTP(rec, req)

	return rec, captured
}

func TestJWTMiddleware_ValidToken(t *testing.T) {
	key := newTestSigningKey(t, "key-1")
	server := newJWKSServer(t, key)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.Header.Set("Authorization", "Bearer "+signToken(t, key, validClaims(server.server.URL+"/auth/v1")))

	rec, identity := runMiddleware(server.middleware(), req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	if identity == nil {
		t.Fatal("expected identity in context")
	}

	if identity.SupabaseID != "11111111-1111-1111-1111-111111111111" {
		t.Errorf("unexpected supabase id: %q", identity.SupabaseID)
	}

	if identity.Email != "alice@example.com" {
		t.Errorf("unexpected email: %q", identity.Email)
	}

	if identity.Name != "Alice Example" {
		t.Errorf("unexpected name: %q", identity.Name)
	}

	if identity.AvatarURL != "https://example.com/avatar.png" {
		t.Errorf("unexpected avatar: %q", identity.AvatarURL)
	}
}

func TestJWTMiddleware_NameFallbacks(t *testing.T) {
	key := newTestSigningKey(t, "key-1")
	server := newJWKSServer(t, key)
	middleware := server.middleware()
	issuer := server.server.URL + "/auth/v1"

	tests := []struct {
		name     string
		metadata map[string]any
		wantName string
		wantPic  string
	}{
		{
			name:     "name fallback",
			metadata: map[string]any{"name": "Alice", "picture": "https://example.com/pic.png"},
			wantName: "Alice",
			wantPic:  "https://example.com/pic.png",
		},
		{
			name:     "user_name fallback",
			metadata: map[string]any{"user_name": "alice-gh"},
			wantName: "alice-gh",
		},
		{
			name:     "no metadata",
			metadata: map[string]any{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			claims := validClaims(issuer)
			claims["user_metadata"] = tt.metadata

			req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
			req.Header.Set("Authorization", "Bearer "+signToken(t, key, claims))

			rec, identity := runMiddleware(middleware, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d", rec.Code)
			}

			if identity.Name != tt.wantName {
				t.Errorf("name = %q, want %q", identity.Name, tt.wantName)
			}

			if identity.AvatarURL != tt.wantPic {
				t.Errorf("avatar = %q, want %q", identity.AvatarURL, tt.wantPic)
			}
		})
	}
}

func TestJWTMiddleware_RejectsInvalidTokens(t *testing.T) {
	key := newTestSigningKey(t, "key-1")
	server := newJWKSServer(t, key)
	middleware := server.middleware()
	issuer := server.server.URL + "/auth/v1"

	now := time.Now()

	tests := []struct {
		name   string
		header string
	}{
		{name: "missing header"},
		{name: "malformed token", header: "Bearer not-a-jwt"},
		{name: "missing bearer prefix", header: "token"},
		{name: "empty bearer", header: "Bearer "},
		{name: "agent key rejected", header: "Bearer dgr_abc123"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)

			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}

			rec, identity := runMiddleware(middleware, req)

			if rec.Code != http.StatusUnauthorized {
				t.Errorf("expected 401, got %d", rec.Code)
			}

			if identity != nil {
				t.Error("handler should not receive an identity")
			}
		})
	}

	claimCases := []struct {
		name   string
		mutate func(jwt.MapClaims)
	}{
		{
			name:   "expired",
			mutate: func(c jwt.MapClaims) { c["exp"] = now.Add(-2 * time.Minute).Unix() },
		},
		{
			name:   "missing exp",
			mutate: func(c jwt.MapClaims) { delete(c, "exp") },
		},
		{
			name:   "wrong aud",
			mutate: func(c jwt.MapClaims) { c["aud"] = "anon" },
		},
		{
			name:   "wrong iss",
			mutate: func(c jwt.MapClaims) { c["iss"] = "https://other.supabase.co/auth/v1" },
		},
		{
			name:   "missing sub",
			mutate: func(c jwt.MapClaims) { delete(c, "sub") },
		},
	}

	for _, tt := range claimCases {
		t.Run(tt.name, func(t *testing.T) {
			claims := validClaims(issuer)
			tt.mutate(claims)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
			req.Header.Set("Authorization", "Bearer "+signToken(t, key, claims))

			rec, identity := runMiddleware(middleware, req)

			if rec.Code != http.StatusUnauthorized {
				t.Errorf("expected 401, got %d", rec.Code)
			}

			if identity != nil {
				t.Error("handler should not receive an identity")
			}
		})
	}
}

func TestJWTMiddleware_RejectsWrongAlgorithm(t *testing.T) {
	server := newJWKSServer(t, newTestSigningKey(t, "key-1"))

	claims := validClaims(server.server.URL + "/auth/v1")
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	token.Header["kid"] = "key-1"

	signed, err := token.SignedString([]byte("some-shared-secret"))

	if err != nil {
		t.Fatalf("signing token: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.Header.Set("Authorization", "Bearer "+signed)

	rec, _ := runMiddleware(server.middleware(), req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}

func TestJWTMiddleware_UnknownKidRefetchesImmediately(t *testing.T) {
	key1 := newTestSigningKey(t, "key-1")
	key2 := newTestSigningKey(t, "key-2")
	server := newJWKSServer(t, key1)
	middleware := server.middleware()
	issuer := server.server.URL + "/auth/v1"

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.Header.Set("Authorization", "Bearer "+signToken(t, key1, validClaims(issuer)))

	rec, _ := runMiddleware(middleware, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with first key, got %d", rec.Code)
	}

	if hits := server.hits.Load(); hits != 1 {
		t.Fatalf("expected 1 JWKS fetch, got %d", hits)
	}

	// Cached token under the same kid must not refetch.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.Header.Set("Authorization", "Bearer "+signToken(t, key1, validClaims(issuer)))

	rec, _ = runMiddleware(middleware, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with cached key, got %d", rec.Code)
	}

	if hits := server.hits.Load(); hits != 1 {
		t.Fatalf("expected cache hit, got %d fetches", hits)
	}

	// Rotate the signing key. The token with the new kid must be accepted
	// without waiting for the cache TTL.
	server.setKeys(key2)

	req = httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.Header.Set("Authorization", "Bearer "+signToken(t, key2, validClaims(issuer)))

	rec, _ = runMiddleware(middleware, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 after rotation, got %d", rec.Code)
	}

	if hits := server.hits.Load(); hits != 2 {
		t.Fatalf("expected an immediate refetch, got %d fetches", hits)
	}
}

func TestJWTMiddleware_UnknownKidStillRejectedAfterRefetch(t *testing.T) {
	key := newTestSigningKey(t, "key-1")
	other := newTestSigningKey(t, "key-missing")
	server := newJWKSServer(t, key)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.Header.Set("Authorization", "Bearer "+signToken(t, other, validClaims(server.server.URL+"/auth/v1")))

	rec, _ := runMiddleware(server.middleware(), req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}

	if hits := server.hits.Load(); hits != 1 {
		t.Errorf("expected one refetch attempt, got %d", hits)
	}
}

func TestJWTMiddleware_HungJWKSDoesNotHangRequest(t *testing.T) {
	release := make(chan struct{})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
	}))

	t.Cleanup(func() {
		close(release)
		server.Close()
	})

	key := newTestSigningKey(t, "key-1")
	cache := newJWKSCache(server.URL)
	cache.client.Timeout = 50 * time.Millisecond
	middleware := newJWTMiddleware(cache, server.URL+"/auth/v1")

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.Header.Set("Authorization", "Bearer "+signToken(t, key, validClaims(server.URL+"/auth/v1")))

	start := time.Now()
	rec, _ := runMiddleware(middleware, req)
	elapsed := time.Since(start)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}

	if elapsed > 2*time.Second {
		t.Errorf("request hung for %s", elapsed)
	}
}

func TestJWTMiddleware_MakesNoDatabaseCalls(t *testing.T) {
	// The middleware constructor takes only a URL: there is no pool or
	// querier to touch. This test pins that contract at compile time.
	key := newTestSigningKey(t, "key-1")
	server := newJWKSServer(t, key)
	middleware := NewJWTMiddleware(server.server.URL)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.Header.Set("Authorization", "Bearer "+signToken(t, key, validClaims(server.server.URL+"/auth/v1")))

	rec, identity := runMiddleware(middleware, req)

	if rec.Code != http.StatusOK || identity == nil {
		t.Fatalf("expected authenticated request, got %d", rec.Code)
	}

	_ = context.Background()
}
