package issues

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/mbaquerizo/dagger/internal/auth"
	"github.com/pashagolub/pgxmock/v5"
)

func TestHandler_GetIssue_Success(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	issueBody := "Issue description"

	// Issue query
	mockPool.ExpectQuery(`SELECT i.id, i.display_id, it.name`).
		WithArgs("DGR-42", 1).
		WillReturnRows(pgxmock.NewRows([]string{"id", "display_id", "type_name", "title", "body", "status", "parent_id", "project_id", "workspace_id"}).
			AddRow(1, "DGR-42", "story", "Test Issue", &issueBody, "open", nil, 1, 1))

	// Linked docs — empty
	mockPool.ExpectQuery(`SELECT d.id, d.display_id, d.type`).
		WithArgs(1, 1).
		WillReturnRows(pgxmock.NewRows([]string{"id", "display_id", "type", "title", "body", "status"}))

	// No parent (parent_id is nil), skip

	// Children — empty
	mockPool.ExpectQuery(`SELECT i.id, i.display_id, it.name`).
		WithArgs(1, 1).
		WillReturnRows(pgxmock.NewRows([]string{"id", "display_id", "type_name", "title", "body", "status", "parent_id", "project_id", "workspace_id"}))

	// Related issues — empty
	mockPool.ExpectQuery(`SELECT i.display_id, i.title, r.name`).
		WithArgs(1, 1).
		WillReturnRows(pgxmock.NewRows([]string{"display_id", "title", "relation_type"}))

	r := httptest.NewRequest(http.MethodGet, "/api/v1/agent/issues/DGR-42", nil)
	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-42")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewGetIssueHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	ct := w.Header().Get("Content-Type")
	if ct != "text/markdown" {
		t.Errorf("expected Content-Type text/markdown, got %s", ct)
	}

	body := w.Body.String()
	if body == "" {
		t.Error("expected non-empty body")
	}
	if !strings.Contains(body, "# DGR-42: Test Issue") {
		t.Errorf("expected header in body, got:\n%s", body)
	}
}

func TestHandler_GetIssue_NotFound(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	mockPool.ExpectQuery(`SELECT i.id, i.display_id, it.name`).
		WithArgs("DGR-999", 1).
		WillReturnRows(pgxmock.NewRows([]string{"id", "display_id", "type_name", "title", "body", "status", "parent_id", "project_id", "workspace_id"}))

	r := httptest.NewRequest(http.MethodGet, "/api/v1/agent/issues/DGR-999", nil)
	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-999")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewGetIssueHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestHandler_GetIssue_NoWorkspace(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/agent/issues/DGR-42", nil)

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-42")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	// handler should fail fast without workspace context
	handler := NewGetIssueHandler(nil)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

func TestHandler_GetIssue_ScopedTokenSuccess(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	issueBody := "Issue description"

	// Issue query
	mockPool.ExpectQuery(`SELECT i.id, i.display_id, it.name`).
		WithArgs("DGR-42", 1).
		WillReturnRows(pgxmock.NewRows([]string{"id", "display_id", "type_name", "title", "body", "status", "parent_id", "project_id", "workspace_id"}).
			AddRow(1, "DGR-42", "story", "Test Issue", &issueBody, "open", nil, 1, 1))

	// Linked docs — empty
	mockPool.ExpectQuery(`SELECT d.id, d.display_id, d.type`).
		WithArgs(1, 1, 1).
		WillReturnRows(pgxmock.NewRows([]string{"id", "display_id", "type", "title", "body", "status"}))

	// No parent (parent_id is nil), skip

	// Children — empty
	mockPool.ExpectQuery(`SELECT i.id, i.display_id, it.name`).
		WithArgs(1, 1, 1).
		WillReturnRows(pgxmock.NewRows([]string{"id", "display_id", "type_name", "title", "body", "status", "parent_id", "project_id", "workspace_id"}))

	// Related issues — empty
	mockPool.ExpectQuery(`SELECT i.display_id, i.title, r.name`).
		WithArgs(1, 1, 1).
		WillReturnRows(pgxmock.NewRows([]string{"display_id", "title", "relation_type"}))

	r := httptest.NewRequest(http.MethodGet, "/api/v1/agent/issues/DGR-42", nil)
	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))
	r = r.WithContext(auth.WithProjectID(r.Context(), 1))

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-42")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewGetIssueHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	ct := w.Header().Get("Content-Type")
	if ct != "text/markdown" {
		t.Errorf("expected Content-Type text/markdown, got %s", ct)
	}

	body := w.Body.String()
	if body == "" {
		t.Error("expected non-empty body")
	}
	if !strings.Contains(body, "# DGR-42: Test Issue") {
		t.Errorf("expected header in body, got:\n%s", body)
	}

}

