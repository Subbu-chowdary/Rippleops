package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/packages/go/redact"
	"github.com/rippleops/rippleops/packages/go/workflow"
	"github.com/rippleops/rippleops/services/auth/internal/store"
)

type workflowStore interface {
	graphStore
	CreateWorkflow(ctx context.Context, w store.Workflow) (store.Workflow, error)
	GetWorkflow(ctx context.Context, id string) (store.Workflow, error)
	ListWorkflows(ctx context.Context, orgID string) ([]store.Workflow, error)
	UpdateWorkflow(ctx context.Context, w store.Workflow) (store.Workflow, error)
	DeleteWorkflow(ctx context.Context, id string) error
	RecordWorkflowRun(ctx context.Context, r store.WorkflowRun) error
	ListWorkflowRuns(ctx context.Context, orgID, workflowID string, limit int) ([]store.WorkflowRun, error)
}

type workflowBody struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	GraphID     string          `json:"graph_id"`
	Definition  json.RawMessage `json:"definition"`
}

// checkedDefinition parses a definition strictly (an unknown field is an error, so nothing rides along unvalidated),
// validates it, and returns it normalised.
func checkedDefinition(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 || len(raw) > 64<<10 {
		return nil, errors.New("send a definition of up to 64 KB")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var d workflow.Definition
	if err := dec.Decode(&d); err != nil {
		return nil, errors.New("the definition is not in the expected shape")
	}
	if err := workflow.Validate(d); err != nil {
		return nil, err
	}
	norm, err := json.Marshal(d)
	return norm, err
}

func workflowErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		http.Error(w, "workflow not found", http.StatusNotFound)
	case errors.Is(err, store.ErrConflict):
		http.Error(w, "a workflow with that name already exists in this graph", http.StatusConflict)
	default:
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
}

