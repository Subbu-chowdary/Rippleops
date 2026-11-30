package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
)

const pubSecret = "fixture-jwt-signing-value-for-tests-only"

type seen struct {
	mu      sync.Mutex
	headers []http.Header
	bodies  []string
	paths   []string
}

func (s *seen) record(r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	s.headers, s.bodies, s.paths = append(s.headers, r.Header.Clone()), append(s.bodies, string(b)), append(s.paths, r.URL.Path)
	s.mu.Unlock()
}
func (s *seen) last() (http.Header, string, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.bodies) == 0 {
		return nil, "", ""
	}
	i := len(s.bodies) - 1
	return s.headers[i], s.bodies[i], s.paths[i]
}
func (s *seen) count() int { s.mu.Lock(); defer s.mu.Unlock(); return len(s.bodies) }

type pubEnv struct {
	api          *publicAPI
	h            http.Handler
	graph, voice *seen
	keys         map[string]string // key -> principal JSON
	authCalls    int
	voiceDelay   time.Duration
	mu           sync.Mutex
}

func principal(extra string) string {
	return `{"client_id":"k1","org_id":"org-a","graph_id":"default","store_key":"sk-org-a","scopes":["search","chat","mcp"],"agent_ok":true` + extra + `}`
}

func newPubEnv(t *testing.T) *pubEnv {
	t.Helper()
	e := &pubEnv{graph: &seen{}, voice: &seen{}, keys: map[string]string{}}
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(authz.HeaderServiceToken) != "svc" {
			http.Error(w, "no", 401)
			return
		}
		var b struct{ Key string }
		_ = json.NewDecoder(r.Body).Decode(&b)
		e.mu.Lock()
		e.authCalls++
		p, ok := e.keys[b.Key]
		e.mu.Unlock()
		if !ok {
			http.Error(w, "invalid key", 404)
			return
		}
		_, _ = w.Write([]byte(p))
	}))
	graph := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.graph.record(r)
		switch {
		case r.URL.Path == "/v1/search":
			_, _ = w.Write([]byte(`{"chunks":[{"id":"c1","doc_id":"sop-1","page":4,"text":"Replace  the\nseal"}],"graph_path":["Machine:LINE3-COMP","Fix:F1"]}`))
		case strings.HasPrefix(r.URL.Path, "/v1/inventory/SEAL-DV-22"):
			_, _ = w.Write([]byte(`{"part_code":"SEAL-DV-22","qty":3,"bin":"B-14"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	voice := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.voice.record(r)
		time.Sleep(e.voiceDelay)
		_, _ = w.Write([]byte(`{"spoken_text":"Replace the seal.","citations":[{"doc_id":"sop-1","page":4}]}`))
	}))
	t.Cleanup(func() { auth.Close(); graph.Close(); voice.Close() })
	e.api = newPublicAPI(auth.URL, graph.URL, voice.URL, pubSecret, "svc", 0)
	e.h = e.api.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	return e
}

func (e *pubEnv) do(method, path, key string, body string, hdr ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if key != "" {
		r.Header.Set("Authorization", "Bearer "+key)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	return w
}

func TestPublicAPIRejectsMissingBadAndRevokedKeys(t *testing.T) {
	e := newPubEnv(t)
	e.keys["rop_good"] = principal("")
	e.api.keys.ttl, e.api.keys.negTTL = 20*time.Millisecond, 20*time.Millisecond
	for name, key := range map[string]string{"none": "", "unknown": "rop_nope", "a session-token shaped value": "eyJhbGciOi.x.y", "the shared key": "rippleops-dev-key"} {
		if c := e.do("GET", "/v1/public/whoami", key, "").Code; c != http.StatusUnauthorized {
			t.Errorf("%s: %d", name, c)
		}
	}
	if c := e.do("GET", "/v1/public/whoami", "rop_good", "").Code; c != 200 {
		t.Fatalf("good key: %d", c)
	}
	e.mu.Lock()
	delete(e.keys, "rop_good")
	e.mu.Unlock()
	time.Sleep(40 * time.Millisecond)
	if c := e.do("GET", "/v1/public/whoami", "rop_good", "").Code; c != http.StatusUnauthorized {
		t.Fatalf("a revoked key must stop working once the short cache expires: %d", c)
	}
	// also accepted as X-API-Key
	e.mu.Lock()
	e.keys["rop_good"] = principal("")
	e.mu.Unlock()
	time.Sleep(40 * time.Millisecond)
	if c := e.do("GET", "/v1/public/whoami", "", "", "X-API-Key", "rop_good").Code; c != 200 {
		t.Fatalf("X-API-Key: %d", c)
	}
}

func TestPublicAPIFailsClosedWhenTheKeyServiceIsDown(t *testing.T) {
	e := newPubEnv(t)
	e.api.keys.authURL = "http://127.0.0.1:1" // nothing listens
	if c := e.do("GET", "/v1/public/whoami", "rop_good", "").Code; c != http.StatusServiceUnavailable {
		t.Fatalf("%d", c)
	}
}

func TestSearchTakesTheTenantFromTheKeyAndRebuildsTheRequest(t *testing.T) {
	e := newPubEnv(t)
	e.keys["rop_a"] = principal("")
	w := e.do("POST", "/v1/public/search", "rop_a", `{"query":"seal","limit":3,"principals":["everyone"],"embedding":[1,2],"top_k":999}`,
		authz.HeaderOrgID, "org-b", authz.HeaderStoreKey, "sk-org-b", authz.HeaderGraph, "other", authz.HeaderUserID, "boss")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "sop-1") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	h, body, path := e.graph.last()
	if path != "/v1/search" || h.Get(authz.HeaderOrgID) != "org-a" || h.Get(authz.HeaderStoreKey) != "sk-org-a" || h.Get(authz.HeaderUserID) != "key:k1" || h.Get(authz.HeaderGraph) != "" {
		t.Fatalf("tenant must come from the key, not the client: %v", h)
	}
	if body != `{"query":"seal","top_k":3}` {
		t.Fatalf("the upstream body is rebuilt from validated fields only: %s", body)
	}
	if e.do("POST", "/v1/public/search", "rop_a", `{"query":" "}`).Code != 400 || e.do("POST", "/v1/public/search", "rop_a", `{"query":"`+strings.Repeat("x", 501)+`"}`).Code != 400 || e.do("POST", "/v1/public/search", "rop_a", `not json`).Code != 400 {
		t.Fatal("bad input must be a 400")
	}
}

func TestScopesAreEnforced(t *testing.T) {
	e := newPubEnv(t)
	e.keys["rop_s"] = `{"client_id":"k2","org_id":"org-a","graph_id":"default","store_key":"sk-org-a","scopes":["search"],"agent_ok":true}`
	for _, c := range [][2]string{{"/v1/public/chat", `{"text":"hi"}`}, {"/v1/public/mcp", `{"jsonrpc":"2.0","id":1,"method":"ping"}`}} {
		if code := e.do("POST", c[0], "rop_s", c[1]).Code; code != http.StatusForbidden {
			t.Errorf("%s: %d", c[0], code)
		}
	}
	if e.voice.count() != 0 {
		t.Fatal("a refused call must not reach a service")
	}
	if code := e.do("POST", "/v1/public/search", "rop_s", `{"query":"seal"}`).Code; code != 200 {
		t.Fatalf("search: %d", code)
	}
}

func TestChatIsReadOnlyAndUsesOnlyTheKeysAgent(t *testing.T) {
	e := newPubEnv(t)
	e.keys["rop_plain"] = principal("")
	e.keys["rop_agent"] = principal(`,"agent":{"id":"a1","name":"Stores","tools":["check_inventory"]}`)

	e.do("POST", "/v1/public/chat", "rop_plain", `{"text":"What fixed it?","language":"hi-IN","agent_id":"someone-elses","confirm":true,"proposal_id":"p1","org_id":"org-b"}`)
	h, body, path := e.voice.last()
	if path != "/v1/turn" || h.Get(authz.HeaderReadOnly) != "1" || h.Get(authz.HeaderOrgID) != "org-a" || h.Get("Authorization") != "" {
		t.Fatalf("%v %s", h, path)
	}
	var sent map[string]any
	_ = json.Unmarshal([]byte(body), &sent)
	if len(sent) != 2 || sent["text"] != "What fixed it?" || sent["language"] != "hi-IN" {
		t.Fatalf("only text and language may be forwarded: %s", body)
	}

	e.do("POST", "/v1/public/chat", "rop_agent", `{"text":"stock?","agent_id":"someone-elses"}`)
	h, body, _ = e.voice.last()
	_ = json.Unmarshal([]byte(body), &sent)
	if sent["agent_id"] != "a1" {
		t.Fatalf("the agent comes from the key: %s", body)
	}
	c, err := authz.ParseJWT(pubSecret, authz.BearerToken(&http.Request{Header: h}))
	if err != nil || c.UserID != "key:k1" || c.OrgID != "org-a" || c.Role != "operator" {
		t.Fatalf("minted identity: %+v %v", c, err)
	}
	if c.ExpiresAt == nil || time.Until(c.ExpiresAt.Time) > 3*time.Minute {
		t.Fatal("the minted token must be short-lived")
	}
	if code := e.do("POST", "/v1/public/chat", "rop_plain", `{"text":""}`).Code; code != 400 {
		t.Fatalf("empty text: %d", code)
	}
}

func TestAKeyWhoseAgentIsGoneIsRefused(t *testing.T) {
	e := newPubEnv(t)
	e.keys["rop_x"] = principal(`,"agent_ok":false`)
	e.keys["rop_x"] = strings.Replace(principal(""), `"agent_ok":true`, `"agent_ok":false`, 1)
	if code := e.do("POST", "/v1/public/chat", "rop_x", `{"text":"hi"}`).Code; code != http.StatusConflict {
		t.Fatalf("%d", code)
	}
	if e.voice.count() != 0 {
		t.Fatal("must not reach the voice service")
	}
}

func TestPerKeyRateLimit(t *testing.T) {
	t.Setenv("RIPPLEOPS_RATE_APIKEY_PER_MIN", "1")
	t.Setenv("RIPPLEOPS_RATE_APIKEY_BURST", "2")
	e := newPubEnv(t)
	e.keys["rop_a"] = principal("")
	e.keys["rop_b"] = strings.Replace(principal(""), `"k1"`, `"k9"`, 1)
	for i := 0; i < 2; i++ {
		if c := e.do("GET", "/v1/public/whoami", "rop_a", "").Code; c != 200 {
			t.Fatalf("%d: %d", i, c)
		}
	}
	w := e.do("GET", "/v1/public/whoami", "rop_a", "")
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("%d", w.Code)
	}
	if c := e.do("GET", "/v1/public/whoami", "rop_b", "").Code; c != 200 {
		t.Fatalf("another key has its own budget: %d", c)
	}
}

func TestAPIKeysOpenNothingOutsideThePublicAPI(t *testing.T) {
	t.Setenv("RIPPLEOPS_ENV", "production")
	e := newPubEnv(t)
	e.keys["rop_a"] = principal("")
	h := e.api.Middleware(edgeGate("the-shared-key", pubSecret, "svc")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })))
	for _, hdr := range [][]string{{"Authorization", "Bearer rop_a"}, {"X-API-Key", "rop_a"}} {
		r := httptest.NewRequest("GET", "/api/schema", nil)
		r.Header.Set(hdr[0], hdr[1])
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%v on a normal route: %d", hdr, w.Code)
		}
	}
	// and a person's session token does not work as an API key
	if c := e.do("GET", "/v1/public/whoami", "eyJhbGciOiJIUzI1NiJ9.x.y", "").Code; c != 401 {
		t.Fatalf("%d", c)
	}
}

func TestInternalEndpointsAreNotReachableThroughTheGateway(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`"/v1/internal/`, `"/api/internal/`, `Handle("/v1/", `, `Handle("/", `} {
		if strings.Contains(string(src), bad) {
			t.Errorf("main.go routes %s, which would expose internal endpoints", bad)
		}
	}
}