func TestHandler_GetIssue_ScopedTokenProjectIDMismatch(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	issueBody := "Issue description"

	// Issue query
	mockPool.ExpectQuery(`SELECT i.id, i.display_id, it.name`).
		WithArgs("DGR-42", 1).
		WillReturnRows(pgxmock.NewRows([]string{"id", "display_id", "type_name", "title", "body", "status", "parent_id", "project_id", "workspace_id"}).
			AddRow(1, "DGR-42", "story", "Test Issue", &issueBody, "open", nil, 1, 1))

	r := httptest.NewRequest(http.MethodGet, "/api/v1/agent/issues/DGR-42", nil)
	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))
	r = r.WithContext(auth.WithProjectID(r.Context(), 2))

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-42")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewGetIssueHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", w.Code)
	}

}

func TestHandler_ListIssues_Success(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	mockPool.ExpectQuery(`SELECT i.id, i.display_id, it.name`).
		WithArgs("open", 1).
		WillReturnRows(pgxmock.NewRows([]string{"id", "display_id", "title", "status", "type_name", "parent_display_id"}).
			AddRow(1, "DGR-1", "First issue", "open", "story", nil))

	r := httptest.NewRequest(http.MethodGet, "/api/v1/issues?status=open", nil)
	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))

	w := httptest.NewRecorder()

	handler := NewListIssuesHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	ct := w.Header().Get("Content-Type")
	if ct != "application/json" {
		t.Errorf("expected Content-Type application/json, got %s", ct)
	}

	body := w.Body.String()
	if !strings.Contains(body, "DGR-1") {
		t.Errorf("expected DGR-1 in response, got %s", body)
	}
}

func TestHandler_ListIssues_DefaultsToAll(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	mockPool.ExpectQuery(`SELECT i.id, i.display_id, it.name`).
		WithArgs("", 1).
		WillReturnRows(pgxmock.NewRows([]string{"id", "display_id", "title", "status", "type_name", "parent_display_id"}))

	// No ?status= query param — handler should default to "all"
	r := httptest.NewRequest(http.MethodGet, "/api/v1/issues", nil)
	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))

	w := httptest.NewRecorder()

	handler := NewListIssuesHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func TestHandler_ListIssues_NoWorkspace(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/issues", nil)

	w := httptest.NewRecorder()

	handler := NewListIssuesHandler(nil)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

func TestHandler_UpdateIssueStatus_Success(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	req := UpdateStatusRequest{
		Status: "in-review",
	}

	body, err := json.Marshal(req)

	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	mockPool.ExpectExec(`UPDATE issues`).
		WithArgs(req.Status, "DGR-42", 1).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))

	r := httptest.NewRequest(http.MethodPatch, "/api/v1/issues/DGR-42/status", bytes.NewReader(body))

	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))
	r.Header.Set("Content-Type", "application/json")

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-42")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewUpdateIssueStatusHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func TestHandler_UpdateIssueStatus_ErrInvalidStatus(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	req := UpdateStatusRequest{
		Status: "pegasus",
	}

	body, err := json.Marshal(req)

	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	r := httptest.NewRequest(http.MethodPatch, "/api/v1/issues/DGR-42/status", bytes.NewReader(body))

	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))
	r.Header.Set("Content-Type", "application/json")

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-42")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewUpdateIssueStatusHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("expected 422, got %d", w.Code)
	}
}

