package main

import (
	"net/http"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/services/voice/internal/agent"
)

// applyTenant decides which organisation, graph and person a text turn is for. The gateway sets these headers from
// the caller's verified token, so they always win over anything in the request body. The body was trusted first
// before, which let a signed-in user name another organisation's org_id and store_key and be answered from its data.
// The body is still used when no header is present: that is a direct call from another service on the private
// network, which the gateway never forwards.
func applyTenant(r *http.Request, req *agent.TurnRequest, defaultOrg string) {
	if h := r.Header.Get(authz.HeaderOrgID); h != "" {
		req.OrgID = h
		req.StoreKey = r.Header.Get(authz.HeaderStoreKey)
	}
	if req.OrgID == "" {
		req.OrgID = defaultOrg
	}
	if req.StoreKey == "" {
		req.StoreKey = req.OrgID
	}
	req.UserID = r.Header.Get(authz.HeaderUserID) // never from the body
}
