package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/rippleops/rippleops/packages/go/agentpolicy"
)

// A small Model Context Protocol server (JSON-RPC 2.0 over HTTP POST, responses as JSON). It exposes read-only
// tools so another agent or assistant can use RippleOps knowledge. It deliberately has no tool that proposes,
// confirms or records anything: those need a person to confirm, which a tool call cannot give.
const mcpVersion = "2025-03-26"

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

var partRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

func str(desc string, max int) map[string]any {
	return map[string]any{"type": "string", "description": desc, "maxLength": max}
}

// toolsFor lists what this key's tools may do. A key with an agent gets only the tools that agent was given.
func toolsFor(p *apiPrincipal) []mcpTool {
	allows := func(t string) bool {
		if p.Agent == nil {
			return true
		}
		for _, x := range p.Agent.Tools {
			if x == t {
				return true
			}
		}
		return false
	}
	var out []mcpTool
	if allows(agentpolicy.ToolSearch) {
		out = append(out, mcpTool{"search_knowledge", "Search the plant knowledge graph (manuals, tickets, fixes, parts) and return cited excerpts. Read-only.",
			map[string]any{"type": "object", "properties": map[string]any{"query": str("What to look for, in any language.", 500), "limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 10}}, "required": []string{"query"}}})
	}
	if allows(agentpolicy.ToolInventory) {
		out = append(out, mcpTool{"check_inventory", "Look up stock for a part code: quantity and bin. Read-only.",
			map[string]any{"type": "object", "properties": map[string]any{"part_code": str("Part code such as SEAL-DV-22.", 64)}, "required": []string{"part_code"}}})
	}
	if allows(agentpolicy.ToolSearch) || allows(agentpolicy.ToolInventory) {
		name, desc := "ask", "Ask the RippleOps assistant a question and get a grounded, cited answer. It can only read; it cannot create work orders or change anything."
		if p.Agent != nil {
			desc = "Ask the \"" + p.Agent.Name + "\" agent a question and get a grounded, cited answer. It can only read."
		}
		out = append(out, mcpTool{name, desc,
			map[string]any{"type": "object", "properties": map[string]any{"question": str("The question.", 2000), "language": str("Optional language code, such as en-IN or hi-IN.", 12)}, "required": []string{"question"}}})
	}
	return out
}

func (a *publicAPI) mcp(w http.ResponseWriter, r *http.Request, p *apiPrincipal) {
	if !needs(w, p, "mcp") {
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil || !json.Valid(raw) {
		writeJSONStatus(w, http.StatusBadRequest, rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32700, "parse error"}})
		return
	}
	trim := strings.TrimSpace(string(raw))
	if strings.HasPrefix(trim, "[") {
		var batch []rpcRequest
		if err := json.Unmarshal(raw, &batch); err != nil || len(batch) == 0 || len(batch) > 20 {
			writeJSONStatus(w, http.StatusBadRequest, rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32600, "invalid batch"}})
			return
		}
		var out []rpcResponse
		for _, req := range batch {
			if resp, ok := a.rpc(req, p); ok {
				out = append(out, resp)
			}
		}
		if len(out) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		writeJSON(w, out)
		return
	}
	var req rpcRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		writeJSONStatus(w, http.StatusBadRequest, rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32700, "parse error"}})
		return
	}
	resp, ok := a.rpc(req, p)
	if !ok {
		w.WriteHeader(http.StatusAccepted) // a notification gets no reply
		return
	}
	writeJSON(w, resp)
}

func writeJSONStatus(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// rpc handles one message. The bool is false for notifications, which have no id and get no response.
func (a *publicAPI) rpc(req rpcRequest, p *apiPrincipal) (rpcResponse, bool) {
	isNote := len(req.ID) == 0 || string(req.ID) == "null"
	resp := rpcResponse{JSONRPC: "2.0", ID: req.ID}
	fail := func(code int, msg string) (rpcResponse, bool) {
		resp.Error = &rpcError{code, msg}
		return resp, !isNote
	}
	if req.JSONRPC != "2.0" {
		return fail(-32600, "invalid request")
	}
	switch req.Method {
	case "initialize":
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &params)
		ver := mcpVersion
		if params.ProtocolVersion != "" && len(params.ProtocolVersion) <= 20 {
			ver = params.ProtocolVersion
		}
		resp.Result = map[string]any{
			"protocolVersion": ver,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "rippleops", "version": "1"},
			"instructions":    "Read-only access to a plant maintenance knowledge graph. Answers cite their sources. Nothing here changes data.",
		}
	case "ping":
		resp.Result = map[string]any{}
	case "notifications/initialized", "notifications/cancelled":
		return resp, false
	case "tools/list":
		resp.Result = map[string]any{"tools": toolsFor(p)}
	case "tools/call":
		var params struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return fail(-32602, "invalid params")
		}
		known := false
		for _, t := range toolsFor(p) {
			if t.Name == params.Name {
				known = true
			}
		}
		if !known {
			return fail(-32602, "unknown tool: "+params.Name)
		}
		resp.Result = a.callTool(p, params.Name, params.Arguments)
	default:
		return fail(-32601, "method not found")
	}
	return resp, !isNote
}

