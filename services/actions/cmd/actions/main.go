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

	"github.com/rippleops/rippleops/packages/go/logging"
)

type proposal struct {
	ID          string `json:"id"`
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
	log := logging.New(logging.Config{
		Level:  env("RIPPLEOPS_LOG_LEVEL", "info"),
		Format: env("RIPPLEOPS_LOG_FORMAT", "json"),
	})
	slog.SetDefault(log)

	var mu sync.Mutex
	proposals := map[string]proposal{}
	seq := 0

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"status": "ok", "service": "actions"})
	})

	mux.HandleFunc("POST /v1/actions/propose", func(w http.ResponseWriter, r *http.Request) {
		var p proposal
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		seq++
		p.ID = "prop-" + time.Now().Format("150405") + "-" + itoa(seq)
		p.Confirmed = false
		proposals[p.ID] = p
		mu.Unlock()
		log.Info("action proposed", "proposal_id", p.ID, "machine", p.MachineCode)
		writeJSON(w, map[string]any{"proposal": p, "side_effect": false, "read_back": readBack(p)})
	})

	mux.HandleFunc("POST /v1/work-orders", func(w http.ResponseWriter, r *http.Request) {
		var req workOrderReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if !req.Confirm {
			http.Error(w, "confirm=true required", http.StatusBadRequest)
			return
		}
		if req.ProposalID != "" {
			mu.Lock()
			p, ok := proposals[req.ProposalID]
			mu.Unlock()
			if !ok {
				http.Error(w, "unknown proposal_id", http.StatusBadRequest)
				return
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
		}
		if req.IdempotencyKey == "" {
			req.IdempotencyKey = "wo-" + time.Now().UTC().Format("20060102T150405")
		}

		// mock CMMS id, then write into graph service
		body, _ := json.Marshal(map[string]any{
			"machine_code":    req.MachineCode,
			"assignee":        req.Assignee,
			"due":             req.Due,
			"description":     req.Description,
			"idempotency_key": req.IdempotencyKey,
		})
		resp, err := http.Post(graphURL+"/v1/work-orders", "application/json", bytes.NewReader(body))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
		log.Info("work order executed", "machine", req.MachineCode, "assignee", req.Assignee)
	})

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
