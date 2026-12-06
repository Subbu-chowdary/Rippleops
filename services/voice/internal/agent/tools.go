package agent

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/rippleops/rippleops/packages/go/agentpolicy"
	"github.com/rippleops/rippleops/services/voice/internal/llm"
)

// ToolContext carries the caller's tenant and language into a tool call.
type ToolContext struct {
	OrgID    string
	StoreKey string
	UserID   string // the signed-in person, from the gateway's header
	Language string
	Policy   *agentpolicy.Policy // nil is the default assistant: every tool
}

// ToolPermission maps a Live tool name to the permission it needs. Confirming needs the work-order permission.
func ToolPermission(name string) string {
	switch name {
	case "confirm_and_execute":
		return agentpolicy.ToolPropose
	}
	return name
}

// CallTool runs one model-requested tool with the same graph and actions logic as typed turns.
// Unlike the typed path it never fills in missing slots: a live model must ask the user instead of
// guessing a machine, assignee or due date. Failures come back as {"error": ...} for the model to relay.
func (r *Runner) CallTool(name string, args map[string]any, tc ToolContext) (map[string]any, error) {
	req := TurnRequest{Language: tc.Language, OrgID: tc.OrgID, StoreKey: tc.StoreKey, UserID: tc.UserID, Policy: tc.Policy}
	// The model was only shown the tools the agent may use, but never rely on that alone: check again where it matters.
	if !tc.Policy.Allows(ToolPermission(name)) {
		return toolError(agentpolicy.Refusal(tc.Policy.Name, ToolPermission(name))), nil
	}
	switch name {
	case "search_knowledge":
		q := strArg(args, "query")
		if q == "" {
			return toolError("query is required"), nil
		}
		req.Text = q
		var out TurnResponse
		if err := r.search(&out, req); err != nil {
			return toolError(err.Error()), nil
		}
		return searchToolResult(out), nil

	case "check_inventory":
		part := strArg(args, "part_code")
		if part == "" {
			return toolError("part_code is required"), nil
		}
		stock, err := r.fetchJSON(req, "/v1/inventory/"+url.PathEscape(part))
		if err != nil {
			return toolError(err.Error()), nil
		}
		stock["part_code"] = part
		return stock, nil

	case "propose_action":
		machine, assignee, due := strArg(args, "machine_code"), strArg(args, "assignee"), strArg(args, "due")
		var missing []string
		for k, v := range map[string]string{"machine_code": machine, "assignee": assignee, "due": due} {
			if v == "" {
				missing = append(missing, k)
			}
		}
		if len(missing) > 0 {
			return toolError("missing " + strings.Join(missing, ", ") + ": ask the user for these before proposing a work order"), nil
		}
		desc := strArg(args, "description")
		if desc == "" {
			desc = "Maintenance work order"
		}
		var out TurnResponse
		if err := r.proposeWith(&out, req, llm.SlotResult{MachineCode: machine, Assignee: assignee, Due: due}, desc); err != nil {
			return toolError(err.Error()), nil
		}
		return proposeToolResult(out), nil

	case "confirm_and_execute":
		pid := strArg(args, "proposal_id")
		if pid == "" {
			return toolError("proposal_id is required"), nil
		}
		req.ProposalID = pid
		req.TraceID = "live-" + pid // stable idempotency key: a retried confirm cannot create a second order
		var out TurnResponse
		if err := r.confirm(&out, req); err != nil {
			return toolError(err.Error()), nil
		}
		if out.Blocked {
			return map[string]any{
				"status":    "blocked",
				"conflicts": out.Conflicts,
				"message":   "Sources disagree about this machine. The work order was NOT created. Tell the user to resolve the conflict in the console.",
			}, nil
		}
		wo, _ := out.Action.(map[string]any)
		return map[string]any{"status": "created", "work_order_id": wo["id"], "work_order": wo}, nil
	}
	return toolError("unknown tool " + name), nil
}

func toolError(msg string) map[string]any { return map[string]any{"error": msg} }

func strArg(args map[string]any, k string) string {
	switch v := args[k].(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return fmt.Sprint(v)
	}
	return ""
}

func searchToolResult(out TurnResponse) map[string]any {
	ev, _ := out.Evidence.(map[string]any)
	var citations []map[string]any
	for i, c := range asMapSlice(ev["chunks"]) {
		if i >= 5 {
			break
		}
		citations = append(citations, map[string]any{
			"n": i + 1, "id": c["id"], "doc_id": c["doc_id"], "page": c["page"], "language": c["language"],
			"text": truncate(asString(c["text"]), 400),
		})
	}
	return map[string]any{
		"found":       len(citations) > 0,
		"summary":     out.SpokenText,
		"citations":   citations,
		"graph_path":  ev["graph_path"],
		"owners":      ev["owners"],
		"stock":       ev["stock"],
		"ranker":      ev["ranker"],
		"retrieve_ms": out.RetrieveMS,
		"cache_hit":   out.CacheHit,
	}
}

func proposeToolResult(out TurnResponse) map[string]any {
	act, _ := out.Action.(map[string]any)
	prop, _ := act["proposal"].(map[string]any)
	res := map[string]any{
		"proposal_id": prop["id"],
		"proposal":    prop,
		"read_back":   act["read_back"],
		"conflicts":   out.Conflicts,
		"blocked":     len(out.Conflicts) > 0,
		"next_step":   "Read the details back to the user and ask them to confirm. Do not call confirm_and_execute until they clearly say yes.",
	}
	if len(out.Conflicts) > 0 {
		res["next_step"] = "Sources disagree about this machine. Tell the user, and that the order cannot be created until the conflict is resolved in the console."
	}
	return res
}

// fetchJSON GETs a graph path for the caller's tenant.
func (r *Runner) fetchJSON(req TurnRequest, path string) (map[string]any, error) {
	httpReq, err := http.NewRequest(http.MethodGet, r.GraphURL+path, nil)
	if err != nil {
		return nil, err
	}
	r.setTenant(httpReq, req.OrgID, req.StoreKey)
	resp, err := r.client().Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("lookup failed: %s", strings.TrimSpace(string(raw)))
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}
