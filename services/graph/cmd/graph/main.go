package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rippleops/rippleops/packages/go/logging"
	"github.com/rippleops/rippleops/packages/go/otelx"
	"github.com/rippleops/rippleops/services/graph/internal/api"
	"github.com/rippleops/rippleops/services/graph/internal/graph"
)

func main() {
	addr := env("GRAPH_HTTP_ADDR", ":8081")
	storePath := env("RIPPLEOPS_STORE_PATH", "./data/rippleops-store")
	log := logging.New(logging.Config{
		Level:  env("RIPPLEOPS_LOG_LEVEL", "info"),
		Format: env("RIPPLEOPS_LOG_FORMAT", "json"),
	})
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if shutdown, err := otelx.Setup(ctx, env("OTEL_SERVICE_NAME", "graph-service")); err != nil {
		log.Warn("otel setup failed", "error", err)
	} else {
		defer func() {
			c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = shutdown(c)
		}()
	}

	store, err := graph.OpenStore(ctx, storePath, log)
	if err != nil {
		log.Error("graph store open failed", "error", err)
		os.Exit(1)
	}
	defer func() { _ = store.Close(context.Background()) }()

	srv := &api.Server{
		Store:        store,
		Log:          log,
		ServiceToken: env("RIPPLEOPS_SERVICE_TOKEN", ""),
	}
	if srv.ServiceToken == "" {
		log.Warn("RIPPLEOPS_SERVICE_TOKEN empty — graph mutations will return 503")
	}
	httpServer := &http.Server{Addr: addr, Handler: srv.Handler(), ReadHeaderTimeout: 5 * time.Second}

	go func() {
		log.Info("graph-service listening", "addr", addr, "backend", store.Backend())
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("http error", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(c)
	log.Info("graph-service stopped")
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
