package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rippleops/rippleops/services/auth/internal/store"
)

// auditEnv is the in-memory graph, agent and API key stores plus an audit trail that applies the real store's rules
// (the same validation and cleaning), so these tests cover what would actually be stored.
type auditEnv struct {
	*fakeClients
	amu    sync.Mutex
	events []store.AuditEvent
	fail   bool
	next   int64
}

func (a *auditEnv) RecordAudit(_ context.Context, in store.AuditInput) error {
	a.amu.Lock()
	defer a.amu.Unlock()
	if a.fail {
		return errors.New("audit database is down")
	}
	if err := store.ValidateAuditInput(in); err != nil {
		return err
	}
	detail, _ := json.Marshal(store.CleanAuditDetail(in.Detail))
	a.next++
	a.events = append(a.events, store.AuditEvent{ID: a.next, OrgID: in.OrgID, UserID: in.UserID, Action: in.Action, Detail: detail, CreatedAt: time.Now()})
	return nil
}

func (a *auditEnv) ListAudit(_ context.Context, org string, limit int, before int64, action string) ([]store.AuditEvent, error) {
	a.amu.Lock()
	defer a.amu.Unlock()
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	out := []store.AuditEvent{}
	for i := len(a.events) - 1; i >= 0 && len(out) < limit; i-- {
		e := a.events[i]
		if e.OrgID == org && (before == 0 || e.ID < before) && (action == "" || e.Action == action) {
			out = append(out, e)
		}
	}
	return out, nil
}

func (a *auditEnv) ExportAudit(_ context.Context, org string, from, to time.Time, limit int) ([]store.AuditEvent, error) {
	a.amu.Lock()
	defer a.amu.Unlock()
	out := []store.AuditEvent{}
	for _, e := range a.events {
		if e.OrgID == org && !e.CreatedAt.Before(from) && e.CreatedAt.Before(to) {
			out = append(out, e)
		}
	}
	return out, nil
}

func (a *auditEnv) actions(org string) []string {
	a.amu.Lock()
	defer a.amu.Unlock()
	var out []string
	for _, e := range a.events {
		if e.OrgID == org {
			out = append(out, e.Action)
		}
	}
	return out
}

type auditHarness struct {
	h  http.Handler
	st *auditEnv
}

func newAuditHarness(t *testing.T) auditHarness {
	t.Helper()
	t.Setenv("RIPPLEOPS_SERVICE_TOKEN", "svc-tok")
	base := &fakeClients{fakeAgents: &fakeAgents{fakeGraphs: newFake(), agents: map[string]store.Agent{}}, clients: map[string]store.APIClient{}}
	st := &auditEnv{fakeClients: base}
	mux := http.NewServeMux()
	registerGraphRoutes(mux, st, testSecret)
	registerAgentRoutes(mux, st, testSecret, agentModels{Text: []string{"text-a"}, Live: []string{"live-a"}})
	registerAPIClientRoutes(mux, st, testSecret)
	registerAuditRoutes(mux, st, testSecret)
	return auditHarness{h: mux, st: st}
}

func (e auditHarness) do(method, path, tok string, body any) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	r := httptest.NewRequest(method, path, &buf)
	if tok != "" {
		r.Header.Set("Authorization", "Bearer "+tok)
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	return w
}

func (e auditHarness) mustDo(t *testing.T, want int, method, path, tok string, body any) []byte {
	t.Helper()
	w := e.do(method, path, tok, body)
	if w.Code != want {
		t.Fatalf("%s %s: %d (want %d) %s", method, path, w.Code, want, w.Body.String())
	}
	return w.Body.Bytes()
}

