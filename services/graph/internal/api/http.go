package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/packages/go/logging"
	"github.com/rippleops/rippleops/services/graph/internal/fast"
	"github.com/rippleops/rippleops/services/graph/internal/graph"
	"github.com/rippleops/rippleops/services/graph/internal/loader"
	"go.opentelemetry.io/otel"
)

// Server is the graph microservice HTTP API (single writer per tenant store).
type Server struct {
	Store        graph.Store          // optional single-store mode (tests)
	Tenants      *graph.TenantStores  // distributive multi-tenant mode
	Cache        *graph.TenantCaches  // per-org semantic evidence cache
	Fast         *fast.Client         // Rust embed + hybrid rank
	QueryEmbed   loader.QueryEmbedder // local embeddings: the question is embedded by the documents' model
	DefaultOrg   string               // fallback when header missing (dev/service)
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
	mux.HandleFunc("POST /v1/search/prefetch", s.prefetch)
	mux.HandleFunc("GET /v1/inventory/{partCode}", s.inventory)
	mux.HandleFunc("POST /v1/work-orders", authz.RequireServiceToken(s.ServiceToken, s.createWO))
	mux.HandleFunc("POST /v1/fixes", authz.RequireServiceToken(s.ServiceToken, s.captureFix))
	mux.HandleFunc("GET /v1/graph/summary", s.schema)
	mux.HandleFunc("GET /v1/lineage", s.lineage)
	mux.HandleFunc("GET /v1/graph/neighborhood", s.neighborhood)
	mux.HandleFunc("GET /v1/graph/overview", s.overview)
	mux.HandleFunc("GET /v1/graph/entity", s.entity)
	mux.HandleFunc("GET /v1/graph/entities", s.entities)
	mux.HandleFunc("GET /v1/graph/path", s.path)
	mux.HandleFunc("GET /v1/graph/hierarchy", s.hierarchy)
	mux.HandleFunc("GET /v1/graph/relationships/summary", s.relationshipSummary)
	mux.HandleFunc("GET /v1/store/stats", s.storeStats)
	mux.HandleFunc("GET /v1/graph/lineage", s.lineage)
	mux.HandleFunc("GET /v1/claims/contradictions", s.contradictions)
	mux.HandleFunc("POST /v1/claims/conflicts/resolve", authz.RequireServiceToken(s.ServiceToken, s.resolveConflict))
	mux.HandleFunc("POST /v1/claims/conflicts/{id}/resolve", authz.RequireServiceToken(s.ServiceToken, s.resolveConflict))
	return mux
}

func (s *Server) contradictions(w http.ResponseWriter, r *http.Request) {
	store, orgID, err := s.storeFor(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	subject := strings.TrimSpace(r.URL.Query().Get("subject"))
	includeResolved := r.URL.Query().Get("status") == "all"
	type lister interface {
		ListContradictionsFilter(ctx context.Context, subject string, includeResolved bool) ([]map[string]any, error)
	}
	type listerSimple interface {
		ListContradictions(ctx context.Context, subject string) ([]map[string]any, error)
	}
	if ls, ok := store.(lister); ok {
		groups, err := ls.ListContradictionsFilter(r.Context(), subject, includeResolved)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"org_id": orgID, "conflicts": groups, "status": "ok"})
		return
	}
	if ls, ok := store.(listerSimple); ok {
		groups, err := ls.ListContradictions(r.Context(), subject)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"org_id": orgID, "conflicts": groups, "status": "ok"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"org_id": orgID, "conflicts": []any{}, "status": "unsupported_backend"})
}

