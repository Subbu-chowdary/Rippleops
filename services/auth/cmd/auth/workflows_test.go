package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rippleops/rippleops/services/auth/internal/store"
)

type fakeWorkflows struct {
	*fakeGraphs
	mu   sync.Mutex
	wfs  map[string]store.Workflow
	runs []store.WorkflowRun
	n    int
}

func (f *fakeWorkflows) CreateWorkflow(_ context.Context, w store.Workflow) (store.Workflow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, x := range f.wfs {
		if x.OrgID == w.OrgID && x.GraphID == w.GraphID && strings.EqualFold(x.Name, w.Name) {
			return store.Workflow{}, store.ErrConflict
		}
	}
	f.n++
	w.ID = fmt.Sprintf("w%03d", f.n)
	w.CreatedAt, w.UpdatedAt = time.Now(), time.Now()
	f.wfs[w.ID] = w
	return w, nil
}
func (f *fakeWorkflows) GetWorkflow(_ context.Context, id string) (store.Workflow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w, ok := f.wfs[id]
	if !ok {
		return store.Workflow{}, store.ErrNotFound
	}
	return w, nil
}
func (f *fakeWorkflows) ListWorkflows(_ context.Context, org string) ([]store.Workflow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []store.Workflow{}
	for _, w := range f.wfs {
		if w.OrgID == org {
			out = append(out, w)
		}
	}
	return out, nil
}
func (f *fakeWorkflows) UpdateWorkflow(_ context.Context, w store.Workflow) (store.Workflow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.wfs[w.ID] = w
	return w, nil
}
func (f *fakeWorkflows) DeleteWorkflow(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.wfs[id]; !ok {
		return store.ErrNotFound
	}
	delete(f.wfs, id)
	return nil
}
func (f *fakeWorkflows) RecordWorkflowRun(_ context.Context, r store.WorkflowRun) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.runs = append(f.runs, r)
	return nil
}
func (f *fakeWorkflows) ListWorkflowRuns(_ context.Context, org, id string, _ int) ([]store.WorkflowRun, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []store.WorkflowRun{}
	for _, r := range f.runs {
		if r.OrgID == org && r.WorkflowID == id {
			out = append(out, r)
		}
	}
	return out, nil
}

type wfHarness struct {
	h  http.Handler
	st *fakeWorkflows
}

func newWorkflowHarness(t *testing.T) wfHarness {
	t.Helper()
	t.Setenv("RIPPLEOPS_SERVICE_TOKEN", "svc-tok")
	st := &fakeWorkflows{fakeGraphs: newFake(), wfs: map[string]store.Workflow{}}
	mux := http.NewServeMux()
	registerGraphRoutes(mux, st, testSecret)
	registerWorkflowRoutes(mux, st, testSecret)
	return wfHarness{h: mux, st: st}
}

