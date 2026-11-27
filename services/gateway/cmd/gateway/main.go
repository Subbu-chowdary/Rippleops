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
	"strings"
	"syscall"
	"time"

	"github.com/rippleops/rippleops/packages/go/logging"
)

func main() {
	addr := env("GATEWAY_HTTP_ADDR", ":8080")
	graphURL := env("GRAPH_SERVICE_URL", "http://127.0.0.1:8081")
	actionsURL := env("ACTIONS_SERVICE_URL", "http://127.0.0.1:8082")
	voiceURL := env("VOICE_SERVICE_URL", "http://127.0.0.1:8083")
	ingestURL := env("INGEST_SERVICE_URL", "http://127.0.0.1:8084")

	log := logging.New(logging.Config{
		Level:  env("RIPPLEOPS_LOG_LEVEL", "info"),
		Format: env("RIPPLEOPS_LOG_FORMAT", "json"),
	})
	slog.SetDefault(log)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"status":  "ok",
			"service": "gateway",
			"routes": map[string]string{
				"graph":   graphURL,
				"actions": actionsURL,
				"voice":   voiceURL,
				"ingest":  ingestURL,
			},
		})
	})

	mux.Handle("/v1/graph/", cors(proxy(graphURL, "/v1/graph", "")))
	mux.Handle("/v1/search", cors(proxy(graphURL, "", "")))
	mux.Handle("/v1/schema", cors(proxy(graphURL, "", "")))
	mux.Handle("/v1/seed", cors(proxy(graphURL, "", "")))
	mux.Handle("/v1/ingest/", cors(proxy(graphURL, "", "")))
	mux.Handle("/v1/inventory/", cors(proxy(graphURL, "", "")))
	mux.Handle("/v1/work-orders", cors(proxy(actionsURL, "", "")))
	mux.Handle("/v1/work-orders/", cors(proxy(actionsURL, "", "")))
	mux.Handle("/v1/fixes", cors(proxy(graphURL, "", "")))
	mux.Handle("/v1/voice/", cors(proxy(voiceURL, "/v1/voice", "/v1")))
	mux.Handle("/v1/actions/", cors(proxy(actionsURL, "/v1/actions", "/v1")))
	mux.Handle("/v1/workers/", cors(proxy(ingestURL, "/v1/workers", "/v1")))

	// convenience aliases used by the web app
	mux.Handle("POST /api/search", cors(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, graphURL+"/v1/search")
	})))
	mux.Handle("GET /api/schema", cors(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, graphURL+"/v1/schema")
	})))
	mux.Handle("GET /api/inventory/", cors(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		code := strings.TrimPrefix(r.URL.Path, "/api/inventory/")
		forward(w, r, graphURL+"/v1/inventory/"+code)
	})))
	mux.Handle("POST /api/work-orders", cors(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, actionsURL+"/v1/work-orders")
	})))
	mux.Handle("POST /api/turn", cors(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, voiceURL+"/v1/turn")
	})))
	mux.Handle("GET /api/live/status", cors(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, voiceURL+"/v1/live/status")
	})))
	mux.Handle("POST /v1/turn", cors(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, voiceURL+"/v1/turn")
	})))
	mux.Handle("/v1/live/", cors(proxy(voiceURL, "", "")))

	httpServer := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Info("gateway listening", "addr", addr)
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

func proxy(target, strip, add string) http.Handler {
	u, err := url.Parse(target)
	if err != nil {
		panic(err)
	}
	p := httputil.NewSingleHostReverseProxy(u)
	original := p.Director
	p.Director = func(r *http.Request) {
		original(r)
		r.Host = u.Host
		if strip != "" && strings.HasPrefix(r.URL.Path, strip) {
			r.URL.Path = strings.TrimPrefix(r.URL.Path, strip)
			if r.URL.Path == "" {
				r.URL.Path = "/"
			}
			if add != "" {
				r.URL.Path = add + r.URL.Path
			}
		}
	}
	return p
}

func forward(w http.ResponseWriter, r *http.Request, target string) {
	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	req.Header = r.Header.Clone()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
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

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Trace-Id")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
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
