package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rippleops/rippleops/packages/go/authz"
)

// Conflict decisions, work-order proposals and agent runs are attributed to the user header. A client must never be
// able to choose it: with no verified sign-in it is removed, with a service-token header it is still not taken from
// the client, and it reaches the services only as the gateway set it.
func TestAClientCannotChooseWhoItIs(t *testing.T) {
	var seen string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen = r.Header.Get(authz.HeaderUserID) }))
	defer up.Close()

	cases := []struct {
		name string
		hdr  map[string]string
	}{
		{"no sign-in at all", nil},
		{"with a made-up service token", map[string]string{authz.HeaderServiceToken: "guess"}},
		{"with an organisation of its choosing", map[string]string{authz.HeaderOrgID: "org-victim"}},
	}
	for _, c := range cases {
		for _, via := range []string{"proxy", "forward"} {
			seen = "unset"
			req := httptest.NewRequest("POST", "/v1/claims/conflicts/resolve", strings.NewReader("{}"))
			req.Header.Set(authz.HeaderUserID, "u-someone-else")
			for k, v := range c.hdr {
				req.Header.Set(k, v)
			}
			// The gateway strips what a client has no right to send before anything else sees the request.
			h := dropInternalHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if via == "proxy" {
					proxy(up.URL, "", "", "").ServeHTTP(w, r)
				} else {
					forward(w, r, up.URL+"/x", "")
				}
			}))
			h.ServeHTTP(httptest.NewRecorder(), req)
			if seen == "u-someone-else" {
				t.Errorf("%s via %s: the client's own user header reached the service", c.name, via)
			}
		}
	}
}
