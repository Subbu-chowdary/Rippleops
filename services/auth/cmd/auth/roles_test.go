package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/services/auth/internal/store"
)

// fakeRoles is an in-memory roleStore with the same organisation rules as the real one: anything of another
// organisation is not found, and nobody can leave an organisation without a member manager.
type fakeRoles struct {
	roles  map[string]store.Role
	people map[string]store.UserAccess
	audit  []store.AuditInput
}

func newFakeRoles() *fakeRoles {
	f := &fakeRoles{roles: map[string]store.Role{}, people: map[string]store.UserAccess{}}
	for _, org := range []string{"o1", "o2"} {
		for _, p := range []string{authz.PresetAdmin, authz.PresetManager, authz.PresetWorker} {
			id := org + "-" + p
			f.roles[id] = store.Role{ID: id, OrgID: org, Name: p, Preset: p, Capabilities: authz.PresetCapabilities(p)}
		}
	}
	add := func(uid, org, preset string) {
		r := f.roles[org+"-"+preset]
		f.people[uid] = store.UserAccess{UserID: uid, OrgID: org, Email: uid + "@example.com", Role: &r}
	}
	add("admin1", "o1", authz.PresetAdmin)
	add("mgr1", "o1", authz.PresetManager)
	add("w1", "o1", authz.PresetWorker)
	add("admin2", "o2", authz.PresetAdmin)
	return f
}

func (f *fakeRoles) Access(_ context.Context, uid string) (store.UserAccess, error) {
	p, ok := f.people[uid]
	if !ok {
		return store.UserAccess{}, store.ErrNotFound
	}
	return p, nil
}
func (f *fakeRoles) ListRoles(_ context.Context, org string) ([]store.Role, error) {
	var out []store.Role
	for _, r := range f.roles {
		if r.OrgID == org {
			out = append(out, r)
		}
	}
	return out, nil
}
func (f *fakeRoles) GetRole(_ context.Context, org, id string) (store.Role, error) {
	r, ok := f.roles[id]
	if !ok || r.OrgID != org {
		return store.Role{}, store.ErrNotFound
	}
	return r, nil
}
func (f *fakeRoles) CreateRole(_ context.Context, org, name, desc string, caps []authz.Capability) (store.Role, error) {
	for _, r := range f.roles {
		if r.OrgID == org && strings.EqualFold(r.Name, name) {
			return store.Role{}, store.ErrConflict
		}
	}
	r := store.Role{ID: "custom-" + name, OrgID: org, Name: name, Description: desc, Capabilities: caps}
	f.roles[r.ID] = r
	return r, nil
}
func (f *fakeRoles) UpdateRole(ctx context.Context, org, id, name, desc string, caps []authz.Capability) (store.Role, error) {
	r, err := f.GetRole(ctx, org, id)
	if err != nil {
		return r, err
	}
	r.Name, r.Description, r.Capabilities = name, desc, caps
	f.roles[id] = r
	return r, nil
}
func (f *fakeRoles) DeleteRole(ctx context.Context, org, id string) error {
	r, err := f.GetRole(ctx, org, id)
	if err != nil {
		return err
	}
	if r.Preset != "" {
		return store.ErrForbidden
	}
	delete(f.roles, id)
	return nil
}
func (f *fakeRoles) managersLeft(org string, except string, with store.UserAccess) bool {
	for id, p := range f.people {
		if p.OrgID != org {
			continue
		}
		if id == except {
			p = with
		}
		if p.Capabilities("").Has(authz.CapMembersManage) {
			return true
		}
	}
	return false
}
func (f *fakeRoles) AssignRole(ctx context.Context, org, uid, roleID string) error {
	p, ok := f.people[uid]
	if !ok || p.OrgID != org {
		return store.ErrNotFound
	}
	r, err := f.GetRole(ctx, org, roleID)
	if err != nil {
		return err
	}
	p.Role = &r
	if !f.managersLeft(org, uid, p) {
		return store.ErrLastManager
	}
	f.people[uid] = p
	return nil
}
func (f *fakeRoles) SetOverrides(_ context.Context, org, uid, _ string, ovr []authz.Override) error {
	p, ok := f.people[uid]
	if !ok || p.OrgID != org {
		return store.ErrNotFound
	}
	p.Overrides = ovr
	if !f.managersLeft(org, uid, p) {
		return store.ErrLastManager
	}
	f.people[uid] = p
	return nil
}
func (f *fakeRoles) ListAccess(_ context.Context, org string) ([]store.UserAccess, error) {
	var out []store.UserAccess
	for _, p := range f.people {
		if p.OrgID == org {
			out = append(out, p)
		}
	}
	return out, nil
}
func (f *fakeRoles) RecordAudit(_ context.Context, in store.AuditInput) error {
	f.audit = append(f.audit, in)
	return nil
}

