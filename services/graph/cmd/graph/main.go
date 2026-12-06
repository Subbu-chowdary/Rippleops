package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/packages/go/logging"
	"github.com/rippleops/rippleops/packages/go/otelx"
	"github.com/rippleops/rippleops/services/graph/internal/api"
	"github.com/rippleops/rippleops/services/graph/internal/fast"
	"github.com/rippleops/rippleops/services/graph/internal/graph"
	"github.com/rippleops/rippleops/services/graph/internal/loader"
)

func main() {
	addr := env("GRAPH_HTTP_ADDR", ":8081")
	storeRoot := env("RIPPLEOPS_STORE_PATH", "./data/rippleops-store")
	defaultOrg := env("RIPPLEOPS_DEFAULT_ORG", "demo")
	maxOpen, _ := strconv.Atoi(env("RIPPLEOPS_TENANT_MAX_OPEN", "16")) // P8 capacity: LRU open tenants
	log := logging.New(logging.Config{
		Level:  env("RIPPLEOPS_LOG_LEVEL", "info"),
		Format: env("RIPPLEOPS_LOG_FORMAT", "json"),
	})
	slog.SetDefault(log)
	if err := authz.CheckSecrets(map[string]string{"RIPPLEOPS_SERVICE_TOKEN": os.Getenv("RIPPLEOPS_SERVICE_TOKEN")}, nil); err != nil {
		log.Error(err.Error())
		os.Exit(1)
	}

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

	// Distributive multi-tenant: one embedded Relate/memory dir per org under storeRoot/{org_id}.
	tenants := graph.NewTenantStores(storeRoot, maxOpen, log)
	defer func() { _ = tenants.Close(context.Background()) }()

	cacheTTL, _ := strconv.Atoi(env("RIPPLEOPS_CACHE_TTL_SEC", "60"))
	cache := graph.NewTenantCaches(time.Duration(cacheTTL)*time.Second, 128)
	dims, _ := strconv.Atoi(env("RIPPLEOPS_EMBEDDING_DIMS", "768"))
	var fastClient *fast.Client
	if u := env("RIPPLEOPS_FAST_URL", ""); u != "" {
		fastClient = fast.New(u, dims)
		log.Info("graph fast path enabled", "url", u)
	}

	srv := &api.Server{
		Tenants:      tenants,
		Cache:        cache,
		Fast:         fastClient,
		DefaultOrg:   defaultOrg,
		Log:          log,
		ServiceToken: env("RIPPLEOPS_SERVICE_TOKEN", ""),
	}
	if srv.ServiceToken == "" {
		log.Warn("RIPPLEOPS_SERVICE_TOKEN empty — graph mutations will return 503")
	}
	// Local embeddings: documents are embedded by ingest's local model, so questions must be too.
	if strings.EqualFold(env("RIPPLEOPS_EMBEDDING_MODE", ""), "local") {
		u := env("RIPPLEOPS_QUERY_EMBED_URL", strings.TrimRight(env("INGEST_SERVICE_URL", "http://127.0.0.1:8084"), "/")+"/v1/embed")
		srv.QueryEmbed = &loader.RemoteEmbedder{URL: u, ServiceToken: srv.ServiceToken}
		log.Info("graph query embeddings from the local model", "url", u)
	}
	httpServer := &http.Server{Addr: addr, Handler: srv.Handler(), ReadHeaderTimeout: 5 * time.Second}

	go func() {
		log.Info("graph-service listening", "addr", addr, "mode", "multi_tenant", "store_root", storeRoot, "default_org", defaultOrg)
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
