package httpx

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"unicode"

	"github.com/go-chi/cors"
)

type corsAppliedKey struct{}

// CORS applies an exact-origin allowlist via go-chi/cors. Requests with a
// non-matching Origin receive 403; /healthz is exempt.
func CORS(allowedOrigin string) func(http.Handler) http.Handler {
	allowedOrigin = normalizeAllowedOrigin(allowedOrigin)
	corsHandler := cors.Handler(cors.Options{
		AllowedOrigins: []string{allowedOrigin},
		AllowedMethods: []string{http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodOptions},
		AllowedHeaders: []string{"Authorization", "Content-Type", "X-Workspace-ID", HeaderRequestID},
		ExposedHeaders: []string{HeaderRequestID},
		MaxAge:         600,
	})

	return func(next http.Handler) http.Handler {
		handler := corsHandler(next)

		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/healthz" {
				next.ServeHTTP(w, r)
				return
			}

			if r.Context().Value(corsAppliedKey{}) != nil {
				next.ServeHTTP(w, r)
				return
			}

			r = r.WithContext(context.WithValue(r.Context(), corsAppliedKey{}, true))

			origin, hasOrigin := requestOrigin(r)

			if !hasOrigin {
				ensureVaryOrigin(w.Header())
				next.ServeHTTP(w, r)
				return
			}

			if allowedOrigin == "" || origin != allowedOrigin {
				// The library only omits headers; reject unknown origins explicitly.
				ensureVaryOrigin(w.Header())
				w.WriteHeader(http.StatusForbidden)
				return
			}

			handler.ServeHTTP(w, r)
		})
	}
}

func normalizeAllowedOrigin(raw string) string {
	origin := strings.TrimSpace(raw)

	if strings.Contains(origin, "*") {
		return ""
	}

	if raw != "" && (strings.Contains(raw, ",") ||
		strings.IndexFunc(raw, unicode.IsSpace) >= 0 ||
		strings.HasSuffix(origin, "/")) {
		slog.Default().Warn("invalid ALLOWED_ORIGIN: expected one exact origin without comma, whitespace, or trailing slash",
			"allowed_origin", raw)
	}

	return origin
}

func requestOrigin(r *http.Request) (string, bool) {
	origins := r.Header.Values("Origin")
	if len(origins) == 0 {
		return "", false
	}

	if len(origins) != 1 {
		return "", true
	}

	return origins[0], true
}

func ensureVaryOrigin(h http.Header) {
	for _, value := range h.Values("Vary") {
		for _, part := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(part), "Origin") {
				return
			}
		}
	}

	h.Add("Vary", "Origin")
}