func toolText(text string, isError bool) map[string]any {
	const max = 8000
	if r := []rune(text); len(r) > max {
		text = string(r[:max]) + "\n[truncated]"
	}
	return map[string]any{"content": []map[string]any{{"type": "text", "text": text}}, "isError": isError}
}

func argString(args map[string]any, k string) string {
	s, _ := args[k].(string)
	return strings.TrimSpace(s)
}

func (a *publicAPI) callTool(p *apiPrincipal, name string, args map[string]any) map[string]any {
	switch name {
	case "search_knowledge":
		q := argString(args, "query")
		if q == "" || len([]rune(q)) > 500 {
			return toolText("query is required and must be at most 500 characters", true)
		}
		limit := 5
		if f, ok := args["limit"].(float64); ok {
			limit = int(f)
		}
		code, out, err := a.runSearch(p, q, limit)
		if err != nil || code != http.StatusOK {
			return toolText("search is unavailable right now", true)
		}
		return toolText(formatSearch(out), false)
	case "check_inventory":
		part := argString(args, "part_code")
		if !partRe.MatchString(part) {
			return toolText("part_code must be letters, digits, dots, dashes or underscores (at most 64)", true)
		}
		code, out, err := a.call(http.MethodGet, a.graphURL+"/v1/inventory/"+url.PathEscape(part), nil, p, "")
		if err != nil || code >= 500 {
			return toolText("inventory is unavailable right now", true)
		}
		if code == http.StatusNotFound {
			return toolText("No record found for part "+part, false)
		}
		return toolText(string(out), code != http.StatusOK)
	case "ask":
		q := argString(args, "question")
		if q == "" || len([]rune(q)) > 2000 {
			return toolText("question is required and must be at most 2000 characters", true)
		}
		code, out, err := a.turn(p, q, argString(args, "language"))
		if err != nil || code != http.StatusOK {
			return toolText("the assistant is unavailable right now", true)
		}
		return toolText(formatAnswer(out), false)
	}
	return toolText("unknown tool", true)
}

func formatSearch(raw []byte) string {
	var r struct {
		Chunks []struct {
			DocID string `json:"doc_id"`
			Page  int    `json:"page"`
			Text  string `json:"text"`
		} `json:"chunks"`
		GraphPath []string `json:"graph_path"`
	}
	if json.Unmarshal(raw, &r) != nil || len(r.Chunks) == 0 {
		return "No supporting record was found."
	}
	var b strings.Builder
	for i, c := range r.Chunks {
		fmt.Fprintf(&b, "[%d] %s", i+1, c.DocID)
		if c.Page > 0 {
			fmt.Fprintf(&b, " p.%d", c.Page)
		}
		b.WriteString(": " + strings.Join(strings.Fields(c.Text), " ") + "\n")
	}
	if len(r.GraphPath) > 0 {
		b.WriteString("Graph path: " + strings.Join(r.GraphPath, " -> ") + "\n")
	}
	return b.String()
}

func formatAnswer(raw []byte) string {
	var r struct {
		SpokenText string `json:"spoken_text"`
		Refused    bool   `json:"refused"`
		Citations  []struct {
			DocID string `json:"doc_id"`
			Page  int    `json:"page"`
		} `json:"citations"`
	}
	if json.Unmarshal(raw, &r) != nil || strings.TrimSpace(r.SpokenText) == "" {
		return "No answer was produced."
	}
	var b strings.Builder
	b.WriteString(r.SpokenText)
	if len(r.Citations) > 0 {
		b.WriteString("\nSources:")
		for _, c := range r.Citations {
			fmt.Fprintf(&b, " %s", c.DocID)
			if c.Page > 0 {
				fmt.Fprintf(&b, " (p.%d)", c.Page)
			}
		}
	}
	return b.String()
}
