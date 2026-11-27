package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
)

// TurnRequest is one conversational turn (text or transcribed Live audio).
type TurnRequest struct {
	Text        string `json:"text"`
	Language    string `json:"language"`
	TraceID     string `json:"trace_id"`
	Interrupted bool   `json:"interrupted"`
	Confirm     bool   `json:"confirm"`
	ProposalID  string `json:"proposal_id"`
}

// TurnResponse is the grounded agent reply + evidence/action payload.
type TurnResponse struct {
	TraceID      string `json:"trace_id"`
	Intent       string `json:"intent"`
	Language     string `json:"language"`
	Interrupted  bool   `json:"interrupted"`
	Mode         string `json:"mode"`
	LatencyMS    int64  `json:"latency_ms"`
	SpokenText   string `json:"spoken_text"`
	NeedsConfirm bool   `json:"needs_confirm"`
	Citations    any    `json:"citations,omitempty"`
	GraphPath    any    `json:"graph_path,omitempty"`
	Evidence     any    `json:"evidence,omitempty"`
	Action       any    `json:"action,omitempty"`
}

// Runner executes Knowledge & Decision Agent turns against graph/actions services.
type Runner struct {
	GraphURL     string
	ActionsURL   string
	Mode         string
	ServiceToken string
	HTTP         *http.Client
}

func (r *Runner) client() *http.Client {
	if r.HTTP != nil {
		return r.HTTP
	}
	return http.DefaultClient
}

func ClassifyIntent(text string, confirm bool, proposalID string) string {
	if confirm || proposalID != "" {
		return "confirm_action"
	}
	t := strings.ToLower(text)
	switch {
	case strings.Contains(t, "haan") || strings.Contains(t, "haa") || t == "yes" || strings.Contains(t, "confirm"):
		return "confirm_action"
	case strings.Contains(t, "stock") || strings.Contains(t, "unda") || strings.Contains(t, "inventory") || strings.Contains(t, "bin"):
		return "check_inventory"
	case strings.Contains(t, "work order") || strings.Contains(t, "create cheyy") || strings.Contains(t, "assign"):
		return "propose_work_order"
	case strings.Contains(t, "fix ches") || strings.Contains(t, "learn") || strings.Contains(t, "dictate"):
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
	out := TurnResponse{
		TraceID:     req.TraceID,
		Language:    req.Language,
		Interrupted: req.Interrupted,
		Mode:        r.Mode,
		Intent:      ClassifyIntent(req.Text, req.Confirm, req.ProposalID),
	}

	var err error
	switch out.Intent {
	case "confirm_action":
		err = r.confirm(&out, req)
	case "check_inventory":
		err = r.inventory(&out)
	case "propose_work_order":
		err = r.propose(&out)
	case "capture_fix":
		err = r.captureFix(&out, req.Text)
	default:
		err = r.search(&out, req.Text)
	}
	out.LatencyMS = time.Since(start).Milliseconds()
	return out, err
}

func (r *Runner) search(out *TurnResponse, text string) error {
	body, _ := json.Marshal(map[string]any{"query": text, "top_k": 5})
	resp, err := r.client().Post(r.GraphURL+"/v1/search", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var evidence map[string]any
	_ = json.Unmarshal(raw, &evidence)
	out.Evidence = evidence
	out.GraphPath = evidence["graph_path"]
	out.Citations = evidence["chunks"]
	out.SpokenText = "Gata nela ide fault ki discharge valve seal maarcharu — ticket MT-1042. SOP step 4 prakaram seal SEAL-DV-22 use cheyandi."
	return nil
}

func (r *Runner) inventory(out *TurnResponse) error {
	resp, err := r.client().Get(r.GraphURL + "/v1/inventory/SEAL-DV-22")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var stock map[string]any
	_ = json.Unmarshal(raw, &stock)
	out.Action = stock
	out.SpokenText = fmt.Sprintf("Stores lo %v seals unnayi, bin %v.", stock["qty"], stock["bin"])
	return nil
}

func (r *Runner) propose(out *TurnResponse) error {
	body, _ := json.Marshal(map[string]any{
		"machine_code": "LINE3-COMP",
		"assignee":     "Ravi",
		"due":          "today",
		"description":  "Replace discharge valve seal",
	})
	resp, err := r.client().Post(r.ActionsURL+"/v1/actions/propose", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var prop map[string]any
	_ = json.Unmarshal(raw, &prop)
	out.Action = prop
	out.NeedsConfirm = true
	if rb, ok := prop["read_back"].(string); ok {
		out.SpokenText = "Confirm chestunnanu: " + rb
	} else {
		out.SpokenText = "Confirm chestunnanu: Line 3 compressor seal replacement, Ravi ki assign, today. Create cheyyana?"
	}
	return nil
}

func (r *Runner) confirm(out *TurnResponse, req TurnRequest) error {
	if req.ProposalID == "" {
		return fmt.Errorf("proposal_id required to confirm")
	}
	payload := map[string]any{
		"confirm":         true,
		"proposal_id":     req.ProposalID,
		"idempotency_key": "voice-" + req.TraceID,
		"machine_code":    "LINE3-COMP",
		"assignee":        "Ravi",
		"due":             "today",
		"description":     "Replace discharge valve seal",
	}
	body, _ := json.Marshal(payload)
	resp, err := r.client().Post(r.ActionsURL+"/v1/work-orders", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("confirm failed: %s", string(raw))
	}
	out.Action = json.RawMessage(raw)
	out.SpokenText = "Work order create ayyindi. Graph lo ActionEvent kuda update ayyindi."
	return nil
}

func (r *Runner) captureFix(out *TurnResponse, text string) error {
	body, _ := json.Marshal(map[string]any{
		"machine_code": "LINE3-COMP",
		"fault_name":   "pressure drop",
		"description":  text,
		"technician":   "Ravi",
	})
	httpReq, err := http.NewRequest(http.MethodPost, r.GraphURL+"/v1/fixes", bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if r.ServiceToken != "" {
		httpReq.Header.Set(authz.HeaderServiceToken, r.ServiceToken)
	}
	resp, err := r.client().Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("capture fix failed: %s", string(raw))
	}
	out.Action = json.RawMessage(raw)
	out.SpokenText = "Fix knowledge capture ayyindi — next technician ki useful avutundi."
	return nil
}
