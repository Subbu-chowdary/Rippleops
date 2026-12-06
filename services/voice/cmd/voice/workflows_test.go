package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/packages/go/workflow"
	"github.com/rippleops/rippleops/services/voice/internal/agent"
	"github.com/rippleops/rippleops/services/voice/internal/agentclient"
)

const restockPlan = `{"inputs":[{"name":"part","label":"Part code","required":true}],"steps":[
 {"id":"stock","type":"stock","params":{"part_code":"{{input.part}}"}},
 {"id":"enough","type":"stop_unless","unless":{"ref":"steps.stock.qty","op":"lt","value":"2"},"message":"Enough in stock"},
 {"id":"order","type":"propose","params":{"machine_code":"LINE3-COMP","assignee":"Ravi","due":"today","description":"Reorder {{input.part}}"}},
 {"id":"done","type":"result","message":"Proposed {{steps.order.proposal_id}}"}]}`

// rig stands in for the three services a run talks to, and counts what each was asked.
type rig struct {
	mu             sync.Mutex
	qty            int
	planStatus     int
	planStoreKey   string
	planDefinition string
	bearer         string // what the auth service saw as the caller's token
	recorded       []agentclient.WorkflowRun
	graphOrg       string // tenant headers the graph saw
	graphStore     string
	proposals      int
	confirms       int // calls to the endpoint that creates a work order
	proposeUser    string
	h              http.Handler
}

func newRig(t *testing.T, qty int) *rig {
	t.Helper()
	g := &rig{qty: qty, planStatus: 200, planStoreKey: "org-a", planDefinition: restockPlan}
	t.Setenv("RIPPLEOPS_SERVICE_TOKEN", "svc")
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/plan"):
			g.bearer = r.Header.Get("Authorization")
			if g.planStatus != 200 {
				http.Error(w, "no", g.planStatus)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "w1", "name": "Reorder seals", "graph_id": "default", "store_key": g.planStoreKey, "definition": json.RawMessage(g.planDefinition)})
		case r.URL.Path == "/v1/internal/workflow-runs":
			var run agentclient.WorkflowRun
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &run)
			if r.Header.Get(authz.HeaderServiceToken) == "svc" {
				g.recorded = append(g.recorded, run)
			}
			w.WriteHeader(http.StatusAccepted)
		default:
			http.NotFound(w, r)
		}
	}))
	graph := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.graphOrg, g.graphStore = r.Header.Get(authz.HeaderOrgID), r.Header.Get(authz.HeaderStoreKey)
		if strings.HasPrefix(r.URL.Path, "/v1/inventory/") {
			_ = json.NewEncoder(w).Encode(map[string]any{"part_code": strings.TrimPrefix(r.URL.Path, "/v1/inventory/"), "qty": g.qty, "bin": "B-14"})
			return
		}
		http.NotFound(w, r)
	}))
	actions := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		switch r.URL.Path {
		case "/v1/actions/propose":
			g.proposals++
			g.proposeUser = r.Header.Get(authz.HeaderUserID)
			_ = json.NewEncoder(w).Encode(map[string]any{"proposal": map[string]any{"id": "p-1", "status": "PROPOSED"}, "read_back": "Reorder SEAL-DV-22 for LINE3-COMP, Ravi, today. Confirm?"})
		case "/v1/work-orders", "/v1/actions/confirm":
			g.confirms++
			w.WriteHeader(http.StatusCreated)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(func() { auth.Close(); graph.Close(); actions.Close() })
	runner := &agent.Runner{GraphURL: graph.URL, ActionsURL: actions.URL, ServiceToken: "svc", Mode: "text_turn", HTTP: &http.Client{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/workflows/{id}/run", runWorkflow(workflowDeps{
		Runner: runner, Plans: agentclient.NewWorkflowClient(auth.URL, "svc"), Default: "demo",
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
	}))
	g.h = mux
	return g
}

type runOut struct {
	Result workflow.Result `json:"result"`
}

