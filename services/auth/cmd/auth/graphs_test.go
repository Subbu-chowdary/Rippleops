package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/services/auth/internal/store"
)

const testSecret = "test-secret"

// fakeGraphs is an in-memory graphStore with the same rules the Postgres store enforces.
type fakeGraphs struct {
	mu      sync.Mutex
	graphs  map[string]store.Graph
	members map[string]map[string]authz.GraphRole // graph -> user -> role
	users   map[string]string                     // user -> org
	n       int
}

func newFake() *fakeGraphs {
	return &fakeGraphs{graphs: map[string]store.Graph{}, members: map[string]map[string]authz.GraphRole{}, users: map[string]string{"admin-a": "org-a", "op-a": "org-a", "view-a": "org-a", "admin-b": "org-b"}}
}
func (f *fakeGraphs) CreateGraph(_ context.Context, org, name, desc, by string) (store.Graph, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, g := range f.graphs {
		if g.OrgID == org && strings.EqualFold(g.Name, name) {
			return store.Graph{}, store.ErrConflict
		}
	}
	f.n++
	id := "g" + strings.Repeat("0", 11) + string(rune('0'+f.n))
	g := store.Graph{ID: id, OrgID: org, Name: name, Description: desc, CreatedBy: by, CreatedAt: time.Now()}
	f.graphs[id] = g
	f.members[id] = map[string]authz.GraphRole{by: authz.GraphAdmin}
	return g, nil
}
func (f *fakeGraphs) GetGraph(_ context.Context, id string) (store.Graph, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if g, ok := f.graphs[id]; ok {
		return g, nil
	}
	return store.Graph{}, store.ErrNotFound
}
func (f *fakeGraphs) ListGraphs(_ context.Context, org string) ([]store.Graph, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []store.Graph
	for _, g := range f.graphs {
		if g.OrgID == org {
			out = append(out, g)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}
func (f *fakeGraphs) DeleteGraph(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.graphs[id]; !ok {
		return store.ErrNotFound
	}
	delete(f.graphs, id)
	return nil
}
func (f *fakeGraphs) MemberRole(_ context.Context, g, u string) (authz.GraphRole, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.members[g][u], nil
}
func (f *fakeGraphs) MemberRoles(_ context.Context, u string) (map[string]authz.GraphRole, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string]authz.GraphRole{}
	for g, m := range f.members {
		if r, ok := m[u]; ok {
			out[g] = r
		}
	}
	return out, nil
}
func (f *fakeGraphs) ListMembers(_ context.Context, g string) ([]store.GraphMember, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []store.GraphMember
	for u, r := range f.members[g] {
		out = append(out, store.GraphMember{UserID: u, Role: string(r)})
	}
	return out, nil
}
func (f *fakeGraphs) SetMember(_ context.Context, g store.Graph, u string, r authz.GraphRole) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !r.Valid() {
		return store.ErrConflict
	}
	if f.users[u] != g.OrgID {
		return store.ErrNotFound
	}
	f.members[g.ID][u] = r
	return nil
}
func (f *fakeGraphs) RemoveMember(_ context.Context, g, u string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.members[g], u)
	return nil
}

type harness struct {
	h http.Handler
}

func newEnv() harness {
	mux := http.NewServeMux()
	registerGraphRoutes(mux, newFake(), testSecret)
	return harness{h: mux}
}

func token(t *testing.T, uid, org, role string) string {
	t.Helper()
	tok, err := authz.IssueJWT(testSecret, authz.Claims{UserID: uid, OrgID: org, StoreKey: org, Role: role}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func (e harness) do(method, path, tok string, body any) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	r := httptest.NewRequest(method, path, &buf)
	if tok != "" {
		r.Header.Set("Authorization", "Bearer "+tok)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, r)
	return rec
}

func (e harness) create(t *testing.T, tok, name string) string {
	t.Helper()
	rec := e.do("POST", "/v1/graphs", tok, map[string]string{"name": name})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %q: %d %s", name, rec.Code, rec.Body.String())
	}
	var g struct{ ID string }
	_ = json.Unmarshal(rec.Body.Bytes(), &g)
	return g.ID
}

func TestGraphsRequireAToken(t *testing.T) {
	e := newEnv()
	for _, p := range []string{"/v1/graphs", "/v1/graphs/default/access"} {
		if c := e.do("GET", p, "", nil).Code; c != http.StatusUnauthorized {
			t.Errorf("%s without a token: %d", p, c)
		}
	}
}

func TestOnlyOrgAdminsCreateGraphs(t *testing.T) {
	e := newEnv()
	if c := e.do("POST", "/v1/graphs", token(t, "op-a", "org-a", "operator"), map[string]string{"name": "Ops"}).Code; c != http.StatusForbidden {
		t.Fatalf("operator creating a graph: %d", c)
	}
	e.create(t, token(t, "admin-a", "org-a", "admin"), "Engineering")
	if c := e.do("POST", "/v1/graphs", token(t, "admin-a", "org-a", "admin"), map[string]string{"name": "engineering"}).Code; c != http.StatusConflict {
		t.Fatalf("duplicate name (case-insensitive) must conflict, got %d", c)
	}
}

