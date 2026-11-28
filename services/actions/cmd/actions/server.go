package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/packages/go/safe"
	"github.com/rippleops/rippleops/packages/go/trace"
	"github.com/rippleops/rippleops/services/actions/internal/exec"
)

type proposal struct {
	ID          string `json:"id"`
	OrgID       string `json:"org_id"`
	MachineCode string `json:"machine_code"`
	Assignee    string `json:"assignee"`
	Due         string `json:"due"`
	Description string `json:"description"`
	Confirmed   bool   `json:"confirmed"`
}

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
		writeJSON(w, map[string]any{"events": s.Exec.Trace.Recent(50)})
	})
	mux.HandleFunc("POST /v1/actions/propose", safe.ServiceOrJWT(s.ServiceToken, s.JWTSecret, s.propose))
	mux.HandleFunc("POST /v1/work-orders", safe.ServiceOrJWT(s.ServiceToken, s.JWTSecret, s.confirmWO))
	return mux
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
	p.Confirmed = false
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
	writeJSON(w, map[string]any{"proposal": p, "side_effect": false, "read_back": readBack(p), "tool": exec.ToolProposeWO})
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
	if err := s.Store.SetConfirmed(merged.ProposalID, true); err != nil {
		s.mu.Unlock()
		http.Error(w, "proposal reserve failed", http.StatusInternalServerError)
		return
	}
	s.mu.Unlock()
	req = merged

	if req.IdempotencyKey == "" {
		req.IdempotencyKey = "wo-" + time.Now().UTC().Format("20060102T150405")
	}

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
		_ = s.Store.SetConfirmed(req.ProposalID, false)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = s.Store.SetConfirmed(req.ProposalID, false)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
	if resp.StatusCode >= 200 && resp.StatusCode < 300 && s.Exec != nil {
		s.Exec.Record("confirm", orgID, req.ProposalID, exec.ToolConfirmWO, map[string]any{
			"machine_code": req.MachineCode, "assignee": req.Assignee, "status": resp.StatusCode,
		})
	}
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
