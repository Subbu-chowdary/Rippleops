package agent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/rippleops/rippleops/packages/go/agentpolicy"
	"github.com/rippleops/rippleops/services/voice/internal/llm"
)

// policyBackend is a graph and actions service that counts every call, so a test can prove nothing was touched.
func policyBackend(t *testing.T) (*Runner, map[string]*atomic.Int32, func()) {
	t.Helper()
	t.Setenv("RIPPLEOPS_VOICE_LLM_SPEAK", "off")
	t.Setenv("RIPPLEOPS_SEARCH_TIMEOUT_MS", "2000")
	calls := map[string]*atomic.Int32{"search": {}, "inventory": {}, "propose": {}, "confirm": {}, "fix": {}}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/search", func(w http.ResponseWriter, r *http.Request) {
		calls["search"].Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"chunks": []map[string]any{{"id": "c1", "text": "Replaced seal", "doc_id": "sop-1", "page": 1}}, "graph_path": []string{"Machine:LINE3-COMP"}})
	})
	mux.HandleFunc("/v1/inventory/", func(w http.ResponseWriter, r *http.Request) {
		calls["inventory"].Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"qty": 3, "bin": "B-14"})
	})
	mux.HandleFunc("/v1/actions/propose", func(w http.ResponseWriter, r *http.Request) {
		calls["propose"].Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"proposal": map[string]any{"id": "prop-1", "machine_code": "LINE3-COMP", "assignee": "Ravi", "due": "today"}, "read_back": "Create work order?"})
	})
	mux.HandleFunc("/v1/work-orders", func(w http.ResponseWriter, r *http.Request) {
		calls["confirm"].Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "WO-1"})
	})
	mux.HandleFunc("/v1/fixes", func(w http.ResponseWriter, r *http.Request) {
		calls["fix"].Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "fix-1"})
	})
	srv := httptest.NewServer(mux)
	return &Runner{GraphURL: srv.URL, ActionsURL: srv.URL, Mode: "text_turn", HTTP: srv.Client()}, calls, srv.Close
}

func total(calls map[string]*atomic.Int32) int32 {
	var n int32
	for _, c := range calls {
		n += c.Load()
	}
	return n
}

func turn(r *Runner, p *agentpolicy.Policy, text string) TurnResponse {
	out, _ := r.Handle(TurnRequest{Text: text, Language: "en-IN", OrgID: "org-a", StoreKey: "org-a", Policy: p})
	return out
}

func TestAReadOnlyAgentCannotCreateWorkOrders(t *testing.T) {
	r, calls, stop := policyBackend(t)
	defer stop()
	stores := &agentpolicy.Policy{AgentID: "a1", Name: "Stores agent", Tools: []string{agentpolicy.ToolInventory, agentpolicy.ToolSearch}}

	got := turn(r, stores, "Create a work order for Ravi to replace the seal")
	if !got.Refused || !strings.Contains(got.SpokenText, "Stores agent") || !strings.Contains(got.SpokenText, "create work orders") {
		t.Fatalf("expected a refusal that names the agent and the missing ability: %+v", got)
	}
	if got.AgentID != "a1" || got.AgentName != "Stores agent" {
		t.Fatalf("the response must say which agent answered: %+v", got)
	}
	if total(calls) != 0 {
		t.Fatalf("a refused request must have no side effect and touch no service, calls: %v", calls)
	}
}

func TestAnAgentCannotConfirmWithoutTheWorkOrderTool(t *testing.T) {
	r, calls, stop := policyBackend(t)
	defer stop()
	p := &agentpolicy.Policy{AgentID: "a1", Name: "Reader", Tools: []string{agentpolicy.ToolSearch}}
	out, _ := r.Handle(TurnRequest{Text: "yes", Confirm: true, ProposalID: "prop-1", Language: "en-IN", OrgID: "org-a", StoreKey: "org-a", Policy: p})
	if !out.Refused || calls["confirm"].Load() != 0 {
		t.Fatalf("confirming must be refused (and must not reach the actions service): %+v calls=%v", out, calls)
	}
}

func TestAllowedToolsStillWork(t *testing.T) {
	r, calls, stop := policyBackend(t)
	defer stop()
	p := &agentpolicy.Policy{AgentID: "a1", Name: "Stores agent", Tools: []string{agentpolicy.ToolInventory, agentpolicy.ToolSearch}}
	if got := turn(r, p, "Is the seal in stock? bin"); got.Refused || got.Intent != "check_inventory" || calls["inventory"].Load() != 1 {
		t.Fatalf("inventory: %+v %v", got, calls)
	}
	if got := turn(r, p, "Line 3 compressor pressure drop, what did we do last time?"); got.Refused || got.Intent != "search_knowledge" || calls["search"].Load() != 1 {
		t.Fatalf("search: %+v %v", got, calls)
	}
}

func TestAnAgentThatMayNotSearchIsRefusedOnQuestions(t *testing.T) {
	r, calls, stop := policyBackend(t)
	defer stop()
	p := &agentpolicy.Policy{AgentID: "a1", Name: "Writer", Tools: []string{agentpolicy.ToolPropose}}
	if got := turn(r, p, "Line 3 compressor pressure drop, what did we do last time?"); !got.Refused || total(calls) != 0 {
		t.Fatalf("%+v %v", got, calls)
	}
}

