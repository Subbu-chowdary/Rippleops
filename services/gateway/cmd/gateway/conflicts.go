package main

import (
	"net/http"
	"net/url"
)

// resolveConflict forwards a conflict decision to the graph service with the service token, which the graph service
// requires for every resolution. Without it the /v1 form (used by API clients) went through the plain proxy and was
// always refused. The id is escaped so it cannot change the upstream path.
func resolveConflict(graphURL, serviceToken string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		target := graphURL + "/v1/claims/conflicts/resolve"
		if id := r.PathValue("id"); id != "" {
			target = graphURL + "/v1/claims/conflicts/" + url.PathEscape(id) + "/resolve"
		}
		forward(w, r, target, serviceToken)
	})
}
