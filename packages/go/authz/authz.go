// Package authz provides shared API-key and service-token checks for RippleOps.
package authz

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

const (
	HeaderAPIKey       = "X-API-Key"
	HeaderServiceToken = "X-RippleOps-Service-Token"
	HeaderOrgID        = "X-RippleOps-Org"
	HeaderUserID       = "X-RippleOps-User" // set by the gateway from the verified token; used to attribute agent runs
	HeaderStoreKey     = "X-RippleOps-Store-Key"
	// HeaderReadOnly asks the voice service to refuse anything that changes data for this request. It can only
	// restrict, so a client setting it on its own request gains nothing. The public API always sets it.
	HeaderReadOnly = "X-RippleOps-Read-Only"
	// HeaderGraph is how a client asks for one of its organisation's graphs. The gateway checks access and then
	// replaces the store key; the header itself is never trusted by upstream services.
	HeaderGraph = "X-RippleOps-Graph"
	// HeaderGraphKey is set only by the gateway after access was granted. Clients' copies are always removed.
	HeaderGraphKey = "X-RippleOps-Graph-Key"
)

// APIKeyFromRequest reads X-API-Key or Authorization: Bearer.
func APIKeyFromRequest(r *http.Request) string {
	if k := strings.TrimSpace(r.Header.Get(HeaderAPIKey)); k != "" {
		return k
	}
	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return ""
}

// Equal reports constant-time equality for secrets.
func Equal(got, want string) bool {
	if want == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

// RequireAPIKey rejects requests that do not present the expected API key.
// GET /healthz is never gated. When expected is empty, all requests are rejected
// with 503 so production cannot accidentally run open.
func RequireAPIKey(expected string) func(http.Handler) http.Handler {
	return RequireAPIKeyOrJWT(expected, "")
}

// RequireAPIKeyOrJWT accepts either a matching API key or a valid user JWT.
func RequireAPIKeyOrJWT(apiKey, jwtSecret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/healthz" || strings.HasSuffix(r.URL.Path, "/healthz") {
				next.ServeHTTP(w, r)
				return
			}
			if r.Method == http.MethodOptions {
				next.ServeHTTP(w, r)
				return
			}
			// Register / login are public; invite validity is enforced by auth-service.
			if isPublicAuthPath(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}
			if apiKey != "" && equal(APIKeyFromRequest(r), apiKey) {
				if tok := BearerToken(r); tok != "" && jwtSecret != "" {
					if c, err := ParseJWT(jwtSecret, tok); err == nil {
						r = r.WithContext(WithClaims(r.Context(), c))
					}
				}
				next.ServeHTTP(w, r)
				return
			}
			if jwtSecret != "" {
				if c, err := ParseJWT(jwtSecret, BearerToken(r)); err == nil {
					next.ServeHTTP(w, r.WithContext(WithClaims(r.Context(), c)))
					return
				}
			}
			if apiKey == "" && jwtSecret == "" {
				http.Error(w, "auth not configured", http.StatusServiceUnavailable)
				return
			}
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		})
	}
}

// RequireServiceToken gates graph mutations to trusted internal callers.
func RequireServiceToken(expected string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if expected == "" {
			http.Error(w, "RIPPLEOPS_SERVICE_TOKEN not configured", http.StatusServiceUnavailable)
			return
		}
		got := strings.TrimSpace(r.Header.Get(HeaderServiceToken))
		if !Equal(got, expected) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

// RequireServiceTokenOrJWT allows internal service token or a valid user JWT.
// When JWT is present, claims are attached and org header is set from oid.
func RequireServiceTokenOrJWT(serviceToken, jwtSecret string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if tok := BearerToken(r); tok != "" && jwtSecret != "" {
			if c, err := ParseJWT(jwtSecret, tok); err == nil {
				if c.OrgID != "" {
					r.Header.Set(HeaderOrgID, c.OrgID)
				}
				if c.StoreKey != "" {
					r.Header.Set(HeaderStoreKey, c.StoreKey)
				}
				next(w, r.WithContext(WithClaims(r.Context(), c)))
				return
			}
		}
		if serviceToken != "" && Equal(strings.TrimSpace(r.Header.Get(HeaderServiceToken)), serviceToken) {
			next(w, r)
			return
		}
		if serviceToken == "" && jwtSecret == "" {
			http.Error(w, "auth not configured", http.StatusServiceUnavailable)
			return
		}
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}
}

// CORS wraps a handler with an origin allowlist (never "*").
// Empty allowlist defaults to local Vite origins.
func CORS(allowlist []string) func(http.Handler) http.Handler {
	origins := allowlist
	if len(origins) == 0 {
		origins = []string{
			"http://127.0.0.1:5173",
			"http://localhost:5173",
			"http://127.0.0.1:8080",
			"http://localhost:8080",
		}
	}
	allowed := map[string]struct{}{}
	for _, o := range origins {
		o = strings.TrimSpace(o)
		if o != "" {
			allowed[o] = struct{}{}
		}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" {
				if _, ok := allowed[origin]; ok {
					w.Header().Set("Access-Control-Allow-Origin", origin)
					w.Header().Set("Vary", "Origin")
					w.Header().Set("Access-Control-Allow-Credentials", "true")
				}
			}
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-API-Key, X-Trace-Id, X-RippleOps-Service-Token, X-RippleOps-Org, X-RippleOps-Store-Key, X-RippleOps-Graph")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ParseCSV splits a comma-separated env value.
func ParseCSV(v string) []string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func equal(got, want string) bool { return Equal(got, want) }

func isPublicAuthPath(path string) bool {
	switch path {
	case "/api/auth/register", "/api/auth/login", "/v1/auth/register", "/v1/auth/login":
		return true
	default:
		return false
	}
}
