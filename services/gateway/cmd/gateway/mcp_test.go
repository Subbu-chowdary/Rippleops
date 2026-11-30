package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func rpc(t *testing.T, e *pubEnv, key, body string) (int, map[string]any) {
	t.Helper()
	w := e.do("POST", "/v1/public/mcp", key, body)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func toolNames(out map[string]any) []string {
	var names []string
	res, _ := out["result"].(map[string]any)
	list, _ := res["tools"].([]any)
	for _, x := range list {
		names = append(names, x.(map[string]any)["name"].(string))
	}
	return names
}

func TestMCPHandshakeAndNotifications(t *testing.T) {
	e := newPubEnv(t)
	e.keys["rop_a"] = principal("")
	code, out := rpc(t, e, "rop_a", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"x","version":"1"}}}`)
	res, _ := out["result"].(map[string]any)
	if code != 200 || res["protocolVersion"] != "2025-03-26" || res["serverInfo"].(map[string]any)["name"] != "rippleops" || res["capabilities"].(map[string]any)["tools"] == nil {
		t.Fatalf("%d %v", code, out)
	}
	if code, _ := rpc(t, e, "rop_a", `{"jsonrpc":"2.0","method":"notifications/initialized"}`); code != http.StatusAccepted {
		t.Fatalf("a notification gets 202: %d", code)
	}
	if _, out := rpc(t, e, "rop_a", `{"jsonrpc":"2.0","id":2,"method":"ping"}`); out["result"] == nil || out["id"].(float64) != 2 {
		t.Fatalf("%v", out)
	}
	if _, out := rpc(t, e, "rop_a", `{"jsonrpc":"2.0","id":3,"method":"nope"}`); out["error"].(map[string]any)["code"].(float64) != -32601 {
		t.Fatalf("%v", out)
	}
	if code, out := rpc(t, e, "rop_a", `{bad`); code != 400 || out["error"].(map[string]any)["code"].(float64) != -32700 {
		t.Fatalf("%d %v", code, out)
	}
	if w := e.do("GET", "/v1/public/mcp", "rop_a", ""); w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != "POST" {
		t.Fatalf("GET: %d", w.Code)
	}
}

func TestMCPOnlyEverExposesReadTools(t *testing.T) {
	e := newPubEnv(t)
	e.keys["rop_plain"] = principal("")
	e.keys["rop_agent"] = principal(`,"agent":{"id":"a1","name":"Stores","tools":["check_inventory","propose_action","capture_fix"]}`)
	e.keys["rop_none"] = principal(`,"agent":{"id":"a2","name":"Writer","tools":["propose_action"]}`)
	_, out := rpc(t, e, "rop_plain", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if got := strings.Join(toolNames(out), ","); got != "search_knowledge,check_inventory,ask" {
		t.Fatalf("default: %s", got)
	}
	_, out = rpc(t, e, "rop_agent", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if got := strings.Join(toolNames(out), ","); got != "check_inventory,ask" {
		t.Fatalf("an agent's key gets only its read tools: %s", got)
	}
	_, out = rpc(t, e, "rop_none", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if len(toolNames(out)) != 0 {
		t.Fatalf("a write-only agent exposes nothing: %v", toolNames(out))
	}
	for _, name := range []string{"propose_action", "confirm_and_execute", "capture_fix", "create_work_order", "search_knowledge"} {
		_, out := rpc(t, e, "rop_agent", `{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"`+name+`","arguments":{"query":"x"}}}`)
		if out["error"] == nil {
			t.Errorf("%s must not be callable through this key: %v", name, out)
		}
	}
	if e.graph.count() != 0 || e.voice.count() != 0 {
		t.Fatal("refused tool calls must not reach a service")
	}
}

func TestMCPToolCalls(t *testing.T) {
	e := newPubEnv(t)
	e.keys["rop_a"] = principal("")
	text := func(out map[string]any) (string, bool) {
		res := out["result"].(map[string]any)
		c := res["content"].([]any)[0].(map[string]any)
		return c["text"].(string), res["isError"].(bool)
	}
	_, out := rpc(t, e, "rop_a", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search_knowledge","arguments":{"query":"seal","limit":2}}}`)
	if s, isErr := text(out); isErr || !strings.Contains(s, "[1] sop-1 p.4: Replace the seal") || !strings.Contains(s, "Machine:LINE3-COMP -> Fix:F1") {
		t.Fatalf("%q", s)
	}
	_, out = rpc(t, e, "rop_a", `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"check_inventory","arguments":{"part_code":"SEAL-DV-22"}}}`)
	if s, isErr := text(out); isErr || !strings.Contains(s, `"bin":"B-14"`) {
		t.Fatalf("%q", s)
	}
	_, out = rpc(t, e, "rop_a", `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"check_inventory","arguments":{"part_code":"../../etc/passwd"}}}`)
	if _, isErr := text(out); !isErr {
		t.Fatal("a part code with slashes must be refused")
	}
	if _, _, path := e.graph.last(); strings.Contains(path, "passwd") {
		t.Fatalf("path traversal reached the service: %s", path)
	}
	_, out = rpc(t, e, "rop_a", `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"ask","arguments":{"question":"What fixed it?"}}}`)
	if s, isErr := text(out); isErr || !strings.Contains(s, "Replace the seal.") || !strings.Contains(s, "sop-1 (p.4)") {
		t.Fatalf("%q", s)
	}
	h, _, _ := e.voice.last()
	if h.Get("X-RippleOps-Read-Only") != "1" {
		t.Fatal("ask must be read-only")
	}
	_, out = rpc(t, e, "rop_a", `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"search_knowledge","arguments":{}}}`)
	if _, isErr := text(out); !isErr {
		t.Fatal("missing query")
	}
}

func TestMCPBatchAndLimits(t *testing.T) {
	e := newPubEnv(t)
	e.keys["rop_a"] = principal("")
	w := e.do("POST", "/v1/public/mcp", "rop_a", `[{"jsonrpc":"2.0","id":1,"method":"ping"},{"jsonrpc":"2.0","method":"notifications/initialized"},{"jsonrpc":"2.0","id":2,"method":"tools/list"}]`)
	var out []map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if w.Code != 200 || len(out) != 2 {
		t.Fatalf("a batch answers its requests but not its notifications: %d %s", w.Code, w.Body.String())
	}
	if w := e.do("POST", "/v1/public/mcp", "rop_a", `[]`); w.Code != 400 {
		t.Fatalf("empty batch: %d", w.Code)
	}
	big := "[" + strings.Repeat(`{"jsonrpc":"2.0","id":1,"method":"ping"},`, 30) + `{"jsonrpc":"2.0","id":1,"method":"ping"}]`
	if w := e.do("POST", "/v1/public/mcp", "rop_a", big); w.Code != 400 {
		t.Fatalf("oversized batch: %d", w.Code)
	}
}
