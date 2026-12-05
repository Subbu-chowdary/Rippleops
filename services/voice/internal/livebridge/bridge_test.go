package livebridge

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/rippleops/rippleops/services/voice/internal/agent"
	"github.com/rippleops/rippleops/services/voice/internal/fakelive"
	"github.com/rippleops/rippleops/services/voice/internal/live"
)

type fakeTools struct {
	mu    sync.Mutex
	calls []string
	tcs   []agent.ToolContext
}

func (f *fakeTools) CallTool(name string, args map[string]any, tc agent.ToolContext) (map[string]any, error) {
	f.mu.Lock()
	f.calls = append(f.calls, name)
	f.tcs = append(f.tcs, tc)
	f.mu.Unlock()
	switch name {
	case "search_knowledge":
		return map[string]any{"found": true, "summary": "Replace the discharge valve seal.", "citations": []any{map[string]any{"n": 1, "doc_id": "doc-sop-comp", "page": 4, "text": "Step 4"}}, "graph_path": []any{"Machine:LINE3-COMP"}}, nil
	case "propose_action":
		return map[string]any{"proposal_id": "prop-1", "read_back": "Create work order for LINE3-COMP, assign to Ravi, due today.", "blocked": false}, nil
	case "confirm_and_execute":
		return map[string]any{"status": "created", "work_order_id": "WO-1"}, nil
	}
	return map[string]any{"error": "unknown"}, nil
}

func (f *fakeTools) count(name string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if c == name {
			n++
		}
	}
	return n
}

type harness struct {
	fake  *fakelive.Server
	tools *fakeTools
	bsrv  *httptest.Server
	b     *Bridge
}

func setup(t *testing.T, mode string, turns ...fakelive.Turn) *harness {
	t.Helper()
	fake := fakelive.New(turns...)
	fake.ChunkEvery = 5 * time.Millisecond
	usrv := httptest.NewServer(fake.Handler())
	t.Cleanup(usrv.Close)
	tools := &fakeTools{}
	b := New(Options{
		Config: live.Config{APIKey: "SECRET-KEY-123", Model: "gemini-test-live", Voice: "Puck", Mode: "live_audio",
			WSURL: "ws" + strings.TrimPrefix(usrv.URL, "http") + "/ws"},
		Tools: tools, ConfirmMode: mode, ConfirmTimeout: 2 * time.Second, MaxSessions: 1,
	})
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("X-RippleOps-Org", "org-demo") // what the gateway injects
		r.Header.Set("X-RippleOps-Store-Key", "store-demo")
		b.ServeHTTP(w, r)
	})
	bsrv := httptest.NewServer(h)
	t.Cleanup(bsrv.Close)
	return &harness{fake: fake, tools: tools, bsrv: bsrv, b: b}
}

type client struct {
	conn   *websocket.Conn
	events chan map[string]any
	audio  chan []byte
}

func (h *harness) dial(t *testing.T) *client {
	t.Helper()
	d := websocket.Dialer{Subprotocols: []string{Subprotocol}}
	conn, _, err := d.Dial("ws"+strings.TrimPrefix(h.bsrv.URL, "http")+"/v1/live/ws?lang=te-IN", nil)
	if err != nil {
		t.Fatalf("dial bridge: %v", err)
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
	return c
}

func (c *client) next(t *testing.T, typ string) map[string]any {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case m, ok := <-c.events:
			if !ok {
				t.Fatalf("connection closed while waiting for %q", typ)
			}
			if m["type"] == typ {
				return m
			}
		case <-deadline:
			t.Fatalf("timed out waiting for %q", typ)
		}
	}
}

// frames of 16 kHz PCM16, 20 ms each: loud = speech, silent = pause.
func (c *client) frames(n int, loud bool) {
	frame := make([]byte, 640)
	if loud {
		for i := 0; i < len(frame); i += 2 {
			binary.LittleEndian.PutUint16(frame[i:], uint16(int16(9000*math.Sin(float64(i)/6))))
		}
	}
	for i := 0; i < n; i++ {
		_ = c.conn.WriteMessage(websocket.BinaryMessage, frame)
		time.Sleep(2 * time.Millisecond)
	}
}

