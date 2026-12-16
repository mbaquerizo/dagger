package httpx

import (
	"net/http"
	"strings"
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
	allowedOrigin = strings.TrimSpace(allowedOrigin)

	if allowedOrigin == "*" {
		allowedOrigin = ""
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/healthz" {
				next.ServeHTTP(w, r)
				return
			}

			w.Header().Set("Vary", "Origin")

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
