package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/rippleops/rippleops/packages/go/authz"
)

const gid = "g0123456789ab"

// fakeAuth answers GET /v1/graphs/{id}/access the way the auth service does.
func fakeAuth(t *testing.T, calls *atomic.Int32, answers map[string]string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			http.Error(w, "unauthorized", 401)
			return
		}
		key := strings.TrimPrefix(strings.TrimSuffix(r.URL.Path, "/access"), "/v1/graphs/") + "|" + strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		body, ok := answers[key]
		if !ok {
			http.Error(w, "graph not found", 404)
			return
		}
		if body == "boom" {
			http.Error(w, "oops", 500)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
}

// downstream records the headers a service behind the gateway would see.
func downstream(g *graphResolver, seen *http.Header, viaJWT bool) http.Handler {
	return g.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set(authz.HeaderStoreKey, "org-a") // what safe.Apply would have set from the token
		applyGraphKey(r, viaJWT)
		*seen = r.Header.Clone()
	}))
}

func call(h http.Handler, method, path, token string, hdr map[string]string, claims bool) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	if claims {
		r = r.WithContext(authz.WithClaims(r.Context(), &authz.Claims{UserID: "u1", OrgID: "org-a", StoreKey: "org-a", Role: "operator"}))
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestGraphScopeSwapsTheStoreKeyAfterAccessIsGranted(t *testing.T) {
	var calls atomic.Int32
	auth := fakeAuth(t, &calls, map[string]string{gid + "|tok": `{"store_key":"org-a--` + gid + `","can_write":true,"role":"editor"}`})
	defer auth.Close()
	var seen http.Header
	h := downstream(newGraphResolver(auth.URL), &seen, true)
	rec := call(h, "POST", "/api/turn", "tok", map[string]string{authz.HeaderGraph: gid}, true)
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if got := seen.Get(authz.HeaderStoreKey); got != "org-a--"+gid {
		t.Fatalf("store key %q", got)
	}
	if seen.Get(authz.HeaderGraphKey) != "" || seen.Get(authz.HeaderGraph) != "" {
		t.Fatal("internal graph headers must not reach upstream services")
	}
}

func TestGraphScopeDeniesAnUnknownOrForeignGraph(t *testing.T) {
	var calls atomic.Int32
	auth := fakeAuth(t, &calls, map[string]string{}) // the auth service knows nothing about this user and graph
	defer auth.Close()
	var seen http.Header
	h := downstream(newGraphResolver(auth.URL), &seen, true)
	if rec := call(h, "GET", "/api/graph/overview", "tok", map[string]string{authz.HeaderGraph: gid}, true); rec.Code != 404 {
		t.Fatalf("want 404, got %d", rec.Code)
	}
	if seen != nil {
		t.Fatal("a denied request must never reach the service")
	}
}

func TestGraphScopeViewerCanReadButNotWrite(t *testing.T) {
	var calls atomic.Int32
	auth := fakeAuth(t, &calls, map[string]string{gid + "|tok": `{"store_key":"org-a--` + gid + `","can_write":false,"role":"viewer"}`})
	defer auth.Close()
	var seen http.Header
	h := downstream(newGraphResolver(auth.URL), &seen, true)
	if rec := call(h, "GET", "/api/graph/overview", "tok", map[string]string{authz.HeaderGraph: gid}, true); rec.Code != 200 {
		t.Fatalf("a viewer reads: %d", rec.Code)
	}
	seen = nil
	for _, m := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		if rec := call(h, m, "/api/connectors/x/sync", "tok", map[string]string{authz.HeaderGraph: gid}, true); rec.Code != 403 {
			t.Fatalf("%s by a viewer: %d", m, rec.Code)
		}
	}
	if seen != nil {
		t.Fatal("a refused write must not reach the service")
	}
}

func TestGraphScopeNeedsASignedInUser(t *testing.T) {
	var calls atomic.Int32
	auth := fakeAuth(t, &calls, map[string]string{gid + "|tok": `{"store_key":"k","can_write":true}`})
	defer auth.Close()
	var seen http.Header
	h := downstream(newGraphResolver(auth.URL), &seen, false)
	// An API key alone (no token claims) cannot choose a graph.
	if rec := call(h, "GET", "/api/schema", "", map[string]string{authz.HeaderGraph: gid}, false); rec.Code != 401 {
		t.Fatalf("want 401, got %d", rec.Code)
	}
	if calls.Load() != 0 {
		t.Fatal("no token, so the auth service must not even be asked")
	}
}