func (e wfHarness) do(method, path, tok string, body any, hdr ...string) *httptest.ResponseRecorder {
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

func goodWorkflow() map[string]any {
	return map[string]any{
		"name": "Reorder seals", "description": "Check stock, propose a reorder",
		"definition": map[string]any{
			"inputs": []map[string]any{{"name": "part", "label": "Part code", "required": true}},
			"steps": []map[string]any{
				{"id": "stock", "type": "stock", "params": map[string]string{"part_code": "{{input.part}}"}},
				{"id": "enough", "type": "stop_unless", "unless": map[string]string{"ref": "steps.stock.qty", "op": "lt", "value": "2"}, "message": "Enough in stock"},
				{"id": "order", "type": "propose", "params": map[string]string{"machine_code": "LINE3-COMP", "assignee": "Ravi", "due": "today"}},
			},
		},
	}
}

func (e wfHarness) create(t *testing.T, tok string, body map[string]any) string {
	t.Helper()
	rec := e.do("POST", "/v1/workflows", tok, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var w store.Workflow
	_ = json.Unmarshal(rec.Body.Bytes(), &w)
	return w.ID
}

func TestWorkflowEndpointsNeedAToken(t *testing.T) {
	e := newWorkflowHarness(t)
	for _, p := range []string{"/v1/workflows", "/v1/workflows/w1", "/v1/workflows/w1/plan", "/v1/workflows/w1/runs"} {
		if c := e.do("GET", p, "", nil).Code; c != http.StatusUnauthorized {
			t.Errorf("%s: %d", p, c)
		}
	}
}

func TestOnlyPeopleWhoManageAgentsManageWorkflows(t *testing.T) {
	e := newWorkflowHarness(t)
	worker := token(t, "op-a", "org-a", "operator")
	admin := token(t, "admin-a", "org-a", "admin")
	id := e.create(t, admin, goodWorkflow())
	for _, req := range [][2]string{{"GET", "/v1/workflows"}, {"POST", "/v1/workflows"}, {"GET", "/v1/workflows/" + id}, {"GET", "/v1/workflows/" + id + "/plan"}, {"PUT", "/v1/workflows/" + id}, {"DELETE", "/v1/workflows/" + id}, {"GET", "/v1/workflows/" + id + "/runs"}} {
		if c := e.do(req[0], req[1], worker, goodWorkflow()).Code; c != http.StatusForbidden {
			t.Errorf("%s %s by a worker: %d", req[0], req[1], c)
		}
	}
}

func TestADefinitionThatCouldConfirmOrWriteIsRefusedWhenSaved(t *testing.T) {
	e := newWorkflowHarness(t)
	admin := token(t, "admin-a", "org-a", "admin")
	steps := func(raw string) map[string]any {
		var s []any
		_ = json.Unmarshal([]byte(raw), &s)
		w := goodWorkflow()
		w["definition"] = map[string]any{"steps": s}
		return w
	}
	for name, body := range map[string]map[string]any{
		"a confirm step":          steps(`[{"id":"go","type":"confirm_and_execute","params":{"proposal_id":"p1"}}]`),
		"a fix-writing step":      steps(`[{"id":"go","type":"capture_fix"}]`),
		"a forward reference":     steps(`[{"id":"a","type":"stock","params":{"part_code":"{{steps.b.qty}}"}},{"id":"b","type":"stock","params":{"part_code":"x"}}]`),
		"an unknown field":        steps(`[{"id":"a","type":"stock","params":{"part_code":"x"},"run":"rm -rf /"}]`),
		"no steps":                steps(`[]`),
		"an unexpected parameter": steps(`[{"id":"a","type":"stock","params":{"part_code":"x","url":"http://evil"}}]`),
	} {
		if c := e.do("POST", "/v1/workflows", admin, body).Code; c != http.StatusBadRequest {
			t.Errorf("%s: %d (must be refused)", name, c)
		}
	}
	if len(e.st.wfs) != 0 {
		t.Fatal("nothing refused may be stored")
	}
	bad := goodWorkflow()
	bad["name"] = "x"
	if c := e.do("POST", "/v1/workflows", admin, bad).Code; c != http.StatusBadRequest {
		t.Fatalf("a one-letter name: %d", c)
	}
	id := e.create(t, admin, goodWorkflow())
	if c := e.do("POST", "/v1/workflows", admin, goodWorkflow()).Code; c != http.StatusConflict {
		t.Fatalf("a duplicate name: %d", c)
	}
	// Editing is validated the same way: a saved workflow cannot be edited into something that confirms.
	b := steps(`[{"id":"go","type":"confirm_and_execute"}]`)
	if c := e.do("PUT", "/v1/workflows/"+id, admin, b).Code; c != http.StatusBadRequest {
		t.Fatalf("editing in a confirm step: %d", c)
	}
}

func TestAnotherOrganisationCannotSeeOrChangeAWorkflow(t *testing.T) {
	e := newWorkflowHarness(t)
	id := e.create(t, token(t, "admin-a", "org-a", "admin"), goodWorkflow())
	other := token(t, "admin-b", "org-b", "admin") // an admin, but of the wrong organisation
	for _, req := range [][2]string{{"GET", "/v1/workflows/" + id}, {"GET", "/v1/workflows/" + id + "/plan"}, {"PUT", "/v1/workflows/" + id}, {"DELETE", "/v1/workflows/" + id}, {"GET", "/v1/workflows/" + id + "/runs"}} {
		if c := e.do(req[0], req[1], other, goodWorkflow()).Code; c != http.StatusNotFound {
			t.Errorf("%s %s from another organisation: %d (must be 404)", req[0], req[1], c)
		}
	}
	var list struct{ Workflows []store.Workflow }
	_ = json.Unmarshal(e.do("GET", "/v1/workflows", other, nil).Body.Bytes(), &list)
	if len(list.Workflows) != 0 {
		t.Fatal("the other organisation's list must be empty")
	}
}

func TestThePlanCarriesTheDefinitionAndTheStoreItWorksOn(t *testing.T) {
	e := newWorkflowHarness(t)
	admin := token(t, "admin-a", "org-a", "admin")
	id := e.create(t, admin, goodWorkflow())
	rec := e.do("GET", "/v1/workflows/"+id+"/plan", admin, nil)
	var plan struct {
		ID, Name, StoreKey string `json:"-"`
		Definition         json.RawMessage
		StoreK             string `json:"store_key"`
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &plan) != nil || plan.StoreK == "" || !strings.Contains(string(plan.Definition), `"stock"`) {
		t.Fatalf("plan: %d %s", rec.Code, rec.Body.String())
	}
}

func TestOnlyTheVoiceServiceRecordsRunsAndOnlyForTheOwningOrganisation(t *testing.T) {
	e := newWorkflowHarness(t)
	admin := token(t, "admin-a", "org-a", "admin")
	id := e.create(t, admin, goodWorkflow())
	run := map[string]any{"workflow_id": id, "org_id": "org-a", "user_id": "admin-a", "status": "completed", "message": "mail me at ravi@example.com",
		"inputs": map[string]string{"part": "SEAL-DV-22"}, "trace": []map[string]any{{"id": "stock", "status": "completed"}}, "proposals": []string{"p-1"}}
	if c := e.do("POST", "/v1/internal/workflow-runs", admin, run).Code; c != http.StatusUnauthorized {
		t.Fatalf("a person's token must not record runs: %d", c)
	}
	if c := e.do("POST", "/v1/internal/workflow-runs", "", run, "X-RippleOps-Service-Token", "wrong").Code; c != http.StatusUnauthorized {
		t.Fatalf("a wrong service token: %d", c)
	}
	foreign := map[string]any{}
	for k, v := range run {
		foreign[k] = v
	}
	foreign["org_id"] = "org-b"
	if c := e.do("POST", "/v1/internal/workflow-runs", "", foreign, "X-RippleOps-Service-Token", "svc-tok").Code; c != http.StatusNotFound {
		t.Fatalf("a run against another organisation's workflow: %d", c)
	}
	if c := e.do("POST", "/v1/internal/workflow-runs", "", run, "X-RippleOps-Service-Token", "svc-tok").Code; c != http.StatusAccepted {
		t.Fatalf("record: %d", c)
	}
	if len(e.st.runs) != 1 || strings.Contains(e.st.runs[0].Message, "ravi@example.com") {
		t.Fatalf("a run is stored with sensitive values replaced: %+v", e.st.runs)
	}
	rec := e.do("GET", "/v1/workflows/"+id+"/runs", admin, nil)
	var out struct{ Runs []store.WorkflowRun }
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &out) != nil || len(out.Runs) != 1 || out.Runs[0].Status != "completed" {
		t.Fatalf("runs: %d %s", rec.Code, rec.Body.String())
	}
}
