package api

import (
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"go.opentelemetry.io/otel"

	"github.com/rippleops/rippleops/services/graph/internal/graph"
)

const (
	maxNeighborhoodHops  = 3
	maxNeighborhoodNodes = 150
)

// NeighborhoodResponse is a bounded, display-safe view around one entity for the console graph explorer.
type NeighborhoodResponse struct {
	Seed      string       `json:"seed"`
	Hops      int          `json:"hops"`
	Nodes     []graph.Node `json:"nodes"`
	Edges     []graph.Edge `json:"edges"`
	Truncated bool         `json:"truncated"`
	Omitted   int          `json:"omitted_chunks"`
}

// publicNeighborhood trims a lineage bundle for display: it never returns Chunk nodes (their text is gated by
// document permissions and is only served through search) and strips embeddings and free text from properties.
// The result is capped so one request cannot pull the whole graph.
func publicNeighborhood(b graph.LineageBundle) NeighborhoodResponse {
	out := NeighborhoodResponse{Seed: b.Seed, Hops: b.Hops, Nodes: []graph.Node{}, Edges: []graph.Edge{}}
	keep := map[string]bool{}
	chunk := map[string]bool{}
	for _, n := range b.Nodes {
		isChunk := false
		for _, l := range n.Labels {
			if l == "Chunk" {
				isChunk = true
			}
		}
		if isChunk {
			chunk[n.ID] = true
			out.Omitted++
			continue
		}
		if len(out.Nodes) >= maxNeighborhoodNodes {
			out.Truncated = true
			continue
		}
		props := map[string]any{}
		for k, v := range n.Properties {
			switch k {
			case "text", "embedding", "principals":
				continue
			}
			props[k] = v
		}
		n.Properties = props
		keep[n.ID] = true
		out.Nodes = append(out.Nodes, n)
	}
	for _, e := range b.Edges {
		if keep[e.From] && keep[e.To] && !chunk[e.From] && !chunk[e.To] {
			out.Edges = append(out.Edges, e)
		}
	}
	return out
}

func (s *Server) neighborhood(w http.ResponseWriter, r *http.Request) {
	ctx, span := otel.Tracer("graph").Start(r.Context(), "api.neighborhood")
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
	hops := 2
	if h, err := strconv.Atoi(q.Get("hops")); err == nil && h > 0 {
		hops = h
	}
	if hops > maxNeighborhoodHops {
		hops = maxNeighborhoodHops
	}
	bundle, err := store.Lineage(ctx, seed, "both", hops)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, filterNeighborhood(publicNeighborhood(bundle), q["kind"], q["rel"]))
}

// StoreStats describes the graph store behind this organisation: what it is and how much it holds.
type StoreStats struct {
	Mode       string         `json:"mode"`
	Store      string         `json:"store"`
	OrgID      string         `json:"org_id,omitempty"`
	Nodes      int            `json:"nodes"`
	Edges      int            `json:"edges"`
	Chunks     int            `json:"chunks"`
	NodeCounts map[string]int `json:"node_counts"`
	EdgeCounts map[string]int `json:"edge_counts"`
}

func statsFrom(sum graph.SchemaSummary) StoreStats {
	st := StoreStats{Mode: sum.Backend, OrgID: sum.OrgID, Chunks: sum.ChunkCount, NodeCounts: sum.NodeCounts, EdgeCounts: sum.EdgeCounts}
	// Only the last path element is shown; the server's directory layout is not for clients.
	if sum.StorePath != "" {
		st.Store = filepath.Base(sum.StorePath)
	}
	for _, n := range sum.NodeCounts {
		st.Nodes += n
	}
	for _, n := range sum.EdgeCounts {
		st.Edges += n
	}
	return st
}

func (s *Server) storeStats(w http.ResponseWriter, r *http.Request) {
	ctx, span := otel.Tracer("graph").Start(r.Context(), "api.storeStats")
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
	writeJSON(w, http.StatusOK, statsFrom(sum))
}

const (
	defaultOverviewNodes = 120
	maxOverviewNodes     = 200
)

// OverviewResponse is the organisation-level picture for the console: the most connected entities, how many
// of each kind exist in the whole graph, and whether the view is a subset.
type OverviewResponse struct {
	Nodes      []graph.Node   `json:"nodes"`
	Edges      []graph.Edge   `json:"edges"`
	TotalNodes int            `json:"total_nodes"`
	TotalEdges int            `json:"total_edges"`
	Shown      int            `json:"shown"`
	Truncated  bool           `json:"truncated"`
	KindCounts map[string]int `json:"kind_counts"`
}

func (s *Server) overview(w http.ResponseWriter, r *http.Request) {
	ctx, span := otel.Tracer("graph").Start(r.Context(), "api.overview")
	defer span.End()
	store, _, err := s.storeFor(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	limit := defaultOverviewNodes
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 {
		limit = n
	}
	if limit > maxOverviewNodes {
		limit = maxOverviewNodes
	}
	ov, err := store.Overview(ctx, limit)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// Same display-safety rules as a neighborhood: no chunk nodes, no free text, no embeddings.
	safe := publicNeighborhood(graph.LineageBundle{Nodes: ov.Nodes, Edges: ov.Edges})
	counts := map[string]int{}
	if sum, err := store.Schema(ctx); err == nil {
		for k, v := range sum.NodeCounts {
			if k != "Chunk" {
				counts[k] = v
			}
		}
	}
	writeJSON(w, http.StatusOK, OverviewResponse{
		Nodes: safe.Nodes, Edges: safe.Edges, TotalNodes: ov.TotalNodes, TotalEdges: ov.TotalEdges,
		Shown: len(safe.Nodes), Truncated: ov.TotalNodes > len(safe.Nodes), KindCounts: counts,
	})
}

func (s *Server) relationshipSummary(w http.ResponseWriter, r *http.Request) {
	ctx, span := otel.Tracer("graph").Start(r.Context(), "api.relationshipSummary")
	defer span.End()
	store, _, err := s.storeFor(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	groups, err := store.RelationshipSummary(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if groups == nil {
		groups = []graph.RelationshipGroup{}
	}
	total := 0
	for _, g := range groups {
		total += g.Count
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": groups, "total": total})
}
