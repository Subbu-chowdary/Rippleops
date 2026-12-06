package main

import (
	"encoding/json"
	"io"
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
	for _, p := range []string{"/api/agents", "/api/agents/a1/publish", "/api/agent-runs", "/api/agent-runs/export", "/api/me/memory", "/api/api-clients", "/api/api-clients/k1", "/api/audit-events", "/api/audit-events/export", "/v1/audit-events", "/v1/me/memory/context", "/v1/agents/a1/policy"} {
		if rec := call(h, "POST", p, "tok", map[string]string{authz.HeaderGraph: gid}, true); rec.Code != 200 {
			t.Fatalf("%s: %d", p, rec.Code)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("agent paths must not trigger graph lookups")
	}
}

// --- members who may only read -----------------------------------------------------------------------------------------------

func callAs(h http.Handler, method, path, token string, hdr map[string]string, role string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	if role != "-" { // "-" is traffic with no signed-in user
		r = r.WithContext(authz.WithClaims(r.Context(), &authz.Claims{UserID: "u1", OrgID: "org-a", StoreKey: "org-a", Role: role}))
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// callAsUser is callAs for a named user: the capability gate caches per person, so different people need different ids.
func callAsUser(h http.Handler, method, path, token string, hdr map[string]string, role, userID string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	if role != "-" {
		r = r.WithContext(authz.WithClaims(r.Context(), &authz.Claims{UserID: userID, OrgID: "org-a", StoreKey: "org-a", Role: role}))
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func viewerGraph(t *testing.T) (http.Handler, *http.Header) {
	t.Helper()
	var calls atomic.Int32
	auth := fakeAuth(t, &calls, map[string]string{gid + "|tok": `{"store_key":"org-a--` + gid + `","can_write":false,"role":"viewer"}`})
	t.Cleanup(auth.Close)
	seen := new(http.Header)
	return downstream(newGraphResolver(auth.URL), seen, true), seen
}

func TestAViewerCanSearchAndAskButStillCannotWrite(t *testing.T) {
	h, seen := viewerGraph(t)
	scope := map[string]string{authz.HeaderGraph: gid}
	for _, p := range []string{"/api/search", "/api/search/prefetch", "/v1/search", "/v1/search/prefetch", "/api/turn", "/v1/turn", "/api/llm/intent", "/api/llm/speak", "/api/llm/slots", "/api/search/"} {
		*seen = nil
		if rec := callAs(h, "POST", p, "tok", scope, "operator"); rec.Code != 200 {
			t.Errorf("a viewer must be able to POST %s (it only reads): %d", p, rec.Code)
			continue
		}
		if seen.Get(authz.HeaderReadOnly) != "1" {
			t.Errorf("%s: a request from a viewer must be marked read-only for the voice service", p)
		}
	}
	for _, p := range []string{"/api/work-orders", "/api/actions/propose", "/api/connectors", "/api/claims/conflicts/resolve", "/api/searching", "/api/search/other", "/v1/ingest/batch", "/api/turnstile"} {
		*seen = nil
		if rec := callAs(h, "POST", p, "tok", scope, "operator"); rec.Code != 403 {
			t.Errorf("a viewer must not POST %s: %d", p, rec.Code)
		}
		if *seen != nil {
			t.Errorf("%s: a refused write must not reach the service", p)
		}
	}
	for _, m := range []string{"PUT", "PATCH", "DELETE"} {
		if rec := callAs(h, m, "/api/search", "tok", scope, "operator"); rec.Code != 403 {
			t.Errorf("only POST is exempt: %s /api/search gave %d", m, rec.Code)
		}
	}
}

func TestEverythingFromAViewerIsMarkedReadOnlyIncludingLiveVoice(t *testing.T) {
	h, seen := viewerGraph(t)
	for _, p := range []string{"/api/live/ws", "/api/graph/overview", "/api/schema"} {
		*seen = nil
		if rec := callAs(h, "GET", p, "tok", map[string]string{authz.HeaderGraph: gid}, "operator"); rec.Code != 200 {
			t.Fatalf("%s: %d", p, rec.Code)
		}
		if seen.Get(authz.HeaderReadOnly) != "1" {
			t.Errorf("%s: the Live voice session and every other read must carry the mark, or a viewer could write through voice", p)
		}
	}
}

// capsAuth answers the graph-access check like fakeAuth and also /v1/auth/capabilities, from the token: each test
// token names a set of capabilities, as the auth service would read them live for that person.
func capsAuth(t *testing.T, graphAnswers map[string]string, capsByToken map[string][]authz.Capability) *httptest.Server {
	t.Helper()
	var calls atomic.Int32
	graphs := fakeAuth(t, &calls, graphAnswers)
	t.Cleanup(graphs.Close)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if r.URL.Path == "/v1/auth/capabilities" {
			caps, ok := capsByToken[tok]
			if !ok {
				http.Error(w, "unauthorized", 401)
				return
			}
			out := make([]string, len(caps))
			for i, c := range caps {
				out[i] = string(c)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"capabilities": out})
			return
		}
		req, _ := http.NewRequest(r.Method, graphs.URL+r.URL.Path, nil)
		req.Header = r.Header.Clone()
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			http.Error(w, "down", 502)
			return
		}
		defer resp.Body.Close()
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// gated is the order the gateway uses: the capability gate, then graph scope, then the service.
func gated(authURL string, seen *http.Header) http.Handler {
	return newCapabilityGate(authURL).Middleware(downstream(newGraphResolver(authURL), seen, true))
}

var testCaps = map[string][]authz.Capability{
	"admin":  authz.PresetCapabilities(authz.PresetAdmin),
	"worker": authz.PresetCapabilities(authz.PresetWorker),
	"viewer": {authz.CapAsk, authz.CapOwnHistory},
	"none":   {},
}

func TestSomeoneWhoMayRaiseWorkOrdersIsNotMarkedReadOnly(t *testing.T) {
	auth := capsAuth(t, map[string]string{gid + "|worker": `{"store_key":"org-a--` + gid + `","can_write":true,"role":"editor"}`}, testCaps)
	var seen http.Header
	h := gated(auth.URL, &seen)
	for _, c := range [][2]string{{"POST", "/api/turn"}, {"POST", "/api/work-orders"}, {"GET", "/api/live/ws"}} {
		seen = nil
		if rec := callAs(h, c[0], c[1], "worker", map[string]string{authz.HeaderGraph: gid}, "operator"); rec.Code != 200 {
			t.Fatalf("%v: %d %s", c, rec.Code, rec.Body.String())
		}
		if seen.Get(authz.HeaderReadOnly) != "" {
			t.Errorf("%v: someone who may write must not be marked read-only", c)
		}
	}
}

func TestAClientCannotSetOrClearTheReadOnlyMark(t *testing.T) {
	// The mark is the gateway's alone: a viewer cannot clear it, and a writer's own copy is dropped, not trusted.
	h, seen := viewerGraph(t)
	callAs(h, "POST", "/api/turn", "tok", map[string]string{authz.HeaderGraph: gid, authz.HeaderReadOnly: "0"}, "operator")
	if seen.Get(authz.HeaderReadOnly) != "1" {
		t.Fatal("a viewer cannot turn the mark off by sending their own")
	}
	auth := capsAuth(t, map[string]string{gid + "|worker": `{"store_key":"org-a--` + gid + `","can_write":true,"role":"editor"}`}, testCaps)
	var seen2 http.Header
	h2 := gated(auth.URL, &seen2)
	callAs(h2, "POST", "/api/turn", "worker", map[string]string{authz.HeaderGraph: gid, authz.HeaderReadOnly: "1"}, "operator")
	if seen2.Get(authz.HeaderReadOnly) != "" {
		t.Fatal("the gateway sets this header itself; a copy from the client is removed")
	}
}

// On the default graph, what a person may do comes from their capabilities (read live through the gate), not from
// the role written in their token. The token below always says "operator": the capabilities decide.
func TestTheDefaultGraphFollowsCapabilities(t *testing.T) {
	auth := capsAuth(t, map[string]string{}, testCaps)
	var seen http.Header
	h := gated(auth.URL, &seen)
	type tc struct {
		who, method, path string
		want              int
		marked            bool
	}
	for _, c := range []tc{
		{"admin", "POST", "/api/work-orders", 200, false},
		{"admin", "GET", "/api/graph/overview", 200, false},
		{"worker", "POST", "/api/work-orders", 200, false},
		{"worker", "POST", "/api/turn", 200, false},
		{"worker", "GET", "/api/live/ws", 200, false},
		{"worker", "GET", "/api/graph/overview", 403, false}, // exploring the graph is a console capability
		{"worker", "POST", "/api/connectors", 403, false},
		{"worker", "POST", "/v1/ingest/batch", 403, false},
		{"worker", "POST", "/api/claims/conflicts/resolve", 403, false},
		{"worker", "POST", "/api/agents", 403, false},
		{"worker", "POST", "/api/graphs", 403, false},
		{"worker", "GET", "/api/agent-runs", 403, false},
		{"worker", "GET", "/api/audit-events", 403, false},
		{"viewer", "POST", "/api/search", 200, true},
		{"viewer", "POST", "/api/turn", 200, true},
		{"viewer", "GET", "/api/live/ws", 200, true},
		{"viewer", "PUT", "/api/me/memory/settings", 200, false}, // personal memory is not graph data: no voice mark
		{"viewer", "POST", "/api/work-orders", 403, false},
		{"none", "POST", "/api/turn", 403, false},
		{"none", "POST", "/api/search", 403, false},
		{"-", "POST", "/api/turn", 401, false},            // no signed-in user: nothing that needs a capability
		{"admin", "GET", "/api/nothing-here", 404, false}, // a route the table does not know is refused
	} {
		seen = nil
		role := "operator"
		if c.who == "-" {
			role = "-"
		}
		rec := callAsUser(h, c.method, c.path, c.who, nil, role, "user-"+c.who)
		if rec.Code != c.want {
			t.Errorf("%s %s %s: %d, want %d", c.who, c.method, c.path, rec.Code, c.want)
			continue
		}
		if c.want == 200 && (seen.Get(authz.HeaderReadOnly) == "1") != c.marked {
			t.Errorf("%s %s %s: read-only mark = %v, want %v", c.who, c.method, c.path, seen.Get(authz.HeaderReadOnly) == "1", c.marked)
		}
		if c.want != 200 && seen != nil {
			t.Errorf("%s %s %s: a refused request must not reach the service", c.who, c.method, c.path)
		}
	}
}