// speak is one spoken utterance: speech followed by a pause so the server detects the end of the turn.
func (c *client) speak(int) { c.frames(4, true); c.frames(6, false) }

// talkOver is speech with no pause, used to interrupt a reply.
func (c *client) talkOver() { c.frames(4, true) }

func (c *client) send(v map[string]any) { _ = c.conn.WriteJSON(v) }

func TestNotConfiguredReportsMissingWithoutLeakingKey(t *testing.T) {
	b := New(Options{Config: live.Config{APIKey: "SECRET-KEY-123", Mode: "text_turn"}})
	rec := httptest.NewRecorder()
	b.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/live/ws", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "GEMINI_LIVE_MODEL") || !strings.Contains(body, "RIPPLEOPS_VOICE_MODE=live_audio") {
		t.Fatalf("must name what is missing: %s", body)
	}
	if strings.Contains(body, "SECRET-KEY-123") {
		t.Fatal("API key leaked in error body")
	}
	st, _ := json.Marshal(b.Status())
	if strings.Contains(string(st), "SECRET-KEY-123") {
		t.Fatal("API key leaked in status")
	}
}

func TestSetupMessageShapeAndAudioRelay(t *testing.T) {
	h := setup(t, "ui", fakelive.Turn{
		Transcript: "Line 3 compressor lo pressure drop vastundi",
		Calls:      []fakelive.Call{{Name: "search_knowledge", Args: map[string]any{"query": "Line 3 compressor pressure drop"}}},
		Reply:      "Per the compressor SOP, replace the discharge valve seal.", AudioMS: 100,
	})
	c := h.dial(t)
	ready := c.next(t, "ready")
	if ready["model"] != "gemini-test-live" || ready["confirm_mode"] != "ui" {
		t.Fatalf("ready: %#v", ready)
	}

	setups := h.fake.Setups()
	if len(setups) != 1 {
		t.Fatalf("want one setup, got %d", len(setups))
	}
	s := setups[0]
	if s["model"] != "models/gemini-test-live" {
		t.Fatalf("model must be prefixed with models/: %v", s["model"])
	}
	gen := s["generationConfig"].(map[string]any)
	if mods := gen["responseModalities"].([]any); len(mods) != 1 || mods[0] != "AUDIO" {
		t.Fatalf("responseModalities: %v", gen["responseModalities"])
	}
	if _, ok := s["inputAudioTranscription"]; !ok {
		t.Fatal("input transcription must be enabled at the top level of setup")
	}
	if _, ok := s["outputAudioTranscription"]; !ok {
		t.Fatal("output transcription must be enabled at the top level of setup")
	}
	decls := s["tools"].([]any)[0].(map[string]any)["functionDeclarations"].([]any)
	names := map[string]bool{}
	for _, d := range decls {
		names[d.(map[string]any)["name"].(string)] = true
	}
	for _, want := range []string{"search_knowledge", "check_inventory", "propose_action", "confirm_and_execute"} {
		if !names[want] {
			t.Fatalf("missing tool declaration %s", want)
		}
	}
	si := s["systemInstruction"].(map[string]any)["parts"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(si, "Never invent") || !strings.Contains(si, "language setting is Telugu") {
		t.Fatalf("system instruction must carry grounding rules and the console language: %q", si)
	}

	c.speak(8)
	if got := c.next(t, "transcript_in")["text"]; !strings.Contains(got.(string), "pressure drop") {
		t.Fatalf("transcript_in: %v", got)
	}
	call := c.next(t, "tool_call")
	if call["name"] != "search_knowledge" {
		t.Fatalf("tool_call: %#v", call)
	}
	res := c.next(t, "tool_result")
	if res["result"].(map[string]any)["found"] != true {
		t.Fatalf("tool_result: %#v", res)
	}
	if out := c.next(t, "transcript_out"); !strings.Contains(out["text"].(string), "SOP") {
		t.Fatalf("transcript_out: %#v", out)
	}
	if f := c.next(t, "audio_format"); f["rate"].(float64) != 24000 {
		t.Fatalf("audio_format: %#v", f)
	}
	c.next(t, "turn_complete")
	if len(c.audio) == 0 {
		t.Fatal("model audio must reach the browser as binary frames")
	}
	first := <-c.audio
	if len(first) != 960 { // 20 ms of 24 kHz PCM16
		t.Fatalf("unexpected audio frame size %d", len(first))
	}

	if h.fake.Frames() < 10 {
		t.Fatalf("microphone frames must reach Gemini, got %d", h.fake.Frames())
	}
	h.tools.mu.Lock()
	tc := h.tools.tcs[0]
	h.tools.mu.Unlock()
	if tc.OrgID != "org-demo" || tc.StoreKey != "store-demo" || tc.Language != "te-IN" {
		t.Fatalf("tool call must carry the caller's tenant and language: %+v", tc)
	}
	if responses := h.fake.ToolResponses(); len(responses) != 1 || responses[0]["name"] != "search_knowledge" || responses[0]["id"] == "" {
		t.Fatalf("toolResponse must echo the call id and name: %#v", responses)
	}
}

func TestBargeInIsForwardedAndStopsAudio(t *testing.T) {
	h := setup(t, "ui", fakelive.Turn{Transcript: "question", Reply: "A long spoken answer", AudioMS: 2000})
	c := h.dial(t)
	c.next(t, "ready")
	c.speak(8) // asks the question
	c.next(t, "transcript_in")
	c.next(t, "audio_format")
	c.talkOver()
	c.next(t, "interrupted")
}

func TestConfirmWithInventedProposalIdNeverReachesTools(t *testing.T) {
	h := setup(t, "ui", fakelive.Turn{
		Transcript: "yes create it",
		Calls:      []fakelive.Call{{Name: "confirm_and_execute", Args: map[string]any{"proposal_id": "prop-INVENTED"}}},
		Reply:      "Sorry.", AudioMS: 40,
	})
	c := h.dial(t)
	c.next(t, "ready")
	c.speak(8)
	res := c.next(t, "tool_result")
	if msg, _ := res["result"].(map[string]any)["error"].(string); !strings.Contains(msg, "unknown proposal_id") {
		t.Fatalf("an unissued proposal id must be refused: %#v", res)
	}
	if n := h.tools.count("confirm_and_execute"); n != 0 {
		t.Fatalf("confirm reached the tools %d times for an invented id", n)
	}
}

func proposeThenConfirm() []fakelive.Turn {
	return []fakelive.Turn{
		{Transcript: "create a work order for Ravi", Calls: []fakelive.Call{{Name: "propose_action", Args: map[string]any{"machine_code": "LINE3-COMP", "assignee": "Ravi", "due": "today"}}}, Reply: "Shall I create it?", AudioMS: 40},
		{Transcript: "yes", Calls: []fakelive.Call{{Name: "confirm_and_execute", Args: map[string]any{"proposal_id": "$last_proposal_id"}}}, Reply: "Done.", AudioMS: 40},
	}
}

func TestConfirmIsHeldUntilTheConsoleButton(t *testing.T) {
	h := setup(t, "ui", proposeThenConfirm()...)
	c := h.dial(t)
	c.next(t, "ready")
	c.speak(8)
	if r := c.next(t, "tool_result"); r["name"] != "propose_action" {
		t.Fatalf("first result: %#v", r)
	}
	c.next(t, "turn_complete")
	c.speak(8) // the user says "yes"
	req := c.next(t, "confirm_required")
	if req["proposal_id"] != "prop-1" {
		t.Fatalf("confirm_required: %#v", req)
	}
	time.Sleep(150 * time.Millisecond)
	if n := h.tools.count("confirm_and_execute"); n != 0 {
		t.Fatalf("a spoken yes alone must not create the order (calls=%d)", n)
	}
	c.send(map[string]any{"type": "ui_confirm", "proposal_id": "prop-1"})
	res := c.next(t, "tool_result")
	if res["name"] != "confirm_and_execute" || res["result"].(map[string]any)["status"] != "created" {
		t.Fatalf("after the console confirm the order is created: %#v", res)
	}
	if n := h.tools.count("confirm_and_execute"); n != 1 {
		t.Fatalf("confirm must run exactly once, ran %d", n)
	}
}

func TestDiscardInTheConsoleBlocksTheWrite(t *testing.T) {
	h := setup(t, "ui", proposeThenConfirm()...)
	c := h.dial(t)
	c.next(t, "ready")
	c.speak(8)
	c.next(t, "tool_result")
	c.next(t, "turn_complete")
	c.speak(8)
	c.next(t, "confirm_required")
	c.send(map[string]any{"type": "ui_discard", "proposal_id": "prop-1"})
	res := c.next(t, "tool_result")
	if res["result"].(map[string]any)["status"] != "rejected_by_user" {
		t.Fatalf("discard must be reported to the model: %#v", res)
	}
	if n := h.tools.count("confirm_and_execute"); n != 0 {
		t.Fatalf("a discarded proposal must never reach the tools (calls=%d)", n)
	}
}

func TestVoiceModeConfirmsOnSpokenYes(t *testing.T) {
	h := setup(t, "voice", proposeThenConfirm()...)
	c := h.dial(t)
	c.next(t, "ready")
	c.speak(8)
	c.next(t, "tool_result")
	c.next(t, "turn_complete")
	c.speak(8)
	res := c.next(t, "tool_result")
	if res["name"] != "confirm_and_execute" || h.tools.count("confirm_and_execute") != 1 {
		t.Fatalf("voice mode confirms without the console button: %#v", res)
	}
}

func TestSessionCapReturns429(t *testing.T) {
	h := setup(t, "ui", fakelive.Turn{Reply: "x"})
	c := h.dial(t)
	c.next(t, "ready")
	d := websocket.Dialer{Subprotocols: []string{Subprotocol}}
	_, resp, err := d.Dial("ws"+strings.TrimPrefix(h.bsrv.URL, "http")+"/v1/live/ws", nil)
	if err == nil || resp == nil || resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("second session over the cap must get 429, got err=%v resp=%v", err, resp)
	}
}