func TestEveryAdminActionIsRecordedWithTheRightOrganisationAndActor(t *testing.T) {
	e := newAuditHarness(t)
	admin := token(t, "admin-a", "org-a", "admin")

	var g struct{ ID string }
	_ = json.Unmarshal(e.mustDo(t, 201, "POST", "/v1/graphs", admin, map[string]string{"name": "Engineering"}), &g)
	e.mustDo(t, 204, "PUT", "/v1/graphs/"+g.ID+"/members/op-a", admin, map[string]string{"role": "viewer"})
	e.mustDo(t, 204, "DELETE", "/v1/graphs/"+g.ID+"/members/op-a", admin, nil)

	var a struct{ ID string }
	_ = json.Unmarshal(e.mustDo(t, 201, "POST", "/v1/agents", admin, map[string]any{"name": "Stores", "tools": []string{"check_inventory"}}), &a)
	e.mustDo(t, 200, "PUT", "/v1/agents/"+a.ID, admin, map[string]any{"name": "Stores 2", "tools": []string{"check_inventory", "search_knowledge"}})
	e.mustDo(t, 200, "POST", "/v1/agents/"+a.ID+"/publish", admin, nil)
	e.mustDo(t, 200, "POST", "/v1/agents/"+a.ID+"/unpublish", admin, nil)
	e.mustDo(t, 204, "DELETE", "/v1/agents/"+a.ID, admin, nil)

	var k struct{ Client store.APIClient }
	_ = json.Unmarshal(e.mustDo(t, 201, "POST", "/v1/api-clients", admin, map[string]any{"name": "Dashboard", "scopes": []string{"search"}}), &k)
	e.mustDo(t, 204, "DELETE", "/v1/api-clients/"+k.Client.ID, admin, nil)

	e.mustDo(t, 204, "DELETE", "/v1/graphs/"+g.ID, admin, nil)

	want := []string{"graph.create", "graph.member.set", "graph.member.remove", "agent.create", "agent.update", "agent.publish", "agent.unpublish", "agent.delete", "apikey.create", "apikey.revoke", "graph.delete"}
	got := e.st.actions("org-a")
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("actions:\n got  %v\n want %v", got, want)
	}
	targets := map[string]string{"graph.create": g.ID, "graph.member.set": "op-a", "agent.create": a.ID, "agent.delete": a.ID, "apikey.create": k.Client.ID, "apikey.revoke": k.Client.ID, "graph.delete": g.ID}
	for _, ev := range e.st.events {
		if ev.OrgID != "org-a" || ev.UserID != "admin-a" {
			t.Errorf("%s: org %q actor %q", ev.Action, ev.OrgID, ev.UserID)
		}
		var d map[string]string
		_ = json.Unmarshal(ev.Detail, &d)
		if want, ok := targets[ev.Action]; ok && d["target"] != want {
			t.Errorf("%s: target %q, want %q", ev.Action, d["target"], want)
		}
	}
	if len(e.st.actions("org-b")) != 0 {
		t.Fatal("another organisation must have no events")
	}
}

func TestOnlyAnActionThatSucceededIsRecorded(t *testing.T) {
	e := newAuditHarness(t)
	admin := token(t, "admin-a", "org-a", "admin")
	op := token(t, "op-a", "org-a", "operator")
	e.do("POST", "/v1/agents", op, map[string]any{"name": "Nope", "tools": []string{"search_knowledge"}})  // 403
	e.do("POST", "/v1/agents", admin, map[string]any{"name": "Bad", "tools": []string{"launch_missiles"}}) // 400
	e.do("DELETE", "/v1/agents/does-not-exist", admin, nil)                                                // 404
	e.do("POST", "/v1/api-clients", admin, map[string]any{"name": "x", "scopes": []string{"admin"}})       // 400
	e.do("DELETE", "/v1/api-clients/missing", admin, nil)                                                  // 404
	e.do("DELETE", "/v1/graphs/"+strings.Repeat("0", 3), admin, nil)                                       // 404
	if got := e.st.actions("org-a"); len(got) != 0 {
		t.Fatalf("refused or failed actions must leave no event: %v", got)
	}
}