func TestHandler_UpdateIssue_Success(t *testing.T) {
	mockPool, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherAny))
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	title := "Updated Title"
	bodyStr := "Updated body"
	status := "in-progress"
	req := UpdateIssueRequest{
		Title:  &title,
		Body:   &bodyStr,
		Status: &status,
	}

	body, err := json.Marshal(req)

	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	// Mock the SELECT to check project_id
	mockPool.ExpectQuery("SELECT project_id FROM issues").
		WithArgs("DGR-42", 1).
		WillReturnRows(pgxmock.NewRows([]string{"project_id"}).AddRow(1))

	// Mock the UPDATE
	mockPool.ExpectExec("UPDATE issues").
		WithArgs(title, bodyStr, status, "DGR-42", 1).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))

	r := httptest.NewRequest(http.MethodPatch, "/api/v1/issues/DGR-42", bytes.NewReader(body))

	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))
	r.Header.Set("Content-Type", "application/json")

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-42")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewUpdateIssueHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func TestHandler_UpdateIssue_ErrNoFields(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	req := UpdateIssueRequest{}

	body, err := json.Marshal(req)

	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	r := httptest.NewRequest(http.MethodPatch, "/api/v1/issues/DGR-42", bytes.NewReader(body))

	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))
	r.Header.Set("Content-Type", "application/json")

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-42")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewUpdateIssueHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestHandler_UpdateIssue_ErrEmptyTitle(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	title := ""
	req := UpdateIssueRequest{
		Title: &title,
	}

	body, err := json.Marshal(req)

	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	r := httptest.NewRequest(http.MethodPatch, "/api/v1/issues/DGR-42", bytes.NewReader(body))

	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))
	r.Header.Set("Content-Type", "application/json")

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-42")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewUpdateIssueHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("expected 422, got %d", w.Code)
	}
}

func TestHandler_UpdateIssue_ErrEmptyBody(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	bodyStr := ""
	req := UpdateIssueRequest{
		Body: &bodyStr,
	}

	body, err := json.Marshal(req)

	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	r := httptest.NewRequest(http.MethodPatch, "/api/v1/issues/DGR-42", bytes.NewReader(body))

	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))
	r.Header.Set("Content-Type", "application/json")

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-42")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewUpdateIssueHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("expected 422, got %d", w.Code)
	}
}

func TestHandler_UpdateIssue_ErrInvalidStatus(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	status := "pegasus"
	req := UpdateIssueRequest{
		Status: &status,
	}

	body, err := json.Marshal(req)

	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	r := httptest.NewRequest(http.MethodPatch, "/api/v1/issues/DGR-42", bytes.NewReader(body))

	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))
	r.Header.Set("Content-Type", "application/json")

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-42")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewUpdateIssueHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("expected 422, got %d", w.Code)
	}
}

func TestHandler_UpdateIssue_NotFound(t *testing.T) {
	mockPool, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherAny))
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	title := "Updated Title"
	req := UpdateIssueRequest{
		Title: &title,
	}

	body, err := json.Marshal(req)

	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	// Mock the SELECT - issue not found
	mockPool.ExpectQuery("SELECT project_id FROM issues").
		WithArgs("DGR-999", 1).
		WillReturnError(pgx.ErrNoRows)

	r := httptest.NewRequest(http.MethodPatch, "/api/v1/issues/DGR-999", bytes.NewReader(body))

	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))
	r.Header.Set("Content-Type", "application/json")

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-999")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewUpdateIssueHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestHandler_UpdateIssue_ProjectIDMismatch(t *testing.T) {
	mockPool, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherAny))
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	title := "Updated Title"
	req := UpdateIssueRequest{
		Title: &title,
	}

	body, err := json.Marshal(req)

	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	// Mock the SELECT - issue exists with project_id=1, but request has project_id=2
	mockPool.ExpectQuery("SELECT project_id FROM issues").
		WithArgs("DGR-42", 1).
		WillReturnRows(pgxmock.NewRows([]string{"project_id"}).AddRow(1))

	r := httptest.NewRequest(http.MethodPatch, "/api/v1/issues/DGR-42", bytes.NewReader(body))

	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))
	r = r.WithContext(auth.WithProjectID(r.Context(), 2))
	r.Header.Set("Content-Type", "application/json")

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-42")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewUpdateIssueHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", w.Code)
	}
}

