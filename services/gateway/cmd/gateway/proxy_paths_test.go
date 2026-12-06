package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// The path an upstream service sees for each way the gateway rewrites a prefix. Upstream routers use exact patterns
// (GET /v1/graphs), so a stray trailing slash is a 404 for the console, and nothing but a real request shows it.
func TestProxyRewritesPrefixesWithoutAddingATrailingSlash(t *testing.T) {
	cases := []struct {
		name, strip, add, in, want string
	}{
		// the exact list routes that reach the auth service (as registered in main)
		{"agents list", "/api/agents", "/v1/agents", "/api/agents", "/v1/agents"},
		{"graphs list", "/api/graphs", "/v1/graphs", "/api/graphs", "/v1/graphs"},
		{"agent runs", "/api/agent-runs", "/v1/agent-runs", "/api/agent-runs", "/v1/agent-runs"},
		{"api clients", "/api/api-clients", "/v1/api-clients", "/api/api-clients", "/v1/api-clients"},
		{"query is kept", "/api/graphs", "/v1/graphs", "/api/graphs?limit=5&x=1", "/v1/graphs?limit=5&x=1"},
		// anything after the prefix is kept as it is
		{"one item", "/api/graphs", "/v1/graphs", "/api/graphs/g0123456789ab", "/v1/graphs/g0123456789ab"},
		{"nested", "/api/graphs", "/v1/graphs", "/api/graphs/g0123456789ab/members/u1", "/v1/graphs/g0123456789ab/members/u1"},
		{"export", "/api/agent-runs", "/v1/agent-runs", "/api/agent-runs/export?from=2026-01-01", "/v1/agent-runs/export?from=2026-01-01"},
		{"me", "/api/me", "/v1/me", "/api/me/memory", "/v1/me/memory"},
		{"me nested", "/api/me", "/v1/me", "/api/me/memory/context", "/v1/me/memory/context"},
		// a request that already ends in a slash keeps it
		{"slash is kept", "/api/graphs", "/v1/graphs", "/api/graphs/", "/v1/graphs/"},
		// the other rewrites in main
		{"voice", "/v1/voice", "/v1", "/v1/voice/turn", "/v1/turn"},
		{"actions", "/v1/actions", "/v1", "/v1/actions/propose", "/v1/propose"},
		{"workers", "/v1/workers", "/v1", "/v1/workers/x", "/v1/x"},
		{"mcp", "/v1/mcp", "/v1/mcp", "/v1/mcp/servers", "/v1/mcp/servers"},
		{"live", "/api/live", "/v1/live", "/api/live/ws", "/v1/live/ws"},
		// a pure strip (no prefix to add) of everything still reaches the root
		{"strip only, nothing left", "/svc", "", "/svc", "/"},
		{"strip only", "/svc", "", "/svc/a/b", "/a/b"},
		// no rewrite when the prefix does not match
		{"other path", "/api/agents", "/v1/agents", "/api/other", "/api/other"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got string
			up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = r.URL.RequestURI()
				w.WriteHeader(http.StatusNoContent)
			}))
			defer up.Close()
			h := proxy(up.URL, c.strip, c.add, "")
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", c.in, nil))
			if got != c.want {
				t.Fatalf("%s: upstream saw %q, want %q", c.in, got, c.want)
			}
		})
	}
}

// The graph service serves its routes under /v1/graph/, so the gateway must pass that path through unchanged. It
// once stripped the prefix, which sent /v1/graph/overview upstream as /overview: a 404 for every API client.
func TestGraphRoutesKeepTheirPrefix(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), `mux.Handle("/v1/graph/", proxy(graphURL, "", "", ""))`) {
		t.Fatal(`/v1/graph/ must be proxied with no prefix rewrite`)
	}
	var got string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r.URL.Path }))
	defer up.Close()
	proxy(up.URL, "", "", "").ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/v1/graph/entity?id=x", nil))
	if got != "/v1/graph/entity" {
		t.Fatalf("upstream saw %q", got)
	}
}
