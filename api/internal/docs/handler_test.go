package docs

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

func TestHandler_GetDoc_Success(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	body := "ADR content"

	mockPool.ExpectQuery(`SELECT d\.id, d\.display_id, d\.type, d\.title, d\.body, d\.status`).
		WithArgs("DGR-3", 1).
		WillReturnRows(pgxmock.NewRows([]string{"id", "display_id", "type", "title", "body", "status", "workspace_id", "project_id", "p_id", "p_project_id", "p_display_id", "p_title"}).
			AddRow(5, "DGR-3", "adr", "Test ADR", &body, "approved", 1, 1, nil, nil, nil, nil))

	r := httptest.NewRequest(http.MethodGet, "/api/v1/agent/docs/DGR-3", nil)
	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-3")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewGetDocHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	ct := w.Header().Get("Content-Type")
	if ct != "text/markdown" {
		t.Errorf("expected Content-Type text/markdown, got %s", ct)
	}

	bodyStr := w.Body.String()
	if bodyStr == "" {
		t.Error("expected non-empty body")
	}
	if !strings.Contains(bodyStr, "# DGR-3: Test ADR") {
		t.Errorf("expected header in response, got:\n%s", bodyStr)
	}
	if !strings.Contains(bodyStr, "ADR content") {
		t.Errorf("expected body content in response, got:\n%s", bodyStr)
	}
}

func TestHandler_GetDoc_NotFound(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	mockPool.ExpectQuery(`SELECT d\.id, d\.display_id, d\.type, d\.title, d\.body, d\.status`).
		WithArgs("DGR-999", 1).
		WillReturnRows(pgxmock.NewRows([]string{"id", "display_id", "type", "title", "body", "status", "workspace_id", "project_id", "p_id", "p_project_id", "p_display_id", "p_title"}))

	r := httptest.NewRequest(http.MethodGet, "/api/v1/agent/docs/DGR-999", nil)
	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-999")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewGetDocHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestHandler_GetDoc_NoWorkspace(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/agent/docs/DGR-3", nil)

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-3")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewGetDocHandler(nil)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

func TestHandler_GetDoc_MissingDisplayID(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/agent/docs/", nil)
	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewGetDocHandler(nil)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestHandler_UpdateDoc_Success(t *testing.T) {
	mockPool, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherAny))
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	title := "Updated Title"
	bodyStr := "Updated body"
	status := "approved"
	req := UpdateDocRequest{
		Title:  &title,
		Body:   &bodyStr,
		Status: &status,
	}

	body, err := json.Marshal(req)

	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	// Mock the SELECT to check project_id
	mockPool.ExpectQuery("SELECT project_id FROM docs").
		WithArgs("DGR-3", 1).
		WillReturnRows(pgxmock.NewRows([]string{"project_id"}).AddRow(1))

	// Mock the UPDATE
	mockPool.ExpectExec("UPDATE docs").
		WithArgs(title, bodyStr, status, "DGR-3", 1).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))

	r := httptest.NewRequest(http.MethodPatch, "/api/v1/docs/DGR-3", bytes.NewReader(body))

	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))
	r.Header.Set("Content-Type", "application/json")

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-3")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewUpdateDocHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func TestHandler_UpdateDoc_ErrNoFields(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	req := UpdateDocRequest{}

	body, err := json.Marshal(req)

	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	r := httptest.NewRequest(http.MethodPatch, "/api/v1/docs/DGR-3", bytes.NewReader(body))

	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))
	r.Header.Set("Content-Type", "application/json")

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-3")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewUpdateDocHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestHandler_UpdateDoc_ErrEmptyTitle(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	title := ""
	req := UpdateDocRequest{
		Title: &title,
	}

	body, err := json.Marshal(req)

	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	r := httptest.NewRequest(http.MethodPatch, "/api/v1/docs/DGR-3", bytes.NewReader(body))

	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))
	r.Header.Set("Content-Type", "application/json")

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-3")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewUpdateDocHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("expected 422, got %d", w.Code)
	}
}

func TestHandler_UpdateDoc_ErrEmptyBody(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	bodyStr := ""
	req := UpdateDocRequest{
		Body: &bodyStr,
	}

	body, err := json.Marshal(req)

	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	r := httptest.NewRequest(http.MethodPatch, "/api/v1/docs/DGR-3", bytes.NewReader(body))

	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))
	r.Header.Set("Content-Type", "application/json")

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-3")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewUpdateDocHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("expected 422, got %d", w.Code)
	}
}