func TestListShowsOnlyWhatTheUserMayOpen(t *testing.T) {
	e := newEnv()
	admin := token(t, "admin-a", "org-a", "admin")
	e.create(t, admin, "Engineering")
	list := func(tok string) []string {
		rec := e.do("GET", "/v1/graphs", tok, nil)
		var out struct{ Graphs []graphView }
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		var names []string
		for _, g := range out.Graphs {
			names = append(names, g.Name+":"+g.Role)
		}
		return names
	}
	if got := strings.Join(list(admin), ","); got != "Default:admin,Engineering:admin" {
		t.Fatalf("admin sees %s", got)
	}
	if got := strings.Join(list(token(t, "view-a", "org-a", "viewer")), ","); got != "Default:viewer" {
		t.Fatalf("a non-member must only see the default graph, got %s", got)
	}
	if got := strings.Join(list(token(t, "admin-b", "org-b", "admin")), ","); got != "Default:admin" {
		t.Fatalf("another organisation must not see org-a's graph, got %s", got)
	}
}

func TestAnotherOrganisationCannotProbeAGraph(t *testing.T) {
	e := newEnv()
	id := e.create(t, token(t, "admin-a", "org-a", "admin"), "Engineering")
	other := token(t, "admin-b", "org-b", "admin") // an admin, but of the wrong organisation
	for _, req := range [][2]string{{"GET", "/v1/graphs/" + id}, {"GET", "/v1/graphs/" + id + "/access"}, {"GET", "/v1/graphs/" + id + "/members"}, {"DELETE", "/v1/graphs/" + id}} {
		if c := e.do(req[0], req[1], other, nil).Code; c != http.StatusNotFound {
			t.Errorf("%s %s from another organisation: %d (must be 404, not 403, so existence is not revealed)", req[0], req[1], c)
		}
	}
	if c := e.do("PUT", "/v1/graphs/"+id+"/members/admin-b", token(t, "admin-a", "org-a", "admin"), map[string]string{"role": "viewer"}).Code; c != http.StatusNotFound {
		t.Errorf("adding a user of another organisation must fail, got %d", c)
	}
}

func TestMembershipDrivesAccessAndTheStoreKey(t *testing.T) {
	e := newEnv()
	admin := token(t, "admin-a", "org-a", "admin")
	id := e.create(t, admin, "Engineering")
	viewer := token(t, "view-a", "org-a", "viewer")
	access := func(tok string) (int, map[string]any) {
		rec := e.do("GET", "/v1/graphs/"+id+"/access", tok, nil)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	if c, _ := access(viewer); c != http.StatusNotFound {
		t.Fatalf("a non-member must get 404, got %d", c)
	}
	e.do("PUT", "/v1/graphs/"+id+"/members/view-a", admin, map[string]string{"role": "viewer"})
	c, out := access(viewer)
	if c != 200 || out["store_key"] != "org-a--"+id || out["can_write"] != false || out["role"] != "viewer" {
		t.Fatalf("viewer access: %d %v", c, out)
	}
	e.do("PUT", "/v1/graphs/"+id+"/members/view-a", admin, map[string]string{"role": "editor"})
	if _, out := access(viewer); out["can_write"] != true {
		t.Fatalf("an editor can write: %v", out)
	}
	e.do("DELETE", "/v1/graphs/"+id+"/members/view-a", admin, nil)
	if c, _ := access(viewer); c != http.StatusNotFound {
		t.Fatalf("a removed member loses access, got %d", c)
	}
	// A graph member who is not a graph admin cannot manage members or delete.
	e.do("PUT", "/v1/graphs/"+id+"/members/op-a", admin, map[string]string{"role": "editor"})
	op := token(t, "op-a", "org-a", "operator")
	if c := e.do("PUT", "/v1/graphs/"+id+"/members/view-a", op, map[string]string{"role": "admin"}).Code; c != http.StatusForbidden {
		t.Errorf("an editor must not manage members: %d", c)
	}
	if c := e.do("DELETE", "/v1/graphs/"+id, op, nil).Code; c != http.StatusForbidden {
		t.Errorf("an editor must not delete the graph: %d", c)
	}
}

func TestDefaultGraphRules(t *testing.T) {
	e := newEnv()
	rec := e.do("GET", "/v1/graphs/default/access", token(t, "view-a", "org-a", "viewer"), nil)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code != 200 || out["store_key"] != "org-a" || out["can_write"] != false {
		t.Fatalf("default graph uses the organisation's own key and is read-only for viewers: %d %v", rec.Code, out)
	}
	admin := token(t, "admin-a", "org-a", "admin")
	if c := e.do("DELETE", "/v1/graphs/default", admin, nil).Code; c != http.StatusBadRequest {
		t.Errorf("the default graph cannot be deleted: %d", c)
	}
	if c := e.do("GET", "/v1/graphs/default/members", admin, nil).Code; c != http.StatusBadRequest {
		t.Errorf("the default graph has no member list: %d", c)
	}
}

func TestMalformedGraphIDsAreRejected(t *testing.T) {
	e := newEnv()
	admin := token(t, "admin-a", "org-a", "admin")
	for _, id := range []string{"g1", "G0123456789AB", "default%2F..", "g0123456789ab--x"} {
		if c := e.do("GET", "/v1/graphs/"+id+"/access", admin, nil).Code; c != http.StatusNotFound {
			t.Errorf("id %q: %d", id, c)
		}
	}
}

func TestDeletedGraphIsGone(t *testing.T) {
	e := newEnv()
	admin := token(t, "admin-a", "org-a", "admin")
	id := e.create(t, admin, "Temp")
	if c := e.do("DELETE", "/v1/graphs/"+id, admin, nil).Code; c != http.StatusNoContent {
		t.Fatalf("delete: %d", c)
	}
	if c := e.do("GET", "/v1/graphs/"+id+"/access", admin, nil).Code; c != http.StatusNotFound {
		t.Fatalf("a deleted graph must be unreachable: %d", c)
	}
}