func rolesServer(f *fakeRoles) *http.ServeMux {
	mux := http.NewServeMux()
	registerRoleRoutes(mux, f, testSecret)
	return mux
}

func call(t *testing.T, mux http.Handler, method, path, tok string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	return w
}

func capsFromBody(t *testing.T, w *httptest.ResponseRecorder) capabilityView {
	t.Helper()
	var v capabilityView
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	return v
}

func has(v capabilityView, c authz.Capability) bool {
	for _, x := range v.Capabilities {
		if x == c {
			return true
		}
	}
	return false
}

func TestCapabilitiesAreLive(t *testing.T) {
	f := newFakeRoles()
	mux := rolesServer(f)
	// The token says "admin", but the person is a worker in the store: the store wins.
	stale := token(t, "w1", "o1", "admin")
	v := capsFromBody(t, call(t, mux, "GET", "/v1/auth/capabilities", stale, nil))
	if v.Console || has(v, authz.CapMembersManage) || !has(v, authz.CapWorkOrders) {
		t.Fatalf("the role in the token must not decide: %+v", v)
	}
	// The admin grants sources in one graph; the next request sees it there and only there.
	admin := token(t, "admin1", "o1", "admin")
	if w := call(t, mux, "PUT", "/v1/admin/users/w1/capabilities", admin, map[string]any{"overrides": []authz.Override{{Capability: authz.CapSourcesManage, Granted: true, GraphID: "g0123456789ab"}}}); w.Code != http.StatusNoContent {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if v := capsFromBody(t, call(t, mux, "GET", "/v1/auth/capabilities?graph_id=g0123456789ab", stale, nil)); !has(v, authz.CapSourcesManage) || !v.Console {
		t.Fatalf("graph override: %+v", v)
	}
	if v := capsFromBody(t, call(t, mux, "GET", "/v1/auth/capabilities", stale, nil)); has(v, authz.CapSourcesManage) {
		t.Fatal("a graph override must not apply outside the graph")
	}
	if w := call(t, mux, "GET", "/v1/auth/capabilities?graph_id=../x", stale, nil); w.Code != http.StatusNotFound {
		t.Fatalf("bad graph id: %d", w.Code)
	}
	if w := call(t, mux, "GET", "/v1/auth/capabilities", "", nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("no token: %d", w.Code)
	}
	// A person whose account moved to another organisation gets nothing from an old token.
	if v := capsFromBody(t, call(t, mux, "GET", "/v1/auth/capabilities", token(t, "w1", "o2", "operator"), nil)); len(v.Capabilities) != 0 {
		t.Fatalf("organisation mismatch must grant nothing: %+v", v)
	}
}

func TestMembersAdminRoutesNeedMembersManage(t *testing.T) {
	f := newFakeRoles()
	mux := rolesServer(f)
	routes := []struct{ method, path string }{
		{"GET", "/v1/admin/roles"}, {"POST", "/v1/admin/roles"}, {"PUT", "/v1/admin/roles/o1-worker"},
		{"DELETE", "/v1/admin/roles/x"}, {"GET", "/v1/admin/access"}, {"GET", "/v1/admin/capabilities"},
		{"PUT", "/v1/admin/users/w1/role"}, {"PUT", "/v1/admin/users/w1/capabilities"},
	}
	for _, who := range []struct {
		uid  string
		want int
	}{{"w1", http.StatusForbidden}, {"mgr1", http.StatusForbidden}} {
		for _, r := range routes {
			if w := call(t, mux, r.method, r.path, token(t, who.uid, "o1", "admin"), map[string]any{}); w.Code != who.want {
				t.Errorf("%s %s as %s: %d", r.method, r.path, who.uid, w.Code)
			}
		}
	}
	for _, r := range routes {
		if w := call(t, mux, r.method, r.path, "", nil); w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: %d", r.method, r.path, w.Code)
		}
	}
	// Granting members_manage to the manager opens them, live.
	f.people["mgr1"] = func() store.UserAccess {
		p := f.people["mgr1"]
		p.Overrides = []authz.Override{{Capability: authz.CapMembersManage, Granted: true}}
		return p
	}()
	if w := call(t, mux, "GET", "/v1/admin/roles", token(t, "mgr1", "o1", "operator"), nil); w.Code != http.StatusOK {
		t.Fatalf("granted manager: %d", w.Code)
	}
}