func TestNothingSensitiveIsStored(t *testing.T) {
	e := newAuditHarness(t)
	admin := token(t, "admin-a", "org-a", "admin")
	e.mustDo(t, 201, "POST", "/v1/agents", admin, map[string]any{"name": "Stores", "tools": []string{"check_inventory"}, "instructions": "SECRET-INSTRUCTION-TEXT do not log"})
	e.mustDo(t, 201, "POST", "/v1/graphs", admin, map[string]string{"name": "Plant for ravi@plant.example"})
	body := e.mustDo(t, 201, "POST", "/v1/api-clients", admin, map[string]any{"name": "Dashboard", "scopes": []string{"search"}})
	var k struct {
		Key    string
		Client store.APIClient
	}
	_ = json.Unmarshal(body, &k)
	if !strings.HasPrefix(k.Key, "rop_") {
		t.Fatalf("test needs the real key: %q", k.Key)
	}
	all, _ := json.Marshal(e.st.events)
	for _, leak := range []string{"SECRET-INSTRUCTION-TEXT", "ravi@plant.example", k.Key, store.HashKey(k.Key)} {
		if strings.Contains(string(all), leak) {
			t.Fatalf("the audit trail holds %q: %s", leak, all)
		}
	}
	if !strings.Contains(string(all), "[redacted:email]") {
		t.Fatalf("personal data in a name should be redacted, not dropped silently: %s", all)
	}
}

func TestAFailingAuditWriteNeverFailsTheAction(t *testing.T) {
	e := newAuditHarness(t)
	e.st.fail = true
	admin := token(t, "admin-a", "org-a", "admin")
	var a struct{ ID string }
	_ = json.Unmarshal(e.mustDo(t, 201, "POST", "/v1/agents", admin, map[string]any{"name": "Stores", "tools": []string{"check_inventory"}}), &a)
	e.mustDo(t, 201, "POST", "/v1/graphs", admin, map[string]string{"name": "Eng"})
	e.mustDo(t, 200, "POST", "/v1/agents/"+a.ID+"/publish", admin, nil)
	e.mustDo(t, 204, "DELETE", "/v1/agents/"+a.ID, admin, nil)
	if len(e.st.events) != 0 {
		t.Fatal("nothing could have been written")
	}
}

func TestAuditTrailIsAdminOnlyAndOrganisationScoped(t *testing.T) {
	e := newAuditHarness(t)
	adminA := token(t, "admin-a", "org-a", "admin")
	adminB := token(t, "admin-b", "org-b", "admin")
	op := token(t, "op-a", "org-a", "operator")
	e.mustDo(t, 201, "POST", "/v1/graphs", adminA, map[string]string{"name": "Org A secret plans"})
	e.mustDo(t, 201, "POST", "/v1/graphs", adminB, map[string]string{"name": "Org B graph"})

	for _, path := range []string{"/v1/audit-events", "/v1/audit-events/export"} {
		if c := e.do("GET", path, "", nil).Code; c != http.StatusUnauthorized {
			t.Errorf("%s without a token: %d", path, c)
		}
		if c := e.do("GET", path, op, nil).Code; c != http.StatusForbidden {
			t.Errorf("%s as an operator: %d", path, c)
		}
	}
	listB := string(e.mustDo(t, 200, "GET", "/v1/audit-events", adminB, nil))
	if strings.Contains(listB, "Org A") || !strings.Contains(listB, "Org B graph") {
		t.Fatalf("organisation B must see only its own events: %s", listB)
	}
	exportB := string(e.mustDo(t, 200, "GET", "/v1/audit-events/export", adminB, nil))
	if strings.Contains(exportB, "Org A") {
		t.Fatalf("export leaked another organisation: %s", exportB)
	}
	// the organisation is never taken from the request
	listB2 := string(e.mustDo(t, 200, "GET", "/v1/audit-events?org_id=org-a&org=org-a", adminB, nil))
	if strings.Contains(listB2, "Org A") {
		t.Fatalf("a query parameter must not choose the organisation: %s", listB2)
	}
}

