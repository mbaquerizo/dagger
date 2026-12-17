package httpx

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testCORSOrigin = "https://app.dagger-ai.com"

type corsResult struct {
	rec     *httptest.ResponseRecorder
	called  bool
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
		headers: rec.Header(),
	}
}

func countVaryOrigin(h http.Header) int {
	count := 0

	for _, value := range h.Values("Vary") {
		for _, part := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(part), "Origin") {
				count++
			}
		}
	}

	return count
}

func captureDefaultLogger(t *testing.T) *bytes.Buffer {
	t.Helper()

	var buf bytes.Buffer

	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	return &buf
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
	_ = captureDefaultLogger(t)

	tests := []struct {
		name          string
		allowedOrigin string
		origin        string
	}{
		{name: "different host", allowedOrigin: testCORSOrigin, origin: "https://evil.example.com"},
		{name: "lookalike subdomain", allowedOrigin: testCORSOrigin, origin: "https://app.dagger-ai.com.evil.example.com"},
		{name: "different scheme", allowedOrigin: testCORSOrigin, origin: "http://app.dagger-ai.com"},
		{name: "trailing slash in configured origin", allowedOrigin: testCORSOrigin + "/", origin: testCORSOrigin},
		{name: "port mismatch", allowedOrigin: "http://localhost:3000", origin: "http://localhost:3001"},
		{name: "comma-separated configured origins", allowedOrigin: testCORSOrigin + ", https://other.example.com", origin: testCORSOrigin},
		{name: "wildcard origin header", allowedOrigin: testCORSOrigin, origin: "*"},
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

func TestCORS_AllowsSurroundingWhitespaceInConfiguredOrigin(t *testing.T) {
	buf := captureDefaultLogger(t)

	res := runCORS(t, "  "+testCORSOrigin+"  ", testCORSOrigin, http.MethodGet, "/api/v1/issues", true)

	if !res.called {
		t.Fatal("expected handler to be called")
	}

	if res.rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", res.rec.Code)
	}

	if got := res.headers.Get("Access-Control-Allow-Origin"); got != testCORSOrigin {
		t.Errorf("expected Access-Control-Allow-Origin %q, got %q", testCORSOrigin, got)
	}

	if !strings.Contains(strings.ToLower(buf.String()), "warn") || !strings.Contains(buf.String(), "ALLOWED_ORIGIN") {
		t.Errorf("expected construction warning for surrounding whitespace, got %q", buf.String())
	}
}

func TestCORS_WarnsOnceOnInvalidConfig(t *testing.T) {
	tests := []struct {
		name          string
		allowedOrigin string
	}{
		{name: "trailing slash", allowedOrigin: testCORSOrigin + "/"},
		{name: "comma-separated", allowedOrigin: testCORSOrigin + ",https://other.example.com"},
		{name: "surrounding whitespace", allowedOrigin: " " + testCORSOrigin + " "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf := captureDefaultLogger(t)

			middleware := CORS(tt.allowedOrigin)

			if got := strings.Count(buf.String(), "invalid ALLOWED_ORIGIN configuration"); got != 1 {
				t.Fatalf("expected one warning at construction, got %d: %q", got, buf.String())
			}

			req := httptest.NewRequest(http.MethodGet, "/api/v1/issues", nil)
			req.Header.Set("Origin", testCORSOrigin)

			rec := httptest.NewRecorder()
			middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			})).ServeHTTP(rec, req)

			if got := strings.Count(buf.String(), "invalid ALLOWED_ORIGIN configuration"); got != 1 {
				t.Errorf("expected warning not to repeat per request, got %d", got)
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

	if got := res.headers.Get("Access-Control-Allow-Methods"); strings.Contains(got, "*") {
		t.Errorf("expected no wildcard in Access-Control-Allow-Methods, got %q", got)
	}

	if got := res.headers.Get("Access-Control-Allow-Headers"); strings.Contains(got, "*") {
		t.Errorf("expected no wildcard in Access-Control-Allow-Headers, got %q", got)
	}

	if got := res.headers.Get("Access-Control-Allow-Origin"); got == "*" || strings.Contains(got, "*") {
		t.Errorf("expected explicit origin without wildcard, got %q", got)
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

func TestCORS_PreservesExistingVary(t *testing.T) {
	tests := []struct {
		name   string
		values []string
	}{
		{name: "other value preserved", values: []string{"Accept-Encoding"}},
		{name: "existing comma-separated origin not duplicated", values: []string{"Accept-Encoding, Origin"}},
		{name: "existing lowercase origin not duplicated", values: []string{"origin"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := CORS(testCORSOrigin)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			}))

			req := httptest.NewRequest(http.MethodGet, "/api/v1/issues", nil)
			req.Header.Set("Origin", testCORSOrigin)

			rec := httptest.NewRecorder()

			for _, value := range tt.values {
				rec.Header().Add("Vary", value)
			}

			handler.ServeHTTP(rec, req)

			if got := countVaryOrigin(rec.Header()); got != 1 {
				t.Errorf("expected Origin once in Vary, got %d from %v", got, rec.Header().Values("Vary"))
			}

			if len(tt.values) == 1 && tt.values[0] == "Accept-Encoding" {
				if got := strings.Join(rec.Header().Values("Vary"), ","); !strings.Contains(got, "Accept-Encoding") {
					t.Errorf("expected existing Vary value preserved, got %q", got)
				}
			}
		})
	}
}

func TestCORS_DuplicateMountIdempotent(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		wantStatus int
		wantCalled bool
	}{
		{name: "GET", method: http.MethodGet, wantStatus: http.StatusOK, wantCalled: true},
		{name: "OPTIONS", method: http.MethodOptions, wantStatus: http.StatusNoContent, wantCalled: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			middleware := CORS(testCORSOrigin)
			handler := middleware(middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
				w.WriteHeader(http.StatusOK)
			})))

			req := httptest.NewRequest(tt.method, "/api/v1/issues", nil)
			req.Header.Set("Origin", testCORSOrigin)

			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("expected %d, got %d", tt.wantStatus, rec.Code)
			}

			if called != tt.wantCalled {
				t.Errorf("called = %v, want %v", called, tt.wantCalled)
			}

			if got := countVaryOrigin(rec.Header()); got != 1 {
				t.Errorf("expected one Vary Origin, got %d from %v", got, rec.Header().Values("Vary"))
			}

			for _, header := range []string{
				"Access-Control-Allow-Origin",
				"Access-Control-Allow-Methods",
				"Access-Control-Allow-Headers",
				"Access-Control-Expose-Headers",
				"Access-Control-Max-Age",
			} {
				if got := len(rec.Header().Values(header)); got > 1 {
					t.Errorf("expected at most one %s header, got %d", header, got)
				}
			}

			if tt.method == http.MethodOptions {
				if got := rec.Header().Get("Access-Control-Allow-Methods"); got == "" {
					t.Error("expected Access-Control-Allow-Methods on preflight")
				}
			}
		})
	}
}
