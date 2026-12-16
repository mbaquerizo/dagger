package auth

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	jwksCacheTTL    = 10 * time.Minute
	jwksHTTPTimeout = 5 * time.Second
	jwtClockSkew    = 30 * time.Second
	jwtAudience     = "authenticated"
	jwtSigningAlg   = "ES256"
)

var errUnknownKey = errors.New("unknown signing key")

type supabaseMetadata struct {
	FullName  string `json:"full_name"`
	Name      string `json:"name"`
	UserName  string `json:"user_name"`
	AvatarURL string `json:"avatar_url"`
	Picture   string `json:"picture"`
}

type supabaseClaims struct {
	Email        string           `json:"email"`
	UserMetadata supabaseMetadata `json:"user_metadata"`
	jwt.RegisteredClaims
}

type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
	N   string `json:"n"`
	E   string `json:"e"`
}

type jwksDocument struct {
	Keys []jwk `json:"keys"`
}

type jwksCache struct {
	url       string
	client    *http.Client
	now       func() time.Time
	mu        sync.Mutex
	keys      map[string]crypto.PublicKey
	fetchedAt time.Time
}

func newJWKSCache(supabaseURL string) *jwksCache {
	return &jwksCache{
		url:    strings.TrimRight(supabaseURL, "/") + "/auth/v1/.well-known/jwks.json",
		client: &http.Client{Timeout: jwksHTTPTimeout},
		now:    time.Now,
		keys:   map[string]crypto.PublicKey{},
	}
}

// key returns the verification key for kid. A cache hit younger than the TTL is
// served directly. An unknown kid triggers an immediate refetch so key rotation
// does not lock users out until the cache expires. The mutex serialises
// concurrent refetches.
func (c *jwksCache) key(ctx context.Context, kid string) (crypto.PublicKey, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if key, ok := c.keys[kid]; ok && c.now().Sub(c.fetchedAt) < jwksCacheTTL {
		return key, nil
	}

	if err := c.refreshLocked(ctx); err != nil {
		return nil, err
	}

	key, ok := c.keys[kid]
	if !ok {
		return nil, fmt.Errorf("%w: kid %q", errUnknownKey, kid)
	}

	return key, nil
}

func (c *jwksCache) refreshLocked(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)

	if err != nil {
		return fmt.Errorf("building JWKS request: %w", err)
	}

	resp, err := c.client.Do(req)

	if err != nil {
		return fmt.Errorf("fetching JWKS: %w", err)
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fetching JWKS: unexpected status %d", resp.StatusCode)
	}

	var doc jwksDocument

	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return fmt.Errorf("decoding JWKS: %w", err)
	}

	keys := make(map[string]crypto.PublicKey, len(doc.Keys))

	for _, raw := range doc.Keys {
		if raw.Kid == "" {
			continue
		}

		key, err := parseJWK(raw)

		if err != nil {
			continue
		}

		keys[raw.Kid] = key
	}

	c.keys = keys
	c.fetchedAt = c.now()

	return nil
}

func parseJWK(raw jwk) (crypto.PublicKey, error) {
	switch raw.Kty {
	case "EC":
		if raw.Crv != "P-256" {
			return nil, fmt.Errorf("unsupported curve %q", raw.Crv)
		}

		x, err := decodeJWKCoordinate(raw.X)

		if err != nil {
			return nil, err
		}

		y, err := decodeJWKCoordinate(raw.Y)

		if err != nil {
			return nil, err
		}

		curve := elliptic.P256()

		if !curve.IsOnCurve(x, y) {
			return nil, errors.New("point not on curve")
		}

		return &ecdsa.PublicKey{Curve: curve, X: x, Y: y}, nil

	case "RSA":
		nBytes, err := base64.RawURLEncoding.DecodeString(raw.N)

		if err != nil || len(nBytes) == 0 {
			return nil, errors.New("invalid RSA modulus")
		}

		eBytes, err := base64.RawURLEncoding.DecodeString(raw.E)

		if err != nil || len(eBytes) == 0 {
			return nil, errors.New("invalid RSA exponent")
		}

		e := new(big.Int).SetBytes(eBytes)

		if !e.IsInt64() || e.Int64() <= 0 || e.Int64() > int64(^uint(0)>>1) {
			return nil, errors.New("RSA exponent out of range")
		}

		return &rsa.PublicKey{N: new(big.Int).SetBytes(nBytes), E: int(e.Int64())}, nil

	default:
		return nil, fmt.Errorf("unsupported key type %q", raw.Kty)
	}
}

func decodeJWKCoordinate(value string) (*big.Int, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(value)

	if err != nil || len(decoded) == 0 {
		return nil, errors.New("invalid EC coordinate")
	}

	return new(big.Int).SetBytes(decoded), nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}

	return ""
}

// NewJWTMiddleware verifies Supabase-issued ES256 JWTs against the project
// JWKS. It performs no database access; it only injects the verified Identity
// into the request context.
func NewJWTMiddleware(supabaseURL string) func(http.Handler) http.Handler {
	baseURL := strings.TrimRight(supabaseURL, "/")

	return newJWTMiddleware(newJWKSCache(baseURL), baseURL+"/auth/v1")
}

func newJWTMiddleware(cache *jwksCache, issuer string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")

			if !strings.HasPrefix(authHeader, "Bearer ") {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}

			rawToken := strings.TrimPrefix(authHeader, "Bearer ")

			if rawToken == "" || strings.HasPrefix(rawToken, KeyPrefix) {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}

			claims := &supabaseClaims{}

			token, err := jwt.ParseWithClaims(rawToken, claims,
				func(t *jwt.Token) (any, error) {
					kid, _ := t.Header["kid"].(string)

					if kid == "" {
						return nil, errors.New("missing kid")
					}

					return cache.key(r.Context(), kid)
				},
				jwt.WithValidMethods([]string{jwtSigningAlg}),
				jwt.WithAudience(jwtAudience),
				jwt.WithIssuer(issuer),
				jwt.WithExpirationRequired(),
				jwt.WithLeeway(jwtClockSkew),
			)

			if err != nil || !token.Valid || claims.Subject == "" {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}

			identity := Identity{
				SupabaseID: claims.Subject,
				Email:      claims.Email,
				Name: firstNonEmpty(
					claims.UserMetadata.FullName,
					claims.UserMetadata.Name,
					claims.UserMetadata.UserName,
				),
				AvatarURL: firstNonEmpty(
					claims.UserMetadata.AvatarURL,
					claims.UserMetadata.Picture,
				),
			}

			next.ServeHTTP(w, r.WithContext(WithIdentity(r.Context(), identity)))
		})
	}
}