// registerWorkflowRoutes: definitions are managed with the same permission as agents, because a workflow is a fixed
// plan for one. Running is done by the voice service, which asks for the plan here with the caller's own token and
// reports each run back with the service token.
func registerWorkflowRoutes(mux *http.ServeMux, st workflowStore, jwtSecret string) {
	need := func(w http.ResponseWriter, r *http.Request) *authz.Claims {
		c, err := claimsFrom(r, jwtSecret)
		if err != nil || c.OrgID == "" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return nil
		}
		if !can(r.Context(), st, c, authz.CapAgentsManage) {
			http.Error(w, "you do not have permission to do this", http.StatusForbidden)
			return nil
		}
		return c
	}
	// usable: the workflow is in the caller's organisation and graph they may read; anything else is "not found".
	usable := func(ctx context.Context, c *authz.Claims, id string) (store.Workflow, error) {
		wf, err := st.GetWorkflow(ctx, id)
		if err != nil {
			return store.Workflow{}, err
		}
		if wf.OrgID != c.OrgID {
			return store.Workflow{}, store.ErrNotFound
		}
		if _, role, err := accessTo(ctx, st, c, wf.GraphID); err != nil || !role.CanRead() {
			return store.Workflow{}, store.ErrNotFound
		}
		return wf, nil
	}
	decode := func(w http.ResponseWriter, r *http.Request, c *authz.Claims) (workflowBody, json.RawMessage, bool) {
		var b workflowBody
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<17)).Decode(&b); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return b, nil, false
		}
		b.Name = strings.TrimSpace(b.Name)
		if n := len(b.Name); n < 2 || n > 60 {
			http.Error(w, "give the workflow a name of 2 to 60 characters", http.StatusBadRequest)
			return b, nil, false
		}
		if len(b.Description) > 200 {
			http.Error(w, "the description is limited to 200 characters", http.StatusBadRequest)
			return b, nil, false
		}
		if b.GraphID == "" {
			b.GraphID = authz.DefaultGraphID
		}
		if _, role, err := accessTo(r.Context(), st, c, b.GraphID); err != nil || !role.CanRead() {
			http.Error(w, "graph not found", http.StatusNotFound)
			return b, nil, false
		}
		def, err := checkedDefinition(b.Definition)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return b, nil, false
		}
		return b, def, true
	}

	mux.HandleFunc("GET /v1/workflows", func(w http.ResponseWriter, r *http.Request) {
		c := need(w, r)
		if c == nil {
			return
		}
		all, err := st.ListWorkflows(r.Context(), c.OrgID)
		if err != nil {
			workflowErr(w, err)
			return
		}
		out := []store.Workflow{}
		for _, wf := range all {
			if _, role, err := accessTo(r.Context(), st, c, wf.GraphID); err == nil && role.CanRead() {
				out = append(out, wf)
			}
		}
		writeJSON(w, map[string]any{"workflows": out})
	})

	mux.HandleFunc("POST /v1/workflows", func(w http.ResponseWriter, r *http.Request) {
		c := need(w, r)
		if c == nil {
			return
		}
		b, def, ok := decode(w, r, c)
		if !ok {
			return
		}
		wf, err := st.CreateWorkflow(r.Context(), store.Workflow{OrgID: c.OrgID, GraphID: b.GraphID, Name: b.Name, Description: b.Description, Definition: def, CreatedBy: c.UserID})
		if err != nil {
			workflowErr(w, err)
			return
		}
		audit(r.Context(), st, c, "workflow.create", wf.ID, map[string]string{"name": wf.Name, "graph_id": wf.GraphID})
		w.WriteHeader(http.StatusCreated)
		writeJSON(w, wf)
	})

	mux.HandleFunc("GET /v1/workflows/{id}", func(w http.ResponseWriter, r *http.Request) {
		c := need(w, r)
		if c == nil {
			return
		}
		wf, err := usable(r.Context(), c, r.PathValue("id"))
		if err != nil {
			workflowErr(w, err)
			return
		}
		writeJSON(w, wf)
	})

	// The plan a run is held to: the definition, the tools it needs, and the store it works on.
	mux.HandleFunc("GET /v1/workflows/{id}/plan", func(w http.ResponseWriter, r *http.Request) {
		c := need(w, r)
		if c == nil {
			return
		}
		wf, err := usable(r.Context(), c, r.PathValue("id"))
		if err != nil {
			workflowErr(w, err)
			return
		}
		key, err := authz.GraphStoreKey(claimsKey(c), wf.GraphID)
		if err != nil {
			http.Error(w, "workflow not found", http.StatusNotFound)
			return
		}
		writeJSON(w, map[string]any{"id": wf.ID, "name": wf.Name, "graph_id": wf.GraphID, "store_key": key, "definition": wf.Definition})
	})

	mux.HandleFunc("PUT /v1/workflows/{id}", func(w http.ResponseWriter, r *http.Request) {
		c := need(w, r)
		if c == nil {
			return
		}
		cur, err := usable(r.Context(), c, r.PathValue("id"))
		if err != nil {
			workflowErr(w, err)
			return
		}
		b, def, ok := decode(w, r, c)
		if !ok {
			return
		}
		cur.Name, cur.Description, cur.GraphID, cur.Definition = b.Name, b.Description, b.GraphID, def
		out, err := st.UpdateWorkflow(r.Context(), cur)
		if err != nil {
			workflowErr(w, err)
			return
		}
		audit(r.Context(), st, c, "workflow.update", out.ID, map[string]string{"name": out.Name, "graph_id": out.GraphID})
		writeJSON(w, out)
	})

	mux.HandleFunc("DELETE /v1/workflows/{id}", func(w http.ResponseWriter, r *http.Request) {
		c := need(w, r)
		if c == nil {
			return
		}
		wf, err := usable(r.Context(), c, r.PathValue("id"))
		if err != nil {
			workflowErr(w, err)
			return
		}
		if err := st.DeleteWorkflow(r.Context(), wf.ID); err != nil {
			workflowErr(w, err)
			return
		}
		audit(r.Context(), st, c, "workflow.delete", wf.ID, map[string]string{"name": wf.Name})
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /v1/workflows/{id}/runs", func(w http.ResponseWriter, r *http.Request) {
		c := need(w, r)
		if c == nil {
			return
		}
		wf, err := usable(r.Context(), c, r.PathValue("id"))
		if err != nil {
			workflowErr(w, err)
			return
		}
		runs, err := st.ListWorkflowRuns(r.Context(), c.OrgID, wf.ID, 25)
		if err != nil {
			workflowErr(w, err)
			return
		}
		writeJSON(w, map[string]any{"runs": runs})
	})

	// The voice service reports each run here with the internal service token. A run is stored only against a
	// workflow of the same organisation.
	mux.HandleFunc("POST /v1/internal/workflow-runs", func(w http.ResponseWriter, r *http.Request) {
		svc := env("RIPPLEOPS_SERVICE_TOKEN", "")
		if svc == "" || !authz.Equal(r.Header.Get(authz.HeaderServiceToken), svc) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var run store.WorkflowRun
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&run); err != nil || run.OrgID == "" || run.WorkflowID == "" {
			http.Error(w, "invalid run", http.StatusBadRequest)
			return
		}
		wf, err := st.GetWorkflow(r.Context(), run.WorkflowID)
		if err != nil || wf.OrgID != run.OrgID {
			http.Error(w, "workflow not found", http.StatusNotFound)
			return
		}
		run.GraphID = wf.GraphID
		// Defence in depth: the voice service redacts too, but history must never hold these values.
		run.Message, _ = redact.Text(run.Message)
		if len(run.Inputs) > 0 {
			t, _ := redact.Text(string(run.Inputs))
			run.Inputs = json.RawMessage(t)
		}
		if len(run.Trace) > 0 {
			t, _ := redact.Text(string(run.Trace))
			run.Trace = json.RawMessage(t)
		}
		if err := st.RecordWorkflowRun(r.Context(), run); err != nil {
			http.Error(w, "could not record run", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	})
}
