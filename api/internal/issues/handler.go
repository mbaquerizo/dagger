package issues

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/mbaquerizo/dagger/internal/auth"
	"github.com/mbaquerizo/dagger/internal/httpapi"
)

func NewGetIssueHandler(pool poolIface) http.HandlerFunc {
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

		issueContext, err := GetIssueContext(r.Context(), pool, displayID, workspaceID, projectIDPtr)

		if err != nil {
			if errors.Is(err, ErrIssueNotFound) {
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

		markdown := RenderIssueContext(issueContext)

		w.Header().Set("Content-Type", "text/markdown")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(markdown))
	}
}

func NewListIssuesHandler(pool poolIface) http.HandlerFunc {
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

		status := r.URL.Query().Get("status")

		issues, err := ListIssues(r.Context(), pool, status, workspaceID, projectIDPtr)

		if err != nil {
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(issues)
	}
}

func NewUpdateIssueStatusHandler(pool poolIface) http.HandlerFunc {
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

		var req UpdateStatusRequest

		err := json.NewDecoder(r.Body).Decode(&req)

		if err != nil {
			http.Error(w, "Invalid JSON", http.StatusBadRequest)
			return
		}

		displayID := chi.URLParam(r, "displayId")

		if displayID == "" {
			http.Error(w, "Missing display ID", http.StatusBadRequest)
			return
		}

		err = ValidateStatus(req.Status)

		if err != nil {
			http.Error(w, "Invalid status value", http.StatusUnprocessableEntity)
			return
		}

		err = UpdateIssueStatus(r.Context(), pool, req, displayID, workspaceID, projectIDPtr)

		if err != nil {
			if errors.Is(err, ErrIssueNotFound) {
				http.Error(w, "Not found", http.StatusNotFound)
				return
			}

			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}
	}
}

func NewAddIssueRelationHandler(pool poolIface) http.HandlerFunc {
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

		var req AddIssueRelationRequest

		err := json.NewDecoder(r.Body).Decode(&req)

		if err != nil {
			http.Error(w, "Invalid JSON", http.StatusBadRequest)
			return
		}

		if !RelationTypes[req.RelationType] {
			http.Error(w, "relationType must be one of: blocks, blocked_by, duplicates, duplicated_from, relates_to, causes, caused_by", http.StatusUnprocessableEntity)
			return
		}

		err = AddIssueRelation(r.Context(), pool, req.SourceID, req.TargetID, req.RelationType, workspaceID, projectIDPtr)

		if err != nil {
			if errors.Is(err, ErrSelfRelation) {
				http.Error(w, "sourceId and targetId cannot be the same", http.StatusUnprocessableEntity)
				return
			}

			if errors.Is(err, ErrIssueNotFound) {
				http.Error(w, "Issue not found", http.StatusNotFound)
				return
			}

			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}
	}
}

func NewUpdateIssueHandler(pool poolIface) http.HandlerFunc {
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

		var req UpdateIssueRequest

		err := json.NewDecoder(r.Body).Decode(&req)

		if err != nil {
			http.Error(w, "Invalid JSON", http.StatusBadRequest)
			return
		}

		if err := ValidateUpdateIssueRequest(req); err != nil {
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

		err = UpdateIssue(r.Context(), pool, req, displayID, workspaceID, projectIDPtr)

		if err != nil {
			if errors.Is(err, ErrIssueNotFound) {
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

// NewGetIssueJSONHandler serves GET /api/v1/issues/{displayId} as JSON. The
// agent markdown endpoint stays at /api/v1/agent/issues/{displayId}.
func NewGetIssueJSONHandler(pool poolIface) http.HandlerFunc {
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

		issue, err := GetIssueJSON(r.Context(), pool, displayID, workspaceID, projectID)

		if err != nil {
			if errors.Is(err, ErrIssueNotFound) {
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

		httpapi.WriteJSON(w, http.StatusOK, issue)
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
