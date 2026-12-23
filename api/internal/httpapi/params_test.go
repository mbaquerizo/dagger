package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/pashagolub/pgxmock/v5"
)

const projectScopeQuery = `SELECT EXISTS \(SELECT 1 FROM projects WHERE id = \$1 AND workspace_id = \$2\)`

func newParamsPool(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()

	pool, err := pgxmock.NewPool()

	if err != nil {
		t.Fatalf("failed to create mock pool: %v", err)
	}

	t.Cleanup(func() { pool.Close() })

	return pool
}

func TestParsePagination_Defaults(t *testing.T) {
	for _, target := range []string{"/api/v1/docs", "/api/v1/docs?limit=&offset="} {
		t.Run(target, func(t *testing.T) {
			pagination, err := ParsePagination(httptest.NewRequest(http.MethodGet, target, nil))

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if pagination.Limit != DefaultLimit || pagination.Offset != 0 {
				t.Fatalf("expected %d/0, got %d/%d", DefaultLimit, pagination.Limit, pagination.Offset)
			}
		})
	}
}

func TestParsePagination_ValuesPassThrough(t *testing.T) {
	pagination, err := ParsePagination(httptest.NewRequest(http.MethodGet, "/api/v1/docs?limit=20&offset=40", nil))

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if pagination.Limit != 20 || pagination.Offset != 40 {
		t.Fatalf("expected 20/40, got %d/%d", pagination.Limit, pagination.Offset)
	}
}

func TestParsePagination_OffsetZeroAllowed(t *testing.T) {
	pagination, err := ParsePagination(httptest.NewRequest(http.MethodGet, "/api/v1/docs?offset=0", nil))

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if pagination.Offset != 0 {
		t.Fatalf("expected offset 0, got %d", pagination.Offset)
	}
}

func TestParsePagination_LimitClamped(t *testing.T) {
	for _, raw := range []string{"101", "250", "10000"} {
		t.Run(raw, func(t *testing.T) {
			pagination, err := ParsePagination(httptest.NewRequest(http.MethodGet, "/api/v1/docs?limit="+raw, nil))

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if pagination.Limit != MaxLimit {
				t.Fatalf("expected limit clamped to %d, got %d", MaxLimit, pagination.Limit)
			}
		})
	}
}

func TestParsePagination_LimitAtMaxKept(t *testing.T) {
	pagination, err := ParsePagination(httptest.NewRequest(http.MethodGet, "/api/v1/docs?limit=100", nil))

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if pagination.Limit != MaxLimit {
		t.Fatalf("expected limit %d, got %d", MaxLimit, pagination.Limit)
	}
}

func TestParsePagination_InvalidLimit(t *testing.T) {
	for _, raw := range []string{"0", "-1", "abc", "1.5"} {
		t.Run(raw, func(t *testing.T) {
			_, err := ParsePagination(httptest.NewRequest(http.MethodGet, "/api/v1/docs?limit="+raw, nil))

			if !errors.Is(err, ErrInvalidLimit) {
				t.Fatalf("expected ErrInvalidLimit, got %v", err)
			}
		})
	}
}

func TestParsePagination_InvalidOffset(t *testing.T) {
	for _, raw := range []string{"-1", "abc", "2.5"} {
		t.Run(raw, func(t *testing.T) {
			_, err := ParsePagination(httptest.NewRequest(http.MethodGet, "/api/v1/docs?offset="+raw, nil))

			if !errors.Is(err, ErrInvalidOffset) {
				t.Fatalf("expected ErrInvalidOffset, got %v", err)
			}
		})
	}
}

func TestParseProjectID_Absent(t *testing.T) {
	for _, target := range []string{"/api/v1/docs", "/api/v1/docs?project_id="} {
		t.Run(target, func(t *testing.T) {
			projectID, err := ParseProjectID(httptest.NewRequest(http.MethodGet, target, nil))

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if projectID != nil {
				t.Fatalf("expected nil project id, got %d", *projectID)
			}
		})
	}
}

func TestParseProjectID_Valid(t *testing.T) {
	projectID, err := ParseProjectID(httptest.NewRequest(http.MethodGet, "/api/v1/docs?project_id=5", nil))

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if projectID == nil || *projectID != 5 {
		t.Fatalf("expected project id 5, got %v", projectID)
	}
}

func TestParseProjectID_Invalid(t *testing.T) {
	for _, raw := range []string{"0", "-3", "abc"} {
		t.Run(raw, func(t *testing.T) {
			projectID, err := ParseProjectID(httptest.NewRequest(http.MethodGet, "/api/v1/docs?project_id="+raw, nil))

			if !errors.Is(err, ErrInvalidProjectID) {
				t.Fatalf("expected ErrInvalidProjectID, got %v", err)
			}

			if projectID != nil {
				t.Fatalf("expected nil project id, got %d", *projectID)
			}
		})
	}
}

