// Package relate owns the embedded Relate graph database (single writer).
// This is the Graph DB pillar of RippleOps.
package relate

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/rippleops/rippleops/server/internal/logging"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
)

// Store is the single-writer facade over the persistent Relate directory store.
// Real Relate Go client wiring lands in feature/graph-store.
type Store struct {
	path   string
	log    *slog.Logger
	opened bool
}

// Open opens (or creates) the directory store at path. Only one process may write.
func Open(ctx context.Context, path string, log *slog.Logger) (*Store, error) {
	ctx, span := otel.Tracer("rippleops/relate").Start(ctx, "relate.Open")
	defer span.End()
	span.SetAttributes(attribute.String("relate.store_path", path))

	log = logging.WithTrace(ctx, log)
	log.Info("opening Relate directory store", "path", path)

	// TODO: github.com/relatedb/relate/clients/go — open persistent directory store
	s := &Store{path: path, log: log, opened: true}
	log.Info("Relate store ready", "path", path, "mode", "directory")
	return s, nil
}

// Close releases the store handle.
func (s *Store) Close(ctx context.Context) error {
	if s == nil || !s.opened {
		return nil
	}
	s.log.Info("closing Relate store", "path", s.path)
	s.opened = false
	return nil
}

// Path returns the on-disk directory store location.
func (s *Store) Path() string { return s.path }

// HybridSearch is the winning query: vector over Chunk → graph expansion.
func (s *Store) HybridSearch(ctx context.Context, queryEmbedding []float32, topK int) (EvidenceBundle, error) {
	ctx, span := otel.Tracer("rippleops/relate").Start(ctx, "relate.HybridSearch")
	defer span.End()
	span.SetAttributes(attribute.Int("retrieval.top_k", topK))

	log := logging.WithTrace(ctx, s.log)
	log.Info("hybrid search", "top_k", topK, "embedding_dims", len(queryEmbedding))

	if !s.opened {
		return EvidenceBundle{}, fmt.Errorf("relate store not open")
	}
	// TODO: Cypher SEARCH + MENTIONS → Machine/Fault → Ticket → Fix → Part → Bin
	return EvidenceBundle{TraceNote: "stub — wire Relate vector SEARCH + graph expand"}, nil
}

// EvidenceBundle is returned to the voice agent for grounded answers.
type EvidenceBundle struct {
	ChunkIDs  []string `json:"chunk_ids"`
	TicketIDs []string `json:"ticket_ids"`
	GraphPath []string `json:"graph_path"`
	TraceNote string   `json:"trace_note,omitempty"`
}
