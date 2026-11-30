// Package safe is Ripple Safe — the access-control rail that wraps every path.
// It composes JWT/service-token mutation gates and tenant header hygiene on top
// of packages/go/authz without changing wire formats.
package safe

import (
	"net/http"

	"github.com/rippleops/rippleops/packages/go/authz"
)

// Tenant is the resolved org + store binding for a request.
type Tenant struct {
	OrgID    string
	StoreKey string
	UserID   string
	Role     string
	Source   string // jwt|header|default|service
}

// FromRequest resolves tenant from JWT claims, then headers, then defaultOrg.
// Spoofed client headers are ignored when no JWT and no service token (strip first).
func FromRequest(r *http.Request, defaultOrg string) Tenant {
	if c, ok := authz.ClaimsFromContext(r.Context()); ok && c.OrgID != "" {
		sk := c.StoreKey
		if sk == "" {
			sk = c.OrgID
		}
		return Tenant{OrgID: c.OrgID, StoreKey: sk, UserID: c.UserID, Role: c.Role, Source: "jwt"}
	}
	authz.StripClientTenantHeaders(r)
	if tok := r.Header.Get(authz.HeaderServiceToken); tok != "" {
		org := r.Header.Get(authz.HeaderOrgID)
		sk := r.Header.Get(authz.HeaderStoreKey)
		if sk == "" {
			sk = org
		}
		return Tenant{OrgID: org, StoreKey: sk, Source: "service"}
	}
	if defaultOrg == "" {
		return Tenant{Source: "none"}
	}
	return Tenant{OrgID: defaultOrg, StoreKey: defaultOrg, Source: "default"}
}

// Apply writes tenant headers onto the request (gateway → upstream).
func Apply(r *http.Request, t Tenant) {
	if t.OrgID != "" {
		r.Header.Set(authz.HeaderOrgID, t.OrgID)
	}
	if t.StoreKey != "" {
		r.Header.Set(authz.HeaderStoreKey, t.StoreKey)
	} else if t.OrgID != "" {
		r.Header.Set(authz.HeaderStoreKey, t.OrgID)
	}
	// Always overwrite: a client must never choose who a run is attributed to.
	if t.UserID != "" {
		r.Header.Set(authz.HeaderUserID, t.UserID)
	} else {
		r.Header.Del(authz.HeaderUserID)
	}
}

// MutationGate rejects API-key-only traffic on mutating routes (Ripple Safe rail).
func MutationGate(jwtSecret, serviceToken string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return authz.RequireJWTOrServiceToken(jwtSecret, serviceToken, next)
	}
}

// EdgeGate is the public gateway fence: API key and/or user JWT.
func EdgeGate(apiKey, jwtSecret string) func(http.Handler) http.Handler {
	return authz.RequireAPIKeyOrJWT(apiKey, jwtSecret)
}

// ServiceOrJWT gates internal propose/confirm style handlers.
func ServiceOrJWT(serviceToken, jwtSecret string, next http.HandlerFunc) http.HandlerFunc {
	return authz.RequireServiceTokenOrJWT(serviceToken, jwtSecret, next)
}
