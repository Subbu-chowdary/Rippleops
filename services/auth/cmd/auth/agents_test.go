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

// fakeAgents adds in-memory agents and runs to the fake graph store, enforcing the same uniqueness rule as Postgres.
type fakeAgents struct {
	*fakeGraphs
	amu    sync.Mutex
	agents map[string]store.Agent
	runs   []store.AgentRun
	n      int
}

func (f *fakeAgents) CreateAgent(_ context.Context, a store.Agent) (store.Agent, error) {
	f.amu.Lock()
	defer f.amu.Unlock()
	for _, x := range f.agents {
		if x.OrgID == a.OrgID && x.GraphID == a.GraphID && strings.EqualFold(x.Name, a.Name) {
			return store.Agent{}, store.ErrConflict
		}
	}
	f.n++
	a.ID = "a00000000000" + string(rune('0'+f.n))
	a.Status = "draft"
	a.CreatedAt, a.UpdatedAt = time.Now(), time.Now()
	f.agents[a.ID] = a
	return a, nil
}
func (f *fakeAgents) GetAgent(_ context.Context, id string) (store.Agent, error) {
	f.amu.Lock()
	defer f.amu.Unlock()
	if a, ok := f.agents[id]; ok {
		return a, nil
	}
	return store.Agent{}, store.ErrNotFound
}
func (f *fakeAgents) ListAgents(_ context.Context, org string, publishedOnly bool) ([]store.Agent, error) {
	f.amu.Lock()
	defer f.amu.Unlock()
	var out []store.Agent
	for _, a := range f.agents {
		if a.OrgID == org && (!publishedOnly || a.Status == "published") {
			out = append(out, a)
		}
	}
	return out, nil
}
func (f *fakeAgents) UpdateAgent(_ context.Context, a store.Agent) (store.Agent, error) {
	f.amu.Lock()
	defer f.amu.Unlock()
	f.agents[a.ID] = a
	return a, nil
}
func (f *fakeAgents) SetAgentStatus(_ context.Context, id, status string) (store.Agent, error) {
	f.amu.Lock()
	defer f.amu.Unlock()
	a := f.agents[id]
	a.Status = status
	f.agents[id] = a
	return a, nil
}
func (f *fakeAgents) ListAgentVersions(_ context.Context, orgID, agentID string, _ int) ([]store.AgentVersion, error) {
	f.amu.Lock()
	defer f.amu.Unlock()
	if a, ok := f.agents[agentID]; !ok || a.OrgID != orgID {
		return []store.AgentVersion{}, nil
	}
	return []store.AgentVersion{{AgentID: agentID, Version: 1, Name: f.agents[agentID].Name, Status: "draft", Note: "Created"}}, nil
}
func (f *fakeAgents) DeleteAgent(_ context.Context, id string) error {
	f.amu.Lock()
	defer f.amu.Unlock()
	if _, ok := f.agents[id]; !ok {
		return store.ErrNotFound
	}
	delete(f.agents, id)
	return nil
}
func (f *fakeAgents) RecordRun(_ context.Context, r store.AgentRun) error {
	f.amu.Lock()
	defer f.amu.Unlock()
	r.ID = int64(len(f.runs) + 1)
	f.runs = append(f.runs, r)
	return nil
}
func (f *fakeAgents) ExportRuns(_ context.Context, org string, from, to time.Time, limit int) ([]store.AgentRun, error) {
	f.amu.Lock()
	defer f.amu.Unlock()
	out := []store.AgentRun{}
	for _, r := range f.runs {
		if r.OrgID == org && !r.CreatedAt.Before(from) && r.CreatedAt.Before(to) {
			out = append(out, r)
		}
	}
	return out, nil
}
func (f *fakeAgents) ListRuns(_ context.Context, org, agentID string, limit int) ([]store.AgentRun, error) {
	f.amu.Lock()
	defer f.amu.Unlock()
	out := []store.AgentRun{}
	for _, r := range f.runs {
		if r.OrgID == org && (agentID == "" || r.AgentID == agentID) {
			out = append(out, r)
		}
	}
	return out, nil
}

type agentHarness struct {
	h  http.Handler
	st *fakeAgents
}

