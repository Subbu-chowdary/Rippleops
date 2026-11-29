// Package graph is the domain model shared by memory and Relate backends.
package graph

// Node is a typed graph entity.
type Node struct {
	ID         string                 `json:"id"`
	Labels     []string               `json:"labels"`
	Properties map[string]any         `json:"properties"`
}

// Edge is a typed relationship.
type Edge struct {
	ID         string         `json:"id"`
	Type       string         `json:"type"`
	From       string         `json:"from"`
	To         string         `json:"to"`
	Properties map[string]any `json:"properties,omitempty"`
}

// ChunkEvidence is a citable text unit with optional embedding.
type ChunkEvidence struct {
	ID                   string    `json:"id"`
	Text                 string    `json:"text"`
	Language             string    `json:"language"`
	Page                 int       `json:"page"`
	DocID                string    `json:"doc_id"`
	DocVersion           string    `json:"doc_version,omitempty"`
	Mentions             []string  `json:"mentions"` // entity ids
	Embedding            []float32 `json:"embedding,omitempty"`
	Principals           []string  `json:"principals,omitempty"` // empty or ["*"] = tenant-wide
	PermissionPolicyID   string    `json:"permission_policy_id,omitempty"`
}

// DecisionTrace is Ripple Trace output from the Context Loader (why chunks were selected).
type DecisionTrace struct {
	TraceID     string            `json:"trace_id,omitempty"`
	OrgID       string            `json:"org_id,omitempty"`
	WhySelected []string          `json:"why_selected,omitempty"`
	Filters     []string          `json:"filters,omitempty"`
	Ranker      string            `json:"ranker,omitempty"`
	CacheHit    bool              `json:"cache_hit,omitempty"`
	Scores      map[string]float64 `json:"scores,omitempty"`
}

// EvidenceBundle is what the voice agent speaks from.
type EvidenceBundle struct {
	Query      string          `json:"query"`
	Chunks     []ChunkEvidence `json:"chunks"`
	GraphPath  []string        `json:"graph_path"`
	TicketIDs  []string        `json:"ticket_ids"`
	PartCodes  []string        `json:"part_codes"`
	Stock      []StockHit      `json:"stock,omitempty"`
	Owners     []string        `json:"owners,omitempty"`
	LatencyMS  int64           `json:"latency_ms"`
	EmbedMS    int64           `json:"embed_ms,omitempty"`
	RankMS     int64           `json:"rank_ms,omitempty"`
	CacheHit   bool            `json:"cache_hit,omitempty"`
	Ranker     string          `json:"ranker,omitempty"` // rust|builtin|cache
	OrgID      string          `json:"org_id,omitempty"`
	TraceID    string          `json:"trace_id,omitempty"`
	Decision   *DecisionTrace  `json:"decision,omitempty"` // Ripple Trace / Context Loader
}

// StockHit is inventory for a part.
type StockHit struct {
	PartCode string `json:"part_code"`
	Qty      int    `json:"qty"`
	Bin      string `json:"bin"`
}

// WorkOrder is created after spoken confirmation.
type WorkOrder struct {
	ID             string `json:"id"`
	MachineCode    string `json:"machine_code"`
	Assignee       string `json:"assignee"`
	Due            string `json:"due"`
	Description    string `json:"description"`
	IdempotencyKey string `json:"idempotency_key"`
}

// IngestBatch is submitted by Python workers to the Go single-writer.
type IngestBatch struct {
	Documents        []Node          `json:"documents"`
	DocumentVersions []Node          `json:"document_versions,omitempty"`
	Chunks           []ChunkEvidence `json:"chunks"`
	Entities         []Node          `json:"entities"`
	Claims           []Node          `json:"claims,omitempty"`
	Edges            []Edge          `json:"edges"`
}

// PrincipalAllowed reports whether a chunk may be shown to the caller.
// Empty principals or "*" means tenant-visible. Otherwise require intersection.
// Call at every retrieval hop (search + graph expansion) — never only at the first hop.
func PrincipalAllowed(chunkPrincipals, callerPrincipals []string) bool {
	if len(chunkPrincipals) == 0 {
		return true
	}
	for _, p := range chunkPrincipals {
		if p == "*" || p == "" {
			return true
		}
	}
	if len(callerPrincipals) == 0 {
		return false
	}
	allow := map[string]struct{}{}
	for _, p := range chunkPrincipals {
		allow[p] = struct{}{}
	}
	for _, c := range callerPrincipals {
		if _, ok := allow[c]; ok {
			return true
		}
		if c == "*" {
			return true
		}
	}
	return false
}

// FilterChunksACL reapplies principal checks (use after each expansion hop).
func FilterChunksACL(chunks []ChunkEvidence, callerPrincipals []string) []ChunkEvidence {
	if callerPrincipals == nil {
		return chunks
	}
	out := make([]ChunkEvidence, 0, len(chunks))
	for _, c := range chunks {
		if PrincipalAllowed(c.Principals, callerPrincipals) {
			out = append(out, c)
		}
	}
	return out
}

// SchemaSummary describes what the store currently holds.
type SchemaSummary struct {
	Backend    string         `json:"backend"`
	StorePath  string         `json:"store_path"`
	OrgID      string         `json:"org_id,omitempty"`
	NodeCounts map[string]int `json:"node_counts"`
	EdgeCounts map[string]int `json:"edge_counts"`
	ChunkCount int            `json:"chunk_count"`
}

// LineageBundle is a hop-limited neighborhood around a seed entity.
type LineageBundle struct {
	Seed      string `json:"seed"`
	Direction string `json:"direction"`
	Hops      int    `json:"hops"`
	Nodes     []Node `json:"nodes"`
	Edges     []Edge `json:"edges"`
}

// OverviewBundle is the organisation-level picture: the most connected entities (never chunks) and the
// relationships among them. Totals say how much of the graph this is.
type OverviewBundle struct {
	Nodes      []Node `json:"nodes"`
	Edges      []Edge `json:"edges"`
	TotalNodes int    `json:"total_nodes"`
	TotalEdges int    `json:"total_edges"`
}

// RelationshipGroup counts relationships of one type between two kinds of entity, for example 12 Ticket REPORTED_ON Machine.
type RelationshipGroup struct {
	SourceKind string `json:"source_kind"`
	Type       string `json:"type"`
	TargetKind string `json:"target_kind"`
	Count      int    `json:"count"`
}
