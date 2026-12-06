package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/rippleops/rippleops/packages/go/agentpolicy"
	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/services/voice/internal/llm"
)

// TurnRequest is one conversational turn (text or transcribed Live audio).
type TurnRequest struct {
	Text        string `json:"text"`
	Language    string `json:"language"`
	TraceID     string `json:"trace_id"`
	Interrupted bool   `json:"interrupted"`
	Confirm     bool   `json:"confirm"`
	ProposalID  string `json:"proposal_id"`
	OrgID       string `json:"org_id,omitempty"`    // tenant — set from X-RippleOps-Org
	StoreKey    string `json:"store_key,omitempty"` // Relate dir — set from X-RippleOps-Store-Key
	AgentID     string `json:"agent_id,omitempty"`  // the configured agent this turn is for; empty is the default assistant
	// UserID is the signed-in person, from the gateway's header; never read from the body. Proposals record it so a
	// person can be shown their own work orders.
	UserID string `json:"-"`

	// Policy is what that agent may do. It is filled in by the server after the auth service has approved the caller,
	// never read from the request body.
	Policy *agentpolicy.Policy `json:"-"`
	// Memory is what the person chose to let the assistant remember (their preferences). Filled in by the server.
	Memory []string `json:"-"`
}

// TurnResponse is the grounded agent reply + evidence/action payload.
type TurnResponse struct {
	TraceID      string      `json:"trace_id"`
	Intent       string      `json:"intent"`
	Language     string      `json:"language"`
	Interrupted  bool        `json:"interrupted"`
	Mode         string      `json:"mode"`
	LatencyMS    int64       `json:"latency_ms"`
	IntentMS     int64       `json:"intent_ms"`
	RetrieveMS   int64       `json:"retrieve_ms,omitempty"`
	SpeakMS      int64       `json:"speak_ms,omitempty"`
	CacheHit     bool        `json:"cache_hit,omitempty"`
	SpokenText   string      `json:"spoken_text"`
	NeedsConfirm bool        `json:"needs_confirm"`
	Citations    any         `json:"citations,omitempty"`
	GraphPath    any         `json:"graph_path,omitempty"`
	Evidence     any         `json:"evidence,omitempty"`
	Action       any         `json:"action,omitempty"`
	Decision     any         `json:"decision,omitempty"` // Ripple Trace from Context Loader
	LLMUsed      bool        `json:"llm_used,omitempty"`
	IntentSource string      `json:"intent_source,omitempty"` // rules|llm|fast
	Trace        []TraceStep `json:"trace,omitempty"`
	Conflicts    []any       `json:"conflicts,omitempty"` // unresolved claim contradictions on the subject
	Blocked      bool        `json:"blocked,omitempty"`   // confirm refused until conflicts are resolved
	AgentID      string      `json:"agent_id,omitempty"`
	AgentName    string      `json:"agent_name,omitempty"`
	Refused      bool        `json:"refused,omitempty"` // the agent is not set up for what was asked
}

// TraceStep is one measured step of a turn, shown in the console's agent trace.
type TraceStep struct {
	Name   string `json:"name"`
	MS     int64  `json:"ms"`
	Detail string `json:"detail,omitempty"`
}

// Runner executes Knowledge & Decision Agent turns against graph/actions services.
type Runner struct {
	GraphURL     string
	ActionsURL   string
	FastURL      string // optional rippleops-fast for intent pre-classify
	Mode         string
	ServiceToken string
	HTTP         *http.Client
	LLM          *llm.Client
	UseLLM       bool // RIPPLEOPS_VOICE_LLM=on
}

func (r *Runner) client() *http.Client {
	if r.HTTP != nil {
		return r.HTTP
	}
	return &http.Client{Timeout: 60 * time.Second}
}

func (r *Runner) setTenant(req *http.Request, orgID, storeKey string) {
	if orgID != "" {
		req.Header.Set(authz.HeaderOrgID, orgID)
	}
	if storeKey != "" {
		req.Header.Set(authz.HeaderStoreKey, storeKey)
	} else if orgID != "" {
		req.Header.Set(authz.HeaderStoreKey, orgID)
	}
}

func (r *Runner) setServiceAuth(req *http.Request) {
	if r.ServiceToken != "" {
		req.Header.Set(authz.HeaderServiceToken, r.ServiceToken)
	}
}