func newAgentHarness(t *testing.T) agentHarness {
	t.Helper()
	t.Setenv("RIPPLEOPS_SERVICE_TOKEN", "svc-tok")
	st := &fakeAgents{fakeGraphs: newFake(), agents: map[string]store.Agent{}}
	mux := http.NewServeMux()
	registerGraphRoutes(mux, st, testSecret)
	registerAgentRoutes(mux, st, testSecret, agentModels{Text: []string{"text-a", "text-b"}, Live: []string{"live-a"}})
	return agentHarness{h: mux, st: st}
}

func (e agentHarness) do(method, path, tok string, body any, hdr ...string) *httptest.ResponseRecorder {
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
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, r)
	return rec
}

func (e agentHarness) create(t *testing.T, tok string, body map[string]any) string {
	t.Helper()
	rec := e.do("POST", "/v1/agents", tok, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var a store.Agent
	_ = json.Unmarshal(rec.Body.Bytes(), &a)
	return a.ID
}

func TestAgentEndpointsNeedAToken(t *testing.T) {
	e := newAgentHarness(t)
	for _, p := range []string{"/v1/agents", "/v1/agents/options", "/v1/agents/templates", "/v1/agents/a1/policy", "/v1/agents/a1/versions", "/v1/agent-runs"} {
		if c := e.do("GET", p, "", nil).Code; c != http.StatusUnauthorized {
			t.Errorf("%s: %d", p, c)
		}
	}
}

func TestLibraryAndOptions(t *testing.T) {
	e := newAgentHarness(t)
	tok := token(t, "op-a", "org-a", "operator")
	var tpl struct{ Templates []store.AgentTemplate }
	_ = json.Unmarshal(e.do("GET", "/v1/agents/templates", tok, nil).Body.Bytes(), &tpl)
	if len(tpl.Templates) < 3 {
		t.Fatalf("the library should offer ready-made agents: %d", len(tpl.Templates))
	}
	for _, x := range tpl.Templates {
		if x.Name == "" || x.Instructions == "" || len(x.Tools) == 0 {
			t.Errorf("template %s is incomplete", x.ID)
		}
	}
	var opts struct {
		Tools      []map[string]any
		TextModels []string `json:"text_models"`
	}
	_ = json.Unmarshal(e.do("GET", "/v1/agents/options", tok, nil).Body.Bytes(), &opts)
	if len(opts.Tools) != 4 || len(opts.TextModels) != 2 {
		t.Fatalf("options %+v", opts)
	}
}

func TestOnlyOrganisationAdminsManageAgents(t *testing.T) {
	e := newAgentHarness(t)
	op := token(t, "op-a", "org-a", "operator")
	admin := token(t, "admin-a", "org-a", "admin")
	body := map[string]any{"name": "Stores", "tools": []string{"check_inventory"}}
	if c := e.do("POST", "/v1/agents", op, body).Code; c != http.StatusForbidden {
		t.Fatalf("operator creating: %d", c)
	}
	id := e.create(t, admin, body)
	for _, req := range [][2]string{{"PUT", "/v1/agents/" + id}, {"POST", "/v1/agents/" + id + "/publish"}, {"POST", "/v1/agents/" + id + "/unpublish"}, {"DELETE", "/v1/agents/" + id}, {"GET", "/v1/agents/" + id + "/versions"}} {
		if c := e.do(req[0], req[1], op, body).Code; c != http.StatusForbidden {
			t.Errorf("%s %s by an operator: %d", req[0], req[1], c)
		}
	}
}

func TestCreatingFromATemplateFillsTheGaps(t *testing.T) {
	e := newAgentHarness(t)
	admin := token(t, "admin-a", "org-a", "admin")
	rec := e.do("POST", "/v1/agents", admin, map[string]any{"template_id": "maintenance-advisor"})
	var a store.Agent
	_ = json.Unmarshal(rec.Body.Bytes(), &a)
	if rec.Code != http.StatusCreated || a.Name != "Maintenance advisor" || len(a.Tools) != 3 || a.Instructions == "" || a.Status != "draft" || a.TemplateID != "maintenance-advisor" {
		t.Fatalf("%d %+v", rec.Code, a)
	}
	// A caller's own values win over the template.
	rec = e.do("POST", "/v1/agents", admin, map[string]any{"template_id": "maintenance-advisor", "name": "Line 3 advisor", "tools": []string{"search_knowledge"}})
	_ = json.Unmarshal(rec.Body.Bytes(), &a)
	if a.Name != "Line 3 advisor" || len(a.Tools) != 1 {
		t.Fatalf("overrides lost: %+v", a)
	}
	if c := e.do("POST", "/v1/agents", admin, map[string]any{"template_id": "nope"}).Code; c != http.StatusBadRequest {
		t.Fatalf("unknown template: %d", c)
	}
}

func TestInvalidDefinitionsAreRefused(t *testing.T) {
	e := newAgentHarness(t)
	admin := token(t, "admin-a", "org-a", "admin")
	ok := func() map[string]any { return map[string]any{"name": "Valid", "tools": []string{"search_knowledge"}} }
	for name, mutate := range map[string]func(map[string]any){
		"unknown tool":  func(m map[string]any) { m["tools"] = []string{"wipe_graph"} },
		"no tools":      func(m map[string]any) { m["tools"] = []string{} },
		"unlisted text": func(m map[string]any) { m["text_model"] = "gpt-9" },
		"unlisted live": func(m map[string]any) { m["live_model"] = "x" },
		"bad graph":     func(m map[string]any) { m["graph_id"] = "../etc" },
		"short name":    func(m map[string]any) { m["name"] = "x" },
	} {
		b := ok()
		mutate(b)
		if c := e.do("POST", "/v1/agents", admin, b).Code; c != http.StatusBadRequest {
			t.Errorf("%s: %d", name, c)
		}
	}
	b := ok()
	b["text_model"], b["live_model"] = "text-b", "live-a"
	e.create(t, admin, b)
	b["name"] = "valid"
	if c := e.do("POST", "/v1/agents", admin, b).Code; c != http.StatusConflict {
		t.Fatalf("duplicate name in the same graph: %d", c)
	}
}

func TestDraftsAreHiddenUntilPublished(t *testing.T) {
	e := newAgentHarness(t)
	admin := token(t, "admin-a", "org-a", "admin")
	op := token(t, "op-a", "org-a", "operator")
	id := e.create(t, admin, map[string]any{"name": "Stores", "tools": []string{"check_inventory"}})
	list := func(tok string) int {
		var out struct{ Agents []store.Agent }
		_ = json.Unmarshal(e.do("GET", "/v1/agents", tok, nil).Body.Bytes(), &out)
		return len(out.Agents)
	}
	if list(admin) != 1 || list(op) != 0 {
		t.Fatal("an admin sees the draft; an operator does not")
	}
	for _, p := range []string{"/v1/agents/" + id, "/v1/agents/" + id + "/policy"} {
		if c := e.do("GET", p, op, nil).Code; c != http.StatusNotFound {
			t.Errorf("draft %s for an operator: %d", p, c)
		}
		if c := e.do("GET", p, admin, nil).Code; c != http.StatusOK {
			t.Errorf("an admin can test a draft: %s %d", p, c)
		}
	}
	e.do("POST", "/v1/agents/"+id+"/publish", admin, nil)
	if list(op) != 1 || e.do("GET", "/v1/agents/"+id+"/policy", op, nil).Code != http.StatusOK {
		t.Fatal("a published agent is usable by the organisation")
	}
	e.do("POST", "/v1/agents/"+id+"/unpublish", admin, nil)
	if list(op) != 0 {
		t.Fatal("unpublishing hides it again")
	}
}

func TestAnotherOrganisationCannotSeeOrChangeAnAgent(t *testing.T) {
	e := newAgentHarness(t)
	id := e.create(t, token(t, "admin-a", "org-a", "admin"), map[string]any{"name": "Stores", "tools": []string{"check_inventory"}})
	e.do("POST", "/v1/agents/"+id+"/publish", token(t, "admin-a", "org-a", "admin"), nil)
	other := token(t, "admin-b", "org-b", "admin") // an admin, but of the wrong organisation
	for _, req := range [][2]string{{"GET", "/v1/agents/" + id}, {"GET", "/v1/agents/" + id + "/policy"}, {"GET", "/v1/agents/" + id + "/versions"}, {"PUT", "/v1/agents/" + id}, {"DELETE", "/v1/agents/" + id}, {"POST", "/v1/agents/" + id + "/publish"}, {"GET", "/v1/agent-runs?agent=" + id}} {
		if c := e.do(req[0], req[1], other, map[string]any{"name": "Hijack", "tools": []string{"search_knowledge"}}).Code; c != http.StatusNotFound {
			t.Errorf("%s %s from another organisation: %d (must be 404)", req[0], req[1], c)
		}
	}
	var list struct{ Agents []store.Agent }
	_ = json.Unmarshal(e.do("GET", "/v1/agents", other, nil).Body.Bytes(), &list)
	if len(list.Agents) != 0 {
		t.Fatal("the other organisation's list must be empty")
	}
}

func TestAnAgentInAPrivateGraphFollowsThatGraphsAccess(t *testing.T) {
	e := newAgentHarness(t)
	admin := token(t, "admin-a", "org-a", "admin")
	g := e.createGraph(t, admin, "Engineering")
	id := e.create(t, admin, map[string]any{"name": "Eng advisor", "tools": []string{"search_knowledge"}, "graph_id": g})
	e.do("POST", "/v1/agents/"+id+"/publish", admin, nil)
	viewer := token(t, "view-a", "org-a", "viewer")
	if c := e.do("GET", "/v1/agents/"+id+"/policy", viewer, nil).Code; c != http.StatusNotFound {
		t.Fatalf("a non-member of the graph must not use its agent: %d", c)
	}
	e.do("PUT", "/v1/graphs/"+g+"/members/view-a", admin, map[string]string{"role": "viewer"})
	rec := e.do("GET", "/v1/agents/"+id+"/policy", viewer, nil)
	var p map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	if rec.Code != 200 || p["store_key"] != "org-a--"+g || p["graph_id"] != g {
		t.Fatalf("member policy: %d %v", rec.Code, p)
	}
	// An agent cannot be created in a graph the admin cannot open (another organisation's graph).
	other := token(t, "admin-b", "org-b", "admin")
	if c := e.do("POST", "/v1/agents", other, map[string]any{"name": "Sneaky", "tools": []string{"search_knowledge"}, "graph_id": g}).Code; c != http.StatusNotFound {
		t.Fatalf("creating in another organisation's graph: %d", c)
	}
}

func (e agentHarness) createGraph(t *testing.T, tok, name string) string {
	t.Helper()
	rec := e.do("POST", "/v1/graphs", tok, map[string]string{"name": name})
	var g struct{ ID string }
	_ = json.Unmarshal(rec.Body.Bytes(), &g)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create graph: %d", rec.Code)
	}
	return g.ID
}

