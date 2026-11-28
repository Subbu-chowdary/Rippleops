package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/packages/go/logging"
	"github.com/rippleops/rippleops/packages/go/otelx"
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

func main() {
	addr := env("ACTIONS_HTTP_ADDR", ":8082")
	graphURL := env("GRAPH_SERVICE_URL", "http://127.0.0.1:8081")
	serviceToken := env("RIPPLEOPS_SERVICE_TOKEN", "")
	jwtSecret := env("RIPPLEOPS_JWT_SECRET", "")
	log := logging.New(logging.Config{
		Level:  env("RIPPLEOPS_LOG_LEVEL", "info"),
		Format: env("RIPPLEOPS_LOG_FORMAT", "json"),
	})
	slog.SetDefault(log)

	otelCtx, otelStop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer otelStop()
	if shutdown, err := otelx.Setup(otelCtx, env("OTEL_SERVICE_NAME", "actions")); err != nil {
		log.Warn("otel setup failed", "error", err)
	} else {
		defer func() {
			c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = shutdown(c)
		}()
	}

	var mu sync.Mutex
	proposals := map[string]proposal{}
	seq := 0
	client := &http.Client{Timeout: 30 * time.Second}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"status": "ok", "service": "actions"})
	})

	mux.HandleFunc("POST /v1/actions/propose", authz.RequireServiceTokenOrJWT(serviceToken, jwtSecret, func(w http.ResponseWriter, r *http.Request) {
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
		mu.Lock()
		seq++
		p.ID = "prop-" + time.Now().Format("150405") + "-" + itoa(seq)
		p.OrgID = orgID
		p.Confirmed = false
		proposals[p.ID] = p
		mu.Unlock()
		log.Info("action proposed", "proposal_id", p.ID, "machine", p.MachineCode, "org_id", orgID)
		writeJSON(w, map[string]any{"proposal": p, "side_effect": false, "read_back": readBack(p)})
	}))

	mux.HandleFunc("POST /v1/work-orders", authz.RequireServiceTokenOrJWT(serviceToken, jwtSecret, func(w http.ResponseWriter, r *http.Request) {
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
		mu.Lock()
		merged, status, errMsg := authorizeConfirm(req, proposals, orgID)
		mu.Unlock()
		if errMsg != "" {
			http.Error(w, errMsg, status)
			return
		}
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
		httpReq, err := http.NewRequest(http.MethodPost, graphURL+"/v1/work-orders", bytes.NewReader(body))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set(authz.HeaderServiceToken, serviceToken)
		httpReq.Header.Set(authz.HeaderOrgID, orgID)
		if sk := r.Header.Get(authz.HeaderStoreKey); sk != "" {
			httpReq.Header.Set(authz.HeaderStoreKey, sk)
		}
		resp, err := client.Do(httpReq)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			mu.Lock()
			if cur, ok := proposals[req.ProposalID]; ok {
				cur.Confirmed = true
				proposals[req.ProposalID] = cur
			}
			mu.Unlock()
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
		log.Info("work order executed", "machine", req.MachineCode, "assignee", req.Assignee, "proposal_id", req.ProposalID, "org_id", orgID)
	}))

	httpServer := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		log.Info("actions-service listening", "addr", addr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("actions http error", "error", err)
			stop()
		}
	}()
	<-ctx.Done()
	c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(c)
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

// authorizeConfirm enforces propose → confirm + same-org re-check. Caller must hold proposals lock.
func authorizeConfirm(req workOrderReq, proposals map[string]proposal, orgID string) (workOrderReq, int, string) {
	if !req.Confirm {
		return req, http.StatusBadRequest, "confirm=true required"
	}
	if req.ProposalID == "" {
		return req, http.StatusBadRequest, "proposal_id required"
	}
	p, ok := proposals[req.ProposalID]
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

func readBack(p proposal) string {
	return "Create work order for " + p.MachineCode + ", assign to " + p.Assignee + ", due " + p.Due + ". Confirm?"
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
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
