package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/packages/go/logging"
	"github.com/rippleops/rippleops/packages/go/otelx"
	"github.com/rippleops/rippleops/packages/go/safe"
)

func main() {
	addr := env("GATEWAY_HTTP_ADDR", ":8080")
	graphURL := env("GRAPH_SERVICE_URL", "http://127.0.0.1:8081")
	actionsURL := env("ACTIONS_SERVICE_URL", "http://127.0.0.1:8082")
	voiceURL := env("VOICE_SERVICE_URL", "http://127.0.0.1:8083")
	ingestURL := env("INGEST_SERVICE_URL", "http://127.0.0.1:8084")
	authURL := env("AUTH_SERVICE_URL", "http://127.0.0.1:8085")
	apiKey := env("RIPPLEOPS_API_KEY", "")
	jwtSecret := env("RIPPLEOPS_JWT_SECRET", "rippleops-jwt-dev-change-me")
	serviceToken := env("RIPPLEOPS_SERVICE_TOKEN", "")
	corsOrigins := authz.ParseCSV(env("GATEWAY_CORS_ORIGINS", "http://127.0.0.1:5173,http://localhost:5173,http://127.0.0.1:8080,http://localhost:8080"))

	log := logging.New(logging.Config{
		Level:  env("RIPPLEOPS_LOG_LEVEL", "info"),
		Format: env("RIPPLEOPS_LOG_FORMAT", "json"),
	})
	slog.SetDefault(log)
	if err := authz.CheckSecrets(map[string]string{"RIPPLEOPS_JWT_SECRET": jwtSecret, "RIPPLEOPS_SERVICE_TOKEN": serviceToken}, map[string]int{"RIPPLEOPS_JWT_SECRET": 32}); err != nil {
		log.Error(err.Error())
		os.Exit(1)
	}
	if apiKey == "" {
		log.Warn("RIPPLEOPS_API_KEY empty — gateway will reject non-health requests")
	}

	otelCtx, otelStop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer otelStop()
	if shutdown, err := otelx.Setup(otelCtx, env("OTEL_SERVICE_NAME", "gateway")); err != nil {
		log.Warn("otel setup failed", "error", err)
	} else {
		defer func() {
			c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = shutdown(c)
		}()
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"status":  "ok",
			"service": "gateway",
			"auth":    apiKey != "",
			"routes": map[string]string{
				"graph":   graphURL,
				"actions": actionsURL,
				"voice":   voiceURL,
				"ingest":  ingestURL,
				"auth":    authURL,
			},
		})
	})

	// Public reads + voice/actions through gateway. Graph WO is NOT proxied —
	// writes must go through actions confirm.
	mux.Handle("/v1/auth/", proxy(authURL, "", "", ""))
	mux.Handle("/v1/graphs", proxy(authURL, "", "", ""))
	mux.Handle("/v1/graphs/", proxy(authURL, "", "", ""))
	mux.Handle("/v1/agents", proxy(authURL, "", "", ""))
	mux.Handle("/v1/agents/", proxy(authURL, "", "", ""))
	mux.Handle("/v1/agent-runs", proxy(authURL, "", "", ""))
	mux.Handle("/v1/agent-runs/", proxy(authURL, "", "", ""))
	mux.Handle("/api/agents", proxy(authURL, "/api/agents", "/v1/agents", ""))
	mux.Handle("/api/agents/", proxy(authURL, "/api/agents", "/v1/agents", ""))
	mux.Handle("/v1/workflows", proxy(authURL, "", "", ""))
	mux.Handle("/v1/workflows/", proxy(authURL, "", "", ""))
	mux.Handle("/api/workflows", proxy(authURL, "/api/workflows", "/v1/workflows", ""))
	mux.Handle("/api/workflows/", proxy(authURL, "/api/workflows", "/v1/workflows", ""))
	mux.Handle("/api/agent-runs", proxy(authURL, "/api/agent-runs", "/v1/agent-runs", ""))
	mux.Handle("/api/agent-runs/", proxy(authURL, "/api/agent-runs", "/v1/agent-runs", ""))
	mux.Handle("/v1/audit-events", proxy(authURL, "", "", ""))
	mux.Handle("/v1/audit-events/", proxy(authURL, "", "", ""))
	mux.Handle("/api/audit-events", proxy(authURL, "/api/audit-events", "/v1/audit-events", ""))
	mux.Handle("/api/audit-events/", proxy(authURL, "/api/audit-events", "/v1/audit-events", ""))
	mux.Handle("/v1/api-clients", proxy(authURL, "", "", ""))
	mux.Handle("/v1/api-clients/", proxy(authURL, "", "", ""))
	mux.Handle("/api/api-clients", proxy(authURL, "/api/api-clients", "/v1/api-clients", ""))
	mux.Handle("/api/api-clients/", proxy(authURL, "/api/api-clients", "/v1/api-clients", ""))
	mux.Handle("/v1/me/", proxy(authURL, "", "", ""))
	mux.Handle("/api/me/", proxy(authURL, "/api/me", "/v1/me", ""))
	mux.Handle("/api/graphs", proxy(authURL, "/api/graphs", "/v1/graphs", ""))
	mux.Handle("/api/graphs/", proxy(authURL, "/api/graphs", "/v1/graphs", ""))
	mux.Handle("/v1/admin/", proxy(authURL, "", "", ""))
	mux.Handle("/v1/graph/", proxy(graphURL, "", "", "")) // the graph service serves /v1/graph/* as is
	mux.Handle("/v1/search", proxy(graphURL, "", "", ""))
	mux.Handle("/v1/search/", proxy(graphURL, "", "", ""))
	mux.Handle("/v1/schema", proxy(graphURL, "", "", ""))
	mux.Handle("/v1/lineage", proxy(graphURL, "", "", ""))
	mux.Handle("/v1/store/", proxy(graphURL, "", "", ""))
	mux.Handle("/v1/claims/", proxy(graphURL, "", "", ""))
	mut := safe.MutationGate(jwtSecret, serviceToken)
	mux.Handle("/v1/seed", mut(proxy(graphURL, "", "", serviceToken)))
	mux.Handle("/v1/ingest/", mut(proxy(graphURL, "", "", serviceToken)))
	mux.Handle("/v1/inventory/", proxy(graphURL, "", "", ""))
	mux.Handle("/v1/work-orders", mut(proxy(actionsURL, "", "", "")))
	mux.Handle("/v1/work-orders/", mut(proxy(actionsURL, "", "", "")))
	mux.Handle("/v1/fixes", mut(proxy(graphURL, "", "", serviceToken)))
	mux.Handle("/v1/voice/", proxy(voiceURL, "/v1/voice", "/v1", ""))
	mux.Handle("/v1/actions/", mut(proxy(actionsURL, "/v1/actions", "/v1", "")))
	mux.Handle("/v1/workers/", mut(proxy(ingestURL, "/v1/workers", "/v1", serviceToken)))
	mux.Handle("/v1/connectors", mut(proxy(ingestURL, "", "", serviceToken)))
	mux.Handle("/v1/connectors/", mut(proxy(ingestURL, "", "", serviceToken)))
	mux.Handle("/v1/mcp/", mut(proxy(ingestURL, "/v1/mcp", "/v1/mcp", serviceToken)))
	mux.Handle("/v1/semantics", mut(proxy(ingestURL, "", "", serviceToken)))
	mux.Handle("/v1/webhooks/", proxy(ingestURL, "", "", ""))
	mux.Handle("/v1/live/", proxy(voiceURL, "", "", ""))
	mux.Handle("POST /v1/turn", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, voiceURL+"/v1/turn", "")
	}))

	mux.Handle("POST /api/auth/register", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, authURL+"/v1/auth/register", "")
	}))
	mux.Handle("POST /api/auth/login", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, authURL+"/v1/auth/login", "")
	}))
	mux.Handle("GET /api/auth/me", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, authURL+"/v1/auth/me", "")
	}))
	mux.Handle("POST /api/search", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, graphURL+"/v1/search", "")
	}))
	mux.Handle("POST /api/search/prefetch", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, graphURL+"/v1/search/prefetch", "")
	}))
	mux.Handle("GET /api/schema", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, graphURL+"/v1/schema", "")
	}))
	mux.Handle("GET /api/lineage", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, graphURL+"/v1/lineage?"+r.URL.RawQuery, "")
	}))
	mux.Handle("GET /api/graph/neighborhood", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, graphURL+"/v1/graph/neighborhood?"+r.URL.RawQuery, "")
	}))
	mux.Handle("GET /api/graph/overview", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, graphURL+"/v1/graph/overview?"+r.URL.RawQuery, "")
	}))
	// Focused exploration: one entity, search, the path between two, and the containment tree.
	for _, name := range []string{"entity", "entities", "path", "hierarchy"} {
		mux.Handle("GET /api/graph/"+name, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			forward(w, r, graphURL+"/v1/graph/"+name+"?"+r.URL.RawQuery, "")
		}))
	}
	mux.Handle("GET /api/graph/relationships/summary", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, graphURL+"/v1/graph/relationships/summary", "")
	}))
	mux.Handle("GET /api/store/stats", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, graphURL+"/v1/store/stats", "")
	}))
	mux.Handle("GET /api/claims/contradictions", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.RawQuery
		target := graphURL + "/v1/claims/contradictions"
		if q != "" {
			target += "?" + q
		}
		forward(w, r, target, "")
	}))
	mux.Handle("POST /api/claims/conflicts/resolve", mut(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, graphURL+"/v1/claims/conflicts/resolve", serviceToken)
	})))
	mux.Handle("POST /v1/claims/conflicts/resolve", mut(resolveConflict(graphURL, serviceToken)))
	mux.Handle("POST /v1/claims/conflicts/{id}/resolve", mut(resolveConflict(graphURL, serviceToken)))
	mux.Handle("GET /api/inventory/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		code := strings.TrimPrefix(r.URL.Path, "/api/inventory/")
		forward(w, r, graphURL+"/v1/inventory/"+code, "")
	}))
	mux.Handle("POST /api/work-orders", mut(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, actionsURL+"/v1/work-orders", "")
	})))
	mux.Handle("GET /api/actions/proposals", mut(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, withQuery(actionsURL+"/v1/actions/proposals", r), "")
	})))
	mux.Handle("POST /api/actions/propose", mut(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, actionsURL+"/v1/actions/propose", "")
	})))
	mux.Handle("POST /api/turn", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, voiceURL+"/v1/turn", "")
	}))
	// Run a workflow (a fixed plan that can only propose). Needs agents_manage; the id is escaped so it cannot change
	// the upstream path.
	mux.Handle("POST /api/workflows/{id}/run", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, voiceURL+"/v1/workflows/"+url.PathEscape(r.PathValue("id"))+"/run", "")
	}))
	mux.Handle("POST /api/llm/intent", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, voiceURL+"/v1/llm/intent", "")
	}))
	mux.Handle("POST /api/llm/speak", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, voiceURL+"/v1/llm/speak", "")
	}))
	mux.Handle("POST /api/llm/slots", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, voiceURL+"/v1/llm/slots", "")
	}))
	mux.Handle("/v1/llm/", proxy(voiceURL, "", "", ""))
	// Live sessions spend model quota and can propose work orders: a signed-in user (or the service token) is required.
	mux.Handle("GET /api/live/ws", mut(proxy(voiceURL, "/api/live", "/v1/live", "")))
	mux.Handle("GET /api/live/status", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, voiceURL+"/v1/live/status", "")
	}))
	mux.Handle("GET /api/connectors", mut(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, ingestURL+"/v1/connectors", serviceToken)
	})))
	mux.Handle("POST /api/connectors", mut(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, ingestURL+"/v1/connectors", serviceToken)
	})))
	for _, m := range []string{"GET", "POST"} {
		mux.Handle(m+" /api/semantics", mut(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			forward(w, r, ingestURL+"/v1/semantics", serviceToken)
		})))
	}
	mux.Handle("/api/connectors/", mut(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		suffix := strings.TrimPrefix(r.URL.Path, "/api/connectors")
		target := ingestURL + "/v1/connectors" + suffix
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		forward(w, r, target, serviceToken)
	})))

	graphs := newGraphResolver(authURL)
	gate := newCapabilityGate(authURL)
	trusted, _ := strconv.Atoi(env("RIPPLEOPS_TRUSTED_PROXIES", "0"))
	pub := newPublicAPI(authURL, graphURL, voiceURL, jwtSecret, serviceToken, trusted)
	apps := newChatApps(pub, os.Getenv("RIPPLEOPS_CHAT_KEY"), os.Getenv("RIPPLEOPS_SLACK_SIGNING_SECRET"), os.Getenv("RIPPLEOPS_SLACK_BOT_TOKEN"), os.Getenv("RIPPLEOPS_TEAMS_SECURITY_TOKEN"))
	handler := rateLimit(trusted, dropInternalHeaders(pub.Middleware(apps.Middleware(wsAuth(corsOrigins, edgeGate(apiKey, jwtSecret, serviceToken)(authz.CORS(corsOrigins)(gate.Middleware(graphs.Middleware(mux)))))))))
	httpServer := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Info("gateway listening", "addr", addr, "cors_origins", len(corsOrigins))
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("gateway http error", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(c)
	log.Info("gateway stopped")
}

