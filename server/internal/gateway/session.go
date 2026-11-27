// Package gateway hosts the voice-agent session boundary (Gemini Live ↔ tools ↔ Relate).
package gateway

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/rippleops/rippleops/server/internal/logging"
	"github.com/rippleops/rippleops/server/internal/tools"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
)

// SessionServer exposes health and tool endpoints used by the web voice console.
type SessionServer struct {
	Tools *tools.Gateway
	Log   *slog.Logger
}

// Handler returns the HTTP mux.
func (s *SessionServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("POST /v1/tools/{name}", s.toolCall)
	return mux
}

func (s *SessionServer) healthz(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok","pillars":["relate-graph","gemini-live-voice"]}`))
}

func (s *SessionServer) toolCall(w http.ResponseWriter, r *http.Request) {
	ctx, span := otel.Tracer("rippleops/gateway").Start(r.Context(), "gateway.toolCall")
	defer span.End()

	name := r.PathValue("name")
	span.SetAttributes(attribute.String("tool.name", name))
	log := logging.WithTrace(ctx, s.Log)
	start := time.Now()

	result, err := s.Tools.Dispatch(ctx, name, map[string]any{})
	latency := time.Since(start)
	if err != nil {
		log.Error("tool call failed", "tool", name, "latency_ms", latency.Milliseconds(), "error", err)
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	log.Info("tool call ok", "tool", name, "latency_ms", latency.Milliseconds(), "result", result)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"ok":true}`))
}
