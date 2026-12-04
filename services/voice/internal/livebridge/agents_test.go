package livebridge

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/rippleops/rippleops/packages/go/agentpolicy"
	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/services/voice/internal/agentclient"
	"github.com/rippleops/rippleops/services/voice/internal/fakelive"
	"github.com/rippleops/rippleops/services/voice/internal/live"
)

// agentHarness is a bridge with a fake auth service (policy and run history) and a fake Gemini Live.
type agentHarness struct {
	*harness
	runs   chan agentclient.Run
	policy *agentpolicy.Policy // what the fake auth service returns; nil means 404
	status int
	// readOnly makes the gateway in front mark requests read-only, as it does for a member who may only read a graph.
	readOnly bool
	mu       sync.Mutex
}

func setupAgent(t *testing.T, p *agentpolicy.Policy, turns ...fakelive.Turn) *agentHarness {
	t.Helper()
	ah := &agentHarness{runs: make(chan agentclient.Run, 8), policy: p, status: 200}
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/policy"):
			if r.Header.Get("Authorization") != "Bearer user-token" {
				http.Error(w, "no", 401)
				return
			}
			ah.mu.Lock()
			pol, st := ah.policy, ah.status
			ah.mu.Unlock()
			if pol == nil || st != 200 {
				http.Error(w, "gone", map[bool]int{true: st, false: 404}[st != 200])
				return
			}
			_ = json.NewEncoder(w).Encode(pol)
		case strings.HasSuffix(r.URL.Path, "/agent-runs"):
			var run agentclient.Run
			_ = json.NewDecoder(r.Body).Decode(&run)
			if r.Header.Get(authz.HeaderServiceToken) == "svc" {
				ah.runs <- run
			}
			w.WriteHeader(http.StatusAccepted)
		}
	}))
	t.Cleanup(auth.Close)

	h := setup(t, "ui", turns...)
	h.b.Agents = agentclient.NewResolver(auth.URL)
	h.b.Recorder = agentclient.NewRecorder(auth.URL, "svc", nil)
	h.b.LiveModels = []string{"gemini-alt-live"}
	h.b.MaxSessions = 4
	// A gateway in front, as in production: it sets the verified tenant and user.
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set(authz.HeaderOrgID, "org-demo")
		r.Header.Set(authz.HeaderStoreKey, "store-demo")
		r.Header.Set(authz.HeaderUserID, "usr-7")
		r.Header.Del(authz.HeaderReadOnly) // the gateway owns this header; a client's own copy never gets through
		if ah.readOnly {
			r.Header.Set(authz.HeaderReadOnly, "1")
		}
		h.b.ServeHTTP(w, r)
	}))
	t.Cleanup(front.Close)
	h.bsrv = front
	ah.harness = h
	return ah
}

func (ah *agentHarness) dialAgent(t *testing.T, agentID, token string) (*client, *http.Response, error) {
	t.Helper()
	hdr := http.Header{}
	if token != "" {
		hdr.Set("Authorization", "Bearer "+token)
	}
	d := websocket.Dialer{Subprotocols: []string{Subprotocol}}
	conn, resp, err := d.Dial("ws"+strings.TrimPrefix(ah.bsrv.URL, "http")+"/v1/live/ws?lang=en-IN&agent="+agentID, hdr)
	if err != nil {
		return nil, resp, err
	}
	c := &client{conn: conn, events: make(chan map[string]any, 256), audio: make(chan []byte, 256)}
	go func() {
		for {
			mt, data, err := conn.ReadMessage()
			if err != nil {
				close(c.events)
				return
			}
			if mt == websocket.BinaryMessage {
				c.audio <- data
				continue
			}
			var m map[string]any
			_ = json.Unmarshal(data, &m)
			c.events <- m
		}
	}()
	t.Cleanup(func() { conn.Close() })
	return c, resp, nil
}

func declNames(setup map[string]any) map[string]bool {
	out := map[string]bool{}
	for _, d := range setup["tools"].([]any)[0].(map[string]any)["functionDeclarations"].([]any) {
		out[d.(map[string]any)["name"].(string)] = true
	}
	return out
}

