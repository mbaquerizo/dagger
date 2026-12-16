package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

const testCORSOrigin = "https://app.dagger-ai.com"

type corsResult struct {
	rec     *httptest.ResponseRecorder
	called  bool
	method  string
	path    string
	headers http.Header
}

func runCORS(t *testing.T, allowedOrigin, origin, method, path string, withOrigin bool) corsResult {
	t.Helper()

	called := false

	handler := CORS(allowedOrigin)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	}))

	req := httptest.NewRequest(method, path, nil)

	if withOrigin {
		req.Header.Set("Origin", origin)
	}

	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	return corsResult{
		rec:     rec,
		called:  called,
		method:  method,
		path:    path,
		headers: rec.Header(),
	}
}

func TestCORS_AllowsListedOrigin(t *testing.T) {
	res := runCORS(t, testCORSOrigin, testCORSOrigin, http.MethodGet, "/api/v1/issues", true)

	if !res.called {
		t.Fatal("expected handler to be called")
	}

	if res.rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", res.rec.Code)
	}

	if got := res.headers.Get("Access-Control-Allow-Origin"); got != testCORSOrigin {
		t.Errorf("expected Access-Control-Allow-Origin %q, got %q", testCORSOrigin, got)
	}

	if got := res.headers.Get("Access-Control-Expose-Headers"); got != HeaderRequestID {
		t.Errorf("expected Access-Control-Expose-Headers %q, got %q", HeaderRequestID, got)
	}

	if got := res.headers.Get("Vary"); got != "Origin" {
		t.Errorf("expected Vary Origin, got %q", got)
	}

	if got := res.headers.Get("Access-Control-Allow-Credentials"); got != "" {
		t.Errorf("expected no Access-Control-Allow-Credentials, got %q", got)
	}
}

func TestCORS_RejectsUnlistedOrigin(t *testing.T) {
	tests := []struct {
		name          string
		allowedOrigin string
		origin        string
	}{
		{name: "different host", allowedOrigin: testCORSOrigin, origin: "https://evil.example.com"},
		{name: "lookalike subdomain", allowedOrigin: testCORSOrigin, origin: "https://app.dagger-ai.com.evil.example.com"},
		{name: "different scheme", allowedOrigin: testCORSOrigin, origin: "http://app.dagger-ai.com"},
		{name: "null origin", allowedOrigin: testCORSOrigin, origin: "null"},
		{name: "empty allowlist", allowedOrigin: "", origin: testCORSOrigin},
		{name: "wildcard config is disabled", allowedOrigin: "*", origin: testCORSOrigin},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := runCORS(t, tt.allowedOrigin, tt.origin, http.MethodGet, "/api/v1/issues", true)

			if res.called {
				t.Fatal("expected handler not to be called")
			}

			if res.rec.Code != http.StatusForbidden {
				t.Errorf("expected 403, got %d", res.rec.Code)
			}

			if got := res.headers.Get("Access-Control-Allow-Origin"); got != "" {
				t.Errorf("expected no Access-Control-Allow-Origin, got %q", got)
			}

			if got := res.headers.Get("Access-Control-Allow-Credentials"); got != "" {
				t.Errorf("expected no Access-Control-Allow-Credentials, got %q", got)
			}

			if got := res.headers.Get("Vary"); got != "Origin" {
				t.Errorf("expected Vary Origin, got %q", got)
			}
		})
	}
}

func TestCORS_NoOriginPassesThroughUntouched(t *testing.T) {
	res := runCORS(t, testCORSOrigin, "", http.MethodPost, "/api/v1/publish", false)

	if !res.called {
		t.Fatal("expected handler to be called")
	}

	if res.rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", res.rec.Code)
	}

	for _, header := range []string{
		"Access-Control-Allow-Origin",
		"Access-Control-Allow-Methods",
		"Access-Control-Allow-Headers",
		"Access-Control-Expose-Headers",
		"Access-Control-Max-Age",
		"Access-Control-Allow-Credentials",
	} {
		if got := res.headers.Get(header); got != "" {
			t.Errorf("expected no %s header, got %q", header, got)
		}
	}

	if got := res.headers.Get("Vary"); got != "Origin" {
		t.Errorf("expected Vary Origin, got %q", got)
	}
}