var httpClient = &http.Client{Timeout: 60 * time.Second}

func proxy(target, strip, add, serviceToken string) http.Handler {
	u, err := url.Parse(target)
	if err != nil {
		panic(err)
	}
	p := httputil.NewSingleHostReverseProxy(u)
	original := p.Director
	p.Director = func(r *http.Request) {
		original(r)
		r.Host = u.Host
		injectOrgHeader(r)
		injectServiceToken(r, serviceToken)
		if strip != "" && strings.HasPrefix(r.URL.Path, strip) {
			rest := strings.TrimPrefix(r.URL.Path, strip)
			switch {
			case add != "":
				// Exactly "add" when nothing follows the stripped prefix. It used to become "add/", which the upstream
				// routers (exact patterns such as GET /v1/graphs) answer with 404.
				r.URL.Path = add + rest
			case rest == "":
				r.URL.Path = "/"
			default:
				r.URL.Path = rest
			}
		}
	}
	p.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		http.Error(w, "bad gateway", http.StatusBadGateway)
	}
	return p
}

func injectOrgHeader(r *http.Request) {
	injectOrgHeaderWithDefault(r, defaultOrg())
}

func injectOrgHeaderWithDefault(r *http.Request, defaultOrg string) {
	// Ripple Safe: resolve tenant (JWT wins, strip spoof, default org for API-key).
	ten := safe.FromRequest(r, defaultOrg)
	safe.Apply(r, ten)
	applyGraphKey(r, ten.Source == "jwt")
}

func injectServiceToken(r *http.Request, token string) {
	if token == "" {
		return
	}
	// Gateway injects the internal token for trusted upstream mutations (ingest/graph writes).
	r.Header.Set(authz.HeaderServiceToken, token)
}

func forward(w http.ResponseWriter, r *http.Request, target, serviceToken string) {
	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, r.Body)
	if err != nil {
		http.Error(w, "bad gateway", http.StatusBadGateway)
		return
	}
	// Keep the length: without it the body goes upstream chunked, and the Python ingest service (which reads exactly
	// Content-Length bytes) saw an empty body, so a connector created through the console lost all its settings.
	req.ContentLength = r.ContentLength
	req.Header = r.Header.Clone()
	injectOrgHeader(req)
	injectServiceToken(req, serviceToken)
	resp, err := httpClient.Do(req)
	if err != nil {
		http.Error(w, "bad gateway", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	for k, vv := range resp.Header {
		for _, v := range vv {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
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

// defaultOrg is the organisation an API-key-only request belongs to. In strict mode there is none: every request
// carries a user, so nothing falls back to the demo organisation.
func defaultOrg() string {
	if authz.RequireLoginEnabled() {
		return ""
	}
	return env("RIPPLEOPS_DEFAULT_ORG", "demo")
}