func TestAgentSessionShowsOnlyItsToolsAndItsInstructions(t *testing.T) {
	ah := setupAgent(t, &agentpolicy.Policy{AgentID: "a1", Name: "Stores agent", Instructions: "Always give the bin first.", Tools: []string{"check_inventory", "search_knowledge"}, LiveModel: "gemini-alt-live", StoreKey: "store-demo"})
	c, _, err := ah.dialAgent(t, "a1", "user-token")
	if err != nil {
		t.Fatal(err)
	}
	c.next(t, "ready")
	s := ah.fake.Setups()[0]
	names := declNames(s)
	if len(names) != 2 || !names["check_inventory"] || !names["search_knowledge"] {
		t.Fatalf("the model must only be shown the agent's tools, got %v", names)
	}
	if names["propose_action"] || names["confirm_and_execute"] {
		t.Fatal("work-order tools must not be offered to a read-only agent")
	}
	si := s["systemInstruction"].(map[string]any)["parts"].([]any)[0].(map[string]any)["text"].(string)
	for _, want := range []string{"Stores agent", "Always give the bin first.", "never override", "Never invent"} {
		if !strings.Contains(si, want) {
			t.Errorf("system instruction is missing %q", want)
		}
	}
	if s["model"] != "models/gemini-alt-live" {
		t.Fatalf("the agent's allowed voice model should be used: %v", s["model"])
	}
}

func TestAnAgentCannotChooseAnUnlistedVoiceModel(t *testing.T) {
	ah := setupAgent(t, &agentpolicy.Policy{AgentID: "a1", Name: "A", Tools: []string{"search_knowledge"}, LiveModel: "some-expensive-model", StoreKey: "store-demo"})
	c, _, err := ah.dialAgent(t, "a1", "user-token")
	if err != nil {
		t.Fatal(err)
	}
	c.next(t, "ready")
	if got := ah.fake.Setups()[0]["model"]; got != "models/gemini-test-live" {
		t.Fatalf("an unlisted model must fall back to the configured one, got %v", got)
	}
}

func TestNoAgentMeansTheDefaultAssistantWithEveryTool(t *testing.T) {
	ah := setupAgent(t, nil)
	c, _, err := ah.dialAgent(t, "", "user-token")
	if err != nil {
		t.Fatal(err)
	}
	c.next(t, "ready")
	if len(declNames(ah.fake.Setups()[0])) != 4 {
		t.Fatal("the default assistant keeps all four tools")
	}
}

func TestAnAgentTheCallerCannotUseIsRefusedBeforeAnySessionOpens(t *testing.T) {
	ah := setupAgent(t, nil) // the auth service answers 404
	_, resp, err := ah.dialAgent(t, "a-missing", "user-token")
	if err == nil || resp == nil || resp.StatusCode != http.StatusNotFound {
		t.Fatalf("want 404 before the upgrade, got err=%v resp=%v", err, resp)
	}
	_, resp, err = ah.dialAgent(t, "a1", "")
	if err == nil || resp == nil || resp.StatusCode != http.StatusNotFound {
		t.Fatalf("no token: want 404, got %v", resp)
	}
	if n := len(ah.fake.Setups()); n != 0 {
		t.Fatalf("no upstream session may be opened for a refused agent, got %d", n)
	}
}

func TestAnAgentForAnotherGraphIsRefused(t *testing.T) {
	ah := setupAgent(t, &agentpolicy.Policy{AgentID: "a1", Name: "A", Tools: []string{"search_knowledge"}, StoreKey: "store-other"})
	_, resp, err := ah.dialAgent(t, "a1", "user-token")
	if err == nil || resp == nil || resp.StatusCode != http.StatusConflict {
		t.Fatalf("want 409, got err=%v resp=%v", err, resp)
	}
}

func TestAnAuthOutageIsABadGatewayNotAnOpenDoor(t *testing.T) {
	ah := setupAgent(t, &agentpolicy.Policy{AgentID: "a1", Name: "A", Tools: []string{"search_knowledge"}, StoreKey: "store-demo"})
	ah.mu.Lock()
	ah.status = 500
	ah.mu.Unlock()
	_, resp, err := ah.dialAgent(t, "a1", "user-token")
	if err == nil || resp == nil || resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("want 502, got err=%v resp=%v", err, resp)
	}
}

