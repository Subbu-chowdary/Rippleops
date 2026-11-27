package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/rippleops/rippleops/packages/go/logging"
	"github.com/rippleops/rippleops/packages/go/otelx"
	"github.com/rippleops/rippleops/services/voice/internal/agent"
	"github.com/rippleops/rippleops/services/voice/internal/live"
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

	runner := &agent.Runner{
		GraphURL:     strings.TrimRight(env("GRAPH_SERVICE_URL", "http://127.0.0.1:8081"), "/"),
		ActionsURL:   strings.TrimRight(env("ACTIONS_SERVICE_URL", "http://127.0.0.1:8082"), "/"),
		Mode:         mode,
		ServiceToken: env("RIPPLEOPS_SERVICE_TOKEN", ""),
		HTTP:         &http.Client{Timeout: 60 * time.Second},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"status":            "ok",
			"service":           "voice",
			"mode":              mode,
			"gemini_configured": env("GEMINI_API_KEY", "") != "",
			"live_ready":        live.Configured(),
			"capabilities": []string{
				"turn_taking", "interruption", "code_switch",
				"cross_language_retrieval", "grounded_action", "latency", "live_audio",
			},
		})
	})

	mux.HandleFunc("POST /v1/turn", func(w http.ResponseWriter, r *http.Request) {
		var req agent.TurnRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		log.Info("voice_turn", "trace_id", req.TraceID, "interrupted", req.Interrupted, "text", req.Text, "mode", mode)
		out, err := runner.Handle(req)
		if err != nil {
			log.Error("voice_turn_failed", "error", err)
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, out)
	})

	mux.HandleFunc("GET /v1/live/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"live_ready": live.Configured(),
			"model":      env("GEMINI_LIVE_MODEL", ""),
			"mode":       mode,
			"note":       "Set GEMINI_API_KEY and RIPPLEOPS_VOICE_MODE=live_audio; browser streams PCM to POST /v1/live/audio",
		})
	})

	// Opens a short-lived Live session, sends optional text, returns first server events (smoke/demo helper).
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
		// For prototype: if text_hint provided, run grounded agent turn (works without completing full Live proxy).
		if body.TextHint != "" {
			out, err := runner.Handle(agent.TurnRequest{Text: body.TextHint, Interrupted: false, Language: env("RIPPLEOPS_DEFAULT_VOICE_LANG", "te-IN")})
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
		log.Info("voice-service listening", "addr", addr, "mode", mode, "live_ready", live.Configured())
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
