package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/packages/go/logging"
	"github.com/rippleops/rippleops/services/graph/internal/graph"
	"go.opentelemetry.io/otel"
)

// Server is the graph microservice HTTP API (single writer for the store).
type Server struct {
	Store        graph.Store
	Log          *slog.Logger
	ServiceToken string // required for mutations (WO, seed, ingest, fixes)
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /v1/schema", s.schema)
	mux.HandleFunc("POST /v1/seed", authz.RequireServiceToken(s.ServiceToken, s.seed))
	mux.HandleFunc("POST /v1/ingest/batch", authz.RequireServiceToken(s.ServiceToken, s.ingestBatch))
	mux.HandleFunc("POST /v1/search", s.search)
	mux.HandleFunc("GET /v1/inventory/{partCode}", s.inventory)
	mux.HandleFunc("POST /v1/work-orders", authz.RequireServiceToken(s.ServiceToken, s.createWO))
	mux.HandleFunc("POST /v1/fixes", authz.RequireServiceToken(s.ServiceToken, s.captureFix))
	mux.HandleFunc("GET /v1/graph/summary", s.schema)
	mux.HandleFunc("GET /v1/lineage", s.lineage)
	mux.HandleFunc("GET /v1/graph/lineage", s.lineage)
	return mux
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"service": "graph",
		"backend": s.Store.Backend(),
	})
}

func (s *Server) schema(w http.ResponseWriter, r *http.Request) {
	ctx, span := otel.Tracer("graph").Start(r.Context(), "api.schema")
	defer span.End()
	sum, err := s.Store.Schema(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

func (s *Server) seed(w http.ResponseWriter, r *http.Request) {
	ctx, span := otel.Tracer("graph").Start(r.Context(), "api.seed")
	defer span.End()
	log := logging.WithTrace(ctx, s.Log)
	if err := s.Store.SeedDemo(ctx); err != nil {
		log.Error("seed failed", "error", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	sum, _ := s.Store.Schema(ctx)
	log.Info("demo graph seeded", "backend", sum.Backend, "chunks", sum.ChunkCount)
	writeJSON(w, http.StatusOK, sum)
}

func (s *Server) ingestBatch(w http.ResponseWriter, r *http.Request) {
	ctx, span := otel.Tracer("graph").Start(r.Context(), "api.ingestBatch")
	defer span.End()
	var batch graph.IngestBatch
	if err := json.NewDecoder(r.Body).Decode(&batch); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := s.Store.UpsertBatch(ctx, batch); err != nil {
		logging.WithTrace(ctx, s.Log).Error("ingest batch failed", "error", err, "chunks", len(batch.Chunks), "entities", len(batch.Entities), "edges", len(batch.Edges))
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

type searchReq struct {
	Query     string    `json:"query"`
	Embedding []float32 `json:"embedding,omitempty"`
	TopK      int       `json:"top_k"`
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	ctx, span := otel.Tracer("graph").Start(r.Context(), "api.search")
	defer span.End()
	log := logging.WithTrace(ctx, s.Log)

	var req searchReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.TopK == 0 {
		req.TopK = 5
	}
	bundle, err := s.Store.HybridSearch(ctx, req.Query, req.Embedding, req.TopK)
	if err != nil {
		log.Error("search failed", "error", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	bundle.LatencyMS = time.Since(start).Milliseconds()
	log.Info("search ok", "query", req.Query, "chunks", len(bundle.Chunks), "latency_ms", bundle.LatencyMS)
	writeJSON(w, http.StatusOK, bundle)
}

func (s *Server) inventory(w http.ResponseWriter, r *http.Request) {
	ctx, span := otel.Tracer("graph").Start(r.Context(), "api.inventory")
	defer span.End()
	code := r.PathValue("partCode")
	hit, err := s.Store.CheckInventory(ctx, code)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, hit)
}

func (s *Server) createWO(w http.ResponseWriter, r *http.Request) {
	ctx, span := otel.Tracer("graph").Start(r.Context(), "api.createWO")
	defer span.End()
	var wo graph.WorkOrder
	if err := json.NewDecoder(r.Body).Decode(&wo); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	out, err := s.Store.CreateWorkOrder(ctx, wo)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	logging.WithTrace(ctx, s.Log).Info("work order written to graph", "id", out.ID)
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) captureFix(w http.ResponseWriter, r *http.Request) {
	ctx, span := otel.Tracer("graph").Start(r.Context(), "api.captureFix")
	defer span.End()
	var body struct {
		MachineCode string `json:"machine_code"`
		FaultName   string `json:"fault_name"`
		Description string `json:"description"`
		Technician  string `json:"technician"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	n, err := s.Store.CaptureFix(ctx, body.MachineCode, body.FaultName, body.Description, body.Technician)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusCreated, n)
}

func (s *Server) lineage(w http.ResponseWriter, r *http.Request) {
	ctx, span := otel.Tracer("graph").Start(r.Context(), "api.lineage")
	defer span.End()
	q := r.URL.Query()
	seed := q.Get("seed")
	if seed == "" {
		seed = "LINE3-COMP"
	}
	dir := q.Get("dir")
	if dir == "" {
		dir = q.Get("direction")
	}
	if dir == "" {
		dir = "both"
	}
	hops := 2
	if h := q.Get("hops"); h != "" {
		if parsed, err := strconv.Atoi(h); err == nil && parsed > 0 {
			hops = parsed
		}
	}
	bundle, err := s.Store.Lineage(ctx, seed, dir, hops)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, bundle)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
