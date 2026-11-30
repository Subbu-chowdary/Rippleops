package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/packages/go/logging"
	"github.com/rippleops/rippleops/packages/go/otelx"
)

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
	if err := authz.CheckSecrets(map[string]string{"RIPPLEOPS_SERVICE_TOKEN": serviceToken, "RIPPLEOPS_JWT_SECRET": jwtSecret}, map[string]int{"RIPPLEOPS_JWT_SECRET": 32}); err != nil {
		log.Error(err.Error())
		os.Exit(1)
	}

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

	var store ProposalStore = newMemoryStore()
	if path := env("RIPPLEOPS_PROPOSALS_PATH", ""); path != "" {
		ds, err := newDirStore(path)
		if err != nil {
			log.Error("proposals store", "error", err)
			os.Exit(1)
		}
		store = ds
		log.Info("proposals durable store", "path", path)
	}
	srv := NewServerWithStore(graphURL, serviceToken, jwtSecret, log, store)
	httpServer := &http.Server{Addr: addr, Handler: srv.Handler(), ReadHeaderTimeout: 5 * time.Second}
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

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
