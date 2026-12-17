package httpx

import (
	"log/slog"
	"net/http"
	"strings"
	"unicode"
)

const (
	corsAllowMethods  = "GET, POST, PATCH, OPTIONS"
	corsAllowHeaders  = "Authorization, Content-Type, X-Workspace-ID, X-Request-ID"
	corsExposeHeaders = HeaderRequestID
	corsMaxAge        = "600"
)

// CORS returns middleware that allows cross-origin browser requests from a
// single explicitly configured origin. It never reflects arbitrary origins,
// never uses a wildcard, and never allows credentials because API auth uses a
// bearer Authorization header rather than cookies.
//
// An empty allowedOrigin (or "*") disables browser cross-origin access: requests
// without an Origin header still pass through untouched, while any request that
// carries an Origin receives 403. /healthz is exempt and always passes through.
func CORS(allowedOrigin string) func(http.Handler) http.Handler {
	rawOrigin := allowedOrigin
	allowedOrigin = strings.TrimSpace(allowedOrigin)

	if allowedOrigin == "*" {
		allowedOrigin = ""
	}

	if rawOrigin != "" && (strings.Contains(rawOrigin, ",") ||
		strings.IndexFunc(rawOrigin, unicode.IsSpace) >= 0 ||
		strings.HasSuffix(allowedOrigin, "/")) {
		slog.Default().Warn("invalid ALLOWED_ORIGIN configuration: expected a single exact origin without whitespace, commas, or a trailing slash",
			"allowed_origin", rawOrigin)
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/healthz" {
				next.ServeHTTP(w, r)
				return
			}

			addVaryOrigin(w.Header())

			origin := r.Header.Get("Origin")

			if origin == "" {
				next.ServeHTTP(w, r)
				return
			}

			if allowedOrigin == "" || origin != allowedOrigin {
				w.WriteHeader(http.StatusForbidden)
				return
			}

			w.Header().Set("Access-Control-Allow-Origin", allowedOrigin)

			if r.Method == http.MethodOptions {
				w.Header().Set("Access-Control-Allow-Methods", corsAllowMethods)
				w.Header().Set("Access-Control-Allow-Headers", corsAllowHeaders)
				w.Header().Set("Access-Control-Expose-Headers", corsExposeHeaders)
				w.Header().Set("Access-Control-Max-Age", corsMaxAge)
				w.WriteHeader(http.StatusNoContent)
				return
			}

			w.Header().Set("Access-Control-Expose-Headers", corsExposeHeaders)

			next.ServeHTTP(w, r)
		})
	}
}

// addVaryOrigin appends Origin to Vary only when no existing comma-separated
// token already names it, so other Vary values are preserved and repeated
// middleware mounts are idempotent.
func addVaryOrigin(h http.Header) {
	for _, value := range h.Values("Vary") {
		for _, part := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(part), "Origin") {
				return
			}
		}
	}

	h.Add("Vary", "Origin")
}
