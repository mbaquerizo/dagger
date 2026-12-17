package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRouter_CORSAllowedPreflightSkipsAuth(t *testing.T) {
	pool := newTestPool(t)
	jwks := newTestJWKS(t)
	router := newRouter(pool, "http://localhost:8080", jwks.server.URL, testAllowedOrigin, newDiscardLogger())

	req := httptest.NewRequest(http.MethodOptions, "/api/v1/issues", nil)
	req.Header.Set("Origin", testAllowedOrigin)
	req.Header.Set("Access-Control-Request-Method", http.MethodGet)
	req.Header.Set("Access-Control-Request-Headers", "authorization")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != testAllowedOrigin {
		t.Errorf("expected Access-Control-Allow-Origin %q, got %q", testAllowedOrigin, got)
	}

	allowHeaders := rec.Header().Get("Access-Control-Allow-Headers")
	if !strings.Contains(allowHeaders, "Authorization") {
		t.Errorf("expected Access-Control-Allow-Headers to contain Authorization, got %q", allowHeaders)
	}

	if got := rec.Header().Get("Access-Control-Allow-Methods"); got != http.MethodGet {
		t.Errorf("expected Access-Control-Allow-Methods GET, got %q", got)
	}

	if got := rec.Header().Get("Access-Control-Max-Age"); got != "600" {
		t.Errorf("expected Access-Control-Max-Age 600, got %q", got)
	}

	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "" {
		t.Errorf("expected no credentials header, got %q", got)
	}

	if got := strings.Join(rec.Header().Values("Vary"), ","); !strings.Contains(got, "Origin") {
		t.Errorf("expected Vary to contain Origin, got %q", got)
	}
}

func TestRouter_CORSDisallowedOriginGets403(t *testing.T) {
	pool := newTestPool(t)
	jwks := newTestJWKS(t)
	router := newRouter(pool, "http://localhost:8080", jwks.server.URL, testAllowedOrigin, newDiscardLogger())

	tests := []struct {
		name   string
		method string
		path   string
	}{
		{name: "GET", method: http.MethodGet, path: "/api/v1/issues"},
		{name: "OPTIONS", method: http.MethodOptions, path: "/api/v1/issues"},
		{name: "JWT route", method: http.MethodGet, path: "/api/v1/me"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			req.Header.Set("Origin", "https://evil.example.com")

			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403, got %d", rec.Code)
			}

			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
				t.Errorf("expected no Access-Control-Allow-Origin, got %q", got)
			}

			if got := rec.Header().Get("X-Request-ID"); got == "" {
				t.Error("expected X-Request-ID on CORS 403 response")
			}

			if got := strings.Join(rec.Header().Values("Vary"), ","); !strings.Contains(got, "Origin") {
				t.Errorf("expected Vary to contain Origin, got %q", got)
			}
		})
	}
}

func TestRouter_CORSHealthzExempt(t *testing.T) {
	pool := newTestPool(t)
	jwks := newTestJWKS(t)
	router := newRouter(pool, "http://localhost:8080", jwks.server.URL, testAllowedOrigin, newDiscardLogger())

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("Origin", "https://evil.example.com")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("expected no Access-Control-Allow-Origin on /healthz, got %q", got)
	}

	if got := rec.Header().Get("Vary"); got != "" {
		t.Errorf("expected no CORS Vary on /healthz, got %q", got)
	}
}
