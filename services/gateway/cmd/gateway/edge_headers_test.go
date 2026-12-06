package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rippleops/rippleops/packages/go/authz"
)

// A client that sends any service-token header used to keep the tenant headers it chose, because tenant headers are
// only stripped when no service token is present. With the shared development key that let a client pick another
// organisation on routes the gateway forwards without its own token.
func TestClientCannotChooseItsOrganisationWithAFakeServiceHeader(t *testing.T) {
	var seenOrg, seenSvc, seenRO, seenOwn string
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		injectOrgHeaderWithDefault(r, "demo")
		seenOrg = r.Header.Get(authz.HeaderOrgID)
		seenSvc = r.Header.Get(authz.HeaderServiceToken)
		seenRO = r.Header.Get(authz.HeaderReadOnly)
		seenOwn = r.Header.Get(headerOwnOnly)
	})
	send := func(h http.Handler) {
		req := httptest.NewRequest("POST", "/api/search", nil)
		req.Header.Set(authz.HeaderServiceToken, "anything")
		req.Header.Set(authz.HeaderOrgID, "someone-else")
		req.Header.Set(authz.HeaderStoreKey, "someone-else")
		req.Header.Set(authz.HeaderReadOnly, "0")
		req.Header.Set(headerOwnOnly, "0")
		h.ServeHTTP(httptest.NewRecorder(), req)
	}

	// Without the edge filter the spoof works: this is the hole being closed.
	send(inner)
	if seenOrg != "someone-else" {
		t.Fatalf("precondition: expected the old behaviour to trust the header, got %q", seenOrg)
	}

	send(dropInternalHeaders(inner))
	if seenOrg != "demo" {
		t.Fatalf("the client chose its organisation: %q", seenOrg)
	}
	if seenSvc != "" || seenRO != "" || seenOwn != "" {
		t.Fatalf("internal headers reached the services: svc=%q ro=%q own=%q", seenSvc, seenRO, seenOwn)
	}
}