func TestHandler_UpdateDoc_ErrInvalidStatus(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	status := "invalid"
	req := UpdateDocRequest{
		Status: &status,
	}

	body, err := json.Marshal(req)

	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	r := httptest.NewRequest(http.MethodPatch, "/api/v1/docs/DGR-3", bytes.NewReader(body))

	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))
	r.Header.Set("Content-Type", "application/json")

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-3")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewUpdateDocHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("expected 422, got %d", w.Code)
	}
}

func TestHandler_UpdateDoc_NotFound(t *testing.T) {
	mockPool, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherAny))
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	title := "Updated Title"
	req := UpdateDocRequest{
		Title: &title,
	}

	body, err := json.Marshal(req)

	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	// Mock the SELECT - doc not found
	mockPool.ExpectQuery("SELECT project_id FROM docs").
		WithArgs("DGR-999", 1).
		WillReturnError(pgx.ErrNoRows)

	r := httptest.NewRequest(http.MethodPatch, "/api/v1/docs/DGR-999", bytes.NewReader(body))

	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))
	r.Header.Set("Content-Type", "application/json")

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-999")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewUpdateDocHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestHandler_UpdateDoc_ProjectIDMismatch(t *testing.T) {
	mockPool, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherAny))
	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}
	t.Cleanup(func() { mockPool.Close() })

	title := "Updated Title"
	req := UpdateDocRequest{
		Title: &title,
	}

	body, err := json.Marshal(req)

	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	// Mock the SELECT - doc exists with project_id=1, but request has project_id=2
	mockPool.ExpectQuery("SELECT project_id FROM docs").
		WithArgs("DGR-3", 1).
		WillReturnRows(pgxmock.NewRows([]string{"project_id"}).AddRow(1))

	r := httptest.NewRequest(http.MethodPatch, "/api/v1/docs/DGR-3", bytes.NewReader(body))

	r = r.WithContext(auth.WithWorkspaceID(r.Context(), 1))
	r = r.WithContext(auth.WithProjectID(r.Context(), 2))
	r.Header.Set("Content-Type", "application/json")

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-3")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewUpdateDocHandler(mockPool)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", w.Code)
	}
}

func TestHandler_UpdateDoc_NoWorkspace(t *testing.T) {
	title := "Updated Title"
	req := UpdateDocRequest{
		Title: &title,
	}

	body, err := json.Marshal(req)

	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	r := httptest.NewRequest(http.MethodPatch, "/api/v1/docs/DGR-3", bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", "DGR-3")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	w := httptest.NewRecorder()

	handler := NewUpdateDocHandler(nil)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

func newDocsReadPool(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()

	mockPool, err := pgxmock.NewPool()

	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}

	t.Cleanup(func() { mockPool.Close() })

	return mockPool
}

func listDocsRequest(target string, workspaceID int) *http.Request {
	r := httptest.NewRequest(http.MethodGet, target, nil)

	return r.WithContext(auth.WithWorkspaceID(r.Context(), workspaceID))
}

func jsonDocsRequest(target string, workspaceID int, displayID string) *http.Request {
	r := listDocsRequest(target, workspaceID)

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("displayId", displayID)
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))

	return r
}

var docListColumns = []string{"id", "display_id", "type", "title", "status", "parent_display_id", "project_id", "created_at"}

var docDetailColumns = []string{
	"id", "display_id", "type", "title", "body", "status",
	"project_id", "workspace_id", "parent_id", "created_at",
	"parent_display_id", "parent_project_id",
}

const docListQueryPattern = `SELECT d\.id, d\.display_id, d\.type, d\.title, d\.status, p\.display_id, d\.project_id, d\.created_at FROM docs d LEFT JOIN docs p ON p\.id = d\.parent_id AND p\.workspace_id = d\.workspace_id`
const docDetailQueryPattern = `SELECT d\.id, d\.display_id, d\.type, d\.title, d\.body, d\.status, d\.project_id, d\.workspace_id, d\.parent_id, d\.created_at, p\.display_id, p\.project_id FROM docs d LEFT JOIN docs p ON p\.id = d\.parent_id AND p\.workspace_id = d\.workspace_id WHERE d\.display_id = \$1 AND d\.workspace_id = \$2`
const projectScopeQueryPattern = `SELECT EXISTS \(SELECT 1 FROM projects WHERE id = \$1 AND workspace_id = \$2\)`

