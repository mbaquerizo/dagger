// Package httpx holds cross-cutting HTTP middleware shared by every route.
package httpx

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"
)

// HeaderRequestID carries the request correlation ID on requests and responses.
const HeaderRequestID = "X-Request-ID"

// maxIncomingRequestIDLength caps a client-supplied ID before it reaches logs
// and response headers.
const maxIncomingRequestIDLength = 128

type contextKey string

const keyRequestID contextKey = "request_id"

// RequestIDFromContext returns the request ID assigned by RequestID.
func RequestIDFromContext(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(keyRequestID).(string)

	if !ok || id == "" {
		return "", false
	}

	return id, true
}

// RequestID assigns every request a UUIDv7 correlation ID, reusing a valid
// incoming X-Request-ID. It exposes the ID on the response header and in the
// request context. It must be mounted first so unauthenticated routes such as
// /healthz are covered.
func RequestID() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := validatedIncomingRequestID(r)

			if id == "" {
				// uuid.Must is safe: crypto/rand does not fail on Go 1.24+.
				id = uuid.Must(uuid.NewV7()).String()
			}

			w.Header().Set(HeaderRequestID, id)

			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), keyRequestID, id)))
		})
	}
}

// validatedIncomingRequestID returns the incoming X-Request-ID if it is visible
// ASCII within the length limit, and "" otherwise.
func validatedIncomingRequestID(r *http.Request) string {
	id := strings.TrimSpace(r.Header.Get(HeaderRequestID))

	if id == "" || len(id) > maxIncomingRequestIDLength {
		return ""
	}

	for i := 0; i < len(id); i++ {
		if id[i] < 0x21 || id[i] > 0x7e {
			return ""
		}
	}

	return id
}