func ClassifyIntent(text string, confirm bool, proposalID string) string {
	if confirm || proposalID != "" {
		return "confirm_action"
	}
	t := strings.ToLower(strings.TrimSpace(text))
	if t == "" {
		return "search_knowledge"
	}
	switch {
	// Word-boundary confirm — avoid "haa" matching inside shaadi/mahaan.
	case t == "haan" || t == "haa" || t == "haan confirm" || t == "yes" || t == "y" ||
		t == "confirm" || strings.HasPrefix(t, "haan ") || strings.HasPrefix(t, "yes ") ||
		strings.HasPrefix(t, "confirm "):
		return "confirm_action"
	case strings.Contains(t, "stock") || strings.Contains(t, "unda") || strings.Contains(t, "inventory") ||
		(strings.Contains(t, "bin") && (strings.Contains(t, "seal") || strings.Contains(t, "spare") || strings.Contains(t, "qty"))):
		return "check_inventory"
	case strings.Contains(t, "work order") || strings.Contains(t, "create cheyy") ||
		strings.Contains(t, "assign to") || strings.Contains(t, " ki assign"):
		return "propose_work_order"
	case strings.Contains(t, "learn this") || strings.Contains(t, "learn:") || strings.Contains(t, "dictate") ||
		strings.Contains(t, "fix cheyy") || strings.HasPrefix(t, "fix "):
		return "capture_fix"
	default:
		return "search_knowledge"
	}
}

func (r *Runner) Handle(req TurnRequest) (TurnResponse, error) {
	start := time.Now()
	if req.TraceID == "" {
		req.TraceID = time.Now().UTC().Format("20060102T150405.000")
	}
	if req.Language == "" {
		req.Language = "te-IN"
	}
	intentStart := time.Now()
	intent, source := r.resolveIntent(req)
	intentMS := time.Since(intentStart).Milliseconds()
	out := TurnResponse{
		TraceID:      req.TraceID,
		Language:     req.Language,
		Interrupted:  req.Interrupted,
		Mode:         r.Mode,
		Intent:       intent,
		IntentSource: source,
		IntentMS:     intentMS,
	}

	if req.Policy != nil {
		out.AgentID, out.AgentName = req.Policy.AgentID, req.Policy.Name
	}
	// An agent only does what it was given tools for. Checking here, before any tool runs, means a refused request
	// has no side effect at all. Confirming a work order needs the same permission as proposing one.
	if tool, ok := agentpolicy.ToolForIntent(out.Intent); ok && !req.Policy.Allows(tool) {
		out.Refused = true
		out.SpokenText = agentpolicy.Refusal(req.Policy.Name, tool)
		out.LatencyMS = elapsedMS(start)
		out.Trace = buildTrace(req, out)
		return out, nil
	}

	var err error
	switch out.Intent {
	case "confirm_action":
		err = r.confirm(&out, req)
	case "check_inventory":
		err = r.inventory(&out, req, r.resolveSlots(req))
	case "propose_work_order":
		err = r.propose(&out, req, r.resolveSlots(req))
	case "capture_fix":
		err = r.captureFix(&out, req, r.resolveSlots(req))
	default:
		err = r.search(&out, req)
	}
	out.LatencyMS = elapsedMS(start)
	out.Trace = buildTrace(req, out)
	return out, err
}

func (r *Runner) resolveIntent(req TurnRequest) (string, string) {
	if req.Confirm || req.ProposalID != "" {
		return "confirm_action", "rules"
	}
	// 1) Rust fast-path (microseconds) when configured
	if r.FastURL != "" {
		if intent, ok := r.fastIntent(req.Text); ok {
			return intent, "fast"
		}
	}
	// 2) Rules are enough for clear phrases — skip LLM round-trip
	ruled := ClassifyIntent(req.Text, false, "")
	ambiguous := ruled == "search_knowledge" && len(strings.Fields(req.Text)) >= 4
	// RIPPLEOPS_VOICE_LLM_INTENT=off keeps the rules (one model call per answer instead of two: quota and ~2 s saved).
	if r.UseLLM && r.LLM != nil && r.LLM.Enabled() && ambiguous && os.Getenv("RIPPLEOPS_VOICE_LLM_INTENT") != "off" {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if intent, err := r.LLM.ClassifyIntentLLM(ctx, req.Text, req.Language); err == nil {
			return intent, "llm"
		}
	}
	return ruled, "rules"
}

