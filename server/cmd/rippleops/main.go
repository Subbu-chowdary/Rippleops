// Command rippleops is the Go entrypoint: owns Relate (graph DB) and the Gemini Live tool gateway (voice agent).
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rippleops/rippleops/server/internal/actions"
	"github.com/rippleops/rippleops/server/internal/config"
	"github.com/rippleops/rippleops/server/internal/gateway"
	"github.com/rippleops/rippleops/server/internal/logging"
	"github.com/rippleops/rippleops/server/internal/otel"
	"github.com/rippleops/rippleops/server/internal/relate"
	"github.com/rippleops/rippleops/server/internal/tools"
)

func main() {
	cfg := config.Load()
	log := logging.New(logging.Config{Level: cfg.LogLevel, Format: cfg.LogFormat})
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	shutdownTracer, err := otel.Setup(ctx, cfg.ServiceName)
	if err != nil {
		log.Warn("otel setup failed; continuing without remote export", "error", err)
	} else {
		defer func() {
			c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = shutdownTracer(c)
		}()
	}

	log.Info("starting RippleOps",
		"env", cfg.Env,
		"pillars", []string{"relate-graph-db", "gemini-live-voice-agent"},
		"store_path", cfg.StorePath,
		"http_addr", cfg.HTTPAddr,
	)

	store, err := relate.Open(ctx, cfg.StorePath, log)
	if err != nil {
		log.Error("failed to open Relate store", "error", err)
		os.Exit(1)
	}
	defer func() { _ = store.Close(context.Background()) }()

	toolGW := &tools.Gateway{Store: store, Log: log}
	_ = &actions.MockCMMS{Log: log} // wired in feature/actions

	srv := &gateway.SessionServer{Tools: toolGW, Log: log}
	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Info("HTTP listening", "addr", cfg.HTTPAddr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("HTTP server error", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
}