func TestHandler_ListDocs_Empty(t *testing.T) {
	pool := newDocsReadPool(t)

	pool.ExpectQuery(docListQueryPattern).
		WithArgs(1, nil, 50, 0).
		WillReturnRows(pgxmock.NewRows(docListColumns))

	w := httptest.NewRecorder()
	NewListDocsHandler(pool)(w, listDocsRequest("/api/v1/docs", 1))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected Content-Type application/json, got %s", ct)
	}

	if body := strings.TrimSpace(w.Body.String()); body != "[]" {
		t.Errorf("expected body [], got %q", body)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestHandler_ListDocs_Paginated(t *testing.T) {
	pool := newDocsReadPool(t)

	newest := time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC)
	older := time.Date(2026, 3, 1, 9, 30, 0, 0, time.UTC)
	parentDisplayID := "DGR-1"

	pool.ExpectQuery(docListQueryPattern).
		WithArgs(1, nil, 20, 40).
		WillReturnRows(pgxmock.NewRows(docListColumns).
			AddRow(12, "DGR-12", "adr", "Newest ADR", "approved", &parentDisplayID, 5, newest).
			AddRow(11, "DGR-11", "exploration", "Older ADR", "proposed", nil, 5, older))

	w := httptest.NewRecorder()
	NewListDocsHandler(pool)(w, listDocsRequest("/api/v1/docs?limit=20&offset=40", 1))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var docs []DocSummary

	if err := json.Unmarshal(w.Body.Bytes(), &docs); err != nil {
		t.Fatalf("decoding response: %v", err)
	}

	if len(docs) != 2 {
		t.Fatalf("expected 2 docs, got %d", len(docs))
	}

	if docs[0].DisplayID != "DGR-12" || docs[1].DisplayID != "DGR-11" {
		t.Errorf("expected newest-first order, got %s then %s", docs[0].DisplayID, docs[1].DisplayID)
	}

	if docs[0].DocType != "adr" || docs[0].Status != "approved" || docs[0].ProjectID != 5 {
		t.Errorf("unexpected first doc: %+v", docs[0])
	}

	if docs[0].ParentDisplayID == nil || *docs[0].ParentDisplayID != parentDisplayID {
		t.Errorf("expected parentDisplayId %s, got %v", parentDisplayID, docs[0].ParentDisplayID)
	}

	if !docs[0].CreatedAt.Equal(newest) {
		t.Errorf("expected createdAt %v, got %v", newest, docs[0].CreatedAt)
	}

	if docs[1].ParentDisplayID != nil {
		t.Errorf("expected nil parentDisplayId, got %v", *docs[1].ParentDisplayID)
	}

	if strings.Contains(w.Body.String(), `"parentDisplayId":null`) {
		t.Errorf("expected parentDisplayId omitted when nil, got %s", w.Body.String())
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestHandler_ListDocs_ProjectScoped(t *testing.T) {
	pool := newDocsReadPool(t)

	created := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)

	pool.ExpectQuery(projectScopeQueryPattern).
		WithArgs(5, 1).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(true))
	pool.ExpectQuery(docListQueryPattern).
		WithArgs(1, 5, 50, 0).
		WillReturnRows(pgxmock.NewRows(docListColumns).
			AddRow(3, "MFP-3", "adr", "Scoped ADR", "approved", nil, 5, created))

	w := httptest.NewRecorder()
	NewListDocsHandler(pool)(w, listDocsRequest("/api/v1/docs?project_id=5", 1))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	if !strings.Contains(w.Body.String(), "MFP-3") {
		t.Errorf("expected scoped doc in response, got %s", w.Body.String())
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestHandler_ListDocs_ForeignProjectForbidden(t *testing.T) {
	pool := newDocsReadPool(t)

	pool.ExpectQuery(projectScopeQueryPattern).
		WithArgs(9, 1).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))

	w := httptest.NewRecorder()
	NewListDocsHandler(pool)(w, listDocsRequest("/api/v1/docs?project_id=9", 1))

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

func TestHandler_ListDocs_InvalidLimitNoQuery(t *testing.T) {
	for _, limit := range []string{"0", "-5", "abc"} {
		t.Run(limit, func(t *testing.T) {
			pool := newDocsReadPool(t)

			w := httptest.NewRecorder()
			NewListDocsHandler(pool)(w, listDocsRequest("/api/v1/docs?limit="+limit, 1))

			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
			}

			if body := strings.TrimSpace(w.Body.String()); body != `{"error":"invalid_limit"}` {
				t.Errorf("expected invalid_limit error, got %s", body)
			}

			if err := pool.ExpectationsWereMet(); err != nil {
				t.Errorf("unexpected database calls: %v", err)
			}
		})
	}
}

func TestHandler_ListDocs_InvalidOffsetNoQuery(t *testing.T) {
	pool := newDocsReadPool(t)

	w := httptest.NewRecorder()
	NewListDocsHandler(pool)(w, listDocsRequest("/api/v1/docs?offset=-1", 1))

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}

	if body := strings.TrimSpace(w.Body.String()); body != `{"error":"invalid_offset"}` {
		t.Errorf("expected invalid_offset error, got %s", body)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unexpected database calls: %v", err)
	}
}

