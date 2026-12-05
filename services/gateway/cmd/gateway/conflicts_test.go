package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rippleops/rippleops/packages/go/authz"
)

func TestResolveConflictReachesTheGraphWithTheServiceToken(t *testing.T) {
	var gotPath, gotTok string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotTok = r.URL.EscapedPath(), r.Header.Get(authz.HeaderServiceToken)
	}))
	defer up.Close()
	mux := http.NewServeMux()
	mux.Handle("POST /v1/claims/conflicts/resolve", resolveConflict(up.URL, "svc"))
	mux.Handle("POST /v1/claims/conflicts/{id}/resolve", resolveConflict(up.URL, "svc"))
	for _, c := range []struct{ in, want string }{
		{"/v1/claims/conflicts/resolve", "/v1/claims/conflicts/resolve"},
		{"/v1/claims/conflicts/conf-1/resolve", "/v1/claims/conflicts/conf-1/resolve"},
		{"/v1/claims/conflicts/a%2F..%2Fb/resolve", "/v1/claims/conflicts/a%2F..%2Fb/resolve"},
	} {
		gotPath, gotTok = "", ""
		mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", c.in, strings.NewReader(`{"resolution":"prefer_a"}`)))
		if gotPath != c.want || gotTok != "svc" {
			t.Fatalf("%s: upstream saw path %q token %q", c.in, gotPath, gotTok)
		}
	}
}