func TestPolicyCarriesWhatTheVoiceServiceEnforces(t *testing.T) {
	e := newAgentHarness(t)
	admin := token(t, "admin-a", "org-a", "admin")
	id := e.create(t, admin, map[string]any{"name": "Stores", "instructions": "Be brief.", "tools": []string{"check_inventory", "search_knowledge"}, "text_model": "text-b"})
	var p struct {
		AgentID      string   `json:"agent_id"`
		Instructions string   `json:"instructions"`
		Tools        []string `json:"tools"`
		TextModel    string   `json:"text_model"`
		StoreKey     string   `json:"store_key"`
	}
	_ = json.Unmarshal(e.do("GET", "/v1/agents/"+id+"/policy", admin, nil).Body.Bytes(), &p)
	if p.AgentID != id || p.Instructions != "Be brief." || len(p.Tools) != 2 || p.TextModel != "text-b" || p.StoreKey != "org-a" {
		t.Fatalf("%+v", p)
	}
}

func TestRunsAreRecordedByTheServiceAndReadByAdminsOnly(t *testing.T) {
	e := newAgentHarness(t)
	admin := token(t, "admin-a", "org-a", "admin")
	id := e.create(t, admin, map[string]any{"name": "Stores", "tools": []string{"check_inventory"}})
	run := map[string]any{"org_id": "org-a", "agent_id": id, "user_id": "op-a", "channel": "voice", "question": "seal stock?", "answer": "3 in B-14", "intent": "check_inventory", "tools_used": []string{"check_inventory"}, "latency_ms": 120, "outcome": "answered"}
	if c := e.do("POST", "/v1/internal/agent-runs", "", run).Code; c != http.StatusUnauthorized {
		t.Fatalf("no service token: %d", c)
	}
	if c := e.do("POST", "/v1/internal/agent-runs", admin, run).Code; c != http.StatusUnauthorized {
		t.Fatalf("a user token is not the service token: %d", c)
	}
	if c := e.do("POST", "/v1/internal/agent-runs", "", run, authz.HeaderServiceToken, "svc-tok").Code; c != http.StatusAccepted {
		t.Fatalf("service token: %d", c)
	}
	var out struct{ Runs []store.AgentRun }
	_ = json.Unmarshal(e.do("GET", "/v1/agent-runs?agent="+id, admin, nil).Body.Bytes(), &out)
	if len(out.Runs) != 1 || out.Runs[0].Question != "seal stock?" || out.Runs[0].Channel != "voice" {
		t.Fatalf("%+v", out.Runs)
	}
	if c := e.do("GET", "/v1/agent-runs", token(t, "op-a", "org-a", "operator"), nil).Code; c != http.StatusForbidden {
		t.Fatalf("an operator must not read colleagues' questions: %d", c)
	}
	// A run cannot be filed against another organisation's agent.
	run["org_id"] = "org-b"
	if c := e.do("POST", "/v1/internal/agent-runs", "", run, authz.HeaderServiceToken, "svc-tok").Code; c != http.StatusNotFound {
		t.Fatalf("cross-organisation run: %d", c)
	}
	// Runs of the default assistant carry no agent.
	delete(run, "agent_id")
	run["org_id"] = "org-a"
	if c := e.do("POST", "/v1/internal/agent-runs", "", run, authz.HeaderServiceToken, "svc-tok").Code; c != http.StatusAccepted {
		t.Fatalf("default assistant run: %d", c)
	}
}

