package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
)

// WriteJSON writes payload as a JSON response. Callers pass a non-nil slice for
// list endpoints so an empty result serialises as [] rather than null.
func WriteJSON(w http.ResponseWriter, status int, payload any) {
	body, err := json.Marshal(payload)

	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":"internal_error"}`))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(body)
}

// WriteError writes {"error":"<code>"}. Codes are stable identifiers for the
// web app; the HTTP status carries the classification.
func WriteError(w http.ResponseWriter, status int, code string) {
	WriteJSON(w, status, map[string]string{"error": code})
}

// WriteParamError maps a ParsePagination, ParseProjectID or ResolveProjectScope
// error to its response. Callers invoke it only when err is non-nil.
func WriteParamError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidLimit):
		WriteError(w, http.StatusBadRequest, "invalid_limit")
	case errors.Is(err, ErrInvalidOffset):
		WriteError(w, http.StatusBadRequest, "invalid_offset")
	case errors.Is(err, ErrInvalidProjectID):
		WriteError(w, http.StatusBadRequest, "invalid_project_id")
	case errors.Is(err, ErrProjectForbidden):
		WriteError(w, http.StatusForbidden, "forbidden")
	default:
		WriteError(w, http.StatusInternalServerError, "internal_error")
	}
}
