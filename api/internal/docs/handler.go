package docs

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/mbaquerizo/dagger/internal/auth"
	"github.com/mbaquerizo/dagger/internal/httpapi"
)

func NewGetDocHandler(pool poolIface) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		workspaceID, ok := auth.WorkspaceIDFromContext(r.Context())

		if !ok {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		displayID := chi.URLParam(r, "displayId")

		if displayID == "" {
			http.Error(w, "Missing display ID", http.StatusBadRequest)
			return
		}

		projectID, ok := auth.ProjectIDFromContext(r.Context())
		var projectIDPtr *int

		if ok {
			projectIDPtr = &projectID
		}

		doc, err := GetDoc(r.Context(), pool, displayID, workspaceID, projectIDPtr)

		if err != nil {
			if errors.Is(err, ErrDocNotFound) {
				http.Error(w, "Not found", http.StatusNotFound)
				return
			}

			if errors.Is(err, ErrProjectIDMismatch) {
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}

			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}

		markdown := RenderDoc(doc)

		w.Header().Set("Content-Type", "text/markdown")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(markdown))
	}
}

func NewUpdateDocHandler(pool poolIface) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		workspaceID, ok := auth.WorkspaceIDFromContext(r.Context())

		if !ok {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		projectID, ok := auth.ProjectIDFromContext(r.Context())
		var projectIDPtr *int

		if ok {
			projectIDPtr = &projectID
		}

		var req UpdateDocRequest

		err := json.NewDecoder(r.Body).Decode(&req)

		if err != nil {
			http.Error(w, "Invalid JSON", http.StatusBadRequest)
			return
		}

		if err := ValidateUpdateDocRequest(req); err != nil {
			if errors.Is(err, ErrNoFieldsToUpdate) {
				http.Error(w, "At least one of title, body, or status must be provided", http.StatusBadRequest)
				return
			}
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}

		displayID := chi.URLParam(r, "displayId")

		if displayID == "" {
			http.Error(w, "Missing display ID", http.StatusBadRequest)
			return
		}

		err = UpdateDoc(r.Context(), pool, req, displayID, workspaceID, projectIDPtr)

		if err != nil {
			if errors.Is(err, ErrDocNotFound) {
				http.Error(w, "Not found", http.StatusNotFound)
				return
			}

			if errors.Is(err, ErrProjectIDMismatch) {
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}

			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}
	}
}

// NewListDocsHandler serves GET /api/v1/docs. Both agents and humans reach it,
// so the response is JSON summaries rather than the agent markdown view.
func NewListDocsHandler(pool poolIface) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		workspaceID, ok := auth.WorkspaceIDFromContext(r.Context())

		if !ok {
			httpapi.WriteError(w, http.StatusUnauthorized, "unauthorized")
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

		docSummaries, err := ListDocs(r.Context(), pool, workspaceID, projectID, pagination.Limit, pagination.Offset)

		if err != nil {
			httpapi.WriteError(w, http.StatusInternalServerError, "internal_error")
			return
		}

		httpapi.WriteJSON(w, http.StatusOK, docSummaries)
	}
}

// NewGetDocJSONHandler serves GET /api/v1/docs/{displayId} as JSON. The agent
// markdown endpoint stays at /api/v1/agent/docs/{displayId}.
func NewGetDocJSONHandler(pool poolIface) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		workspaceID, ok := auth.WorkspaceIDFromContext(r.Context())

		if !ok {
			httpapi.WriteError(w, http.StatusUnauthorized, "unauthorized")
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

		displayID := chi.URLParam(r, "displayId")

		if displayID == "" {
			httpapi.WriteError(w, http.StatusBadRequest, "invalid_display_id")
			return
		}

		doc, err := GetDocJSON(r.Context(), pool, displayID, workspaceID, projectID)

		if err != nil {
			if errors.Is(err, ErrDocNotFound) {
				httpapi.WriteError(w, http.StatusNotFound, "not_found")
				return
			}

			if errors.Is(err, ErrProjectIDMismatch) {
				httpapi.WriteError(w, http.StatusForbidden, "forbidden")
				return
			}

			httpapi.WriteError(w, http.StatusInternalServerError, "internal_error")
			return
		}

		httpapi.WriteJSON(w, http.StatusOK, doc)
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