func TestResolveProjectScope_AbsentReturnsNilWithoutQuery(t *testing.T) {
	pool := newParamsPool(t)

	projectID, err := ResolveProjectScope(context.Background(), pool, 1, nil, nil)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if projectID != nil {
		t.Fatalf("expected nil project id, got %d", *projectID)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unexpected database calls: %v", err)
	}
}

func TestResolveProjectScope_ContextWinsWithoutQuery(t *testing.T) {
	pool := newParamsPool(t)

	ctxProjectID := 3
	requested := 3

	projectID, err := ResolveProjectScope(context.Background(), pool, 1, &ctxProjectID, &requested)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if projectID == nil || *projectID != 3 {
		t.Fatalf("expected context project 3, got %v", projectID)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unexpected database calls: %v", err)
	}
}

func TestResolveProjectScope_ContextWinsWhenNoRequested(t *testing.T) {
	pool := newParamsPool(t)

	ctxProjectID := 3

	projectID, err := ResolveProjectScope(context.Background(), pool, 1, &ctxProjectID, nil)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if projectID == nil || *projectID != 3 {
		t.Fatalf("expected context project 3, got %v", projectID)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unexpected database calls: %v", err)
	}
}

func TestResolveProjectScope_ContextMismatchForbidden(t *testing.T) {
	pool := newParamsPool(t)

	ctxProjectID := 3
	requested := 4

	projectID, err := ResolveProjectScope(context.Background(), pool, 1, &ctxProjectID, &requested)

	if !errors.Is(err, ErrProjectForbidden) {
		t.Fatalf("expected ErrProjectForbidden, got %v", err)
	}

	if projectID != nil {
		t.Fatalf("expected nil project id, got %d", *projectID)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unexpected database calls: %v", err)
	}
}

func TestResolveProjectScope_RequestedInWorkspace(t *testing.T) {
	pool := newParamsPool(t)

	pool.ExpectQuery(projectScopeQuery).
		WithArgs(5, 21).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(true))

	requested := 5

	projectID, err := ResolveProjectScope(context.Background(), pool, 21, nil, &requested)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if projectID == nil || *projectID != 5 {
		t.Fatalf("expected project 5, got %v", projectID)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestResolveProjectScope_RequestedFromOtherWorkspaceForbidden(t *testing.T) {
	pool := newParamsPool(t)

	pool.ExpectQuery(projectScopeQuery).
		WithArgs(5, 21).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))

	requested := 5

	projectID, err := ResolveProjectScope(context.Background(), pool, 21, nil, &requested)

	if !errors.Is(err, ErrProjectForbidden) {
		t.Fatalf("expected ErrProjectForbidden, got %v", err)
	}

	if projectID != nil {
		t.Fatalf("expected nil project id, got %d", *projectID)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestResolveProjectScope_QueryError(t *testing.T) {
	pool := newParamsPool(t)

	pool.ExpectQuery(projectScopeQuery).
		WithArgs(5, 21).
		WillReturnError(errors.New("connection lost"))

	requested := 5

	projectID, err := ResolveProjectScope(context.Background(), pool, 21, nil, &requested)

	if err == nil {
		t.Fatal("expected query error, got nil")
	}

	if errors.Is(err, ErrProjectForbidden) {
		t.Fatalf("expected wrapped query error, got forbidden: %v", err)
	}

	if projectID != nil {
		t.Fatalf("expected nil project id, got %d", *projectID)
	}

	if err := pool.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestWriteParamError_Mapping(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		status int
		body   string
	}{
		{"limit", ErrInvalidLimit, http.StatusBadRequest, `{"error":"invalid_limit"}`},
		{"offset", ErrInvalidOffset, http.StatusBadRequest, `{"error":"invalid_offset"}`},
		{"project id", ErrInvalidProjectID, http.StatusBadRequest, `{"error":"invalid_project_id"}`},
		{"forbidden", ErrProjectForbidden, http.StatusForbidden, `{"error":"forbidden"}`},
		{"other", errors.New("boom"), http.StatusInternalServerError, `{"error":"internal_error"}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			WriteParamError(w, tc.err)

			if w.Code != tc.status {
				t.Fatalf("expected %d, got %d", tc.status, w.Code)
			}

			if w.Body.String() != tc.body {
				t.Errorf("expected body %q, got %q", tc.body, w.Body.String())
			}

			if ct := w.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("expected Content-Type application/json, got %s", ct)
			}
		})
	}
}