func (g *rig) run(t *testing.T, id string, inputs map[string]string, hdr map[string]string) (int, runOut) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"inputs": inputs})
	req := httptest.NewRequest("POST", "/v1/workflows/"+id+"/run", bytes.NewReader(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rr := httptest.NewRecorder()
	g.h.ServeHTTP(rr, req)
	var out runOut
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	return rr.Code, out
}

var asAda = map[string]string{"Authorization": "Bearer ada-token", authz.HeaderOrgID: "org-a", authz.HeaderStoreKey: "org-a", authz.HeaderUserID: "u-ada"}

func TestARunProposesAndNeverConfirms(t *testing.T) {
	g := newRig(t, 1)
	code, out := g.run(t, "w1", map[string]string{"part": "SEAL-DV-22"}, asAda)
	if code != 200 || out.Result.Status != "completed" || len(out.Result.Proposals) != 1 || out.Result.Proposals[0] != "p-1" {
		t.Fatalf("run: %d %+v", code, out.Result)
	}
	if g.proposals != 1 {
		t.Fatalf("exactly one proposal, got %d", g.proposals)
	}
	if g.confirms != 0 {
		t.Fatalf("a workflow must never create a work order: the confirm endpoint was called %d times", g.confirms)
	}
	if g.bearer != "Bearer ada-token" {
		t.Fatalf("the plan is read with the caller's own token, got %q", g.bearer)
	}
	if g.proposeUser != "u-ada" || g.graphOrg != "org-a" || g.graphStore != "org-a" {
		t.Fatalf("the proposal and lookups carry the gateway's tenant and person: user=%q org=%q store=%q", g.proposeUser, g.graphOrg, g.graphStore)
	}
	if len(g.recorded) != 1 || g.recorded[0].Status != "completed" || g.recorded[0].UserID != "u-ada" || g.recorded[0].OrgID != "org-a" || len(g.recorded[0].Proposals) != 1 {
		t.Fatalf("the run is recorded: %+v", g.recorded)
	}
	if !strings.Contains(string(g.recorded[0].Trace), `"stock"`) {
		t.Fatalf("the record holds the trace: %s", g.recorded[0].Trace)
	}
}

func TestEnoughStockProposesNothing(t *testing.T) {
	g := newRig(t, 9)
	code, out := g.run(t, "w1", map[string]string{"part": "SEAL-DV-22"}, asAda)
	if code != 200 || out.Result.Status != "stopped" || g.proposals != 0 || g.confirms != 0 {
		t.Fatalf("run: %d %+v proposals=%d confirms=%d", code, out.Result, g.proposals, g.confirms)
	}
	if len(g.recorded) != 1 || g.recorded[0].Status != "stopped" {
		t.Fatalf("a stopped run is recorded too: %+v", g.recorded)
	}
}

func TestACallerWhoCannotRaiseWorkOrdersMakesNoProposal(t *testing.T) {
	g := newRig(t, 0)
	hdr := map[string]string{}
	for k, v := range asAda {
		hdr[k] = v
	}
	hdr[authz.HeaderReadOnly] = "1"
	code, out := g.run(t, "w1", map[string]string{"part": "SEAL-DV-22"}, hdr)
	if code != 200 || out.Result.Status != "failed" || !strings.Contains(out.Result.Message, "permission") {
		t.Fatalf("run: %d %+v", code, out.Result)
	}
	if g.proposals != 0 || g.confirms != 0 {
		t.Fatalf("no call to actions without the permission: proposals=%d confirms=%d", g.proposals, g.confirms)
	}
}

func TestAWorkflowThatIsNotTheCallersIsNotFoundAndMakesNoCall(t *testing.T) {
	for _, status := range []int{404, 403, 401} {
		g := newRig(t, 0)
		g.planStatus = status
		code, _ := g.run(t, "w1", map[string]string{"part": "P"}, asAda)
		if code != 404 || g.proposals != 0 || len(g.recorded) != 0 {
			t.Errorf("plan %d: code %d proposals %d recorded %d", status, code, g.proposals, len(g.recorded))
		}
	}
	g := newRig(t, 0)
	if code, _ := g.run(t, "w1", map[string]string{"part": "P"}, map[string]string{authz.HeaderOrgID: "org-a"}); code != 404 {
		t.Fatalf("no sign-in token: %d", code)
	}
}

func TestAWorkflowForAnotherGraphIsRefused(t *testing.T) {
	g := newRig(t, 0)
	g.planStoreKey = "org-a--g0123456789ab"
	code, _ := g.run(t, "w1", map[string]string{"part": "P"}, asAda) // the request is scoped to org-a's default graph
	if code != http.StatusConflict || g.proposals != 0 || g.graphStore != "" {
		t.Fatalf("code %d, proposals %d, graph store touched %q", code, g.proposals, g.graphStore)
	}
}

func TestATamperedPlanThatConfirmsMakesNoCall(t *testing.T) {
	// Even if a stored definition were edited to confirm, nothing runs: it is not valid, and nothing is called.
	for name, def := range map[string]string{
		"a confirm step": `{"steps":[{"id":"go","type":"confirm_and_execute","params":{"proposal_id":"p-1"}}]}`,
		"a write step":   `{"steps":[{"id":"go","type":"capture_fix"}]}`,
		"mixed in":       `{"steps":[{"id":"a","type":"stock","params":{"part_code":"x"}},{"id":"go","type":"confirm"}]}`,
	} {
		g := newRig(t, 0)
		g.planDefinition = def
		code, _ := g.run(t, "w1", nil, asAda)
		if code != http.StatusUnprocessableEntity || g.proposals != 0 || g.confirms != 0 || g.graphOrg != "" {
			t.Errorf("%s: code %d, proposals %d, confirms %d, graph called %q", name, code, g.proposals, g.confirms, g.graphOrg)
		}
	}
}

func TestMissingInputsFailTheRunBeforeAnyCall(t *testing.T) {
	g := newRig(t, 0)
	code, out := g.run(t, "w1", map[string]string{}, asAda)
	if code != 200 || out.Result.Status != "failed" || g.graphOrg != "" || g.proposals != 0 {
		t.Fatalf("run: %d %+v", code, out.Result)
	}
}

func TestTheWorkflowToolBoxCannotReachConfirm(t *testing.T) {
	var called []string
	tools := workflowTools{run: fakeRunner(func(name string) { called = append(called, name) })}
	for _, name := range []string{"confirm_and_execute", "confirm_action", "capture_fix", "anything_else"} {
		if _, err := tools.Call(nil, name, nil); err == nil { //nolint:staticcheck // a nil context is fine for a refusal
			t.Errorf("%s must be refused", name)
		}
	}
	if len(called) != 0 {
		t.Fatalf("refused tools must never reach the runner: %v", called)
	}
	for _, name := range []string{workflow.ToolSearch, workflow.ToolStock, workflow.ToolPropose} {
		if _, err := tools.Call(nil, name, nil); err != nil { //nolint:staticcheck
			t.Errorf("%s should be allowed: %v", name, err)
		}
	}
	if len(called) != 3 {
		t.Fatalf("allowed tools reach the runner: %v", called)
	}
}

type fakeRunner func(name string)

func (f fakeRunner) CallTool(name string, _ map[string]any, _ agent.ToolContext) (map[string]any, error) {
	f(name)
	return map[string]any{}, nil
}
