package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/services/auth/internal/store"
)

type fakeClients struct {
	*fakeAgents
	cmu     sync.Mutex
	clients map[string]store.APIClient // by key hash
	n       int
}

func (f *fakeClients) GetOrgByID(_ context.Context, id string) (*store.Org, error) {
	return &store.Org{ID: id, StoreKey: "sk-" + id}, nil
}
func (f *fakeClients) CreateAPIClient(_ context.Context, c store.APIClient) (store.APIClient, string, error) {
	f.cmu.Lock()
	defer f.cmu.Unlock()
	key, prefix, _ := store.NewKey()
	f.n++
	c.ID, c.KeyPrefix, c.CreatedAt = "k"+string(rune('a'+f.n)), prefix, time.Now()
	f.clients[store.HashKey(key)] = c
	return c, key, nil
}
func (f *fakeClients) ListAPIClients(_ context.Context, org string) ([]store.APIClient, error) {
	f.cmu.Lock()
	defer f.cmu.Unlock()
	out := []store.APIClient{}
	for _, c := range f.clients {
		if c.OrgID == org {
			out = append(out, c)
		}
	}
	return out, nil
}
func (f *fakeClients) RevokeAPIClient(_ context.Context, org, id string) error {
	f.cmu.Lock()
	defer f.cmu.Unlock()
	for h, c := range f.clients {
		if c.ID == id && c.OrgID == org && c.RevokedAt == nil {
			now := time.Now()
			c.RevokedAt = &now
			f.clients[h] = c
			return nil
		}
	}
	return store.ErrNotFound
}
func (f *fakeClients) VerifyAPIKey(_ context.Context, key string) (store.APIClient, error) {
	f.cmu.Lock()
	defer f.cmu.Unlock()
	if c, ok := f.clients[store.HashKey(key)]; ok && c.RevokedAt == nil {
		return c, nil
	}
	return store.APIClient{}, store.ErrNotFound
}

type keyEnv struct {
	h  http.Handler
	st *fakeClients
}

func newKeyEnv(t *testing.T) keyEnv {
	t.Helper()
	t.Setenv("RIPPLEOPS_SERVICE_TOKEN", "svc-tok")
	st := &fakeClients{fakeAgents: &fakeAgents{fakeGraphs: newFake(), agents: map[string]store.Agent{}}, clients: map[string]store.APIClient{}}
	mux := http.NewServeMux()
	registerAPIClientRoutes(mux, st, testSecret)
	return keyEnv{h: mux, st: st}
}

func (e keyEnv) do(method, path, tok string, body any, hdr ...string) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	r := httptest.NewRequest(method, path, &buf)
	if tok != "" {
		r.Header.Set("Authorization", "Bearer "+tok)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	return w
}

func (e keyEnv) create(t *testing.T, tok string, body map[string]any) (store.APIClient, string) {
	t.Helper()
	w := e.do("POST", "/v1/api-clients", tok, body)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	var out struct {
		Client store.APIClient
		Key    string
	}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out.Client, out.Key
}

