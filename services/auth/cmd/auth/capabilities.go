package main

import (
	"context"
	"errors"
	"net/http"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/services/auth/internal/store"
)

// accessReader is how handlers learn what the caller may do. The real store reads it live from the database, so a
// change an admin makes applies to the next request; it is not frozen into the caller's token.
type accessReader interface {
	Access(ctx context.Context, userID string) (store.UserAccess, error)
}

var _ accessReader = (*store.Store)(nil)

// capsOf returns what the caller may do in one graph ("" outside any graph). With a store that can read access it is
// live and fails closed: an error, or an account that moved organisation, grants nothing. Stores that cannot read
// access (handler test fakes) fall back to the role in the token.
func capsOf(ctx context.Context, st any, c *authz.Claims, graphID string) authz.CapSet {
	if c == nil {
		return authz.CapSet{}
	}
	if ar, ok := st.(accessReader); ok {
		a, err := ar.Access(ctx, c.UserID)
		if err != nil || a.OrgID != c.OrgID {
			return authz.CapSet{}
		}
		return a.Capabilities(graphID)
	}
	return authz.Effective(authz.LegacyRoleCapabilities(c.Role), nil, graphID)
}

// can reports whether the caller holds one capability outside any graph.
func can(ctx context.Context, st any, c *authz.Claims, cp authz.Capability) bool {
	return capsOf(ctx, st, c, "").Has(cp)
}

// requireCap checks the token and one capability. It returns store.ErrForbidden when the capability is missing.
func requireCap(r *http.Request, secret string, st any, cp authz.Capability) (*authz.Claims, error) {
	c, err := claimsFrom(r, secret)
	if err != nil {
		return nil, err
	}
	if !can(r.Context(), st, c, cp) {
		return nil, store.ErrForbidden
	}
	return c, nil
}

// writeCapErr answers a failed requireCap: 401 for a missing or bad token, 403 for a missing capability.
func writeCapErr(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrForbidden) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	http.Error(w, "unauthorized", http.StatusUnauthorized)
}

// orgRole is the caller's organisation role for GraphAccess, derived from live capabilities instead of the token.
func orgRole(ctx context.Context, st any, c *authz.Claims) string {
	return authz.OrgRoleFor(capsOf(ctx, st, c, ""))
}
