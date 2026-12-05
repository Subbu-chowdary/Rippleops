package main

import (
	"net/http"

	"github.com/rippleops/rippleops/packages/go/authz"
)

// internalHeaders are set only by the gateway for the services behind it. A client that sends one is either confused
// or attacking: with a service-token header present (even a wrong one), tenant headers used to be trusted instead of
// stripped, so in development a client could choose its organisation.
var internalHeaders = []string{
	authz.HeaderServiceToken,
	authz.HeaderReadOnly,
	headerOwnOnly,
}

// headerOwnOnly tells the actions service to list only the caller's own proposals (set by the capability gate).
const headerOwnOnly = "X-RippleOps-Own-Only"

// dropInternalHeaders removes every internal header a client sent, before anything else looks at the request.
// No RippleOps service talks to another through the gateway, so nothing legitimate is lost.
func dropInternalHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, h := range internalHeaders {
			r.Header.Del(h)
		}
		next.ServeHTTP(w, r)
	})
}