func TestTheDefaultAssistantIsUnchanged(t *testing.T) {
	r, calls, stop := policyBackend(t)
	defer stop()
	for text, key := range map[string]string{"Create a work order for Ravi": "propose", "seal stock unda?": "inventory", "Line 3 pressure drop last time": "search"} {
		if got := turn(r, nil, text); got.Refused || got.AgentID != "" || calls[key].Load() == 0 {
			t.Fatalf("%q: %+v %v", text, got, calls)
		}
	}
}

func TestLiveToolCallsHonourTheSameList(t *testing.T) {
	r, calls, stop := policyBackend(t)
	defer stop()
	p := &agentpolicy.Policy{AgentID: "a1", Name: "Stores agent", Tools: []string{agentpolicy.ToolInventory}}
	tc := ToolContext{OrgID: "org-a", StoreKey: "org-a", Language: "en-IN", Policy: p}
	for _, name := range []string{"propose_action", "confirm_and_execute", "search_knowledge"} {
		res, _ := r.CallTool(name, map[string]any{"machine_code": "M", "assignee": "A", "due": "today", "proposal_id": "p1", "query": "q"}, tc)
		msg, _ := res["error"].(string)
		if msg == "" || !strings.Contains(msg, "not set up") {
			t.Errorf("%s must be refused for this agent, got %v", name, res)
		}
	}
	if total(calls) != 0 {
		t.Fatalf("refused tool calls must touch nothing: %v", calls)
	}
	if res, _ := r.CallTool("check_inventory", map[string]any{"part_code": "SEAL-DV-22"}, tc); res["error"] != nil || calls["inventory"].Load() != 1 {
		t.Fatalf("the allowed tool works: %v %v", res, calls)
	}
}

func TestConfirmingNeedsTheWorkOrderPermissionInLiveToo(t *testing.T) {
	if ToolPermission("confirm_and_execute") != agentpolicy.ToolPropose {
		t.Fatal("confirm_and_execute must need the same permission as propose_action")
	}
}

// fakeGemini records what the model was asked and answers with a fixed sentence.
func fakeGemini(t *testing.T, status int) (*httptest.Server, *atomic.Value) {
	t.Helper()
	seen := &atomic.Value{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := make([]byte, 1<<16)
		n, _ := r.Body.Read(raw)
		seen.Store(r.URL.Path + "\n" + string(raw[:n]))
		if status != 200 {
			http.Error(w, "boom", status)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"candidates": []map[string]any{{"content": map[string]any{"parts": []map[string]any{{"text": "AGENT-STYLE ANSWER"}}}}}})
	}))
	t.Cleanup(srv.Close)
	return srv, seen
}

func TestAgentInstructionsAndModelReachTheModel(t *testing.T) {
	r, _, stop := policyBackend(t)
	defer stop()
	gem, seen := fakeGemini(t, 200)
	t.Setenv("GEMINI_API_KEY", "k")
	t.Setenv("GEMINI_API_BASE", gem.URL)
	r.UseLLM = true
	r.LLM = llm.NewFromEnv()
	p := &agentpolicy.Policy{AgentID: "a1", Name: "Handover", Instructions: "Answer in at most three short sentences and cite ticket ids.", Tools: []string{agentpolicy.ToolSearch}, TextModel: "gemini-agent-model"}
	got := turn(r, p, "compressor pressure drop")
	if got.SpokenText != "AGENT-STYLE ANSWER" || !got.LLMUsed {
		t.Fatalf("the agent should have answered through the model: %+v", got)
	}
	sent, _ := seen.Load().(string)
	if !strings.Contains(sent, "gemini-agent-model") {
		t.Errorf("the agent's own model was not used: %s", sent)
	}
	if !strings.Contains(sent, "at most three short sentences") {
		t.Errorf("the agent's instructions did not reach the model: %s", sent)
	}
	if !strings.Contains(sent, "never add facts of your own") {
		t.Errorf("the model must be told to state only what the evidence says: %s", sent)
	}
}

func TestAnAgentWithoutInstructionsKeepsTheTemplateAnswer(t *testing.T) {
	r, _, stop := policyBackend(t)
	defer stop()
	gem, seen := fakeGemini(t, 200)
	t.Setenv("GEMINI_API_KEY", "k")
	t.Setenv("GEMINI_API_BASE", gem.URL)
	r.UseLLM = true
	r.LLM = llm.NewFromEnv()
	p := &agentpolicy.Policy{AgentID: "a1", Name: "Plain", Tools: []string{agentpolicy.ToolSearch}}
	got := turn(r, p, "compressor pressure drop")
	if got.LLMUsed || got.SpokenText == "AGENT-STYLE ANSWER" {
		t.Fatalf("no instructions means no extra model call: %+v", got)
	}
	if seen.Load() != nil {
		t.Fatal("the model must not be called")
	}
}

func TestAModelFailureFallsBackToTheGroundedTemplate(t *testing.T) {
	r, _, stop := policyBackend(t)
	defer stop()
	gem, _ := fakeGemini(t, 500)
	t.Setenv("GEMINI_API_KEY", "k")
	t.Setenv("GEMINI_API_BASE", gem.URL)
	r.UseLLM = true
	r.LLM = llm.NewFromEnv()
	p := &agentpolicy.Policy{AgentID: "a1", Name: "Handover", Instructions: "Be brief.", Tools: []string{agentpolicy.ToolSearch}}
	got := turn(r, p, "compressor pressure drop")
	if got.LLMUsed || got.SpokenText == "" || got.Refused {
		t.Fatalf("a model outage must not break the answer: %+v", got)
	}
	if !strings.Contains(got.SpokenText, "LINE3-COMP") {
		t.Fatalf("the fallback is the grounded template: %q", got.SpokenText)
	}
}
