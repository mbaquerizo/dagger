package auth

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/mbaquerizo/dagger/internal/httpx"
)

// NewRequireProject resolves {projectSlug} within the caller's workspace and
// injects project_id into context. The slug is a locator only: the query is
// scoped by the workspace resolved in NewRequireUser, so a slug from another
// workspace is not found and its existence is not disclosed.
func NewRequireProject(q rowQuerier) func(http.Handler) http.Handler {
	requireUser := NewRequireUser(q)

	return func(next http.Handler) http.Handler {
		inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			workspaceID, ok := WorkspaceIDFromContext(r.Context())

			if !ok {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}

			slug := chi.URLParam(r, "projectSlug")

			if slug == "" {
				writeJSONError(w, http.StatusNotFound, projectNotFoundBody)
				return
			}

			var projectID int

			err := q.QueryRow(r.Context(),
				`SELECT id FROM projects WHERE workspace_id = $1 AND slug = $2`,
				workspaceID, slug).Scan(&projectID)

			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					writeJSONError(w, http.StatusNotFound, projectNotFoundBody)
					return
				}

				// Coupling to httpx: attach the DB error to the request log record.
				httpx.SetLogError(r.Context(), err)
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
				return
			}

			next.ServeHTTP(w, r.WithContext(WithProjectID(r.Context(), projectID)))
		})

		return requireUser(inner)
	}
}
