package search

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/mbaquerizo/dagger/internal/auth"
	"github.com/pashagolub/pgxmock/v5"
)

var searchColumns = []string{"type", "id", "display_id", "title", "status", "project_id", "rank", "snippet"}

const searchQueryPattern = `WITH matches AS \( SELECT 'issue'::text AS type, i\.id, i\.display_id, i\.title, i\.status, i\.project_id, ts_rank_cd\(i\.search_tsv, websearch_to_tsquery\('english', \$1\)\) AS rank, ts_headline\('english', coalesce\(i\.body, i\.title\), websearch_to_tsquery\('english', \$1\), 'MaxWords=35,StartSel=<b>,StopSel=</b>'\) AS snippet FROM issues i`

const searchProjectScopePattern = `SELECT EXISTS \(SELECT 1 FROM projects WHERE id = \$1 AND workspace_id = \$2\)`

func newSearchPool(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()

	pool, err := pgxmock.NewPool()

	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}

	t.Cleanup(func() { pool.Close() })

	return pool
}

func searchRequest(target string, workspaceID int) *http.Request {
	r := httptest.NewRequest(http.MethodGet, target, nil)

	return r.WithContext(auth.WithWorkspaceID(r.Context(), workspaceID))
}

func TestHandler_Search_MissingQuery(t *testing.T) {
	pool := newSearchPool(t)

	w := httptest.NewRecorder()
	NewSearchHandler(pool)(w, searchRequest("/api/v1/search", 1))

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}

	if body := strings.TrimSpace(w.Body.String()); body != `{"error":"invalid_query"}` {
		t.Errorf("expected invalid_query error, got %s", body)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unexpected database calls: %v", err)
	}
}

func TestHandler_Search_ShortQuery(t *testing.T) {
	queries := []string{"a", " a ", "é"}

	for _, raw := range queries {
		t.Run(raw, func(t *testing.T) {
			pool := newSearchPool(t)

			w := httptest.NewRecorder()
			NewSearchHandler(pool)(w, searchRequest("/api/v1/search?q="+url.QueryEscape(raw), 1))

			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
			}

			if body := strings.TrimSpace(w.Body.String()); body != `{"error":"invalid_query"}` {
				t.Errorf("expected invalid_query error, got %s", body)
			}

			if err := pool.ExpectationsWereMet(); err != nil {
				t.Errorf("unexpected database calls: %v", err)
			}
		})
	}
}

func TestHandler_Search_NoResults(t *testing.T) {
	pool := newSearchPool(t)

	pool.ExpectQuery(searchQueryPattern).
		WithArgs("bug", 1, nil, 50, 0).
		WillReturnRows(pgxmock.NewRows(searchColumns))

	w := httptest.NewRecorder()
	NewSearchHandler(pool)(w, searchRequest("/api/v1/search?q=bug", 1))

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

func TestHandler_Search_RankedResults(t *testing.T) {
	pool := newSearchPool(t)

	pool.ExpectQuery(searchQueryPattern).
		WithArgs("auth session", 1, nil, 10, 0).
		WillReturnRows(pgxmock.NewRows(searchColumns).
			AddRow("issue", 42, "DGR-42", "Auth session handling", "open", 5, float32(0.6), "The <b>auth</b> <b>session</b> is verified.").
			AddRow("doc", 3, "DGR-3", "Auth session ADR", "approved", 5, float32(0.3), "Discusses the <b>auth</b> <b>session</b> design."))

	w := httptest.NewRecorder()
	NewSearchHandler(pool)(w, searchRequest("/api/v1/search?q=auth+session&limit=10", 1))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var results []SearchResult

	if err := json.Unmarshal(w.Body.Bytes(), &results); err != nil {
		t.Fatalf("decoding response: %v", err)
	}

	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}

	if results[0].Type != "issue" || results[0].ID != 42 || results[0].Rank != float32(0.6) {
		t.Errorf("expected issue first, got %+v", results[0])
	}

	if results[1].Type != "doc" || results[1].ID != 3 || results[1].Rank != float32(0.3) {
		t.Errorf("expected doc second, got %+v", results[1])
	}

	for i, result := range results {
		if result.Snippet == "" {
			t.Errorf("expected non-empty snippet for result %d", i)
		}

		if !strings.Contains(result.Snippet, "<b>") {
			t.Errorf("expected highlighted snippet for result %d, got %q", i, result.Snippet)
		}
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestHandler_Search_PaginationArgs(t *testing.T) {
	pool := newSearchPool(t)

	pool.ExpectQuery(searchQueryPattern).
		WithArgs("bug", 1, nil, 5, 15).
		WillReturnRows(pgxmock.NewRows(searchColumns))

	w := httptest.NewRecorder()
	NewSearchHandler(pool)(w, searchRequest("/api/v1/search?q=bug&limit=5&offset=15", 1))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestHandler_Search_ProjectScoped(t *testing.T) {
	pool := newSearchPool(t)

	pool.ExpectQuery(searchProjectScopePattern).
		WithArgs(5, 1).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(true))
	pool.ExpectQuery(searchQueryPattern).
		WithArgs("bug", 1, 5, 50, 0).
		WillReturnRows(pgxmock.NewRows(searchColumns).
			AddRow("issue", 7, "MFP-7", "Scoped bug", "open", 5, float32(0.5), "A <b>bug</b> in project 5."))

	w := httptest.NewRecorder()
	NewSearchHandler(pool)(w, searchRequest("/api/v1/search?q=bug&project_id=5", 1))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	if !strings.Contains(w.Body.String(), "MFP-7") {
		t.Errorf("expected scoped result, got %s", w.Body.String())
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestHandler_Search_ForeignProjectForbidden(t *testing.T) {
	pool := newSearchPool(t)

	pool.ExpectQuery(searchProjectScopePattern).
		WithArgs(9, 1).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))

	w := httptest.NewRecorder()
	NewSearchHandler(pool)(w, searchRequest("/api/v1/search?q=bug&project_id=9", 1))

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

func TestHandler_Search_NoWorkspace(t *testing.T) {
	pool := newSearchPool(t)

	r := httptest.NewRequest(http.MethodGet, "/api/v1/search?q=bug", nil)
	w := httptest.NewRecorder()

	NewSearchHandler(pool)(w, r)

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

func TestHandler_Search_InvalidLimit(t *testing.T) {
	pool := newSearchPool(t)

	w := httptest.NewRecorder()
	NewSearchHandler(pool)(w, searchRequest("/api/v1/search?q=bug&limit=0", 1))

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}

	if body := strings.TrimSpace(w.Body.String()); body != `{"error":"invalid_limit"}` {
		t.Errorf("expected invalid_limit error, got %s", body)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unexpected database calls: %v", err)
	}
}
