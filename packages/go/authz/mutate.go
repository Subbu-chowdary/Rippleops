package authz

import (
	"net/http"
	"strings"
)

// RequireJWTOrServiceToken rejects API-key-only traffic on mutating routes.
// Accepts a valid user JWT (claims attached) or a matching service token.
func RequireJWTOrServiceToken(jwtSecret, serviceToken string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		if tok := BearerToken(r); tok != "" && jwtSecret != "" {
			if c, err := ParseJWT(jwtSecret, tok); err == nil {
				if c.OrgID != "" {
					r.Header.Set(HeaderOrgID, c.OrgID)
				}
				if c.StoreKey != "" {
					r.Header.Set(HeaderStoreKey, c.StoreKey)
				} else if c.OrgID != "" {
					r.Header.Set(HeaderStoreKey, c.OrgID)
				}
				next.ServeHTTP(w, r.WithContext(WithClaims(r.Context(), c)))
				return
			}
		}
		if serviceToken != "" && Equal(strings.TrimSpace(r.Header.Get(HeaderServiceToken)), serviceToken) {
			next.ServeHTTP(w, r)
			return
		}
		if jwtSecret == "" && serviceToken == "" {
			http.Error(w, "auth not configured", http.StatusServiceUnavailable)
			return
		}
		http.Error(w, "JWT or service token required", http.StatusUnauthorized)
	})
}

// StripClientTenantHeaders removes client-supplied org/store headers when the
// caller is not JWT-authenticated and is not presenting a service token.
// Use on the public gateway so API-key-only clients cannot spoof tenants.
func StripClientTenantHeaders(r *http.Request) {
	if _, ok := ClaimsFromContext(r.Context()); ok {
		return
	}
	if strings.TrimSpace(r.Header.Get(HeaderServiceToken)) != "" {
		return
	}
	r.Header.Del(HeaderOrgID)
	r.Header.Del(HeaderStoreKey)
	r.Header.Del(HeaderUserID)
}
