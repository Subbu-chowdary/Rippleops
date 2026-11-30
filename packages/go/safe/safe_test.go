package safe

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rippleops/rippleops/packages/go/authz"
)

func TestFromRequestJWTWins(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(authz.HeaderOrgID, "spoof")
	ctx := authz.WithClaims(req.Context(), &authz.Claims{OrgID: "org-a", StoreKey: "sk-a", UserID: "u1", Role: "admin"})
	req = req.WithContext(ctx)
	ten := FromRequest(req, "demo")
	if ten.OrgID != "org-a" || ten.StoreKey != "sk-a" || ten.Source != "jwt" {
		t.Fatalf("%#v", ten)
	}
}

func TestFromRequestDefaultAfterStrip(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(authz.HeaderOrgID, "spoof")
	ten := FromRequest(req, "demo")
	if ten.OrgID != "demo" || ten.Source != "default" {
		t.Fatalf("%#v", ten)
	}
	if req.Header.Get(authz.HeaderOrgID) != "" {
		t.Fatal("spoof should be stripped before default apply by caller")
	}
}

func TestApply(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	Apply(req, Tenant{OrgID: "o1", StoreKey: "s1"})
	if req.Header.Get(authz.HeaderOrgID) != "o1" || req.Header.Get(authz.HeaderStoreKey) != "s1" {
		t.Fatal(req.Header)
	}
}

func TestApplyAttributesTheVerifiedUserAndIgnoresSpoofs(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(authz.HeaderUserID, "someone-else")
	Apply(req, Tenant{OrgID: "o1", StoreKey: "s1", UserID: "u1"})
	if got := req.Header.Get(authz.HeaderUserID); got != "u1" {
		t.Fatalf("user header %q", got)
	}
	// No verified user (API key or default organisation): a client-sent value must not survive.
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(authz.HeaderUserID, "spoofed")
	Apply(req, Tenant{OrgID: "o1", Source: "default"})
	if got := req.Header.Get(authz.HeaderUserID); got != "" {
		t.Fatalf("spoofed user header survived: %q", got)
	}
}