func TestRolesCrossOrganisation(t *testing.T) {
	f := newFakeRoles()
	mux := rolesServer(f)
	other := token(t, "admin2", "o2", "admin")
	if w := call(t, mux, "PUT", "/v1/admin/users/w1/role", other, map[string]string{"role_id": "o2-admin"}); w.Code != http.StatusNotFound {
		t.Fatalf("assign a person of another organisation: %d", w.Code)
	}
	if w := call(t, mux, "PUT", "/v1/admin/users/w1/capabilities", other, map[string]any{"overrides": []authz.Override{}}); w.Code != http.StatusNotFound {
		t.Fatalf("overrides on a person of another organisation: %d", w.Code)
	}
	admin := token(t, "admin1", "o1", "admin")
	if w := call(t, mux, "PUT", "/v1/admin/users/w1/role", admin, map[string]string{"role_id": "o2-admin"}); w.Code != http.StatusNotFound {
		t.Fatalf("a role of another organisation: %d", w.Code)
	}
	if w := call(t, mux, "PUT", "/v1/admin/roles/o2-worker", admin, map[string]any{"name": "x", "capabilities": []string{"ask"}}); w.Code != http.StatusNotFound {
		t.Fatalf("edit another organisation's role: %d", w.Code)
	}
	var body struct {
		People []personView `json:"people"`
	}
	_ = json.Unmarshal(call(t, mux, "GET", "/v1/admin/access", other, nil).Body.Bytes(), &body)
	for _, p := range body.People {
		if p.OrgID != "o2" {
			t.Fatalf("organisation 2 sees %s", p.UserID)
		}
	}
	if f.people["w1"].Role.Preset != authz.PresetWorker {
		t.Fatal("nothing must have changed in organisation 1")
	}
}