func TestHandler_UpdateIssue_NoWorkspace(t *testing.T) {
	title := "Updated Title"
	req := UpdateIssueRequest{
		Title: &title,
	}

	body, err := json.Marshal(req)

	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	r := httptest.NewRequest(http.MethodPatch, "/api/v1/issues/DGR-42", bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-42")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewUpdateIssueHandler(nil)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

func TestHandler_AddIssueRelation_Success(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	mockPool.ExpectQuery("SELECT EXISTS.*FROM issues").
		WithArgs(5, 1).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(true))
	mockPool.ExpectQuery("SELECT EXISTS.*FROM issues").
		WithArgs(6, 1).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(true))
	mockPool.ExpectExec("INSERT INTO issue_relations").
		WithArgs(5, 6, "blocks", "blocked_by").
		WillReturnResult(pgxmock.NewResult("INSERT", 2))

	req := AddIssueRelationRequest{
		SourceID:     5,
		TargetID:     6,
		RelationType: "blocks",
	}

	body, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	r := httptest.NewRequest(http.MethodPost, "/api/v1/issues/relations", bytes.NewReader(body))
	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))
	r.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()

	handler := NewAddIssueRelationHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	if err := mockPool.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestHandler_AddIssueRelation_InvalidRelationType(t *testing.T) {
	req := AddIssueRelationRequest{
		SourceID:     5,
		TargetID:     6,
		RelationType: "invalid",
	}

	body, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	r := httptest.NewRequest(http.MethodPost, "/api/v1/issues/relations", bytes.NewReader(body))
	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))
	r.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()

	handler := NewAddIssueRelationHandler(nil)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("expected 422, got %d", w.Code)
	}
}

func TestHandler_AddIssueRelation_SelfRelation(t *testing.T) {
	req := AddIssueRelationRequest{
		SourceID:     5,
		TargetID:     5,
		RelationType: "blocks",
	}

	body, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	r := httptest.NewRequest(http.MethodPost, "/api/v1/issues/relations", bytes.NewReader(body))
	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))
	r.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()

	handler := NewAddIssueRelationHandler(nil)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("expected 422, got %d", w.Code)
	}
}

func TestHandler_AddIssueRelation_NotFound(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	mockPool.ExpectQuery("SELECT EXISTS.*FROM issues").
		WithArgs(999, 1).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))

	req := AddIssueRelationRequest{
		SourceID:     999,
		TargetID:     5,
		RelationType: "blocks",
	}

	body, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	r := httptest.NewRequest(http.MethodPost, "/api/v1/issues/relations", bytes.NewReader(body))
	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))
	r.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()

	handler := NewAddIssueRelationHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestHandler_AddIssueRelation_NoWorkspace(t *testing.T) {
	req := AddIssueRelationRequest{
		SourceID:     5,
		TargetID:     6,
		RelationType: "blocks",
	}

	body, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	r := httptest.NewRequest(http.MethodPost, "/api/v1/issues/relations", bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()

	handler := NewAddIssueRelationHandler(nil)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

var issueDetailColumns = []string{
	"id", "display_id", "type_name", "title", "body", "status",
	"parent_id", "project_id", "workspace_id", "created_at",
}

const issueDetailQueryPattern = `SELECT i\.id, i\.display_id, it\.name, i\.title, i\.body, i\.status, i\.parent_id, i\.project_id, i\.workspace_id, i\.created_at`

func newIssuesReadPool(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()

	mockPool, err := pgxmock.NewPool()

	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}

	t.Cleanup(func() { mockPool.Close() })

	return mockPool
}

func issueJSONRequest(target string, workspaceID int, displayID string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, target, nil)
	r = r.WithContext(auth.WithWorkspaceID(r.Context(), workspaceID))

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", displayID)
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	return r
}

