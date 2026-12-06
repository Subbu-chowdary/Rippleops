package main

import (
	"net/http/httptest"
	"testing"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/services/voice/internal/agent"
)

func TestTheGatewaysTenantWinsOverTheRequestBody(t *testing.T) {
	r := httptest.NewRequest("POST", "/v1/turn", nil)
	r.Header.Set(authz.HeaderOrgID, "org-mine")
	r.Header.Set(authz.HeaderStoreKey, "org-mine--g0123456789ab")
	r.Header.Set(authz.HeaderUserID, "u-me")
	req := agent.TurnRequest{OrgID: "org-victim", StoreKey: "org-victim", UserID: "u-victim"}
	applyTenant(r, &req, "demo")
	if req.OrgID != "org-mine" || req.StoreKey != "org-mine--g0123456789ab" || req.UserID != "u-me" {
		t.Fatalf("the body chose the tenant: %+v", req)
	}
}

func TestADirectCallWithoutHeadersUsesTheBodyOrTheDefault(t *testing.T) {
	r := httptest.NewRequest("POST", "/v1/turn", nil)
	req := agent.TurnRequest{OrgID: "org-a"}
	applyTenant(r, &req, "demo")
	if req.OrgID != "org-a" || req.StoreKey != "org-a" || req.UserID != "" {
		t.Fatalf("%+v", req)
	}
	req = agent.TurnRequest{}
	applyTenant(r, &req, "demo")
	if req.OrgID != "demo" || req.StoreKey != "demo" {
		t.Fatalf("%+v", req)
	}
}