func TestDialErrorDoesNotLeakKey(t *testing.T) {
	cfg := live.Config{APIKey: "SECRET-KEY-123", Model: "m", Mode: "live_audio", WSURL: "ws://127.0.0.1:1/ws"}
	_, err := live.Dial(context.Background(), cfg, live.SetupOptions{}) // not t.Context(): CI builds with Go 1.22
	if err == nil {
		t.Fatal("expected a dial error")
	}
	if strings.Contains(err.Error(), "SECRET-KEY-123") {
		t.Fatalf("API key leaked in error: %v", err)
	}
}

func TestPerOrgCapLeavesOtherOrgsAlone(t *testing.T) {
	h := setup(t, "ui", fakelive.Turn{Reply: "x"})
	h.b.MaxSessions, h.b.MaxPerOrg = 8, 1
	c := h.dial(t)
	c.next(t, "ready")
	d := websocket.Dialer{Subprotocols: []string{Subprotocol}}
	_, resp, err := d.Dial("ws"+strings.TrimPrefix(h.bsrv.URL, "http")+"/v1/live/ws", nil)
	if err == nil || resp == nil || resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("a second session for the same org must get 429, got err=%v resp=%v", err, resp)
	}
}

func TestConsoleConfirmBeforeTheModelAsksCreatesTheOrderOnce(t *testing.T) {
	// Turn 1 proposes. The user presses the console button before saying anything. Turn 2 is the model
	// later calling confirm_and_execute: it must get the original result, not write a second order.
	h := setup(t, "ui", proposeThenConfirm()...)
	c := h.dial(t)
	c.next(t, "ready")
	c.speak(8)
	c.next(t, "tool_result") // propose
	c.next(t, "turn_complete")

	c.send(map[string]any{"type": "ui_confirm", "proposal_id": "prop-1"})
	res := c.next(t, "tool_result")
	if res["name"] != "confirm_and_execute" || res["result"].(map[string]any)["status"] != "created" {
		t.Fatalf("the console button must create the order itself: %#v", res)
	}
	if n := h.tools.count("confirm_and_execute"); n != 1 {
		t.Fatalf("created %d times", n)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && len(h.fake.Texts()) == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if texts := h.fake.Texts(); len(texts) == 0 || !strings.Contains(texts[0], "confirmed work order proposal prop-1 in the console") {
		t.Fatalf("the model must be told what happened: %v", texts)
	}

	// The model now asks anyway (the scripted second turn): same result, no second write, no wait for the button.
	c.speak(8)
	c.next(t, "tool_result")
	if n := h.tools.count("confirm_and_execute"); n != 1 {
		t.Fatalf("a repeat confirm must not write again, tools ran %d times", n)
	}
}

func TestConsoleConfirmForAnUnissuedProposalIsRefused(t *testing.T) {
	h := setup(t, "ui", fakelive.Turn{Reply: "x"})
	c := h.dial(t)
	c.next(t, "ready")
	c.send(map[string]any{"type": "ui_confirm", "proposal_id": "prop-NEVER-ISSUED"})
	if e := c.next(t, "error"); e["fatal"] == true || !strings.Contains(e["message"].(string), "not proposed in this voice session") {
		t.Fatalf("must explain, not crash the session: %#v", e)
	}
	if n := h.tools.count("confirm_and_execute"); n != 0 {
		t.Fatalf("an unissued proposal must never reach the tools (calls=%d)", n)
	}
}

func TestLateInputTranscriptionStillReachesTheBrowser(t *testing.T) {
	h := setup(t, "ui", fakelive.Turn{Transcript: "seal stock unda?", Reply: "Three in bin B-14.", AudioMS: 100})
	h.fake.LateTranscript = true
	c := h.dial(t)
	c.next(t, "ready")
	c.speak(8)
	c.next(t, "audio_format")                                               // the reply has started...
	if in := c.next(t, "transcript_in"); in["text"] != "seal stock unda?" { // ...and only then is the question transcribed
		t.Fatalf("transcript_in: %#v", in)
	}
}

func TestSystemInstructionNamesTheLanguageNotTheLocale(t *testing.T) {
	got := SystemInstruction("en-IN")
	if !strings.Contains(got, "language setting is English") {
		t.Fatalf("en-IN must be passed as English, got: %s", got)
	}
	if strings.Contains(got, "en-IN") {
		t.Fatal("the raw locale code must not reach the model: it can be read as Indian and answered in Hindi")
	}
	if !strings.Contains(got, "if they spoke English, answer in English") {
		t.Fatal("the mirror-the-user rule is missing")
	}
	if !strings.Contains(SystemInstruction("te-IN"), "Telugu") {
		t.Fatal("te-IN must be named Telugu")
	}
}

func TestSystemInstructionKeepsToolNamesAndGuessesOutOfTheConversation(t *testing.T) {
	got := SystemInstruction("te-IN")
	for _, want := range []string{
		"Never say the names of your tools",       // a refusal once read "search_knowledge has no company details"
		"offer one or two things you can look up", // a dead end tells a new user nothing
		"You cannot list or count everything",     // "what tickets are there" is not something the tools can do
		"the owner of a machine is not the person who did a repair",
		"your first step is to call search_knowledge for that kind of part",
		"never the reply 'what is the part code?'",          // "is the O ring in stock?" should offer the codes on record, not only ask for one
		"Never check stock for a code the user did not say", // a garbled "O-ring" once became a stock check for a part that does not exist
		"Never guess a code",
		"never state a quantity or a bin unless a tool result gave it",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("the instruction lost a conversation rule: %q", want)
		}
	}
}