func TestDeletedAgentIsGone(t *testing.T) {
	e := newAgentHarness(t)
	admin := token(t, "admin-a", "org-a", "admin")
	id := e.create(t, admin, map[string]any{"name": "Temp", "tools": []string{"search_knowledge"}})
	if c := e.do("DELETE", "/v1/agents/"+id, admin, nil).Code; c != http.StatusNoContent {
		t.Fatal(c)
	}
	if c := e.do("GET", "/v1/agents/"+id+"/policy", admin, nil).Code; c != http.StatusNotFound {
		t.Fatalf("deleted agent policy: %d", c)
	}
}

func TestRunHistoryNeverStoresSensitiveValues(t *testing.T) {
	e := newAgentHarness(t)
	admin := token(t, "admin-a", "org-a", "admin")
	run := map[string]any{"org_id": "org-a", "channel": "text", "question": "email ravi@plant.example about card 4111 1111 1111 1111", "answer": "Called 9876543210", "outcome": "answered", "trace": []map[string]any{{"name": "x", "ms": 1, "detail": "ravi@plant.example"}}}
	if c := e.do("POST", "/v1/internal/agent-runs", "", run, authz.HeaderServiceToken, "svc-tok").Code; c != http.StatusAccepted {
		t.Fatalf("record: %d", c)
	}
	body := e.do("GET", "/v1/agent-runs", admin, nil).Body.String()
	for _, leak := range []string{"ravi@plant.example", "4111 1111 1111 1111", "9876543210"} {
		if strings.Contains(body, leak) {
			t.Fatalf("history holds %q: %s", leak, body)
		}
	}
	if !strings.Contains(body, "[redacted:email]") || !strings.Contains(body, "[redacted:card]") {
		t.Fatalf("expected markers: %s", body)
	}
}

