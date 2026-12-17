package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
)

const (
	// DefaultLimit is the page size when the caller does not ask for one.
	DefaultLimit = 50
	// MaxLimit caps the page size; larger requests are clamped, not rejected.
	MaxLimit = 100
)

var (
	ErrInvalidLimit     = errors.New("invalid limit")
	ErrInvalidOffset    = errors.New("invalid offset")
	ErrInvalidProjectID = errors.New("invalid project_id")
	ErrProjectForbidden = errors.New("project_id not accessible")
)

// Pagination is the limit/offset pair shared by the list and search endpoints.
type Pagination struct {
	Limit  int
	Offset int
}

// rowQuerier is the slice of pgx behaviour needed to resolve a project scope.
// It mirrors auth's unexported rowQuerier rather than exporting it.
type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// ParsePagination reads limit and offset from the query string. An absent or
// empty value takes the default; a non-integer, zero or negative limit is an
// error, while a limit above MaxLimit is clamped. A negative or non-integer
// offset is an error.
func ParsePagination(r *http.Request) (Pagination, error) {
	pagination := Pagination{Limit: DefaultLimit, Offset: 0}

	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)

		if err != nil || limit < 1 {
			return Pagination{}, ErrInvalidLimit
		}

		if limit > MaxLimit {
			limit = MaxLimit
		}

		pagination.Limit = limit
	}

	if raw := r.URL.Query().Get("offset"); raw != "" {
		offset, err := strconv.Atoi(raw)

		if err != nil || offset < 0 {
			return Pagination{}, ErrInvalidOffset
		}

		pagination.Offset = offset
	}

	return pagination, nil
}

// ParseProjectID reads the optional project_id filter. An absent or empty value
// yields nil; a non-integer or non-positive value is an error.
func ParseProjectID(r *http.Request) (*int, error) {
	raw := r.URL.Query().Get("project_id")

	if raw == "" {
		return nil, nil
	}

	projectID, err := strconv.Atoi(raw)

	if err != nil || projectID < 1 {
		return nil, ErrInvalidProjectID
	}

	return &projectID, nil
}

// ResolveProjectScope decides which project, if any, a read is scoped to.
// A project already in context (a project-scoped API key) wins and is never
// re-queried; a conflicting requested project is forbidden. A requested project
// without one in context must belong to the caller's workspace, otherwise the
// request is forbidden rather than not-found, because the caller supplied the
// identifier itself. Neither present means workspace-wide.
func ResolveProjectScope(ctx context.Context, q rowQuerier, workspaceID int, ctxProjectID, requested *int) (*int, error) {
	if ctxProjectID != nil {
		if requested != nil && *requested != *ctxProjectID {
			return nil, ErrProjectForbidden
		}

		projectID := *ctxProjectID

		return &projectID, nil
	}

	if requested == nil {
		return nil, nil
	}

	var exists bool

	err := q.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM projects WHERE id = $1 AND workspace_id = $2)`,
		*requested, workspaceID).Scan(&exists)

	if err != nil {
		return nil, fmt.Errorf("resolving project scope: %w", err)
	}

	if !exists {
		return nil, ErrProjectForbidden
	}

	projectID := *requested

	return &projectID, nil
}
