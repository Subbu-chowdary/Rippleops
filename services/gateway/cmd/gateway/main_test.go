package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rippleops/rippleops/packages/go/authz"
)

func TestInjectOrgHeaderJWTWins(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/v1/search", nil)
	req.Header.Set(authz.HeaderOrgID, "spoof-org")
	req.Header.Set(authz.HeaderStoreKey, "spoof-store")
	ctx := authz.WithClaims(req.Context(), &authz.Claims{OrgID: "org-real", StoreKey: "store-real"})
	req = req.WithContext(ctx)

	injectOrgHeader(req)

	if got := req.Header.Get(authz.HeaderOrgID); got != "org-real" {
		t.Fatalf("org %q", got)
	}
	if got := req.Header.Get(authz.HeaderStoreKey); got != "store-real" {
		t.Fatalf("store %q", got)
	}
}

func TestInjectOrgHeaderStripsSpoofWithoutJWT(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/v1/search", nil)
	req.Header.Set(authz.HeaderOrgID, "spoof-org")
	req.Header.Set(authz.HeaderStoreKey, "spoof-store")
	injectOrgHeaderWithDefault(req, "demo")
	if got := req.Header.Get(authz.HeaderOrgID); got != "demo" {
		t.Fatalf("want default org, got %q", got)
	}
	if got := req.Header.Get(authz.HeaderStoreKey); got != "demo" {
		t.Fatalf("want default store, got %q", got)
	}
}

func TestInjectOrgHeaderDefaultsStoreToOrg(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/v1/search", nil)
	ctx := authz.WithClaims(req.Context(), &authz.Claims{OrgID: "org-only"})
	req = req.WithContext(ctx)
	injectOrgHeader(req)
	if got := req.Header.Get(authz.HeaderStoreKey); got != "org-only" {
		t.Fatalf("store default %q", got)
	}
}

func TestInjectServiceToken(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/connectors", nil)
	injectServiceToken(req, "svc-secret")
	if got := req.Header.Get(authz.HeaderServiceToken); got != "svc-secret" {
		t.Fatalf("token %q", got)
	}
	injectServiceToken(req, "")
	if got := req.Header.Get(authz.HeaderServiceToken); got != "svc-secret" {
		t.Fatalf("empty inject should leave existing, got %q", got)
	}
}