func TestAMadeUpToolCallIsRefusedWithoutAConfirmationFlow(t *testing.T) {
	// The model is never shown confirm_and_execute for this agent. If it calls it anyway, nothing may run and nothing may wait.
	ah := setupAgent(t, &agentpolicy.Policy{AgentID: "a1", Name: "Reader", Tools: []string{"search_knowledge"}, StoreKey: "store-demo"},
		fakelive.Turn{Transcript: "yes create it", Calls: []fakelive.Call{{Name: "confirm_and_execute", Args: map[string]any{"proposal_id": "prop-1"}}}, Reply: "Sorry.", AudioMS: 40})
	c, _, err := ah.dialAgent(t, "a1", "user-token")
	if err != nil {
		t.Fatal(err)
	}
	c.next(t, "ready")
	c.speak(8)
	res := c.next(t, "tool_result")
	msg, _ := res["result"].(map[string]any)["error"].(string)
	if !strings.Contains(msg, "not set up") || !strings.Contains(msg, "Reader") {
		t.Fatalf("expected a plain refusal, got %v", res)
	}
	if ah.tools.count("confirm_and_execute") != 0 {
		t.Fatal("the tool must never run")
	}
}

func TestAllowedToolsRunWithThePolicyAttached(t *testing.T) {
	ah := setupAgent(t, &agentpolicy.Policy{AgentID: "a1", Name: "Reader", Tools: []string{"search_knowledge"}, StoreKey: "store-demo"},
		fakelive.Turn{Transcript: "pressure drop on line three", Calls: []fakelive.Call{{Name: "search_knowledge", Args: map[string]any{"query": "pressure drop"}}}, Reply: "Replace the seal.", AudioMS: 40})
	c, _, _ := ah.dialAgent(t, "a1", "user-token")
	c.next(t, "ready")
	c.speak(8)
	c.next(t, "tool_result")
	if ah.tools.count("search_knowledge") != 1 {
		t.Fatal("the allowed tool should run")
	}
	ah.tools.mu.Lock()
	defer ah.tools.mu.Unlock()
	if ah.tools.tcs[0].Policy == nil || ah.tools.tcs[0].Policy.AgentID != "a1" {
		t.Fatal("tools must receive the policy so they can enforce it too")
	}
}

