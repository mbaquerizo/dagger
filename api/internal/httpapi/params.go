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

type Pagination struct {
	Limit  int
	Offset int
}

// rowQuerier is the pgx slice ResolveProjectScope needs.
type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// ParsePagination reads limit and offset. Absent values take the defaults;
// invalid values are errors, except a limit above MaxLimit, which is clamped.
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

// ParseProjectID reads the optional project_id filter; empty means unfiltered.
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

// ResolveProjectScope decides which project a read is scoped to. A project
// already in context wins; a conflicting or foreign requested project is
// forbidden rather than not-found because the caller supplied the id. Neither
// present means workspace-wide.
func ResolveProjectScope(ctx context.Context, q rowQuerier, workspaceID int, ctxProjectID, requestedProjectID *int) (*int, error) {
	if ctxProjectID != nil {
		if requestedProjectID != nil && *requestedProjectID != *ctxProjectID {
			return nil, ErrProjectForbidden
		}

		projectID := *ctxProjectID

		return &projectID, nil
	}

	if requestedProjectID == nil {
		return nil, nil
	}

	var exists bool

	err := q.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM projects WHERE id = $1 AND workspace_id = $2)`,
		*requestedProjectID, workspaceID).Scan(&exists)

	if err != nil {
		return nil, fmt.Errorf("resolving project scope: %w", err)
	}

	if !exists {
		return nil, ErrProjectForbidden
	}

	projectID := *requestedProjectID

	return &projectID, nil
}
