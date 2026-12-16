package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/pashagolub/pgxmock/v5"
)

func requestWithSlug(method, target, slug string, identity Identity) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	req = req.WithContext(WithIdentity(context.Background(), identity))

	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add("projectSlug", slug)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, chiCtx))

	return req
}

func TestRequireProject_ResolvesWithinWorkspace(t *testing.T) {
	pool := newUserPool(t)

	pool.ExpectQuery(`SELECT id FROM users WHERE supabase_id = \$1`).
		WithArgs(testSupabaseID).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(5))
	pool.ExpectQuery(`SELECT workspace_id FROM workspace_members WHERE user_id = \$1 ORDER BY workspace_id LIMIT 1`).
		WithArgs(5).
		WillReturnRows(pgxmock.NewRows([]string{"workspace_id"}).AddRow(9))
	pool.ExpectQuery(`SELECT id FROM projects WHERE workspace_id = \$1 AND slug = \$2`).
		WithArgs(9, "my-first-project").
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(3))

	var gotWorkspaceID, gotProjectID int

	handler := NewRequireProject(pool)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotWorkspaceID, _ = WorkspaceIDFromContext(r.Context())
		gotProjectID, _ = ProjectIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := requestWithSlug(http.MethodGet, "/api/v1/projects/my-first-project/issues", "my-first-project",
		Identity{SupabaseID: testSupabaseID})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	if gotWorkspaceID != 9 || gotProjectID != 3 {
		t.Errorf("got workspace %d project %d, want 9 and 3", gotWorkspaceID, gotProjectID)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestRequireProject_CrossWorkspaceReturns404(t *testing.T) {
	pool := newUserPool(t)

	pool.ExpectQuery(`SELECT id FROM users WHERE supabase_id = \$1`).
		WithArgs(testSupabaseID).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(5))
	pool.ExpectQuery(`SELECT workspace_id FROM workspace_members WHERE user_id = \$1 ORDER BY workspace_id LIMIT 1`).
		WithArgs(5).
		WillReturnRows(pgxmock.NewRows([]string{"workspace_id"}).AddRow(9))
	// The project exists in workspace 10, not 9: scoped lookup finds nothing.
	pool.ExpectQuery(`SELECT id FROM projects WHERE workspace_id = \$1 AND slug = \$2`).
		WithArgs(9, "other-project").
		WillReturnRows(pgxmock.NewRows([]string{"id"}))

	handler := NewRequireProject(pool)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called")
	}))

	req := requestWithSlug(http.MethodGet, "/api/v1/projects/other-project/issues", "other-project",
		Identity{SupabaseID: testSupabaseID})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}

	if body := rec.Body.String(); body != projectNotFoundBody {
		t.Errorf("body = %q, want %q", body, projectNotFoundBody)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestRequireProject_HeaderWorkspaceScopesLookup(t *testing.T) {
	pool := newUserPool(t)

	pool.ExpectQuery(`SELECT id FROM users WHERE supabase_id = \$1`).
		WithArgs(testSupabaseID).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(5))
	pool.ExpectQuery(`SELECT workspace_id FROM workspace_members WHERE user_id = \$1 AND workspace_id = \$2`).
		WithArgs(5, 10).
		WillReturnRows(pgxmock.NewRows([]string{"workspace_id"}).AddRow(10))
	pool.ExpectQuery(`SELECT id FROM projects WHERE workspace_id = \$1 AND slug = \$2`).
		WithArgs(10, "my-first-project").
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(11))

	var gotProjectID int

	handler := NewRequireProject(pool)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotProjectID, _ = ProjectIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := requestWithSlug(http.MethodGet, "/api/v1/projects/my-first-project/issues", "my-first-project",
		Identity{SupabaseID: testSupabaseID})
	req.Header.Set(workspaceHeader, "10")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	if gotProjectID != 11 {
		t.Errorf("project = %d, want 11", gotProjectID)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestRequireProject_MissingSlugReturns404(t *testing.T) {
	pool := newUserPool(t)

	pool.ExpectQuery(`SELECT id FROM users WHERE supabase_id = \$1`).
		WithArgs(testSupabaseID).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(5))
	pool.ExpectQuery(`SELECT workspace_id FROM workspace_members WHERE user_id = \$1 ORDER BY workspace_id LIMIT 1`).
		WithArgs(5).
		WillReturnRows(pgxmock.NewRows([]string{"workspace_id"}).AddRow(9))

	handler := NewRequireProject(pool)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called")
	}))

	req := requestWithSlug(http.MethodGet, "/api/v1/projects//issues", "",
		Identity{SupabaseID: testSupabaseID})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}
