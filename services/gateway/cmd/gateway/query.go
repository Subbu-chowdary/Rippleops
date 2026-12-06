package main

import "net/http"

// withQuery adds the request's own query string to an upstream address, for routes that name their target by hand.
// Without it a filter or a page cursor never reaches the service.
func withQuery(target string, r *http.Request) string {
	if r.URL.RawQuery == "" {
		return target
	}
	return target + "?" + r.URL.RawQuery
}