func TestHandler_ListDocs_LimitClamped(t *testing.T) {
	pool := newDocsReadPool(t)

	pool.ExpectQuery(docListQueryPattern).
		WithArgs(1, nil, 100, 0).
		WillReturnRows(pgxmock.NewRows(docListColumns))

	w := httptest.NewRecorder()
	NewListDocsHandler(pool)(w, listDocsRequest("/api/v1/docs?limit=250", 1))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestHandler_ListDocs_NoWorkspace(t *testing.T) {
	pool := newDocsReadPool(t)

	r := httptest.NewRequest(http.MethodGet, "/api/v1/docs", nil)
	w := httptest.NewRecorder()

	NewListDocsHandler(pool)(w, r)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}

	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected Content-Type application/json, got %s", ct)
	}

	if body := strings.TrimSpace(w.Body.String()); body != `{"error":"unauthorized"}` {
		t.Errorf("expected unauthorized error, got %s", body)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unexpected database calls: %v", err)
	}
}

func TestHandler_GetDocJSON_Success(t *testing.T) {
	pool := newDocsReadPool(t)

	body := "ADR content"
	created := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)

	pool.ExpectQuery(docDetailQueryPattern).
		WithArgs("DGR-3", 1).
		WillReturnRows(pgxmock.NewRows(docDetailColumns).
			AddRow(5, "DGR-3", "adr", "Test ADR", &body, "approved", 1, 1, nil, created, nil, nil))

	w := httptest.NewRecorder()
	NewGetDocJSONHandler(pool)(w, jsonDocsRequest("/api/v1/docs/DGR-3", 1, "DGR-3"))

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

	var doc Doc

	if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil {
		t.Fatalf("decoding response: %v", err)
	}

	if doc.DisplayID != "DGR-3" || doc.DocType != "adr" || doc.Title != "Test ADR" {
		t.Errorf("unexpected doc: %+v", doc)
	}

	if doc.Body == nil || *doc.Body != body {
		t.Errorf("expected body %q, got %v", body, doc.Body)
	}

	if !doc.CreatedAt.Equal(created) {
		t.Errorf("expected createdAt %v, got %v", created, doc.CreatedAt)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestHandler_GetDocJSON_NotFound(t *testing.T) {
	pool := newDocsReadPool(t)

	pool.ExpectQuery(docDetailQueryPattern).
		WithArgs("DGR-999", 1).
		WillReturnRows(pgxmock.NewRows(docDetailColumns))

	w := httptest.NewRecorder()
	NewGetDocJSONHandler(pool)(w, jsonDocsRequest("/api/v1/docs/DGR-999", 1, "DGR-999"))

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

func TestHandler_GetDocJSON_ProjectMismatch(t *testing.T) {
	pool := newDocsReadPool(t)

	created := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)

	pool.ExpectQuery(docDetailQueryPattern).
		WithArgs("DGR-3", 1).
		WillReturnRows(pgxmock.NewRows(docDetailColumns).
			AddRow(5, "DGR-3", "adr", "Test ADR", nil, "approved", 1, 1, nil, created, nil, nil))

	r := jsonDocsRequest("/api/v1/docs/DGR-3", 1, "DGR-3")
	r = r.WithContext(auth.WithProjectID(r.Context(), 2))

	w := httptest.NewRecorder()
	NewGetDocJSONHandler(pool)(w, r)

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

func TestHandler_GetDocJSON_InvalidProjectID(t *testing.T) {
	pool := newDocsReadPool(t)

	w := httptest.NewRecorder()
	NewGetDocJSONHandler(pool)(w, jsonDocsRequest("/api/v1/docs/DGR-3?project_id=abc", 1, "DGR-3"))

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}

	if body := strings.TrimSpace(w.Body.String()); body != `{"error":"invalid_project_id"}` {
		t.Errorf("expected invalid_project_id error, got %s", body)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unexpected database calls: %v", err)
	}
}

func TestHandler_GetDocJSON_MissingDisplayID(t *testing.T) {
	pool := newDocsReadPool(t)

	w := httptest.NewRecorder()
	NewGetDocJSONHandler(pool)(w, jsonDocsRequest("/api/v1/docs/", 1, ""))

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}

	if body := strings.TrimSpace(w.Body.String()); body != `{"error":"invalid_display_id"}` {
		t.Errorf("expected invalid_display_id error, got %s", body)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unexpected database calls: %v", err)
	}
}
