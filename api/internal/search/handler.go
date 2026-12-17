package search

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/mbaquerizo/dagger/internal/auth"
	"github.com/mbaquerizo/dagger/internal/httpapi"
)

// NewSearchHandler serves GET /api/v1/search?q=... The query is validated
// before any database access so a missing or too-short query never resolves a
// project or runs a search.
func NewSearchHandler(pool poolIface) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		workspaceID, ok := auth.WorkspaceIDFromContext(r.Context())

		if !ok {
			httpapi.WriteError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		query := strings.TrimSpace(r.URL.Query().Get("q"))

		if utf8.RuneCountInString(query) < MinQueryLength {
			httpapi.WriteError(w, http.StatusBadRequest, "invalid_query")
			return
		}

		pagination, err := httpapi.ParsePagination(r)

		if err != nil {
			httpapi.WriteParamError(w, err)
			return
		}

		requestedProjectID, err := httpapi.ParseProjectID(r)

		if err != nil {
			httpapi.WriteParamError(w, err)
			return
		}

		projectID, err := httpapi.ResolveProjectScope(r.Context(), pool, workspaceID, authProjectID(r), requestedProjectID)

		if err != nil {
			httpapi.WriteParamError(w, err)
			return
		}

		results, err := Search(r.Context(), pool, query, workspaceID, projectID, pagination.Limit, pagination.Offset)

		if err != nil {
			if errors.Is(err, ErrQueryTooShort) {
				httpapi.WriteError(w, http.StatusBadRequest, "invalid_query")
				return
			}

			httpapi.WriteError(w, http.StatusInternalServerError, "internal_error")
			return
		}

		httpapi.WriteJSON(w, http.StatusOK, results)
	}
}

// authProjectID returns the project already in context, if any. A project-scoped
// API key sets it; a human request does not.
func authProjectID(r *http.Request) *int {
	projectID, ok := auth.ProjectIDFromContext(r.Context())

	if !ok {
		return nil
	}

	return &projectID
}
