package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"sync"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/packages/go/safe"
	"github.com/rippleops/rippleops/packages/go/trace"
	"github.com/rippleops/rippleops/services/actions/internal/exec"
)

const (
	statusProposed        = "PROPOSED"
	statusExecuting       = "EXECUTING"
	statusSucceeded       = "SUCCEEDED"
	statusFailed          = "FAILED"
	statusUnknownOutcome  = "UNKNOWN_OUTCOME"
	statusCompensationReq = "COMPENSATION_REQUIRED"
)

type proposal struct {
	ID             string `json:"id"`
	OrgID          string `json:"org_id"`
	MachineCode    string `json:"machine_code"`
	Assignee       string `json:"assignee"`
	Due            string `json:"due"`
	Description    string `json:"description"`
	Confirmed      bool   `json:"confirmed"`
	Status         string `json:"status,omitempty"`
	IdempotencyKey string `json:"idempotency_key,omitempty"`
	ExternalID     string `json:"external_id,omitempty"`
	LastError      string `json:"last_error,omitempty"`
	CreatedAt      string `json:"created_at,omitempty"`
	// ProposedBy is the signed-in person who asked for it, from the gateway's header (never from the body).
	ProposedBy string `json:"proposed_by,omitempty"`
}

// headerOwnOnly is set by the gateway when the caller may see only their own proposals.
const headerOwnOnly = "X-RippleOps-Own-Only"

type workOrderReq struct {
	MachineCode    string `json:"machine_code"`
	Assignee       string `json:"assignee"`
	Due            string `json:"due"`
	Description    string `json:"description"`
	IdempotencyKey string `json:"idempotency_key"`
	ProposalID     string `json:"proposal_id"`
	Confirm        bool   `json:"confirm"`
}

// Server is the actions microservice (Exec Factory: propose → confirm → graph WO).
type Server struct {
	GraphURL     string
	ServiceToken string
	JWTSecret    string
	Log          *slog.Logger
	HTTP         *http.Client
	Store        ProposalStore
	Exec         *exec.Factory

	mu  sync.Mutex
	seq int
}

func NewServer(graphURL, serviceToken, jwtSecret string, log *slog.Logger) *Server {
	return NewServerWithStore(graphURL, serviceToken, jwtSecret, log, newMemoryStore())
}

func NewServerWithStore(graphURL, serviceToken, jwtSecret string, log *slog.Logger, store ProposalStore) *Server {
	if log == nil {
		log = slog.Default()
	}
	if store == nil {
		store = newMemoryStore()
	}
	return &Server{
		GraphURL:     graphURL,
		ServiceToken: serviceToken,
		JWTSecret:    jwtSecret,
		Log:          log,
		HTTP:         &http.Client{Timeout: 30 * time.Second},
		Store:        store,
		Exec:         exec.New(trace.NewRing(512)),
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		traceN := 0
		if s.Exec != nil && s.Exec.Trace != nil {
			traceN = s.Exec.Trace.Len()
		}
		writeJSON(w, map[string]any{
			"status": "ok", "service": "actions", "role": "exec_factory",
			"proposals": s.Store.Count(), "trace_events": traceN,
		})
	})
	mux.HandleFunc("GET /v1/actions/tools", func(w http.ResponseWriter, r *http.Request) {
		if s.Exec == nil {
			writeJSON(w, map[string]any{"tools": []any{}})
			return
		}
		writeJSON(w, map[string]any{"tools": s.Exec.List()})
	})
	mux.HandleFunc("GET /v1/actions/trace", func(w http.ResponseWriter, r *http.Request) {
		if s.Exec == nil || s.Exec.Trace == nil {
			writeJSON(w, map[string]any{"events": []any{}})
			return
		}
		// The ring is shared by every organisation; return only this one's events, and nothing without an org.
		orgID := requestOrg(r)
		events := []trace.Event{}
		if orgID != "" {
			for _, e := range s.Exec.Trace.Recent(512) {
				if e.OrgID == orgID {
					events = append(events, e)
				}
			}
			if len(events) > 50 {
				events = events[len(events)-50:]
			}
		}
		writeJSON(w, map[string]any{"events": events})
	})
	mux.HandleFunc("POST /v1/actions/propose", safe.ServiceOrJWT(s.ServiceToken, s.JWTSecret, s.propose))
	mux.HandleFunc("POST /v1/work-orders", safe.ServiceOrJWT(s.ServiceToken, s.JWTSecret, s.confirmWO))
	mux.HandleFunc("GET /v1/actions/proposals", safe.ServiceOrJWT(s.ServiceToken, s.JWTSecret, s.listProposals))
	mux.HandleFunc("GET /v1/actions/proposals/{id}", safe.ServiceOrJWT(s.ServiceToken, s.JWTSecret, s.getProposal))
	mux.HandleFunc("POST /v1/actions/proposals/{id}/reconcile", safe.ServiceOrJWT(s.ServiceToken, s.JWTSecret, s.reconcileProposal))
	return mux
}

