// Package livebridge connects a browser to Gemini Live: it relays microphone PCM and model audio, runs the
// model's function calls through the agent tools, and holds work-order confirmation until the user
// presses Confirm in the console.
//
// Browser protocol (WebSocket subprotocol "rippleops.live.v1"):
//
//	browser -> server  binary: 16 kHz mono PCM16 little-endian microphone frames
//	                   text:   {"type":"text","text":"..."} | {"type":"ui_confirm","proposal_id":"..."} |
//	                           {"type":"ui_discard","proposal_id":"..."} | {"type":"audio_end"} | {"type":"ping"}
//	server -> browser  binary: model audio PCM16 little-endian (rate announced by audio_format)
//	                   text:   ready, audio_format, transcript_in, transcript_out, interrupted, turn_complete,
//	                           tool_call, tool_result, confirm_required, tool_cancelled, go_away, error, closed, pong
package livebridge

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"github.com/rippleops/rippleops/packages/go/agentpolicy"
	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/services/voice/internal/agent"
	"github.com/rippleops/rippleops/services/voice/internal/agentclient"
	"github.com/rippleops/rippleops/services/voice/internal/live"
)

const (
	Subprotocol   = "rippleops.live.v1"
	maxAudioFrame = 64 * 1024
	maxControl    = 4 * 1024
)

// ToolRunner executes model-requested tools (satisfied by *agent.Runner).
type ToolRunner interface {
	CallTool(name string, args map[string]any, tc agent.ToolContext) (map[string]any, error)
}

type Options struct {
	Config         live.Config
	Tools          ToolRunner
	ConfirmMode    string // "ui" (default): hold confirm until the console button is pressed. "voice": trust the spoken yes.
	MaxSessions    int
	MaxPerOrg      int // concurrent sessions for one organisation (default 4)
	MaxDuration    time.Duration
	ConfirmTimeout time.Duration
	Log            *slog.Logger

	// Configured agents. Agents resolves the policy for the signed-in caller; Recorder reports each turn. Both may be nil
	// (no agents configured): then only the default assistant can be used.
	Agents     *agentclient.Resolver
	Memory     *agentclient.MemoryClient // optional: the person's saved preferences
	Recorder   *agentclient.Recorder
	LiveModels []string // models an agent may choose for voice; empty means only the configured model
}

type Bridge struct {
	Options
	active atomic.Int32
	orgMu  sync.Mutex
	byOrg  map[string]int
}