func TestHandler_GetIssueJSON_Success(t *testing.T) {
	pool := newIssuesReadPool(t)

	body := "Issue description"
	created := time.Date(2026, 2, 10, 8, 15, 0, 0, time.UTC)

	pool.ExpectQuery(issueDetailQueryPattern).
		WithArgs("DGR-42", 1).
		WillReturnRows(pgxmock.NewRows(issueDetailColumns).
			AddRow(42, "DGR-42", "story", "Test Issue", &body, "in-progress", nil, 1, 1, created))

	w := httptest.NewRecorder()
	NewGetIssueJSONHandler(pool)(w, issueJSONRequest("/api/v1/issues/DGR-42", 1, "DGR-42"))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected Content-Type application/json, got %s", ct)
	}

	raw := w.Body.String()

	if strings.Contains(raw, "---") {
		t.Errorf("expected JSON, not markdown frontmatter, got %s", raw)
	}

	var issue Issue

	if err := json.Unmarshal(w.Body.Bytes(), &issue); err != nil {
		t.Fatalf("decoding response: %v", err)
	}

	if issue.ID != 42 || issue.DisplayID != "DGR-42" {
		t.Errorf("unexpected issue identity: %+v", issue)
	}

	if issue.TypeName != "story" {
		t.Errorf("expected type story from issue_types join, got %q", issue.TypeName)
	}

	if issue.Body == nil || *issue.Body != body {
		t.Errorf("expected body %q, got %v", body, issue.Body)
	}

	if issue.ParentID != nil {
		t.Errorf("expected nil parentId, got %v", *issue.ParentID)
	}

	if issue.ProjectID != 1 || issue.WorkspaceID != 1 {
		t.Errorf("unexpected scope ids: project %d workspace %d", issue.ProjectID, issue.WorkspaceID)
	}

	if !issue.CreatedAt.Equal(created) {
		t.Errorf("expected createdAt %v, got %v", created, issue.CreatedAt)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestHandler_GetIssueJSON_NotFound(t *testing.T) {
	pool := newIssuesReadPool(t)

	pool.ExpectQuery(issueDetailQueryPattern).
		WithArgs("DGR-999", 1).
		WillReturnRows(pgxmock.NewRows(issueDetailColumns))

	w := httptest.NewRecorder()
	NewGetIssueJSONHandler(pool)(w, issueJSONRequest("/api/v1/issues/DGR-999", 1, "DGR-999"))

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", w.Code, w.Body.String())
	}

	if body := strings.TrimSpace(w.Body.String()); body != `{"error":"not_found"}` {
		t.Errorf("expected not_found error, got %s", body)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestHandler_GetIssueJSON_ProjectMismatchForbidden(t *testing.T) {
	pool := newIssuesReadPool(t)

	created := time.Date(2026, 2, 10, 8, 15, 0, 0, time.UTC)

	pool.ExpectQuery(issueDetailQueryPattern).
		WithArgs("DGR-42", 1).
		WillReturnRows(pgxmock.NewRows(issueDetailColumns).
			AddRow(42, "DGR-42", "story", "Test Issue", nil, "open", nil, 1, 1, created))

	r := issueJSONRequest("/api/v1/issues/DGR-42", 1, "DGR-42")
	r = r.WithContext(auth.WithProjectID(r.Context(), 2))

	w := httptest.NewRecorder()
	NewGetIssueJSONHandler(pool)(w, r)

	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", w.Code, w.Body.String())
	}

	if body := strings.TrimSpace(w.Body.String()); body != `{"error":"forbidden"}` {
		t.Errorf("expected forbidden error, got %s", body)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestHandler_GetIssueJSON_ForeignProjectForbidden(t *testing.T) {
	pool := newIssuesReadPool(t)

	pool.ExpectQuery(`SELECT EXISTS \(SELECT 1 FROM projects WHERE id = \$1 AND workspace_id = \$2\)`).
		WithArgs(9, 1).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))

	w := httptest.NewRecorder()
	NewGetIssueJSONHandler(pool)(w, issueJSONRequest("/api/v1/issues/DGR-42?project_id=9", 1, "DGR-42"))

	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", w.Code, w.Body.String())
	}

	if body := strings.TrimSpace(w.Body.String()); body != `{"error":"forbidden"}` {
		t.Errorf("expected forbidden error, got %s", body)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestHandler_GetIssueJSON_NoWorkspace(t *testing.T) {
	pool := newIssuesReadPool(t)

	r := httptest.NewRequest(http.MethodGet, "/api/v1/issues/DGR-42", nil)

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-42")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()
	NewGetIssueJSONHandler(pool)(w, r)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}

	if body := strings.TrimSpace(w.Body.String()); body != `{"error":"unauthorized"}` {
		t.Errorf("expected unauthorized error, got %s", body)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unexpected database calls: %v", err)
	}
}
