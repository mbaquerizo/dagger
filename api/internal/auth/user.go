package auth

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/mbaquerizo/dagger/internal/httpx"
)

const (
	workspaceHeader       = "X-Workspace-ID"
	notProvisionedBody    = `{"error":"not_provisioned"}`
	workspaceNotFoundBody = `{"error":"workspace_not_found"}`
	invalidWorkspaceBody  = `{"error":"invalid_workspace"}`
	projectNotFoundBody   = `{"error":"project_not_found"}`
)

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func writeJSONError(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write([]byte(body))
}

// NewRequireUser resolves the verified Supabase identity to an application user
// and a workspace membership. It is strictly read-only: no inserts or updates
// happen here, which keeps GET /me a safe method. An optional X-Workspace-ID
// header selects a specific membership; without it the earliest membership is
// used.
func NewRequireUser(q rowQuerier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			identity, ok := IdentityFromContext(r.Context())

			if !ok || identity.SupabaseID == "" {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}

			ctx := r.Context()

			var userID int

			err := q.QueryRow(ctx, `SELECT id FROM users WHERE supabase_id = $1`, identity.SupabaseID).Scan(&userID)

			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					writeJSONError(w, http.StatusNotFound, notProvisionedBody)
					return
				}

				// Coupling to httpx: attach the DB error to the request log record.
				httpx.SetLogError(ctx, err)
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
				return
			}

			// Coupling to httpx: enrich the httpx logger with the user identity.
			httpx.SetLogUserID(ctx, userID)

			workspaceID, handled := resolveWorkspace(ctx, q, w, r, userID)

			if handled {
				return
			}

			ctx = WithUserID(ctx, userID)
			ctx = WithWorkspaceID(ctx, workspaceID)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// resolveWorkspace selects the workspace from the optional header or falls back
// to the earliest membership. It writes the error response itself and reports
// handled=true when it has done so.
func resolveWorkspace(ctx context.Context, q rowQuerier, w http.ResponseWriter, r *http.Request, userID int) (int, bool) {
	rawHeader := strings.TrimSpace(r.Header.Get(workspaceHeader))

	if rawHeader != "" {
		requestedID, err := strconv.Atoi(rawHeader)

		if err != nil || requestedID <= 0 {
			writeJSONError(w, http.StatusBadRequest, invalidWorkspaceBody)
			return 0, true
		}

		var workspaceID int

		err = q.QueryRow(ctx,
			`SELECT workspace_id FROM workspace_members WHERE user_id = $1 AND workspace_id = $2`,
			userID, requestedID).Scan(&workspaceID)

		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				writeJSONError(w, http.StatusNotFound, workspaceNotFoundBody)
				return 0, true
			}

			// Coupling to httpx: attach the DB error to the request log record.
			httpx.SetLogError(ctx, err)
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return 0, true
		}

		return workspaceID, false
	}

	var workspaceID int

	err := q.QueryRow(ctx,
		`SELECT workspace_id FROM workspace_members WHERE user_id = $1 ORDER BY workspace_id LIMIT 1`,
		userID).Scan(&workspaceID)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, notProvisionedBody)
			return 0, true
		}

		// Coupling to httpx: attach the DB error to the request log record.
		httpx.SetLogError(ctx, err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return 0, true
	}

	return workspaceID, false
}