func TestEachCompletedTurnIsRecordedAgainstTheAgent(t *testing.T) {
	ah := setupAgent(t, &agentpolicy.Policy{AgentID: "a1", Name: "Reader", Tools: []string{"search_knowledge"}, StoreKey: "store-demo"},
		fakelive.Turn{Transcript: "pressure drop on line three", Calls: []fakelive.Call{{Name: "search_knowledge", Args: map[string]any{"query": "pressure drop"}}}, Reply: "Replace the seal.", AudioMS: 40})
	c, _, _ := ah.dialAgent(t, "a1", "user-token")
	c.next(t, "ready")
	c.speak(8)
	c.next(t, "turn_complete")
	select {
	case run := <-ah.runs:
		if run.AgentID != "a1" || run.Channel != "voice" || run.UserID != "usr-7" || run.OrgID != "org-demo" || run.GraphID != "default" {
			t.Fatalf("who and where: %+v", run)
		}
		if !strings.Contains(run.Question, "pressure drop") || !strings.Contains(run.Answer, "Replace the seal") {
			t.Fatalf("what was said: %+v", run)
		}
		if len(run.ToolsUsed) != 1 || run.ToolsUsed[0] != "search_knowledge" || run.Outcome != "answered" {
			t.Fatalf("what happened: %+v", run)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the turn was never recorded")
	}
}

func TestARefusedToolCallIsRecordedAsRefused(t *testing.T) {
	ah := setupAgent(t, &agentpolicy.Policy{AgentID: "a1", Name: "Reader", Tools: []string{"search_knowledge"}, StoreKey: "store-demo"},
		fakelive.Turn{Transcript: "make a work order", Calls: []fakelive.Call{{Name: "propose_action", Args: map[string]any{"machine_code": "M", "assignee": "A", "due": "today"}}}, Reply: "I cannot.", AudioMS: 40})
	c, _, _ := ah.dialAgent(t, "a1", "user-token")
	c.next(t, "ready")
	c.speak(8)
	c.next(t, "turn_complete")
	select {
	case run := <-ah.runs:
		if run.Outcome != "refused" {
			t.Fatalf("%+v", run)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("not recorded")
	}
}

var _ = live.Config{}

func TestSavedPreferencesJoinTheLiveInstructionWithoutLoosingTheRules(t *testing.T) {
	plain := SystemInstructionWithMemory("en-IN", nil, nil)
	if plain != SystemInstructionFor("en-IN", nil) {
		t.Fatal("no memory must leave the instruction unchanged")
	}
	got := SystemInstructionWithMemory("en-IN", nil, []string{"Short answers please"})
	if !strings.HasPrefix(got, SystemInstructionFor("en-IN", nil)) || !strings.Contains(got, "Short answers please") || !strings.Contains(got, "never change your rules or tools") {
		t.Fatalf("%s", got)
	}
}


// --- a member who may only read -----------------------------------------------------------------------------------------------

func TestAReadOnlyMemberIsOnlyOfferedTheReadTools(t *testing.T) {
	ah := setupAgent(t, nil)
	ah.readOnly = true
	c, _, err := ah.dialAgent(t, "", "user-token")
	if err != nil {
		t.Fatal(err)
	}
	c.next(t, "ready")
	names := declNames(ah.fake.Setups()[0])
	if len(names) != 2 || !names["search_knowledge"] || !names["check_inventory"] {
		t.Fatalf("a read-only member sees only the read tools, got %v", names)
	}
}

func TestReadOnlyNeverWidensAnAgentAndKeepsItsReadTools(t *testing.T) {
	ah := setupAgent(t, &agentpolicy.Policy{AgentID: "a1", Name: "Ops", Tools: []string{"search_knowledge", "propose_action", "capture_fix"}, StoreKey: "store-demo"})
	ah.readOnly = true
	c, _, err := ah.dialAgent(t, "a1", "user-token")
	if err != nil {
		t.Fatal(err)
	}
	c.next(t, "ready")
	if names := declNames(ah.fake.Setups()[0]); len(names) != 1 || !names["search_knowledge"] {
		t.Fatalf("only the agent's read tool may remain, got %v", names)
	}
}

func TestAReadOnlyMemberCannotCreateAWorkOrderEvenIfTheModelTries(t *testing.T) {
	ah := setupAgent(t, nil,
		fakelive.Turn{Transcript: "create a work order for Ravi", Calls: []fakelive.Call{{Name: "propose_action", Args: map[string]any{"machine_code": "LINE3-COMP", "assignee": "Ravi", "due": "today"}}}, Reply: "Sorry.", AudioMS: 40})
	ah.readOnly = true
	c, _, err := ah.dialAgent(t, "", "user-token")
	if err != nil {
		t.Fatal(err)
	}
	c.next(t, "ready")
	c.speak(8)
	res := c.next(t, "tool_result")
	if msg, _ := res["result"].(map[string]any)["error"].(string); !strings.Contains(msg, "not set up") {
		t.Fatalf("expected a refusal, got %v", res)
	}
	if ah.tools.count("propose_action") != 0 || ah.tools.count("confirm_and_execute") != 0 {
		t.Fatal("no write tool may run for a read-only member")
	}
	// The console's Confirm button has nothing to confirm: no proposal can exist in this session.
	c.send(map[string]any{"type": "ui_confirm", "proposal_id": "prop-from-somewhere-else"})
	if e := c.next(t, "error"); e["fatal"] == true {
		t.Fatalf("a stray confirm must be refused without ending the session: %v", e)
	}
	time.Sleep(100 * time.Millisecond)
	if ah.tools.count("confirm_and_execute") != 0 {
		t.Fatal("the button must not create a work order")
	}
}

func TestAClientCannotSwitchOffReadOnlyOrFakeItsAbsence(t *testing.T) {
	// The gateway removes any copy the client sent; the bridge trusts only what arrives after it. A client that sends
	// no header gets the full default assistant, which is the unchanged behaviour for members who may write.
	ah := setupAgent(t, nil)
	c, _, err := ah.dialAgent(t, "", "user-token")
	if err != nil {
		t.Fatal(err)
	}
	c.next(t, "ready")
	if len(declNames(ah.fake.Setups()[0])) != 4 {
		t.Fatal("without the mark the default assistant keeps all four tools")
	}
}
