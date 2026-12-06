package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/rippleops/rippleops/packages/go/agentpolicy"
	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/packages/go/workflow"
	"github.com/rippleops/rippleops/services/voice/internal/agent"
	"github.com/rippleops/rippleops/services/voice/internal/agentclient"
)

// toolRunner is the part of the agent runner a workflow uses.
type toolRunner interface {
	CallTool(name string, args map[string]any, tc agent.ToolContext) (map[string]any, error)
}

// workflowTools gives a run the same tools an agent has, bound to the caller's tenant and policy. It is the last of
// three locks against writing: it refuses any tool that is not search, stock or propose, so even a definition that
// got past validation and the runner could not reach the confirm tool.
type workflowTools struct {
	run toolRunner
	tc  agent.ToolContext
}

func (t workflowTools) Call(_ context.Context, tool string, args map[string]any) (map[string]any, error) {
	switch tool {
	case workflow.ToolSearch, workflow.ToolStock, workflow.ToolPropose:
		return t.run.CallTool(tool, args, t.tc)
	}
	return nil, errors.New("a workflow cannot use this tool")
}

type workflowDeps struct {
	Runner  toolRunner
	Plans   *agentclient.WorkflowClient
	Default string
	Log     *slog.Logger
}

const maxRunInputValue = 200

// runWorkflow answers POST /v1/workflows/{id}/run. The plan is read with the caller's own token (so another
// organisation's workflow, or a graph the caller cannot read, answers 404), it must be for the graph the request is
// scoped to, and the run is held to a policy built from the workflow's own tools. Proposing needs the work-order
// permission the gateway reports; the result of the run is recorded for the history.
func runWorkflow(d workflowDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Inputs map[string]string `json:"inputs"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<15)).Decode(&body); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		if len(body.Inputs) > workflow.MaxInputs {
			http.Error(w, "too many inputs", http.StatusBadRequest)
			return
		}
		for k, v := range body.Inputs {
			if len(v) > maxRunInputValue {
				body.Inputs[k] = v[:maxRunInputValue]
			}
		}
		// The gateway sets these from the verified token; they always win over anything in the body.
		org := r.Header.Get(authz.HeaderOrgID)
		if org == "" {
			org = d.Default
		}
		storeKey := r.Header.Get(authz.HeaderStoreKey)
		if storeKey == "" {
			storeKey = org
		}
		user := r.Header.Get(authz.HeaderUserID)

		plan, err := d.Plans.Plan(r.Context(), authz.BearerToken(r), r.PathValue("id"))
		switch {
		case errors.Is(err, agentclient.ErrWorkflowNotAvailable):
			http.Error(w, "workflow not found", http.StatusNotFound)
			return
		case err != nil:
			d.Log.Error("workflow_plan_failed", "error", err)
			http.Error(w, "workflow service unavailable", http.StatusBadGateway)
			return
		}
		if plan.StoreKey != "" && plan.StoreKey != storeKey {
			http.Error(w, "this workflow works on a different graph from the one selected", http.StatusConflict)
			return
		}
		var def workflow.Definition
		if err := json.Unmarshal(plan.Definition, &def); err != nil {
			http.Error(w, "this workflow is not valid", http.StatusUnprocessableEntity)
			return
		}
		if err := workflow.Validate(def); err != nil {
			http.Error(w, "this workflow is not valid: "+err.Error(), http.StatusUnprocessableEntity)
			return
		}

		// Held to the tools the workflow itself names, and no more; a read-only caller loses the writing one.
		pol := &agentpolicy.Policy{AgentID: plan.ID, Name: plan.Name, Tools: policyTools(def), StoreKey: plan.StoreKey}
		readOnly := r.Header.Get(authz.HeaderReadOnly) == "1"
		if readOnly {
			pol = agentpolicy.ReadOnly(pol)
		}
		tools := workflowTools{run: d.Runner, tc: agent.ToolContext{OrgID: org, StoreKey: storeKey, UserID: user, Language: "en-IN", Policy: pol}}

		started := time.Now()
		res := workflow.Run(r.Context(), def, body.Inputs, tools, workflow.Options{CanPropose: !readOnly})
		ms := int(time.Since(started).Milliseconds())

		trace, _ := json.Marshal(res.Steps)
		inputs, _ := json.Marshal(body.Inputs)
		if err := d.Plans.RecordRun(r.Context(), agentclient.WorkflowRun{
			WorkflowID: plan.ID, OrgID: org, UserID: user, Status: res.Status, Message: res.Message,
			Inputs: inputs, Trace: trace, Proposals: res.Proposals, DurationMS: ms,
		}); err != nil {
			d.Log.Warn("workflow_run_not_recorded", "error", err)
		}
		d.Log.Info("workflow_run", "workflow", plan.ID, "org_id", org, "status", res.Status, "steps", len(res.Steps), "proposals", len(res.Proposals), "ms", ms)
		writeJSON(w, map[string]any{"workflow_id": plan.ID, "name": plan.Name, "duration_ms": ms, "result": res})
	}
}

// policyTools maps a workflow's tools to the agent policy ids the runner enforces.
func policyTools(def workflow.Definition) []string {
	var out []string
	for _, t := range workflow.ToolsNeeded(def) {
		switch t {
		case workflow.ToolSearch:
			out = append(out, agentpolicy.ToolSearch)
		case workflow.ToolStock:
			out = append(out, agentpolicy.ToolInventory)
		case workflow.ToolPropose:
			out = append(out, agentpolicy.ToolPropose)
		}
	}
	return out
}
