package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
)

func TestTheGateRefusesWhenTheAccessCheckIsUnavailable(t *testing.T) {
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "boom", 500) }))
	defer down.Close()
	var seen http.Header
	h := newCapabilityGate(down.URL).Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen = r.Header.Clone() }))
	if rec := callAsUser(h, "POST", "/api/turn", "admin", nil, "admin", "u-admin"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("an unavailable auth service must refuse, got %d", rec.Code)
	}
	if seen != nil {
		t.Fatal("nothing may reach the service when the check failed")
	}
	h2 := newCapabilityGate("http://127.0.0.1:1").Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen = r.Header.Clone() }))
	if rec := callAsUser(h2, "POST", "/api/turn", "admin", nil, "admin", "u-admin"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("an unreachable auth service must refuse, got %d", rec.Code)
	}
}

func TestProposalListsAreLimitedToYourOwnUnlessYouSeeActivity(t *testing.T) {
	auth := capsAuth(t, map[string]string{}, testCaps)
	var seen http.Header
	h := newCapabilityGate(auth.URL).Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen = r.Header.Clone() }))
	callAsUser(h, "GET", "/api/actions/proposals", "worker", map[string]string{headerOwnOnly: "0"}, "operator", "u-worker")
	if seen.Get(headerOwnOnly) != "1" {
		t.Fatal("a worker's proposal list must be marked own-only")
	}
	seen = nil
	callAsUser(h, "GET", "/api/actions/proposals", "admin", nil, "admin", "u-admin")
	if seen.Get(headerOwnOnly) != "" {
		t.Fatal("someone with activity_view sees everyone's proposals")
	}
}

func TestAnAdminChangeAppliesWhenTheCacheExpires(t *testing.T) {
	var granted atomic.Bool
	var asks atomic.Int32
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asks.Add(1)
		if granted.Load() {
			_, _ = w.Write([]byte(`{"capabilities":["ask","sources_manage"]}`))
			return
		}
		_, _ = w.Write([]byte(`{"capabilities":["ask"]}`))
	}))
	defer auth.Close()
	g := newCapabilityGate(auth.URL)
	g.ttl = 50 * time.Millisecond
	h := g.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	if rec := callAsUser(h, "POST", "/api/connectors", "t", nil, "operator", "u1"); rec.Code != 403 {
		t.Fatalf("before the grant: %d", rec.Code)
	}
	granted.Store(true)
	time.Sleep(80 * time.Millisecond)
	if rec := callAsUser(h, "POST", "/api/connectors", "t", nil, "operator", "u1"); rec.Code != 200 {
		t.Fatalf("after the grant and the cache window: %d", rec.Code)
	}
	before := asks.Load()
	callAsUser(h, "POST", "/api/connectors", "t", nil, "operator", "u1")
	if asks.Load() != before {
		t.Fatal("within the cache window the auth service is not asked again")
	}
}

// Every route the gateway registers must be in the route table; an unknown route is refused, so a route missing from
// the table would be unreachable, and this test says which one. Paths are read from main.go so the list cannot drift.
func TestEveryGatewayRouteIsInTheRouteTable(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`mux\.Handle(?:Func)?\("(?:([A-Z]+) )?(/[^"]*)"`)
	found := 0
	for _, m := range re.FindAllStringSubmatch(string(src), -1) {
		method, path := m[1], m[2]
		if method == "" {
			method = "GET"
		}
		if strings.HasSuffix(path, "/") {
			path += "x"
		}
		found++
		if req, _ := authz.RouteRequirement(method, path); req == authz.ReqUnknown {
			t.Errorf("%s %s is registered in main.go but missing from authz.RouteRequirement", method, path)
		}
	}
	if found < 50 {
		t.Fatalf("expected the gateway's routes, found %d", found)
	}
}
