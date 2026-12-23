package auth

import (
	"net/http"
	"strings"
)

// RequireAPIKeyOrUser dispatches each request to the API key chain when the
// bearer token has KeyPrefix, otherwise to the JWT and user chain. Share the
// middleware instances across groups so the server keeps one JWKS cache, and
// register each shared route once: chi silently overwrites duplicate routes.
func RequireAPIKeyOrUser(
	apiKeyMiddleware func(http.Handler) http.Handler,
	jwtMiddleware func(http.Handler) http.Handler,
	requireUserMiddleware func(http.Handler) http.Handler,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		apiKeyHandler := apiKeyMiddleware(next)
		userHandler := jwtMiddleware(requireUserMiddleware(next))

		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if hasAPIKeyCredential(r) {
				apiKeyHandler.ServeHTTP(w, r)
				return
			}

			userHandler.ServeHTTP(w, r)
		})
	}
}

// hasAPIKeyCredential reports whether the bearer token uses the API key prefix.
// NewMiddleware rejects non-key tokens and NewJWTMiddleware rejects dgr_ tokens,
// so exactly one chain can accept any given request.
func hasAPIKeyCredential(r *http.Request) bool {
	rawKey := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")

	return strings.HasPrefix(rawKey, KeyPrefix)
}
