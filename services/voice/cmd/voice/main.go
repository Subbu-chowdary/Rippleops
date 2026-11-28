package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/packages/go/logging"
	"github.com/rippleops/rippleops/packages/go/otelx"
	"github.com/rippleops/rippleops/services/voice/internal/agent"
	"github.com/rippleops/rippleops/services/voice/internal/live"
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

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"status":            "ok",
			"service":           "voice",
			"mode":              mode,
			"gemini_configured": env("GEMINI_API_KEY", "") != "",
			"live_ready":        live.Configured(),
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
		if req.OrgID == "" {
			req.OrgID = r.Header.Get(authz.HeaderOrgID)
		}
		if req.OrgID == "" {
			req.OrgID = defaultOrg
		}
		if req.StoreKey == "" {
			req.StoreKey = r.Header.Get(authz.HeaderStoreKey)
		}
		if req.StoreKey == "" {
			req.StoreKey = req.OrgID
		}
		log.Info("voice_turn", "trace_id", req.TraceID, "interrupted", req.Interrupted, "text", req.Text, "mode", mode, "org_id", req.OrgID, "store_key", req.StoreKey)
		out, err := runner.Handle(req)
		if err != nil {
			log.Error("voice_turn_failed", "error", err)
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, out)
	})

	// --- Fast LLM micro-APIs for the voice agent (Flash + cache) ---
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
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		start := time.Now()
		text, err := llmClient.SpeakFromEvidenceLLM(r.Context(), body.Language, body.Evidence, body.Fallback)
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

	mux.HandleFunc("GET /v1/live/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"live_ready": live.Configured(),
			"model":      env("GEMINI_LIVE_MODEL", ""),
			"mode":       mode,
			"note":       "Set GEMINI_API_KEY and RIPPLEOPS_VOICE_MODE=live_audio; browser streams PCM to POST /v1/live/audio",
		})
	})

	mux.HandleFunc("POST /v1/live/session", func(w http.ResponseWriter, r *http.Request) {
		if !live.Configured() && env("GEMINI_API_KEY", "") == "" {
			http.Error(w, "GEMINI_API_KEY required", http.StatusServiceUnavailable)
			return
		}
		var body struct {
			Text string `json:"text"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)

		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		sess, err := live.Dial(ctx)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer sess.Close()

		events := []map[string]any{}
		if body.Text != "" {
			if err := sess.SendClientContent(body.Text); err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		}
		deadline := time.Now().Add(8 * time.Second)
		for time.Now().Before(deadline) && len(events) < 5 {
			_ = sess.SetReadDeadline(deadline)
			msg, err := sess.ReadMessage()
			if err != nil {
				break
			}
			events = append(events, msg)
		}
		writeJSON(w, map[string]any{"status": "ok", "events": events, "count": len(events)})
	})

	mux.HandleFunc("POST /v1/live/audio", func(w http.ResponseWriter, r *http.Request) {
		if env("GEMINI_API_KEY", "") == "" {
			http.Error(w, "GEMINI_API_KEY required", http.StatusServiceUnavailable)
			return
		}
		var body struct {
			AudioBase64 string `json:"audio_base64"`
			MimeType    string `json:"mime_type"`
			TextHint    string `json:"text_hint"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if body.TextHint != "" {
			org := r.Header.Get(authz.HeaderOrgID)
			// Warm org cache from Live partial / hint before the grounded turn.
			go runner.Prefetch(org, body.TextHint)
			out, err := runner.Handle(agent.TurnRequest{
				Text: body.TextHint, Interrupted: false,
				Language: env("RIPPLEOPS_DEFAULT_VOICE_LANG", "te-IN"),
				OrgID:    org,
			})
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			writeJSON(w, map[string]any{"status": "ok", "path": "grounded_turn", "result": out})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		sess, err := live.Dial(ctx)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer sess.Close()
		if err := sess.SendRealtimeInput(body.AudioBase64, body.MimeType); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		msg, err := sess.ReadMessage()
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, map[string]any{"status": "ok", "path": "live_audio", "event": msg})
	})

	httpServer := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		log.Info("voice-service listening", "addr", addr, "mode", mode, "live_ready", live.Configured(), "voice_llm", useLLM && llmClient.Enabled())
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
