package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v5"
)

// stubMiddleware records which chain ran and passes the request on with a
// marker in the context so the handler can assert the dispatch.
func stubMiddleware(name string, calls *[]string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			*calls = append(*calls, name)
			next.ServeHTTP(w, r)
		})
	}
}

func rejectingMiddleware(name string, calls *[]string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			*calls = append(*calls, name)
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
		})
	}
}

func TestRequireAPIKeyOrUser_APIKeyDispatchesToKeyChain(t *testing.T) {
	var calls []string
	called := false

	middleware := newRequireAPIKeyOrUser(
		stubMiddleware("key", &calls),
		rejectingMiddleware("jwt", &calls),
		stubMiddleware("user", &calls),
	)

	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/docs", nil)
	req.Header.Set("Authorization", "Bearer dgr_test")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	if !called {
		t.Fatal("expected handler to run")
	}

	if len(calls) != 1 || calls[0] != "key" {
		t.Fatalf("expected only the API key chain, got %v", calls)
	}
}

func TestRequireAPIKeyOrUser_JWTDispatchesToUserChain(t *testing.T) {
	var calls []string
	called := false

	middleware := newRequireAPIKeyOrUser(
		rejectingMiddleware("key", &calls),
		stubMiddleware("jwt", &calls),
		stubMiddleware("user", &calls),
	)

	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/docs", nil)
	req.Header.Set("Authorization", "Bearer eyJhbGciOiJFUzI1NiJ9.payload.sig")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	if !called {
		t.Fatal("expected handler to run")
	}

	if len(calls) != 2 || calls[0] != "jwt" || calls[1] != "user" {
		t.Fatalf("expected JWT then user middleware, got %v", calls)
	}
}

func TestRequireAPIKeyOrUser_NoHeaderDispatchesToUserChain(t *testing.T) {
	var calls []string

	middleware := newRequireAPIKeyOrUser(
		stubMiddleware("key", &calls),
		rejectingMiddleware("jwt", &calls),
		stubMiddleware("user", &calls),
	)

	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not run without credentials")
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/docs", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	if len(calls) != 1 || calls[0] != "jwt" {
		t.Fatalf("expected only the JWT chain, got %v", calls)
	}
}

func TestRequireAPIKeyOrUser_RealAPIKeyChainRejectsUnknownKey(t *testing.T) {
	pool, _ := newFixture(t)

	pool.ExpectQuery("").
		WithArgs(pgxmock.AnyArg()).
		WillReturnError(pgx.ErrNoRows)

	var jwtCalled bool

	middleware := newRequireAPIKeyOrUser(
		NewMiddleware(pool),
		func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				jwtCalled = true
				next.ServeHTTP(w, r)
			})
		},
		func(next http.Handler) http.Handler { return next },
	)

	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not run for an unknown key")
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/docs", nil)
	req.Header.Set("Authorization", "Bearer dgr_unknown")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	if jwtCalled {
		t.Error("JWT chain should not run for a dgr_ token")
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}
