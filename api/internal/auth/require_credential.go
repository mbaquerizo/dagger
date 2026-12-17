package auth

import (
	"net/http"
	"strings"
)

// RequireAPIKeyOrUser authenticates a request with either credential type: a
// dgr_ API key for agents, or a Supabase JWT plus workspace resolution for
// humans. Routes that both may read must be registered once with this
// middleware: chi shares one routing tree across groups and silently
// overwrites a duplicate method+pattern, so the same path cannot live in two
// groups.
func RequireAPIKeyOrUser(pool rowQuerier, supabaseURL string) func(http.Handler) http.Handler {
	return newRequireAPIKeyOrUser(
		NewMiddleware(pool),
		NewJWTMiddleware(supabaseURL),
		NewRequireUser(pool),
	)
}

// newRequireAPIKeyOrUser takes the credential-specific middlewares as
// parameters so tests can stub both chains without a JWKS server or a database.
func newRequireAPIKeyOrUser(
	apiKeyMiddleware func(http.Handler) http.Handler,
	jwtMiddleware func(http.Handler) http.Handler,
	requireUser func(http.Handler) http.Handler,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		apiKeyHandler := apiKeyMiddleware(next)
		userHandler := jwtMiddleware(requireUser(next))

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