func TestNobodyLocksThemselvesOut(t *testing.T) {
	f := newFakeRoles()
	mux := rolesServer(f)
	admin := token(t, "admin1", "o1", "admin")
	if w := call(t, mux, "PUT", "/v1/admin/users/admin1/role", admin, map[string]string{"role_id": "o1-worker"}); w.Code != http.StatusConflict {
		t.Fatalf("demote yourself: %d", w.Code)
	}
	if w := call(t, mux, "PUT", "/v1/admin/users/admin1/capabilities", admin, map[string]any{"overrides": []authz.Override{{Capability: authz.CapMembersManage}}}); w.Code != http.StatusConflict {
		t.Fatalf("remove your own members_manage: %d", w.Code)
	}
	if f.people["admin1"].Role.Preset != authz.PresetAdmin || len(f.people["admin1"].Overrides) != 0 {
		t.Fatal("the refused change must not be stored")
	}
	// Even when someone else could still manage members, an admin cannot remove their own right: they would lock
	// themselves out of the screen they are using, and only another admin should be able to do that.
	f.people["mgr1"] = func() store.UserAccess {
		p := f.people["mgr1"]
		p.Overrides = []authz.Override{{Capability: authz.CapMembersManage, Granted: true}}
		return p
	}()
	if w := call(t, mux, "PUT", "/v1/admin/users/admin1/role", admin, map[string]string{"role_id": "o1-worker"}); w.Code != http.StatusConflict {
		t.Fatalf("demote yourself while another manager exists: %d", w.Code)
	}
	if w := call(t, mux, "PUT", "/v1/admin/users/admin1/capabilities", admin, map[string]any{"overrides": []authz.Override{{Capability: authz.CapMembersManage}}}); w.Code != http.StatusConflict {
		t.Fatalf("remove your own members_manage while another manager exists: %d", w.Code)
	}
	// Taking away your own work orders is allowed: it does not lock anyone out.
	if w := call(t, mux, "PUT", "/v1/admin/users/admin1/capabilities", admin, map[string]any{"overrides": []authz.Override{{Capability: authz.CapWorkOrders}}}); w.Code != http.StatusNoContent {
		t.Fatalf("narrowing yourself otherwise: %d", w.Code)
	}
}

func TestRoleInputAndAudit(t *testing.T) {
	f := newFakeRoles()
	mux := rolesServer(f)
	admin := token(t, "admin1", "o1", "admin")
	for _, bad := range []map[string]any{
		{"name": "", "capabilities": []string{"ask"}},
		{"name": "x", "capabilities": []string{"superuser"}},
		{"name": strings.Repeat("n", 61), "capabilities": []string{"ask"}},
	} {
		if w := call(t, mux, "POST", "/v1/admin/roles", admin, bad); w.Code != http.StatusBadRequest {
			t.Errorf("%v: %d", bad, w.Code)
		}
	}
	if w := call(t, mux, "PUT", "/v1/admin/users/w1/capabilities", admin, map[string]any{"overrides": []map[string]any{{"capability": "root", "granted": true}}}); w.Code != http.StatusBadRequest {
		t.Fatalf("unknown capability override: %d", w.Code)
	}
	if w := call(t, mux, "POST", "/v1/admin/roles", admin, map[string]any{"name": "Planner", "capabilities": []string{"ask", "activity_view"}}); w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	if w := call(t, mux, "POST", "/v1/admin/roles", admin, map[string]any{"name": "planner", "capabilities": []string{"ask"}}); w.Code != http.StatusConflict {
		t.Fatalf("duplicate: %d", w.Code)
	}
	if w := call(t, mux, "DELETE", "/v1/admin/roles/o1-worker", admin, nil); w.Code != http.StatusForbidden {
		t.Fatalf("delete a built-in role: %d", w.Code)
	}
	_ = call(t, mux, "PUT", "/v1/admin/users/w1/role", admin, map[string]string{"role_id": "o1-manager"})
	_ = call(t, mux, "PUT", "/v1/admin/users/w1/capabilities", admin, map[string]any{"overrides": []authz.Override{{Capability: authz.CapRunsExport}}})
	want := map[string]bool{"role.create": false, "member.role.set": false, "member.capabilities.set": false}
	for _, e := range f.audit {
		if _, ok := want[e.Action]; ok {
			want[e.Action] = true
		}
		if e.OrgID != "o1" || e.UserID != "admin1" {
			t.Fatalf("audit event %+v", e)
		}
		for k, v := range e.Detail {
			if strings.Contains(v, "@example.com") {
				t.Fatalf("audit detail %s holds an email: %q", k, v)
			}
		}
	}
	for a, seen := range want {
		if !seen {
			t.Errorf("no %s event", a)
		}
	}
}