func (e keyEnv) verify(key string) (int, map[string]any) {
	w := e.do("POST", "/v1/internal/api-keys/verify", "", map[string]string{"key": key}, authz.HeaderServiceToken, "svc-tok")
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestOnlyAdminsManageKeysAndTheKeyIsShownOnce(t *testing.T) {
	e := newKeyEnv(t)
	admin := token(t, "admin-a", "org-a", "admin")
	op := token(t, "op-a", "org-a", "operator")
	body := map[string]any{"name": "Dashboard", "scopes": []string{"search", "chat"}}
	for _, tok := range []string{"", op} {
		want := http.StatusUnauthorized
		if tok != "" {
			want = http.StatusForbidden
		}
		for _, req := range [][2]string{{"GET", "/v1/api-clients"}, {"POST", "/v1/api-clients"}, {"DELETE", "/v1/api-clients/ka"}} {
			if c := e.do(req[0], req[1], tok, body).Code; c != want {
				t.Fatalf("%v with token %q: %d, want %d", req, tok, c, want)
			}
		}
	}
	w := e.do("POST", "/v1/api-clients", admin, body)
	if w.Code != http.StatusCreated || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	var out struct {
		Client store.APIClient
		Key    string
	}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if !strings.HasPrefix(out.Key, "rop_") || len(out.Key) < 60 || out.Client.KeyPrefix == out.Key {
		t.Fatalf("key %q prefix %q", out.Key, out.Client.KeyPrefix)
	}
	list := e.do("GET", "/v1/api-clients", admin, nil).Body.String()
	if strings.Contains(list, out.Key) || strings.Contains(list, store.HashKey(out.Key)) || !strings.Contains(list, out.Client.KeyPrefix) {
		t.Fatalf("the list must show the prefix only: %s", list)
	}
}

func TestKeyValidation(t *testing.T) {
	e := newKeyEnv(t)
	admin := token(t, "admin-a", "org-a", "admin")
	otherOrgGraph, _ := e.st.CreateGraph(context.Background(), "org-b", "Theirs", "", "x")
	own, _ := e.st.CreateGraph(context.Background(), "org-a", "Mine", "", "admin-a")
	e.st.agents["draft"] = store.Agent{ID: "draft", OrgID: "org-a", GraphID: "default", Status: "draft", Tools: []string{"search_knowledge"}}
	e.st.agents["pub"] = store.Agent{ID: "pub", OrgID: "org-a", GraphID: "default", Status: "published", Name: "Stores", Tools: []string{"check_inventory"}}
	e.st.agents["ongraph"] = store.Agent{ID: "ongraph", OrgID: "org-a", GraphID: own.ID, Status: "published", Tools: []string{"search_knowledge"}}
	e.st.agents["theirs"] = store.Agent{ID: "theirs", OrgID: "org-b", GraphID: "default", Status: "published"}
	for name, c := range map[string]struct {
		body map[string]any
		want int
	}{
		"no name":                    {map[string]any{"name": " ", "scopes": []string{"search"}}, 400},
		"no scopes":                  {map[string]any{"name": "x"}, 400},
		"unknown scope":              {map[string]any{"name": "x", "scopes": []string{"admin"}}, 400},
		"another org's graph":        {map[string]any{"name": "x", "scopes": []string{"search"}, "graph_id": otherOrgGraph.ID}, 404},
		"missing graph":              {map[string]any{"name": "x", "scopes": []string{"search"}, "graph_id": "gffffffffffff"}, 404},
		"draft agent":                {map[string]any{"name": "x", "scopes": []string{"chat"}, "agent_id": "draft"}, 400},
		"another org's agent":        {map[string]any{"name": "x", "scopes": []string{"chat"}, "agent_id": "theirs"}, 404},
		"agent on other graph":       {map[string]any{"name": "x", "scopes": []string{"chat"}, "agent_id": "pub", "graph_id": own.ID}, 400},
		"agent on non-default graph": {map[string]any{"name": "x", "scopes": []string{"chat"}, "agent_id": "ongraph", "graph_id": own.ID}, 400},
		"good, own graph":            {map[string]any{"name": "x", "scopes": []string{"search"}, "graph_id": own.ID}, 201},
		"good, agent":                {map[string]any{"name": "x", "scopes": []string{"Chat", "chat", "mcp"}, "agent_id": "pub"}, 201},
	} {
		if got := e.do("POST", "/v1/api-clients", admin, c.body).Code; got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
}

func TestVerifyTurnsAKeyIntoATenantAndRevocationIsImmediate(t *testing.T) {
	e := newKeyEnv(t)
	admin := token(t, "admin-a", "org-a", "admin")
	g, _ := e.st.CreateGraph(context.Background(), "org-a", "Eng", "", "admin-a")
	e.st.agents["pub"] = store.Agent{ID: "pub", OrgID: "org-a", GraphID: "default", Status: "published", Name: "Stores", Tools: []string{"check_inventory"}}
	def, defKey := e.create(t, admin, map[string]any{"name": "default", "scopes": []string{"search"}})
	_, gKey := e.create(t, admin, map[string]any{"name": "eng", "scopes": []string{"search", "mcp"}, "graph_id": g.ID})
	_, aKey := e.create(t, admin, map[string]any{"name": "agent", "scopes": []string{"chat"}, "agent_id": "pub"})

	if c, out := e.verify(defKey); c != 200 || out["store_key"] != "sk-org-a" || out["org_id"] != "org-a" || out["client_id"] != def.ID {
		t.Fatalf("%d %v", c, out)
	}
	if _, out := e.verify(gKey); out["store_key"] != "sk-org-a--"+g.ID {
		t.Fatalf("graph key: %v", out)
	}
	if _, out := e.verify(aKey); out["agent_ok"] != true || out["agent"] == nil {
		t.Fatalf("agent key: %v", out)
	}
	// the agent is unpublished later: the key fails closed
	a := e.st.agents["pub"]
	a.Status = "draft"
	e.st.agents["pub"] = a
	if _, out := e.verify(aKey); out["agent_ok"] != false || out["agent"] != nil {
		t.Fatalf("unpublished agent: %v", out)
	}
	// the graph is deleted: the key is dead
	_ = e.st.DeleteGraph(context.Background(), g.ID)
	if c, _ := e.verify(gKey); c != http.StatusNotFound {
		t.Fatalf("deleted graph: %d", c)
	}
	// revoke
	if c := e.do("DELETE", "/v1/api-clients/"+def.ID, admin, nil).Code; c != http.StatusNoContent {
		t.Fatalf("revoke: %d", c)
	}
	if c, _ := e.verify(defKey); c != http.StatusNotFound {
		t.Fatalf("revoked key still works: %d", c)
	}
}

func TestVerifyIsInternalAndDoesNotRevealWhichKeysExisted(t *testing.T) {
	e := newKeyEnv(t)
	admin := token(t, "admin-a", "org-a", "admin")
	c, key := e.create(t, admin, map[string]any{"name": "x", "scopes": []string{"search"}})
	post := func(tok string, hdr ...string) int {
		return e.do("POST", "/v1/internal/api-keys/verify", tok, map[string]string{"key": key}, hdr...).Code
	}
	if post("") != 401 || post(admin) != 401 || post("", authz.HeaderServiceToken, "wrong") != 401 {
		t.Fatal("only the service token may verify keys")
	}
	_ = e.do("DELETE", "/v1/api-clients/"+c.ID, admin, nil)
	a := e.do("POST", "/v1/internal/api-keys/verify", "", map[string]string{"key": key}, authz.HeaderServiceToken, "svc-tok")
	b := e.do("POST", "/v1/internal/api-keys/verify", "", map[string]string{"key": "rop_" + strings.Repeat("0", 64)}, authz.HeaderServiceToken, "svc-tok")
	if a.Code != b.Code || a.Body.String() != b.Body.String() {
		t.Fatalf("revoked and never-existed keys must look the same: %d %q vs %d %q", a.Code, a.Body.String(), b.Code, b.Body.String())
	}
}

func TestAnAdminCannotRevokeAnotherOrganisationsKey(t *testing.T) {
	e := newKeyEnv(t)
	c, key := e.create(t, token(t, "admin-a", "org-a", "admin"), map[string]any{"name": "x", "scopes": []string{"search"}})
	if code := e.do("DELETE", "/v1/api-clients/"+c.ID, token(t, "admin-b", "org-b", "admin"), nil).Code; code != http.StatusNotFound {
		t.Fatalf("%d", code)
	}
	if code, _ := e.verify(key); code != 200 {
		t.Fatal("the key must survive another organisation's revoke")
	}
	if body := e.do("GET", "/v1/api-clients", token(t, "admin-b", "org-b", "admin"), nil).Body.String(); strings.Contains(body, c.ID) {
		t.Fatalf("listed another organisation's key: %s", body)
	}
}