func TestAuditListPagesAndFilters(t *testing.T) {
	e := newAuditHarness(t)
	admin := token(t, "admin-a", "org-a", "admin")
	for i := 0; i < 5; i++ {
		e.mustDo(t, 201, "POST", "/v1/graphs", admin, map[string]string{"name": "G" + string(rune('A'+i))})
	}
	k := struct{ Client store.APIClient }{}
	_ = json.Unmarshal(e.mustDo(t, 201, "POST", "/v1/api-clients", admin, map[string]any{"name": "K", "scopes": []string{"search"}}), &k)

	page := func(q string) (events []store.AuditEvent, next int64) {
		var out struct {
			Events     []store.AuditEvent `json:"events"`
			NextBefore int64              `json:"next_before"`
		}
		_ = json.Unmarshal(e.mustDo(t, 200, "GET", "/v1/audit-events"+q, admin, nil), &out)
		return out.Events, out.NextBefore
	}
	first, next := page("?limit=2")
	if len(first) != 2 || first[0].Action != "apikey.create" || first[1].Action != "graph.create" || first[0].ID <= first[1].ID {
		t.Fatalf("newest first: %+v", first)
	}
	second, _ := page("?limit=2&before=" + itoa(next))
	if len(second) != 2 || second[0].ID >= first[1].ID {
		t.Fatalf("the next page continues after the last id: %+v", second)
	}
	only, _ := page("?action=apikey.create")
	if len(only) != 1 || only[0].Action != "apikey.create" {
		t.Fatalf("filter by action: %+v", only)
	}
	var ids []int64
	all, _ := page("?limit=500")
	for _, ev := range all {
		ids = append(ids, ev.ID)
	}
	if !sort.SliceIsSorted(ids, func(i, j int) bool { return ids[i] > ids[j] }) || len(all) != 6 {
		t.Fatalf("%d events, ids %v", len(all), ids)
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

func TestAuditExportIsCSVAndSpreadsheetSafe(t *testing.T) {
	e := newAuditHarness(t)
	admin := token(t, "admin-a", "org-a", "admin")
	e.st.events = append(e.st.events, store.AuditEvent{ID: 99, OrgID: "org-a", UserID: "=cmd|' /C calc'!A0", Action: "agent.create", Detail: json.RawMessage(`{"name":"x"}`), CreatedAt: time.Now()})
	w := e.do("GET", "/v1/audit-events/export", admin, nil)
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/csv") || !strings.Contains(w.Header().Get("Content-Disposition"), "audit-events.csv") {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	body := w.Body.String()
	if !strings.HasPrefix(body, "time,user,action,detail\n") || !strings.Contains(body, "'=cmd|") || strings.Contains(body, ",=cmd|") {
		t.Fatalf("formula not neutralised: %s", body)
	}
	if c := e.do("GET", "/v1/audit-events/export?from=yesterday", admin, nil).Code; c != http.StatusBadRequest {
		t.Fatalf("bad date: %d", c)
	}
	if c := e.do("GET", "/v1/audit-events/export?to=2020-13-45", admin, nil).Code; c != http.StatusBadRequest {
		t.Fatalf("bad date: %d", c)
	}
}

// --- sign-in lockout ---------------------------------------------------------------------------------------------------

type lockoutFake struct {
	users  map[string]*store.User
	events []store.AuditInput
}

func (f *lockoutFake) GetUserByEmail(_ context.Context, email string) (*store.User, error) {
	if u, ok := f.users[email]; ok {
		return u, nil
	}
	return nil, store.ErrNotFound
}
func (f *lockoutFake) RecordAudit(_ context.Context, in store.AuditInput) error {
	f.events = append(f.events, in)
	return nil
}

func TestALockoutIsRecordedInTheAccountsOrganisationWithoutTheAddress(t *testing.T) {
	f := &lockoutFake{users: map[string]*store.User{"ravi@plant.example": {ID: "u-1", OrgID: "org-a", Email: "ravi@plant.example"}}}
	auditLockout(context.Background(), f, "  Ravi@Plant.Example ")
	if len(f.events) != 1 {
		t.Fatalf("%+v", f.events)
	}
	ev := f.events[0]
	if ev.Action != "auth.lockout" || ev.OrgID != "org-a" || ev.UserID != "u-1" {
		t.Fatalf("%+v", ev)
	}
	for _, v := range ev.Detail {
		if strings.Contains(strings.ToLower(v), "ravi") || strings.Contains(v, "@") {
			t.Fatalf("the address must not be recorded: %v", ev.Detail)
		}
	}
	auditLockout(context.Background(), f, "nobody@nowhere.example")
	if len(f.events) != 1 {
		t.Fatal("an unknown account has no organisation, so there is nothing to record")
	}
}