func TestAuditExportIsAdminOnlyScopedAndSpreadsheetSafe(t *testing.T) {
	e := newAgentHarness(t)
	admin := token(t, "admin-a", "org-a", "admin")
	now := time.Now().UTC()
	for _, r := range []map[string]any{
		{"org_id": "org-a", "channel": "text", "question": "=HYPERLINK(\"http://evil\")", "answer": "ok", "outcome": "answered"},
		{"org_id": "org-b", "channel": "text", "question": "other org", "answer": "x", "outcome": "answered"},
	} {
		e.do("POST", "/v1/internal/agent-runs", "", r, authz.HeaderServiceToken, "svc-tok")
	}
	for i := range e.st.runs {
		e.st.runs[i].CreatedAt = now
	}
	if c := e.do("GET", "/v1/agent-runs/export", token(t, "op-a", "org-a", "operator"), nil).Code; c != http.StatusForbidden {
		t.Fatalf("operators must not export: %d", c)
	}
	if c := e.do("GET", "/v1/agent-runs/export?from=yesterday", admin, nil).Code; c != http.StatusBadRequest {
		t.Fatalf("bad date: %d", c)
	}
	w := e.do("GET", "/v1/agent-runs/export", admin, nil)
	if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("%d %s", w.Code, w.Header().Get("Content-Type"))
	}
	body := w.Body.String()
	if strings.Contains(body, "other org") {
		t.Fatal("export leaked another organisation's run")
	}
	if !strings.Contains(body, "'=HYPERLINK") || strings.Contains(body, ",=HYPERLINK") || strings.Contains(body, ",\"=HYPERLINK") {
		t.Fatalf("formula not neutralised: %s", body)
	}
}