func New(o Options) *Bridge {
	if o.ConfirmMode != "voice" {
		o.ConfirmMode = "ui"
	}
	if o.MaxSessions <= 0 {
		o.MaxSessions = 8
	}
	if o.MaxPerOrg <= 0 {
		o.MaxPerOrg = 4
	}
	if o.MaxDuration <= 0 {
		o.MaxDuration = 15 * time.Minute
	}
	if o.ConfirmTimeout <= 0 {
		o.ConfirmTimeout = 2 * time.Minute
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	return &Bridge{Options: o, byOrg: map[string]int{}}
}

// Status is safe to expose: it never includes the API key.
func (b *Bridge) Status() map[string]any {
	return map[string]any{
		"live_ready":      b.Config.Ready(),
		"missing":         b.Config.Missing(),
		"model":           b.Config.Model,
		"voice":           b.Config.Voice,
		"confirm_mode":    b.ConfirmMode,
		"max_sessions":    b.MaxSessions,
		"active_sessions": b.active.Load(),
		"subprotocol":     Subprotocol,
	}
}

var upgrader = websocket.Upgrader{
	Subprotocols:    []string{Subprotocol},
	ReadBufferSize:  64 * 1024,
	WriteBufferSize: 64 * 1024,
	// The gateway authenticates the caller and enforces the origin allowlist before proxying here.
	CheckOrigin: func(*http.Request) bool { return true },
}

var langRe = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})?$`)

func (b *Bridge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !b.Config.Ready() {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "live_not_configured", "missing": b.Config.Missing()})
		return
	}
	// A configured agent is resolved before anything else, so a caller who may not use it gets a clear refusal,
	// not a half-open voice session.
	var policy *agentpolicy.Policy
	if id := strings.TrimSpace(r.URL.Query().Get("agent")); id != "" {
		if b.Agents == nil {
			http.Error(w, "agents are not configured", http.StatusServiceUnavailable)
			return
		}
		p, err := b.Agents.Policy(r.Context(), authz.BearerToken(r), id, r.Header.Get(authz.HeaderStoreKey))
		switch {
		case errors.Is(err, agentclient.ErrNotAvailable):
			http.Error(w, "agent not available", http.StatusNotFound)
			return
		case errors.Is(err, agentclient.ErrWrongGraph):
			http.Error(w, "this agent works on a different graph from the one selected", http.StatusConflict)
			return
		case err != nil:
			http.Error(w, "agent service unavailable", http.StatusBadGateway)
			return
		}
		policy = p
	}
	// A member who may only read (marked by the gateway) can talk to the assistant but never change anything through it:
	// the same restriction a typed turn gets. Without a write tool a proposal cannot exist, so the console's Confirm button
	// has nothing to confirm either.
	if r.Header.Get(authz.HeaderReadOnly) == "1" {
		policy = agentpolicy.ReadOnly(policy)
	}
	if int(b.active.Add(1)) > b.MaxSessions {
		b.active.Add(-1)
		http.Error(w, "too many live sessions", http.StatusTooManyRequests)
		return
	}
	defer b.active.Add(-1)

	org := r.Header.Get(authz.HeaderOrgID)
	b.orgMu.Lock()
	if b.byOrg[org] >= b.MaxPerOrg {
		b.orgMu.Unlock()
		http.Error(w, "too many live sessions for this organisation", http.StatusTooManyRequests)
		return
	}
	b.byOrg[org]++
	b.orgMu.Unlock()
	defer func() {
		b.orgMu.Lock()
		if b.byOrg[org]--; b.byOrg[org] <= 0 {
			delete(b.byOrg, org)
		}
		b.orgMu.Unlock()
	}()

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	lang := r.URL.Query().Get("lang")
	if !langRe.MatchString(lang) {
		lang = ""
	}
	s := &session{
		b:         b,
		conn:      conn,
		tc:        agent.ToolContext{OrgID: r.Header.Get(authz.HeaderOrgID), StoreKey: r.Header.Get(authz.HeaderStoreKey), UserID: r.Header.Get(authz.HeaderUserID), Language: lang, Policy: policy},
		policy:    policy,
		memory:    b.Memory.Preferences(r.Context(), authz.BearerToken(r)),
		userID:    r.Header.Get(authz.HeaderUserID),
		lang:      lang,
		proposals: map[string]bool{},
		confirms:  map[string]chan bool{},
		done:      map[string]map[string]any{},
		calls:     map[string]context.CancelFunc{},
	}
	s.run()
}

type session struct {
	b    *Bridge
	conn *websocket.Conn
	up   *live.Session
	tc   agent.ToolContext
	lang string

	policy *agentpolicy.Policy // nil is the default assistant
	memory []string            // the person's saved preferences, empty unless they turned memory on
	userID string

	// What was said in the turn in progress, kept only to write one line of run history when it completes.
	runMu        sync.Mutex
	qBuf, aBuf   strings.Builder
	toolsUsed    []string
	runRefused   bool
	runConfirmed bool
	runStart     time.Time

	wmu sync.Mutex
	mu  sync.Mutex // guards the maps below

	proposals map[string]bool // proposal ids issued in THIS session: the only ones confirm may act on
	confirms  map[string]chan bool
	done      map[string]map[string]any // confirmed proposals: a second confirm returns this instead of writing twice
	confirmMu sync.Mutex                // serialises confirm so it runs exactly once per proposal
	calls     map[string]context.CancelFunc

	audioIn, audioOut int64
	rate              int
}

// modelAllowed: an agent may only pick a voice model the operator listed (or the configured one).
func (s *session) modelAllowed(m string) bool {
	if m == s.b.Config.Model {
		return true
	}
	for _, x := range s.b.LiveModels {
		if x == m {
			return true
		}
	}
	return false
}

// noteText and flushRun keep a one-line history of each completed turn. Transcripts can arrive late, so this is
// best effort: it is for review, never for deciding anything.
func (s *session) noteText(in bool, t string) {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	if s.runStart.IsZero() {
		s.runStart = time.Now()
	}
	if in {
		s.qBuf.WriteString(t)
	} else {
		s.aBuf.WriteString(t)
	}
}

func (s *session) noteTool(name string, res map[string]any) {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	if s.runStart.IsZero() {
		s.runStart = time.Now()
	}
	s.toolsUsed = append(s.toolsUsed, name)
	if msg, _ := res["error"].(string); strings.Contains(msg, "not set up") {
		s.runRefused = true
	}
	if res["status"] == "created" {
		s.runConfirmed = true
	}
}

func (s *session) flushRun() {
	s.runMu.Lock()
	q, a, tools, refused, confirmed, start := strings.TrimSpace(s.qBuf.String()), strings.TrimSpace(s.aBuf.String()), s.toolsUsed, s.runRefused, s.runConfirmed, s.runStart
	s.qBuf.Reset()
	s.aBuf.Reset()
	s.toolsUsed, s.runRefused, s.runConfirmed, s.runStart = nil, false, false, time.Time{}
	s.runMu.Unlock()
	if q == "" && a == "" && len(tools) == 0 {
		return
	}
	outcome := "answered"
	switch {
	case refused:
		outcome = "refused"
	case confirmed:
		outcome = "confirmed"
	}
	var ms int64
	if !start.IsZero() {
		ms = time.Since(start).Milliseconds()
	}
	agentID := ""
	if s.policy != nil {
		agentID = s.policy.AgentID
	}
	s.b.Recorder.Record(agentclient.Run{OrgID: s.tc.OrgID, GraphID: agentclient.GraphIDFromStoreKey(s.tc.StoreKey), AgentID: agentID, UserID: s.userID,
		Channel: "voice", Question: q, Answer: a, ToolsUsed: tools, LatencyMS: ms, Outcome: outcome})
}

func (s *session) sendJSON(v map[string]any) {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	_ = s.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_ = s.conn.WriteJSON(v)
}

func (s *session) sendAudio(pcm []byte) {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	_ = s.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_ = s.conn.WriteMessage(websocket.BinaryMessage, pcm)
}

func (s *session) run() {
	log := s.b.Log.With("org", s.tc.OrgID, "lang", s.lang)
	ctx, cancel := context.WithTimeout(context.Background(), s.b.MaxDuration)
	defer cancel()
	defer s.conn.Close()
	s.conn.SetReadLimit(maxAudioFrame)

	cfg := s.b.Config
	if s.policy != nil && s.policy.LiveModel != "" && s.modelAllowed(s.policy.LiveModel) {
		cfg.Model = s.policy.LiveModel
	}
	up, err := live.Dial(ctx, cfg, live.SetupOptions{SystemInstruction: SystemInstructionWithMemory(s.lang, s.policy, s.memory), Functions: FilterDeclarations(Declarations(), s.policy)})
	if err != nil {
		log.Warn("live dial failed", "error", err)
		s.sendJSON(map[string]any{"type": "error", "fatal": true, "message": "Could not reach Gemini Live. Check the API key and model, or use browser speech."})
		return
	}
	s.up = up
	defer up.Close()

	// Wait for setupComplete before telling the browser it may stream audio.
	_ = up.SetReadDeadline(time.Now().Add(15 * time.Second))
	ready := false
	for !ready {
		m, err := up.Read()
		if err != nil {
			log.Warn("live setup failed", "error", err)
			s.sendJSON(map[string]any{"type": "error", "fatal": true, "message": "Gemini Live rejected the session setup. Check GEMINI_LIVE_MODEL and the server logs."})
			return
		}
		ready = m.SetupComplete != nil
	}
	_ = up.SetReadDeadline(time.Time{})
	s.sendJSON(map[string]any{"type": "ready", "model": s.b.Config.Model, "input_rate": 16000, "confirm_mode": s.b.ConfirmMode})
	log.Info("live session started")

	done := make(chan struct{})
	go func() {
		defer close(done)
		s.pumpUpstream(ctx)
	}()
	go func() { // unblock both readers on timeout or when either side ends
		select {
		case <-ctx.Done():
			s.sendJSON(map[string]any{"type": "closed", "reason": "session time limit reached"})
		case <-done:
		}
		_ = s.conn.Close()
		_ = up.Close()
	}()
	s.pumpBrowser(ctx)
	cancel()
	<-done
	log.Info("live session ended", "audio_in_bytes", atomic.LoadInt64(&s.audioIn), "audio_out_bytes", atomic.LoadInt64(&s.audioOut))
}

type control struct {
	Type       string `json:"type"`
	Text       string `json:"text"`
	ProposalID string `json:"proposal_id"`
}

func (s *session) pumpBrowser(ctx context.Context) {
	for {
		_ = s.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		mt, data, err := s.conn.ReadMessage()
		if err != nil {
			return
		}
		switch mt {
		case websocket.BinaryMessage:
			if len(data) == 0 || len(data)%2 != 0 {
				continue // PCM16 frames are whole samples
			}
			atomic.AddInt64(&s.audioIn, int64(len(data)))
			if err := s.up.SendAudio(data); err != nil {
				return
			}
		case websocket.TextMessage:
			if len(data) > maxControl {
				continue
			}
			var c control
			if json.Unmarshal(data, &c) != nil {
				continue
			}
			switch c.Type {
			case "text":
				if t := strings.TrimSpace(c.Text); t != "" {
					_ = s.up.SendText(t)
				}
			case "audio_end":
				_ = s.up.AudioStreamEnd()
			case "ui_confirm":
				s.uiDecision(c.ProposalID, true)
			case "ui_discard":
				s.uiDecision(c.ProposalID, false)
			case "ping":
				s.sendJSON(map[string]any{"type": "pong"})
			}
		}
	}
}

func (s *session) pumpUpstream(ctx context.Context) {
	for {
		m, err := s.up.Read()
		if err != nil {
			if ctx.Err() == nil {
				s.sendJSON(map[string]any{"type": "error", "fatal": true, "message": "The Gemini Live connection ended."})
			}
			return
		}
		if c := m.ServerContent; c != nil {
			if c.ModelTurn != nil {
				for _, p := range c.ModelTurn.Parts {
					if p.InlineData == nil || !strings.HasPrefix(p.InlineData.MimeType, "audio/") {
						continue
					}
					pcm, err := base64.StdEncoding.DecodeString(p.InlineData.Data)
					if err != nil || len(pcm) == 0 {
						continue
					}
					if rate := live.OutputRate(p.InlineData.MimeType); rate != s.rate {
						s.rate = rate
						s.sendJSON(map[string]any{"type": "audio_format", "rate": rate})
					}
					atomic.AddInt64(&s.audioOut, int64(len(pcm)))
					s.sendAudio(pcm)
				}
			}
			if t := c.InputTranscription; t != nil && t.Text != "" {
				s.noteText(true, t.Text)
				s.sendJSON(map[string]any{"type": "transcript_in", "text": t.Text})
			}
			if t := c.OutputTranscription; t != nil && t.Text != "" {
				s.noteText(false, t.Text)
				s.sendJSON(map[string]any{"type": "transcript_out", "text": t.Text})
			}
			if c.Interrupted {
				s.sendJSON(map[string]any{"type": "interrupted"})
			}
			if c.TurnComplete {
				s.sendJSON(map[string]any{"type": "turn_complete"})
				s.flushRun()
			}
		}
		if t := m.InputTranscription; t != nil && t.Text != "" {
			s.noteText(true, t.Text)
			s.sendJSON(map[string]any{"type": "transcript_in", "text": t.Text})
		}
		if t := m.OutputTranscription; t != nil && t.Text != "" {
			s.noteText(false, t.Text)
			s.sendJSON(map[string]any{"type": "transcript_out", "text": t.Text})
		}
		if m.ToolCall != nil {
			for _, fc := range m.ToolCall.FunctionCalls {
				go s.handleToolCall(ctx, fc)
			}
		}
		if m.ToolCallCancellation != nil {
			s.mu.Lock()
			for _, id := range m.ToolCallCancellation.IDs {
				if cancel, ok := s.calls[id]; ok {
					cancel()
				}
			}
			s.mu.Unlock()
			s.sendJSON(map[string]any{"type": "tool_cancelled", "ids": m.ToolCallCancellation.IDs})
		}
		if m.GoAway != nil {
			s.sendJSON(map[string]any{"type": "go_away", "time_left": m.GoAway.TimeLeft})
		}
	}
}

func (s *session) handleToolCall(ctx context.Context, fc live.FunctionCall) {
	callCtx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	s.calls[fc.ID] = cancel
	s.mu.Unlock()
	defer func() {
		cancel()
		s.mu.Lock()
		delete(s.calls, fc.ID)
		s.mu.Unlock()
	}()

	s.sendJSON(map[string]any{"type": "tool_call", "id": fc.ID, "name": fc.Name, "args": fc.Args})
	start := time.Now()
	var result map[string]any
	if perm := agent.ToolPermission(fc.Name); !s.policy.Allows(perm) {
		// The model was never shown this tool, so this is a made-up call. Refuse it before any confirmation flow starts.
		result = map[string]any{"error": agentpolicy.Refusal(s.policy.Name, perm)}
	} else if fc.Name == "confirm_and_execute" {
		result = s.confirmFlow(callCtx, fc)
	} else {
		r, err := s.b.Tools.CallTool(fc.Name, fc.Args, s.tc)
		if err != nil {
			r = map[string]any{"error": err.Error()}
		}
		result = r
	}
	if callCtx.Err() != nil && ctx.Err() == nil {
		return // the model cancelled this call (user interrupted): it no longer expects a response
	}
	s.noteTool(fc.Name, result)
	if fc.Name == "propose_action" {
		if id, _ := result["proposal_id"].(string); id != "" {
			s.mu.Lock()
			s.proposals[id] = true
			s.mu.Unlock()
		}
	}
	s.sendJSON(map[string]any{"type": "tool_result", "id": fc.ID, "name": fc.Name, "ms": time.Since(start).Milliseconds(), "result": result})
	if err := s.up.SendToolResponse([]live.ToolResponse{{ID: fc.ID, Name: fc.Name, Response: result}}); err != nil {
		s.b.Log.Warn("tool response not delivered", "tool", fc.Name, "error", err)
	}
}

// runConfirm creates the work order at most once per proposal, whoever asks first: the model after the
// user's yes, or the console button. A repeat gets the original result instead of a second write.
func (s *session) runConfirm(pid string) map[string]any {
	s.confirmMu.Lock()
	defer s.confirmMu.Unlock()
	s.mu.Lock()
	prev, ok := s.done[pid]
	s.mu.Unlock()
	if ok {
		return prev
	}
	res, err := s.b.Tools.CallTool("confirm_and_execute", map[string]any{"proposal_id": pid}, s.tc)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	if res["status"] == "created" {
		s.mu.Lock()
		s.done[pid] = res
		s.mu.Unlock()
	}
	return res
}

// confirmFlow enforces the write rules in code, whatever the model says:
// the proposal must have been issued in this session, and in "ui" mode the user must press Confirm.
func (s *session) confirmFlow(ctx context.Context, fc live.FunctionCall) map[string]any {
	pid, _ := fc.Args["proposal_id"].(string)
	s.mu.Lock()
	known := s.proposals[pid]
	prev, already := s.done[pid]
	s.mu.Unlock()
	if !known {
		return map[string]any{"error": "unknown proposal_id: call propose_action first and use the proposal_id it returns"}
	}
	if already {
		return prev // the console already created it
	}
	if s.b.ConfirmMode == "ui" {
		ch := make(chan bool, 1)
		s.mu.Lock()
		s.confirms[pid] = ch
		s.mu.Unlock()
		defer func() {
			s.mu.Lock()
			delete(s.confirms, pid)
			s.mu.Unlock()
		}()
		s.sendJSON(map[string]any{"type": "confirm_required", "proposal_id": pid})
		select {
		case ok := <-ch:
			if !ok {
				return map[string]any{"status": "rejected_by_user", "message": "The user declined in the console. Do not create the work order."}
			}
		case <-time.After(s.b.ConfirmTimeout):
			return map[string]any{"status": "timed_out", "message": "The user did not confirm in the console in time. The work order was not created."}
		case <-ctx.Done():
			return map[string]any{"status": "cancelled"}
		}
	}
	return s.runConfirm(pid)
}

// uiDecision handles the console's Confirm / Discard buttons.
func (s *session) uiDecision(pid string, ok bool) {
	s.mu.Lock()
	known := s.proposals[pid]
	ch := s.confirms[pid]
	s.mu.Unlock()
	if !known {
		s.sendJSON(map[string]any{"type": "error", "fatal": false, "message": "That work order was not proposed in this voice session. Confirm it from the conversation instead."})
		return
	}
	if ch != nil { // the model is waiting for this decision
		select {
		case ch <- ok:
		default:
		}
		return
	}
	if !ok {
		return
	}
	// The user pressed Confirm and no model call is waiting (they were faster than the model, or it never asked).
	// The console button is authoritative, so create the order now and tell the model what happened.
	go s.executeFromUI(pid)
}

func (s *session) executeFromUI(pid string) {
	id := "ui-" + pid
	s.sendJSON(map[string]any{"type": "tool_call", "id": id, "name": "confirm_and_execute", "args": map[string]any{"proposal_id": pid, "source": "console"}})
	start := time.Now()
	res := s.runConfirm(pid)
	s.sendJSON(map[string]any{"type": "tool_result", "id": id, "name": "confirm_and_execute", "ms": time.Since(start).Milliseconds(), "result": res})
	out, _ := json.Marshal(res)
	_ = s.up.SendText("The user confirmed work order proposal " + pid + " in the console. Result: " + string(out) + ". Tell the user the outcome in one short sentence and do not call confirm_and_execute again.")
}