func TestCORS_NoOriginPassesThroughWithEmptyAllowlist(t *testing.T) {
	res := runCORS(t, "", "", http.MethodGet, "/api/v1/issues", false)

	if !res.called {
		t.Fatal("expected handler to be called")
	}

	if res.rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", res.rec.Code)
	}
}

func TestCORS_AllowedPreflight(t *testing.T) {
	res := runCORS(t, testCORSOrigin, testCORSOrigin, http.MethodOptions, "/api/v1/issues", true)

	if res.called {
		t.Fatal("expected preflight not to reach handler")
	}

	if res.rec.Code != http.StatusNoContent {
		t.Errorf("expected 204, got %d", res.rec.Code)
	}

	wantHeaders := map[string]string{
		"Access-Control-Allow-Origin":   testCORSOrigin,
		"Access-Control-Allow-Methods":  "GET, POST, PATCH, OPTIONS",
		"Access-Control-Allow-Headers":  "Authorization, Content-Type, X-Workspace-ID, X-Request-ID",
		"Access-Control-Expose-Headers": HeaderRequestID,
		"Access-Control-Max-Age":        "600",
		"Vary":                          "Origin",
	}

	for header, want := range wantHeaders {
		if got := res.headers.Get(header); got != want {
			t.Errorf("expected %s %q, got %q", header, want, got)
		}
	}

	if got := res.headers.Get("Access-Control-Allow-Credentials"); got != "" {
		t.Errorf("expected no Access-Control-Allow-Credentials, got %q", got)
	}

	if got := res.headers.Get("Access-Control-Allow-Methods"); got == "*" {
		t.Errorf("expected wildcard methods not to be used")
	}

	if got := res.headers.Get("Access-Control-Allow-Headers"); got == "*" {
		t.Errorf("expected wildcard headers not to be used")
	}
}

func TestCORS_RejectedPreflight(t *testing.T) {
	res := runCORS(t, testCORSOrigin, "https://evil.example.com", http.MethodOptions, "/api/v1/issues", true)

	if res.called {
		t.Fatal("expected preflight not to reach handler")
	}

	if res.rec.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", res.rec.Code)
	}

	for _, header := range []string{
		"Access-Control-Allow-Origin",
		"Access-Control-Allow-Methods",
		"Access-Control-Allow-Headers",
		"Access-Control-Max-Age",
	} {
		if got := res.headers.Get(header); got != "" {
			t.Errorf("expected no %s header, got %q", header, got)
		}
	}
}

func TestCORS_SkipsHealthz(t *testing.T) {
	tests := []struct {
		name   string
		method string
		origin string
	}{
		{name: "GET disallowed origin", method: http.MethodGet, origin: "https://evil.example.com"},
		{name: "OPTIONS disallowed origin", method: http.MethodOptions, origin: "https://evil.example.com"},
		{name: "GET allowed origin", method: http.MethodGet, origin: testCORSOrigin},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := runCORS(t, testCORSOrigin, tt.origin, tt.method, "/healthz", true)

			if !res.called {
				t.Fatal("expected /healthz to reach handler")
			}

			if res.rec.Code != http.StatusOK {
				t.Errorf("expected 200, got %d", res.rec.Code)
			}

			for _, header := range []string{
				"Access-Control-Allow-Origin",
				"Access-Control-Allow-Methods",
				"Access-Control-Allow-Headers",
				"Access-Control-Expose-Headers",
				"Access-Control-Max-Age",
				"Vary",
			} {
				if got := res.headers.Get(header); got != "" {
					t.Errorf("expected no %s header on /healthz, got %q", header, got)
				}
			}
		})
	}
}