func (r *Runner) fastIntent(text string) (string, bool) {
	body, _ := json.Marshal(map[string]string{"text": text})
	resp, err := r.client().Post(strings.TrimRight(r.FastURL, "/")+"/v1/voice/intent", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", false
	}
	var out struct {
		Intent string `json:"intent"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || out.Intent == "" {
		return "", false
	}
	return out.Intent, true
}

func (r *Runner) resolveSlots(req TurnRequest) llm.SlotResult {
	// Prefer IDs/names grounded in the utterance; fill gaps with plant defaults.
	slots := applySlotDefaults(ExtractSlotsFromText(req.Text))
	if !(r.UseLLM && r.LLM != nil && r.LLM.Enabled()) {
		return slots
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	llmSlots, err := r.LLM.ExtractSlots(ctx, req.Text, req.Language)
	if err != nil {
		return slots
	}
	if llmSlots.MachineCode != "" {
		slots.MachineCode = llmSlots.MachineCode
	}
	if llmSlots.PartCode != "" {
		slots.PartCode = llmSlots.PartCode
	}
	if llmSlots.Assignee != "" {
		slots.Assignee = llmSlots.Assignee
	}
	if llmSlots.Due != "" {
		slots.Due = llmSlots.Due
	}
	if llmSlots.Fault != "" {
		slots.Fault = llmSlots.Fault
	}
	return slots
}

func (r *Runner) search(out *TurnResponse, req TurnRequest) error {
	retrieveStart := time.Now()
	body, _ := json.Marshal(map[string]any{"query": req.Text, "top_k": 5, "language": req.Language})
	httpReq, err := http.NewRequest(http.MethodPost, r.GraphURL+"/v1/search", bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	r.setTenant(httpReq, req.OrgID, req.StoreKey)
	ctx, cancel := context.WithTimeout(context.Background(), searchTimeout())
	defer cancel()
	httpReq = httpReq.WithContext(ctx)
	resp, err := r.client().Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("search failed: %s", string(raw))
	}
	var evidence map[string]any
	_ = json.Unmarshal(raw, &evidence)
	out.RetrieveMS = elapsedMS(retrieveStart)
	if hit, ok := evidence["cache_hit"].(bool); ok {
		out.CacheHit = hit
	}
	out.Evidence = evidence
	out.GraphPath = evidence["graph_path"]
	out.Citations = evidence["chunks"]
	if d, ok := evidence["decision"]; ok {
		out.Decision = d
	}

	speakStart := time.Now()
	fallback := speakFromEvidence(req.Language, evidence)
	out.SpokenText = fallback
	// Default: template speak (honest latency). Opt-in Flash polish with RIPPLEOPS_VOICE_LLM_SPEAK=on. An agent with
	// instructions always asks the model to answer the way it was told to (and falls back to the template if that fails).
	instructions := ""
	if req.Policy != nil {
		instructions = strings.TrimSpace(req.Policy.Instructions)
	}
	instructions = withMemory(instructions, req.Memory)
	agentSpeaks := instructions != ""
	if r.UseLLM && r.LLM != nil && r.LLM.Enabled() && (agentSpeaks || os.Getenv("RIPPLEOPS_VOICE_LLM_SPEAK") == "on") {
		// The model client has its own timeout (RIPPLEOPS_VOICE_LLM_TIMEOUT_MS); a fixed 2 s here cut current models off.
		sctx, scancel := context.WithTimeout(context.Background(), r.LLM.Timeout+500*time.Millisecond)
		defer scancel()
		var polished string
		var err error
		if agentSpeaks {
			c := r.LLM
			if req.Policy != nil {
				c = c.WithModel(req.Policy.TextModel)
			}
			polished, err = c.SpeakAsAgent(sctx, instructions, req.Language, evidence, fallback)
		} else {
			polished, err = r.LLM.SpeakFromEvidenceLLM(sctx, req.Language, req.Text, evidence, fallback)
		}
		if err == nil {
			out.SpokenText = polished
			out.LLMUsed = true
		} else {
			// Falling back is right, but silently hid a retired model for weeks: say so in the log.
			slog.Warn("answer model failed, used the template answer", "error", err)
		}
	}
	out.SpeakMS = time.Since(speakStart).Milliseconds()
	return nil
}

func searchTimeout() time.Duration {
	if v := os.Getenv("RIPPLEOPS_SEARCH_TIMEOUT_MS"); v != "" {
		if ms, err := time.ParseDuration(v + "ms"); err == nil && ms > 0 {
			return ms
		}
	}
	return 300 * time.Millisecond
}

// elapsedMS returns elapsed milliseconds with a 1ms floor when work completed (sub-ms clocks).
func elapsedMS(start time.Time) int64 {
	ms := time.Since(start).Milliseconds()
	if ms <= 0 {
		return 1
	}
	return ms
}

// Prefetch warms the org semantic cache from a Live partial transcript (non-blocking caller).
func (r *Runner) Prefetch(orgID, query string) {
	query = strings.TrimSpace(query)
	if query == "" || len(strings.Fields(query)) < 2 {
		return
	}
	body, _ := json.Marshal(map[string]any{"query": query, "top_k": 5})
	httpReq, err := http.NewRequest(http.MethodPost, r.GraphURL+"/v1/search/prefetch", bytes.NewReader(body))
	if err != nil {
		return
	}
	httpReq.Header.Set("Content-Type", "application/json")
	r.setTenant(httpReq, orgID, "")
	ctx, cancel := context.WithTimeout(context.Background(), searchTimeout())
	defer cancel()
	httpReq = httpReq.WithContext(ctx)
	resp, err := r.client().Do(httpReq)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
}

func (r *Runner) inventory(out *TurnResponse, req TurnRequest, slots llm.SlotResult) error {
	part := slots.PartCode
	if part == "" {
		part = "SEAL-DV-22"
	}
	httpReq, err := http.NewRequest(http.MethodGet, r.GraphURL+"/v1/inventory/"+part, nil)
	if err != nil {
		return err
	}
	r.setTenant(httpReq, req.OrgID, req.StoreKey)
	resp, err := r.client().Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("inventory failed: %s", string(raw))
	}
	var stock map[string]any
	_ = json.Unmarshal(raw, &stock)
	out.Action = stock
	out.SpokenText = speakInventory(req.Language, stock)
	return nil
}

func (r *Runner) propose(out *TurnResponse, req TurnRequest, slots llm.SlotResult) error {
	return r.proposeWith(out, req, slots, "Replace discharge valve seal")
}

func (r *Runner) proposeWith(out *TurnResponse, req TurnRequest, slots llm.SlotResult, description string) error {
	body, _ := json.Marshal(map[string]any{
		"machine_code": slots.MachineCode,
		"assignee":     slots.Assignee,
		"due":          slots.Due,
		"description":  description,
	})
	httpReq, err := http.NewRequest(http.MethodPost, r.ActionsURL+"/v1/actions/propose", bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	r.setTenant(httpReq, req.OrgID, req.StoreKey)
	if req.UserID != "" {
		httpReq.Header.Set(authz.HeaderUserID, req.UserID)
	}
	r.setServiceAuth(httpReq)
	resp, err := r.client().Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("propose failed: %s", string(raw))
	}
	var prop map[string]any
	_ = json.Unmarshal(raw, &prop)
	out.Action = prop
	out.NeedsConfirm = true
	rb, _ := prop["read_back"].(string)
	if rb == "" {
		rb = fmt.Sprintf("Create work order for %s, assign to %s, due %s. Confirm?", slots.MachineCode, slots.Assignee, slots.Due)
	}
	out.SpokenText = speakPropose(req.Language, rb)
	if warn, _ := prop["conflict_warning"].(bool); warn {
		out.Conflicts = asAnySlice(prop["conflicts"])
		out.SpokenText += " " + localized(req.Language, "conflict_warning", nil)
	}
	return nil
}

func (r *Runner) confirm(out *TurnResponse, req TurnRequest) error {
	if req.ProposalID == "" {
		// Soft clarify — "Haan" without a pending proposal must not 502 the turn.
		out.NeedsConfirm = true
		out.SpokenText = speakConfirmClarify(req.Language)
		return nil
	}
	payload := map[string]any{
		"confirm":         true,
		"proposal_id":     req.ProposalID,
		"idempotency_key": "voice-" + req.TraceID,
	}
	body, _ := json.Marshal(payload)
	httpReq, err := http.NewRequest(http.MethodPost, r.ActionsURL+"/v1/work-orders", bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	r.setTenant(httpReq, req.OrgID, req.StoreKey)
	r.setServiceAuth(httpReq)
	resp, err := r.client().Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusConflict {
		var blocked struct {
			Error     string `json:"error"`
			Conflicts []any  `json:"conflicts"`
		}
		if json.Unmarshal(raw, &blocked) == nil && blocked.Error == "unresolved_contradictions" {
			// Not a failure: the proposal stays pending until an operator resolves the conflict.
			out.Blocked = true
			out.NeedsConfirm = true
			out.Conflicts = blocked.Conflicts
			out.SpokenText = localized(req.Language, "conflict_blocked", nil)
			return nil
		}
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("confirm failed: %s", string(raw))
	}
	var wo map[string]any
	_ = json.Unmarshal(raw, &wo)
	out.Action = wo
	out.SpokenText = speakConfirm(req.Language, wo)
	return nil
}

func (r *Runner) captureFix(out *TurnResponse, req TurnRequest, slots llm.SlotResult) error {
	body, _ := json.Marshal(map[string]any{
		"machine_code": slots.MachineCode,
		"fault_name":   slots.Fault,
		"description":  req.Text,
		"technician":   slots.Assignee,
	})
	httpReq, err := http.NewRequest(http.MethodPost, r.GraphURL+"/v1/fixes", bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if r.ServiceToken != "" {
		httpReq.Header.Set(authz.HeaderServiceToken, r.ServiceToken)
	}
	r.setTenant(httpReq, req.OrgID, req.StoreKey)
	resp, err := r.client().Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("capture fix failed: %s", string(raw))
	}
	var n map[string]any
	_ = json.Unmarshal(raw, &n)
	out.Action = n
	out.SpokenText = speakFix(req.Language, n)
	return nil
}
