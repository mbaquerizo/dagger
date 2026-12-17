package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pashagolub/pgxmock/v5"
)

func newLogCapture() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer

	return slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})), &buf
}

func decodeSingleLog(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()

	out := strings.TrimSpace(buf.String())

	if out == "" {
		t.Fatal("expected a log line")
	}

	if strings.Contains(out, "\n") {
		t.Fatalf("expected a single JSON log line, got %q", out)
	}

	var entry map[string]any

	if err := json.Unmarshal([]byte(out), &entry); err != nil {
		t.Fatalf("decoding log line: %v (line %q)", err, out)
	}

	return entry
}

func TestRouter_HealthzLogsRequest(t *testing.T) {
	pool := newTestPool(t)
	jwks := newTestJWKS(t)
	logger, buf := newLogCapture()
	router := newRouter(pool, "http://localhost:8080", jwks.server.URL, testAllowedOrigin, logger)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	entry := decodeSingleLog(t, buf)

	if entry["request_id"] != rec.Header().Get("X-Request-ID") || entry["request_id"] == "" {
		t.Errorf("expected request_id to match response header, got %v", entry["request_id"])
	}

	if entry["method"] != http.MethodGet || entry["path"] != "/healthz" {
		t.Errorf("unexpected method/path: %v %v", entry["method"], entry["path"])
	}

	if entry["status"] != float64(http.StatusOK) {
		t.Errorf("expected status 200, got %v", entry["status"])
	}
}

func TestRouter_LogsJWTRequestWithUserID(t *testing.T) {
	pool := newTestPool(t)
	jwks := newTestJWKS(t)
	logger, buf := newLogCapture()
	router := newRouter(pool, "http://localhost:8080", jwks.server.URL, testAllowedOrigin, logger)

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

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/my-first-project/issues", nil)
	req.Header.Set("Authorization", "Bearer "+jwks.token(t))
	req.Header.Set("X-Workspace-ID", "21")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	entry := decodeSingleLog(t, buf)

	if entry["user_id"] != float64(7) {
		t.Errorf("expected user_id 7, got %v", entry["user_id"])
	}

	if _, ok := entry["key_id"]; ok {
		t.Errorf("expected no key_id for JWT request, got %v", entry["key_id"])
	}

	if entry["status"] != float64(http.StatusOK) {
		t.Errorf("expected status 200, got %v", entry["status"])
	}
}

func TestRouter_LogsAPIKeyRequestWithKeyID(t *testing.T) {
	pool := newTestPool(t)
	jwks := newTestJWKS(t)
	logger, buf := newLogCapture()
	router := newRouter(pool, "http://localhost:8080", jwks.server.URL, testAllowedOrigin, logger)

	pool.ExpectQuery(`SELECT id, workspace_id, project_id`).
		WithArgs(pgxmock.AnyArg()).
		WillReturnRows(pgxmock.NewRows([]string{"id", "workspace_id", "project_id"}).AddRow(12, 34, nil))
	pool.ExpectQuery(`SELECT i\.id, i\.display_id, it\.name, i\.title, i\.status, p\.display_id`).
		WithArgs("", 34).
		WillReturnRows(pgxmock.NewRows([]string{"id", "display_id", "type_name", "title", "status", "parent_display_id"}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/issues", nil)
	req.Header.Set("Authorization", "Bearer dgr_test_key")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	entry := decodeSingleLog(t, buf)

	if entry["key_id"] != float64(12) {
		t.Errorf("expected key_id 12, got %v", entry["key_id"])
	}

	if _, ok := entry["user_id"]; ok {
		t.Errorf("expected no user_id for API key request, got %v", entry["user_id"])
	}

	if entry["status"] != float64(http.StatusOK) {
		t.Errorf("expected status 200, got %v", entry["status"])
	}
}

func TestRouter_ProjectDBErrorLogsError(t *testing.T) {
	pool := newTestPool(t)
	jwks := newTestJWKS(t)
	logger, buf := newLogCapture()
	router := newRouter(pool, "http://localhost:8080", jwks.server.URL, testAllowedOrigin, logger)

	pool.ExpectQuery(`SELECT id FROM users WHERE supabase_id = \$1`).
		WithArgs(testSupabaseID).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(7))
	pool.ExpectQuery(`SELECT workspace_id FROM workspace_members WHERE user_id = \$1 AND workspace_id = \$2`).
		WithArgs(7, 21).
		WillReturnRows(pgxmock.NewRows([]string{"workspace_id"}).AddRow(21))
	pool.ExpectQuery(`SELECT id FROM projects WHERE workspace_id = \$1 AND slug = \$2`).
		WithArgs(21, "my-first-project").
		WillReturnError(errors.New("project lookup failed"))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/my-first-project/issues", nil)
	req.Header.Set("Authorization", "Bearer "+jwks.token(t))
	req.Header.Set("X-Workspace-ID", "21")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d: %s", rec.Code, rec.Body.String())
	}

	entry := decodeSingleLog(t, buf)

	if entry["level"] != "ERROR" {
		t.Errorf("expected ERROR level, got %v", entry["level"])
	}

	if entry["status"] != float64(http.StatusInternalServerError) {
		t.Errorf("expected status 500, got %v", entry["status"])
	}

	if entry["error"] != "project lookup failed" {
		t.Errorf("expected recorded error, got %v", entry["error"])
	}

	if entry["user_id"] != float64(7) {
		t.Errorf("expected user_id 7, got %v", entry["user_id"])
	}
}

func TestRouter_UnauthorizedLogsWithoutIdentity(t *testing.T) {
	pool := newTestPool(t)
	jwks := newTestJWKS(t)
	logger, buf := newLogCapture()
	router := newRouter(pool, "http://localhost:8080", jwks.server.URL, testAllowedOrigin, logger)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/issues", nil))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", rec.Code, rec.Body.String())
	}

	entry := decodeSingleLog(t, buf)

	if entry["status"] != float64(http.StatusUnauthorized) {
		t.Errorf("expected status 401, got %v", entry["status"])
	}

	if entry["request_id"] == "" {
		t.Error("expected request_id on unauthorized request log")
	}

	for _, key := range []string{"user_id", "key_id"} {
		if _, ok := entry[key]; ok {
			t.Errorf("expected %s to be omitted, got %v", key, entry[key])
		}
	}
}
