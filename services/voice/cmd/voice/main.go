package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/rippleops/rippleops/packages/go/agentpolicy"
	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/packages/go/logging"
	"github.com/rippleops/rippleops/packages/go/otelx"
	"github.com/rippleops/rippleops/services/voice/internal/agent"
	"github.com/rippleops/rippleops/services/voice/internal/agentclient"
	"github.com/rippleops/rippleops/services/voice/internal/live"
	"github.com/rippleops/rippleops/services/voice/internal/livebridge"
	"github.com/rippleops/rippleops/services/voice/internal/llm"
)

func main() {
	addr := env("VOICE_HTTP_ADDR", ":8083")
	mode := env("RIPPLEOPS_VOICE_MODE", "text_turn")
	log := logging.New(logging.Config{
		Level:  env("RIPPLEOPS_LOG_LEVEL", "info"),
		Format: env("RIPPLEOPS_LOG_FORMAT", "json"),
	})
	slog.SetDefault(log)
	if err := authz.CheckSecrets(map[string]string{"RIPPLEOPS_SERVICE_TOKEN": os.Getenv("RIPPLEOPS_SERVICE_TOKEN")}, nil); err != nil {
		log.Error(err.Error())
		os.Exit(1)
	}

	otelCtx, otelStop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer otelStop()
	if shutdown, err := otelx.Setup(otelCtx, env("OTEL_SERVICE_NAME", "voice")); err != nil {
		log.Warn("otel setup failed", "error", err)
	} else {
		defer func() {
			c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = shutdown(c)
		}()
	}

	llmClient := llm.NewFromEnv()
	useLLM := envBool("RIPPLEOPS_VOICE_LLM", llmClient.Enabled())
	defaultOrg := env("RIPPLEOPS_DEFAULT_ORG", "demo")

	runner := &agent.Runner{
		GraphURL:     strings.TrimRight(env("GRAPH_SERVICE_URL", "http://127.0.0.1:8081"), "/"),
		ActionsURL:   strings.TrimRight(env("ACTIONS_SERVICE_URL", "http://127.0.0.1:8082"), "/"),
		FastURL:      strings.TrimRight(env("RIPPLEOPS_FAST_URL", ""), "/"),
		Mode:         mode,
		ServiceToken: env("RIPPLEOPS_SERVICE_TOKEN", ""),
		HTTP:         &http.Client{Timeout: 60 * time.Second},
		LLM:          llmClient,
		UseLLM:       useLLM,
	}

	authURL := env("AUTH_SERVICE_URL", "http://127.0.0.1:8085")
	resolver := agentclient.NewResolver(authURL)
	memory := agentclient.NewMemoryClient(authURL)
	recorder := agentclient.NewRecorder(authURL, env("RIPPLEOPS_SERVICE_TOKEN", ""), log)
	allowedLive := agentpolicy.ParseList(env("RIPPLEOPS_LIVE_MODELS", ""))

	bridge := livebridge.New(livebridge.Options{
		Agents:      resolver,
		Memory:      memory,
		Recorder:    recorder,
		LiveModels:  allowedLive,
		Config:      live.ConfigFromEnv(),
		Tools:       runner,
		ConfirmMode: env("RIPPLEOPS_LIVE_CONFIRM", "ui"),
		MaxSessions: envInt("RIPPLEOPS_LIVE_MAX_SESSIONS", 8),
		MaxDuration: time.Duration(envInt("RIPPLEOPS_LIVE_MAX_SECONDS", 900)) * time.Second,
		Log:         log,
	})

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"status":            "ok",
			"service":           "voice",
			"mode":              mode,
			"gemini_configured": env("GEMINI_API_KEY", "") != "",
			"live_ready":        bridge.Config.Ready(),
			"voice_llm":         useLLM && llmClient.Enabled(),
			"voice_llm_model":   llmClient.Model,
			"fast_url":          runner.FastURL != "",
			"capabilities": []string{
				"turn_taking", "interruption", "code_switch",
				"cross_language_retrieval", "grounded_action", "latency", "live_audio",
				"llm_intent", "llm_speak", "llm_slots",
			},
		})
	})

	mux.HandleFunc("POST /v1/turn", func(w http.ResponseWriter, r *http.Request) {
		var req agent.TurnRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		applyTenant(r, &req, defaultOrg)
		// A configured agent: the auth service decides whether this caller may use it (with the caller's own token) and
		// what it may do. The policy never comes from the request body.
		if req.AgentID != "" {
			pol, err := resolver.Policy(r.Context(), authz.BearerToken(r), req.AgentID, req.StoreKey)
			switch {
			case errors.Is(err, agentclient.ErrNotAvailable):
				http.Error(w, "agent not available", http.StatusNotFound)
				return
			case errors.Is(err, agentclient.ErrWrongGraph):
				http.Error(w, "this agent works on a different graph from the one selected", http.StatusConflict)
				return
			case err != nil:
				log.Error("agent_policy_failed", "error", err)
				http.Error(w, "agent service unavailable", http.StatusBadGateway)
				return
			}
			req.Policy = pol
		}
		if r.Header.Get(authz.HeaderReadOnly) == "1" {
			req.Policy = agentpolicy.ReadOnly(req.Policy)
		}
		req.Memory = memory.Preferences(r.Context(), authz.BearerToken(r))
		log.Info("voice_turn", "trace_id", req.TraceID, "interrupted", req.Interrupted, "text", req.Text, "mode", mode, "org_id", req.OrgID, "store_key", req.StoreKey, "agent", req.AgentID)
		out, err := runner.Handle(req)
		recordTurn(recorder, r, req, out, err)
		if err != nil {
			log.Error("voice_turn_failed", "error", err)
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, out)
	})

	// --- Fast LLM micro-APIs for the voice agent (Flash + cache) ---
	// Workflows: a fixed plan that can only propose. Defined and stored by the auth service; run here, with the same
	// tools and policy as an agent.
	mux.HandleFunc("POST /v1/workflows/{id}/run", runWorkflow(workflowDeps{
		Runner:  runner,
		Plans:   agentclient.NewWorkflowClient(authURL, env("RIPPLEOPS_SERVICE_TOKEN", "")),
		Default: defaultOrg,
		Log:     log,
	}))

	mux.HandleFunc("POST /v1/llm/intent", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Text     string `json:"text"`
			Language string `json:"language"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		start := time.Now()
		// Prefer rules / fast before paying for Flash.
		intent := agent.ClassifyIntent(body.Text, false, "")
		source := "rules"
		if runner.FastURL != "" {
			if fi, ok := fastIntent(runner, body.Text); ok {
				intent, source = fi, "fast"
			}
		}
		if llmClient.Enabled() && (source == "rules" && intent == "search_knowledge") {
			ctx := r.Context()
			if i, err := llmClient.ClassifyIntentLLM(ctx, body.Text, body.Language); err == nil {
				intent, source = i, "llm"
			}
		}
		writeJSON(w, map[string]any{
			"intent":     intent,
			"source":     source,
			"latency_ms": time.Since(start).Milliseconds(),
			"model":      llmClient.Model,
		})
	})

	mux.HandleFunc("POST /v1/llm/speak", func(w http.ResponseWriter, r *http.Request) {
		if !llmClient.Enabled() {
			http.Error(w, "GEMINI_API_KEY required", http.StatusServiceUnavailable)
			return
		}
		var body struct {
			Language string         `json:"language"`
			Evidence map[string]any `json:"evidence"`
			Fallback string         `json:"fallback"`
			Question string         `json:"question"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		start := time.Now()
		text, err := llmClient.SpeakFromEvidenceLLM(r.Context(), body.Language, body.Question, body.Evidence, body.Fallback)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, map[string]any{
			"spoken_text": text,
			"latency_ms":  time.Since(start).Milliseconds(),
			"model":       llmClient.Model,
			"cached_hint": true,
		})
	})

	mux.HandleFunc("POST /v1/llm/slots", func(w http.ResponseWriter, r *http.Request) {
		if !llmClient.Enabled() {
			http.Error(w, "GEMINI_API_KEY required", http.StatusServiceUnavailable)
			return
		}
		var body struct {
			Text     string `json:"text"`
			Language string `json:"language"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		start := time.Now()
		slots, err := llmClient.ExtractSlots(r.Context(), body.Text, body.Language)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, map[string]any{
			"slots":      slots,
			"latency_ms": time.Since(start).Milliseconds(),
			"model":      llmClient.Model,
		})
	})

	mux.HandleFunc("POST /v1/prefetch", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Text string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		org := r.Header.Get(authz.HeaderOrgID)
		go runner.Prefetch(org, body.Text)
		writeJSON(w, map[string]any{"status": "accepted", "org_id": org})
	})

	// Gemini Live: GET /v1/live/status reports readiness and what is missing; GET /v1/live/ws is the streaming
	// audio bridge the console connects to (through the gateway, which authenticates the caller).
	mux.HandleFunc("GET /v1/live/status", func(w http.ResponseWriter, r *http.Request) {
		st := bridge.Status()
		st["mode"] = mode
		writeJSON(w, st)
	})
	mux.Handle("GET /v1/live/ws", bridge)

	httpServer := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		log.Info("voice-service listening", "addr", addr, "mode", mode, "live_ready", bridge.Config.Ready(), "voice_llm", useLLM && llmClient.Enabled())
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("voice http error", "error", err)
			stop()
		}
	}()
	<-ctx.Done()
	c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(c)
}

func fastIntent(runner *agent.Runner, text string) (string, bool) {
	// Reuse runner path via a tiny local call — duplicate of Runner.fastIntent logic for handlers.
	body, _ := json.Marshal(map[string]string{"text": text})
	client := runner.HTTP
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Second}
	}
	resp, err := client.Post(strings.TrimRight(runner.FastURL, "/")+"/v1/voice/intent", "application/json", bytes.NewReader(body))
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

func envBool(k string, def bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(k)))
	switch v {
	case "1", "true", "on", "yes":
		return true
	case "0", "false", "off", "no":
		return false
	default:
		return def
	}
}

func envInt(k string, def int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return def
}

// recordTurn reports a typed turn to the run history. It never delays or fails the reply.
func recordTurn(rec *agentclient.Recorder, r *http.Request, req agent.TurnRequest, out agent.TurnResponse, err error) {
	var tools []string
	if tool, ok := agentpolicy.ToolForIntent(out.Intent); ok && !out.Refused && err == nil {
		tools = []string{tool}
	}
	trace, _ := json.Marshal(out.Trace)
	rec.Record(agentclient.Run{
		OrgID: req.OrgID, GraphID: agentclient.GraphIDFromStoreKey(req.StoreKey), AgentID: req.AgentID,
		UserID: r.Header.Get(authz.HeaderUserID), Channel: "text", Question: req.Text, Answer: out.SpokenText, Intent: out.Intent,
		ToolsUsed: tools, LatencyMS: out.LatencyMS, Trace: trace,
		Outcome: agentclient.Outcome(out.Refused, out.Blocked, out.NeedsConfirm, out.Intent, err != nil),
	})
}
