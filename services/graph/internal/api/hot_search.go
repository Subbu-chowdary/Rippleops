package api

import (
	"context"

	"github.com/rippleops/rippleops/services/graph/internal/graph"
	"github.com/rippleops/rippleops/services/graph/internal/loader"
)

// hotRetrieve delegates to Context Loader (Ripple Engine retrieval face).
func (s *Server) hotRetrieve(ctx context.Context, store graph.Store, orgID, query string, embedding []float32, topK int) (graph.EvidenceBundle, error) {
	ld := &loader.Loader{Cache: s.Cache, Fast: s.Fast}
	return ld.Retrieve(ctx, store, orgID, query, embedding, topK)
}