func TestClientCannotInjectTheInternalHeaderOrABadId(t *testing.T) {
	var calls atomic.Int32
	auth := fakeAuth(t, &calls, map[string]string{})
	defer auth.Close()
	var seen http.Header
	h := downstream(newGraphResolver(auth.URL), &seen, true)
	// No graph requested, but the client tries to set the internal header: it must be dropped.
	call(h, "GET", "/api/schema", "tok", map[string]string{authz.HeaderGraphKey: "someone-elses-store"}, true)
	if got := seen.Get(authz.HeaderStoreKey); got != "org-a" {
		t.Fatalf("spoofed internal header changed the store key to %q", got)
	}
	for _, bad := range []string{"../etc", "g1", "default/../x", gid + "--x"} {
		seen = nil
		if rec := call(h, "GET", "/api/schema", "tok", map[string]string{authz.HeaderGraph: bad}, true); rec.Code != 404 || seen != nil {
			t.Errorf("graph id %q: status %d", bad, rec.Code)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("malformed ids are rejected without asking the auth service")
	}
}

func TestServiceAndDefaultTrafficCanNeverBeRedirected(t *testing.T) {
	// If the tenant was not resolved from a JWT, a graph key must be ignored.
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set(authz.HeaderStoreKey, "org-a")
	r.Header.Set(authz.HeaderGraphKey, "org-a--"+gid)
	applyGraphKey(r, false)
	if r.Header.Get(authz.HeaderStoreKey) != "org-a" || r.Header.Get(authz.HeaderGraphKey) != "" {
		t.Fatalf("headers: %v", r.Header)
	}
}

func TestAuthOutageFailsClosedAndIsNotCached(t *testing.T) {
	var calls atomic.Int32
	auth := fakeAuth(t, &calls, map[string]string{gid + "|tok": "boom"})
	defer auth.Close()
	var seen http.Header
	h := downstream(newGraphResolver(auth.URL), &seen, true)
	for i := 0; i < 2; i++ {
		if rec := call(h, "GET", "/api/schema", "tok", map[string]string{authz.HeaderGraph: gid}, true); rec.Code != 502 {
			t.Fatalf("want 502, got %d", rec.Code)
		}
	}
	if seen != nil || calls.Load() != 2 {
		t.Fatalf("an outage must not be served from cache or let the request through (calls=%d)", calls.Load())
	}
}

func TestAccessAnswersAreCachedBriefly(t *testing.T) {
	var calls atomic.Int32
	auth := fakeAuth(t, &calls, map[string]string{gid + "|tok": `{"store_key":"k","can_write":true}`})
	defer auth.Close()
	var seen http.Header
	h := downstream(newGraphResolver(auth.URL), &seen, true)
	for i := 0; i < 5; i++ {
		call(h, "GET", "/api/schema", "tok", map[string]string{authz.HeaderGraph: gid}, true)
	}
	if calls.Load() != 1 {
		t.Fatalf("five requests should cost one auth call, got %d", calls.Load())
	}
}

func TestManagingGraphsIsNotScoped(t *testing.T) {
	var calls atomic.Int32
	auth := fakeAuth(t, &calls, map[string]string{})
	defer auth.Close()
	var seen http.Header
	h := downstream(newGraphResolver(auth.URL), &seen, true)
	if rec := call(h, "GET", "/api/graphs", "tok", map[string]string{authz.HeaderGraph: gid}, true); rec.Code != 200 || calls.Load() != 0 {
		t.Fatalf("listing graphs must work whichever graph is selected: %d, auth calls %d", rec.Code, calls.Load())
	}
}

func TestSigningInIsNeverScopedToAGraph(t *testing.T) {
	// A stale graph choice from a previous user must not break the next login.
	var calls atomic.Int32
	auth := fakeAuth(t, &calls, map[string]string{})
	defer auth.Close()
	var seen http.Header
	h := downstream(newGraphResolver(auth.URL), &seen, true)
	for _, p := range []string{"/api/auth/login", "/api/auth/me", "/v1/auth/register"} {
		if rec := call(h, "POST", p, "", map[string]string{authz.HeaderGraph: gid}, false); rec.Code != 200 {
			t.Fatalf("%s: %d", p, rec.Code)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("no graph lookups for auth paths")
	}
}

func TestManagingAgentsIsNotGraphScoped(t *testing.T) {
	// A read-only graph must not stop an admin from managing agents: agents are an organisation-level setting.
	var calls atomic.Int32
	auth := fakeAuth(t, &calls, map[string]string{gid + "|tok": `{"store_key":"k","can_write":false}`})
	defer auth.Close()
	var seen http.Header
	h := downstream(newGraphResolver(auth.URL), &seen, true)
	for _, p := range []string{"/api/agents", "/api/agents/a1/publish", "/api/agent-runs", "/api/agent-runs/export", "/api/me/memory", "/api/api-clients", "/api/api-clients/k1", "/v1/me/memory/context", "/v1/agents/a1/policy"} {
		if rec := call(h, "POST", p, "tok", map[string]string{authz.HeaderGraph: gid}, true); rec.Code != 200 {
			t.Fatalf("%s: %d", p, rec.Code)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("agent paths must not trigger graph lookups")
	}
}
