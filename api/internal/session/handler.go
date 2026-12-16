package session

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/mbaquerizo/dagger/internal/auth"
)

const notProvisionedBody = `{"error":"not_provisioned"}`

// NewMeHandler serves GET /api/v1/me. It is read-only.
func NewMeHandler(pool poolIface) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.UserIDFromContext(r.Context())
		workspaceID, workspaceOK := auth.WorkspaceIDFromContext(r.Context())

		if !ok || !workspaceOK {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		envelope, err := Load(r.Context(), pool, userID, workspaceID)

		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				writeJSON(w, http.StatusNotFound, []byte(notProvisionedBody))
				return
			}

			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}

		writeEnvelope(w, envelope)
	}
}

// NewSessionHandler serves POST /api/v1/session. It is the only endpoint that
// provisions a user and their personal workspace.
func NewSessionHandler(pool poolIface) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		identity, ok := auth.IdentityFromContext(r.Context())

		if !ok || identity.SupabaseID == "" {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		envelope, err := Provision(r.Context(), pool, identity)

		if err != nil {
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}

		writeEnvelope(w, envelope)
	}
}

func writeEnvelope(w http.ResponseWriter, envelope *Envelope) {
	body, err := json.Marshal(envelope)

	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, body)
}

func writeJSON(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(body)
}