// listProposals returns this organisation's proposals, newest first. An unknown organisation gets nothing, never everything.
func (s *Server) listProposals(w http.ResponseWriter, r *http.Request) {
	orgID := requestOrg(r)
	if orgID == "" {
		http.Error(w, "X-RippleOps-Org required", http.StatusBadRequest)
		return
	}
	all := s.Store.List(orgID)
	if r.Header.Get(headerOwnOnly) == "1" {
		// Someone without activity_view sees only what they asked for. With no signed-in person there is nothing of
		// theirs, so the list is empty rather than everyone's.
		me := r.Header.Get(authz.HeaderUserID)
		mine := all[:0:0]
		for _, p := range all {
			if me != "" && p.ProposedBy == me {
				mine = append(mine, p)
			}
		}
		all = mine
	}
	q, err := parseListQuery(r.URL.Query())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, filterProposals(all, q))
}

func (s *Server) getProposal(w http.ResponseWriter, r *http.Request) {
	orgID := requestOrg(r)
	p, ok := s.Store.Get(r.PathValue("id"))
	if !ok {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if p.OrgID != "" && orgID != "" && p.OrgID != orgID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if r.Header.Get(headerOwnOnly) == "1" {
		if me := r.Header.Get(authz.HeaderUserID); me == "" || p.ProposedBy != me {
			http.Error(w, "not found", http.StatusNotFound) // someone else's proposal is hidden, not forbidden
			return
		}
	}
	writeJSON(w, map[string]any{"proposal": p})
}

func (s *Server) reconcileProposal(w http.ResponseWriter, r *http.Request) {
	orgID := requestOrg(r)
	id := r.PathValue("id")
	p, ok := s.Store.Get(id)
	if !ok {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if p.OrgID != "" && orgID != "" && p.OrgID != orgID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var body struct {
		Outcome    string `json:"outcome"` // SUCCEEDED | FAILED | COMPENSATION_REQUIRED
		ExternalID string `json:"external_id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	switch body.Outcome {
	case statusSucceeded:
		_ = s.Store.Patch(id, func(pr *proposal) {
			pr.Status = statusSucceeded
			pr.Confirmed = true
			pr.ExternalID = body.ExternalID
			pr.LastError = ""
		})
	case statusFailed:
		_ = s.Store.Patch(id, func(pr *proposal) {
			pr.Status = statusFailed
			pr.Confirmed = false
			pr.LastError = "reconciled as failed"
		})
	case statusCompensationReq:
		_ = s.Store.Patch(id, func(pr *proposal) {
			pr.Status = statusCompensationReq
			pr.LastError = "compensation required"
		})
	default:
		http.Error(w, "outcome must be SUCCEEDED, FAILED, or COMPENSATION_REQUIRED", http.StatusBadRequest)
		return
	}
	p, _ = s.Store.Get(id)
	if s.Exec != nil {
		s.Exec.Record("reconcile", orgID, id, exec.ToolConfirmWO, map[string]any{"outcome": body.Outcome})
	}
	writeJSON(w, map[string]any{"proposal": p, "reconciled": true})
}

func (s *Server) propose(w http.ResponseWriter, r *http.Request) {
	orgID := requestOrg(r)
	if orgID == "" {
		http.Error(w, "X-RippleOps-Org required", http.StatusBadRequest)
		return
	}
	var p proposal
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	s.seq++
	p.ID = "prop-" + time.Now().Format("150405") + "-" + itoa(s.seq)
	s.mu.Unlock()
	p.OrgID = orgID
	p.ProposedBy = r.Header.Get(authz.HeaderUserID)
	p.Confirmed = false
	p.Status = statusProposed
	p.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	if err := s.Store.Put(p); err != nil {
		http.Error(w, "proposal persist failed", http.StatusInternalServerError)
		return
	}
	if s.Exec != nil {
		s.Exec.Record("propose", orgID, p.ID, exec.ToolProposeWO, map[string]any{
			"machine_code": p.MachineCode, "assignee": p.Assignee,
		})
	}
	s.Log.Info("action proposed", "proposal_id", p.ID, "machine", p.MachineCode, "org_id", orgID)
	out := map[string]any{"proposal": p, "side_effect": false, "read_back": readBack(p), "tool": exec.ToolProposeWO}
	if conflicts, blocked := s.unresolvedConflicts(r, orgID, p.MachineCode); blocked {
		out["conflicts"] = conflicts
		out["conflict_warning"] = true
	}
	writeJSON(w, out)
}

func (s *Server) confirmWO(w http.ResponseWriter, r *http.Request) {
	orgID := requestOrg(r)
	if orgID == "" {
		http.Error(w, "X-RippleOps-Org required", http.StatusBadRequest)
		return
	}
	var req workOrderReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Reserve under process lock; durable store prevents reuse across restarts.
	s.mu.Lock()
	merged, status, errMsg := authorizeConfirmStore(req, s.Store, orgID)
	if errMsg != "" {
		s.mu.Unlock()
		http.Error(w, errMsg, status)
		return
	}
	req = merged
	// Reserve now, inside the same critical section as the check. Reserving later (after the conflict lookup
	// below) let concurrent confirms all pass the check and each write a work order.
	if err := s.Store.SetConfirmed(req.ProposalID, true); err != nil {
		s.mu.Unlock()
		http.Error(w, "proposal reserve failed", http.StatusInternalServerError)
		return
	}
	s.mu.Unlock()

	// Gate confirm on unresolved claim contradictions (dual-live CONTRADICTS).
	if conflicts, blocked := s.unresolvedConflicts(r, orgID, req.MachineCode); blocked {
		// Nothing was written, so release the reservation: the operator can resolve the conflict and confirm again.
		_ = s.Store.SetConfirmed(req.ProposalID, false)
		if s.Exec != nil {
			s.Exec.Record("confirm_blocked", orgID, req.ProposalID, exec.ToolConfirmWO, map[string]any{
				"reason": "unresolved_contradictions", "machine_code": req.MachineCode, "count": len(conflicts),
			})
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error":       "unresolved_contradictions",
			"proposal_id": req.ProposalID,
			"conflicts":   conflicts,
			"message":     "Resolve claim conflicts before confirming this work order",
		})
		return
	}

	if req.IdempotencyKey == "" {
		// One key per proposal. A timestamp key collided for two proposals confirmed in the same second,
		// and the graph then merged them into a single work order while both reported success.
		req.IdempotencyKey = "wo-" + req.ProposalID
	}
	_ = s.Store.Patch(req.ProposalID, func(p *proposal) {
		p.Status = statusExecuting
		p.IdempotencyKey = req.IdempotencyKey
		p.LastError = ""
	})

	body, _ := json.Marshal(map[string]any{
		"machine_code":    req.MachineCode,
		"assignee":        req.Assignee,
		"due":             req.Due,
		"description":     req.Description,
		"idempotency_key": req.IdempotencyKey,
	})
	httpReq, err := http.NewRequest(http.MethodPost, s.GraphURL+"/v1/work-orders", bytes.NewReader(body))
	if err != nil {
		_ = s.Store.SetConfirmed(req.ProposalID, false)
		_ = s.Store.Patch(req.ProposalID, func(p *proposal) {
			p.Status = statusFailed
			p.LastError = err.Error()
		})
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set(authz.HeaderServiceToken, s.ServiceToken)
	httpReq.Header.Set(authz.HeaderOrgID, orgID)
	if sk := r.Header.Get(authz.HeaderStoreKey); sk != "" {
		httpReq.Header.Set(authz.HeaderStoreKey, sk)
	}
	resp, err := s.HTTP.Do(httpReq)
	if err != nil {
		// Request may have been accepted by graph — do not unconfirm / retry blindly.
		_ = s.Store.Patch(req.ProposalID, func(p *proposal) {
			p.Status = statusUnknownOutcome
			p.LastError = err.Error()
			p.Confirmed = true
		})
		if s.Exec != nil {
			s.Exec.Record("confirm", orgID, req.ProposalID, exec.ToolConfirmWO, map[string]any{
				"status": statusUnknownOutcome, "error": err.Error(),
			})
		}
		writeJSON(w, map[string]any{
			"status":          statusUnknownOutcome,
			"proposal_id":     req.ProposalID,
			"idempotency_key": req.IdempotencyKey,
			"message":         "provider outcome uncertain; reconcile before retry",
			"reconcile_hint":  "/v1/actions/proposals/" + req.ProposalID + "/reconcile",
		})
		return
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = s.Store.SetConfirmed(req.ProposalID, false)
		_ = s.Store.Patch(req.ProposalID, func(p *proposal) {
			p.Status = statusFailed
			p.LastError = string(respBody)
		})
	} else {
		extID := ""
		var parsed map[string]any
		if json.Unmarshal(respBody, &parsed) == nil {
			if id, ok := parsed["id"].(string); ok {
				extID = id
			}
		}
		_ = s.Store.Patch(req.ProposalID, func(p *proposal) {
			p.Status = statusSucceeded
			p.ExternalID = extID
			p.LastError = ""
		})
		if s.Exec != nil {
			s.Exec.Record("confirm", orgID, req.ProposalID, exec.ToolConfirmWO, map[string]any{
				"machine_code": req.MachineCode, "assignee": req.Assignee, "status": resp.StatusCode,
			})
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(respBody)
	s.Log.Info("work order executed", "machine", req.MachineCode, "assignee", req.Assignee, "proposal_id", req.ProposalID, "org_id", orgID, "status", resp.StatusCode)
}

func requestOrg(r *http.Request) string {
	if org := r.Header.Get(authz.HeaderOrgID); org != "" {
		return org
	}
	if c, ok := authz.ClaimsFromContext(r.Context()); ok {
		return c.OrgID
	}
	return ""
}

// unresolvedConflicts queries graph for dual-live CONTRADICTS on the proposal subject.
func (s *Server) unresolvedConflicts(r *http.Request, orgID, subject string) ([]any, bool) {
	if s.GraphURL == "" || subject == "" {
		return nil, false
	}
	u := s.GraphURL + "/v1/claims/contradictions?subject=" + url.QueryEscape(subject)
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, false
	}
	req.Header.Set(authz.HeaderServiceToken, s.ServiceToken)
	req.Header.Set(authz.HeaderOrgID, orgID)
	if sk := r.Header.Get(authz.HeaderStoreKey); sk != "" {
		req.Header.Set(authz.HeaderStoreKey, sk)
	}
	resp, err := s.HTTP.Do(req)
	if err != nil || resp == nil {
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, false
	}
	var parsed struct {
		Conflicts []any `json:"conflicts"`
	}
	if json.NewDecoder(resp.Body).Decode(&parsed) != nil {
		return nil, false
	}
	if len(parsed.Conflicts) == 0 {
		return nil, false
	}
	return parsed.Conflicts, true
}

func authorizeConfirmStore(req workOrderReq, store ProposalStore, orgID string) (workOrderReq, int, string) {
	if !req.Confirm {
		return req, http.StatusBadRequest, "confirm=true required"
	}
	if req.ProposalID == "" {
		return req, http.StatusBadRequest, "proposal_id required"
	}
	p, ok := store.Get(req.ProposalID)
	if !ok {
		return req, http.StatusBadRequest, "unknown proposal_id"
	}
	if p.Status == statusUnknownOutcome {
		return req, http.StatusConflict, "proposal has UNKNOWN_OUTCOME — reconcile before retry"
	}
	if p.Status == statusSucceeded {
		return req, http.StatusConflict, "proposal already succeeded"
	}
	if p.Confirmed {
		return req, http.StatusConflict, "proposal already confirmed"
	}
	if p.OrgID != "" && orgID != "" && p.OrgID != orgID {
		return req, http.StatusForbidden, "proposal org mismatch"
	}
	if req.MachineCode == "" {
		req.MachineCode = p.MachineCode
	}
	if req.Assignee == "" {
		req.Assignee = p.Assignee
	}
	if req.Due == "" {
		req.Due = p.Due
	}
	if req.Description == "" {
		req.Description = p.Description
	}
	return req, 0, ""
}

// authorizeConfirm keeps unit tests working against an in-memory map snapshot.
func authorizeConfirm(req workOrderReq, proposals map[string]proposal, orgID string) (workOrderReq, int, string) {
	store := newMemoryStore()
	for _, p := range proposals {
		_ = store.Put(p)
	}
	return authorizeConfirmStore(req, store, orgID)
}

func readBack(p proposal) string {
	return "Create work order for " + p.MachineCode + ", assign to " + p.Assignee + ", due " + p.Due + ". Confirm?"
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [16]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// sortedProposals orders newest first (by creation time, then id) and caps the list.
func sortedProposals(in []proposal, limit int) []proposal {
	out := append([]proposal{}, in...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt > out[j].CreatedAt
		}
		return out[i].ID > out[j].ID
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}