func (s *Server) resolveConflict(w http.ResponseWriter, r *http.Request) {
	store, orgID, err := s.storeFor(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var body struct {
		ConflictID string `json:"conflict_id"`
		Resolution string `json:"resolution"`
		Note       string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if id := r.PathValue("id"); id != "" && body.ConflictID == "" {
		body.ConflictID = id
	}
	if body.ConflictID == "" || body.Resolution == "" {
		http.Error(w, "conflict_id and resolution required", http.StatusBadRequest)
		return
	}
	type resolver interface {
		ResolveContradiction(ctx context.Context, conflictID, resolution, note, by string) (map[string]any, error)
	}
	rs, ok := store.(resolver)
	if !ok {
		http.Error(w, "resolve unsupported on this backend", http.StatusNotImplemented)
		return
	}
	out, err := rs.ResolveContradiction(r.Context(), body.ConflictID, body.Resolution, body.Note, strings.TrimSpace(r.Header.Get(authz.HeaderUserID)))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	out["org_id"] = orgID
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) storeFor(r *http.Request) (graph.Store, string, error) {
	orgID := strings.TrimSpace(r.Header.Get(authz.HeaderOrgID))
	storeKey := strings.TrimSpace(r.Header.Get(authz.HeaderStoreKey))
	if c, ok := authz.ClaimsFromContext(r.Context()); ok {
		if orgID == "" && c.OrgID != "" {
			orgID = c.OrgID
		}
		if storeKey == "" && c.StoreKey != "" {
			storeKey = c.StoreKey
		}
	}
	if orgID == "" {
		orgID = s.DefaultOrg
	}
	if storeKey == "" {
		storeKey = orgID
	}
	if s.Tenants != nil {
		st, err := s.Tenants.ForOrg(r.Context(), storeKey)
		return st, orgID, err
	}
	if s.Store == nil {
		return nil, orgID, errNoStore
	}
	return s.Store, orgID, nil
}

var errNoStore = errString("graph store not configured")

type errString string

func (e errString) Error() string { return string(e) }

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	body := map[string]any{
		"status":  "ok",
		"service": "graph",
		"mode":    "single",
	}
	if s.Tenants != nil {
		body["mode"] = "multi_tenant"
		body["tenants"] = s.Tenants.Stats()
	} else if s.Store != nil {
		body["backend"] = s.Store.Backend()
	}
	if s.Cache != nil {
		body["cache"] = s.Cache.Stats()
	}
	if s.Fast != nil && s.Fast.Enabled() {
		body["fast"] = true
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) schema(w http.ResponseWriter, r *http.Request) {
	ctx, span := otel.Tracer("graph").Start(r.Context(), "api.schema")
	defer span.End()
	store, orgID, err := s.storeFor(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	sum, err := store.Schema(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	sum.OrgID = orgID
	writeJSON(w, http.StatusOK, sum)
}

func (s *Server) seed(w http.ResponseWriter, r *http.Request) {
	ctx, span := otel.Tracer("graph").Start(r.Context(), "api.seed")
	defer span.End()
	log := logging.WithTrace(ctx, s.Log)
	store, orgID, err := s.storeFor(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := store.SeedDemo(ctx); err != nil {
		log.Error("seed failed", "error", err, "org_id", orgID)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	sum, _ := store.Schema(ctx)
	sum.OrgID = orgID
	log.Info("demo graph seeded", "backend", sum.Backend, "chunks", sum.ChunkCount, "org_id", orgID)
	writeJSON(w, http.StatusOK, sum)
}

func (s *Server) ingestBatch(w http.ResponseWriter, r *http.Request) {
	ctx, span := otel.Tracer("graph").Start(r.Context(), "api.ingestBatch")
	defer span.End()
	store, orgID, err := s.storeFor(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var batch graph.IngestBatch
	if err := json.NewDecoder(r.Body).Decode(&batch); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := store.UpsertBatch(ctx, batch); err != nil {
		logging.WithTrace(ctx, s.Log).Error("ingest batch failed", "error", err, "org_id", orgID, "chunks", len(batch.Chunks), "entities", len(batch.Entities), "edges", len(batch.Edges))
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "org_id": orgID})
}

type searchReq struct {
	Query      string    `json:"query"`
	Embedding  []float32 `json:"embedding,omitempty"`
	TopK       int       `json:"top_k"`
	Principals []string  `json:"principals,omitempty"`
}

func principalsFrom(r *http.Request, body []string) []string {
	if len(body) > 0 {
		return body
	}
	raw := strings.TrimSpace(r.Header.Get("X-RippleOps-Principals"))
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	ctx, span := otel.Tracer("graph").Start(r.Context(), "api.search")
	defer span.End()
	log := logging.WithTrace(ctx, s.Log)

	store, orgID, err := s.storeFor(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var req searchReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.TopK == 0 {
		req.TopK = 5
	}
	bundle, err := s.hotRetrieveACL(ctx, store, orgID, req.Query, req.Embedding, req.TopK, principalsFrom(r, req.Principals))
	if err != nil {
		log.Error("search failed", "error", err, "org_id", orgID)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	bundle.LatencyMS = time.Since(start).Milliseconds()
	log.Info("search ok", "query", req.Query, "chunks", len(bundle.Chunks), "latency_ms", bundle.LatencyMS,
		"cache_hit", bundle.CacheHit, "ranker", bundle.Ranker, "org_id", orgID)
	writeJSON(w, http.StatusOK, bundle)
}

func (s *Server) prefetch(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	ctx, span := otel.Tracer("graph").Start(r.Context(), "api.prefetch")
	defer span.End()
	store, orgID, err := s.storeFor(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var req searchReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Query) == "" {
		http.Error(w, "query required", http.StatusBadRequest)
		return
	}
	if req.TopK == 0 {
		req.TopK = 5
	}
	// Warm cache asynchronously-friendly: still sync but intended for Live partials.
	bundle, err := s.hotRetrieve(ctx, store, orgID, req.Query, req.Embedding, req.TopK)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	bundle.LatencyMS = time.Since(start).Milliseconds()
	writeJSON(w, http.StatusOK, map[string]any{
		"status":     "ok",
		"prefetch":   true,
		"cache_hit":  bundle.CacheHit,
		"latency_ms": bundle.LatencyMS,
		"chunks":     len(bundle.Chunks),
		"org_id":     orgID,
	})
}

func (s *Server) inventory(w http.ResponseWriter, r *http.Request) {
	ctx, span := otel.Tracer("graph").Start(r.Context(), "api.inventory")
	defer span.End()
	store, _, err := s.storeFor(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	code := r.PathValue("partCode")
	hit, err := store.CheckInventory(ctx, code)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, hit)
}

func (s *Server) createWO(w http.ResponseWriter, r *http.Request) {
	ctx, span := otel.Tracer("graph").Start(r.Context(), "api.createWO")
	defer span.End()
	store, orgID, err := s.storeFor(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var wo graph.WorkOrder
	if err := json.NewDecoder(r.Body).Decode(&wo); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	out, err := store.CreateWorkOrder(ctx, wo)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	logging.WithTrace(ctx, s.Log).Info("work order written to graph", "id", out.ID, "org_id", orgID)
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) captureFix(w http.ResponseWriter, r *http.Request) {
	ctx, span := otel.Tracer("graph").Start(r.Context(), "api.captureFix")
	defer span.End()
	store, _, err := s.storeFor(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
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
	n, err := store.CaptureFix(ctx, body.MachineCode, body.FaultName, body.Description, body.Technician)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusCreated, n)
}

func (s *Server) lineage(w http.ResponseWriter, r *http.Request) {
	ctx, span := otel.Tracer("graph").Start(r.Context(), "api.lineage")
	defer span.End()
	store, _, err := s.storeFor(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	q := r.URL.Query()
	seed := strings.TrimSpace(q.Get("seed"))
	if seed == "" {
		http.Error(w, "seed query param required", http.StatusBadRequest)
		return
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
	bundle, err := store.Lineage(ctx, seed, dir, hops)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, publicLineage(bundle))
}

// publicLineage keeps the provenance chain, chunks included (they show which document a fact came from), but never
// returns text, embeddings or access lists: chunk text is gated by document permissions and is served only by search.
func publicLineage(b graph.LineageBundle) graph.LineageBundle {
	nodes := make([]graph.Node, 0, len(b.Nodes))
	for _, n := range b.Nodes {
		props := make(map[string]any, len(n.Properties))
		for k, v := range n.Properties {
			switch k {
			case "text", "embedding", "principals":
				continue
			}
			props[k] = v
		}
		n.Properties = props
		nodes = append(nodes, n)
	}
	b.Nodes = nodes
	return b
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
