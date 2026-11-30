package authz

import (
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
)

// IsProduction reports whether this process is configured as a production deployment.
func IsProduction() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("RIPPLEOPS_ENV"))) {
	case "production", "prod":
		return true
	}
	return false
}

// RequireLoginEnabled says whether the edge must insist on a signed-in user. It is on in production and can be forced on
// elsewhere with RIPPLEOPS_REQUIRE_LOGIN=1 (or off with 0, for a local demo behind production-like settings).
func RequireLoginEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("RIPPLEOPS_REQUIRE_LOGIN"))) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	return IsProduction()
}

// knownWeak are values shipped in the repository, its examples or its container defaults. A real deployment must never use them.
var knownWeak = []string{
	"rippleops-jwt-dev-change-me", "rippleops-dev-key", "rippleops-svc-dev", "rippleops", "changeme", "change-me", "secret", "password",
}

// CheckSecrets refuses weak secrets. It only enforces anything in production; in development the published defaults are fine.
// minLen is the shortest acceptable value (a signing key needs more than an API key).
func CheckSecrets(secrets map[string]string, minLen map[string]int) error {
	if !IsProduction() {
		return nil
	}
	var problems []string
	names := make([]string, 0, len(secrets))
	for n := range secrets {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		v := strings.TrimSpace(secrets[name])
		min := minLen[name]
		if min == 0 {
			min = 24
		}
		lower := strings.ToLower(v)
		switch {
		case v == "":
			problems = append(problems, name+" is not set")
		case strings.Contains(lower, "change_me") || strings.Contains(lower, "change-me") || strings.Contains(lower, "changeme"):
			problems = append(problems, name+" is still a placeholder")
		case isKnownWeak(lower):
			problems = append(problems, name+" is a published default")
		case len(v) < min:
			problems = append(problems, fmt.Sprintf("%s is too short (%d characters, need %d)", name, len(v), min))
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("refusing to start in production with weak secrets: %s. Generate real ones (scripts/server-setup.sh does), or unset RIPPLEOPS_ENV", strings.Join(problems, "; "))
}

func isKnownWeak(lower string) bool {
	for _, w := range knownWeak {
		if lower == w {
			return true
		}
	}
	return false
}

// RequireLogin is the strict edge: everything needs a valid signed-in user's token (or the internal service token for
// automation), except signing in, registering, preflight requests and the health check. The API key is not an
// identity (it ships inside the web page), so it never grants access to data on its own.
//
// Webhooks from outside systems carry no user, so /v1/webhooks/ needs the API key alone, as before.
func RequireLogin(apiKey, jwtSecret, serviceToken string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			path := r.URL.Path
			if path == "/healthz" || strings.HasSuffix(path, "/healthz") || r.Method == http.MethodOptions || isPublicAuthPath(path) {
				next.ServeHTTP(w, r)
				return
			}
			keyOK := apiKey == "" || Equal(APIKeyFromRequest(r), apiKey)
			if strings.HasPrefix(path, "/v1/webhooks/") {
				if keyOK && apiKey != "" {
					next.ServeHTTP(w, r)
					return
				}
				deny(w)
				return
			}
			if serviceToken != "" && Equal(strings.TrimSpace(r.Header.Get(HeaderServiceToken)), serviceToken) {
				next.ServeHTTP(w, r)
				return
			}
			if jwtSecret != "" {
				if tok := BearerToken(r); tok != "" {
					if c, err := ParseJWT(jwtSecret, tok); err == nil && c.OrgID != "" {
						next.ServeHTTP(w, r.WithContext(WithClaims(r.Context(), c)))
						return
					}
				}
			}
			deny(w)
		})
	}
}

func deny(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="rippleops"`)
	http.Error(w, "sign in required", http.StatusUnauthorized)
}
