package api

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/rippleops/rippleops/services/graph/internal/graph"
)

// hotRetrieve runs cache → embed → HybridSearch → optional Rust re-rank.
func (s *Server) hotRetrieve(ctx context.Context, store graph.Store, orgID, query string, embedding []float32, topK int) (graph.EvidenceBundle, error) {
	if topK <= 0 {
		topK = 5
	}
	if s.Cache != nil {
		if hit, ok := s.Cache.Get(orgID, query); ok {
			hit.OrgID = orgID
			hit.Ranker = "cache"
			return hit, nil
		}
	}

	var embedMS, rankMS int64
	emb := embedding
	ranker := "builtin"

	// Only auto hash-embed when chunk vectors are also hash-space (mock).
	// Gemini-stored embeddings must not be queried with hash vectors.
	if len(emb) == 0 && s.Fast != nil && s.Fast.Enabled() && useHashQueryEmbed() {
		t0 := time.Now()
		vecs, err := s.Fast.HashEmbed(ctx, []string{query})
		embedMS = time.Since(t0).Milliseconds()
		if err == nil && len(vecs) > 0 {
			emb = vecs[0]
		}
	}

	bundle, err := store.HybridSearch(ctx, query, emb, topK*2) // over-fetch for re-rank
	if err != nil {
		return bundle, err
	}
	bundle.EmbedMS = embedMS
	bundle.OrgID = orgID

	if s.Fast != nil && s.Fast.Enabled() && len(bundle.Chunks) > 1 {
		texts := make([]string, len(bundle.Chunks))
		cembs := make([][]float32, len(bundle.Chunks))
		for i, c := range bundle.Chunks {
			texts[i] = c.Text
			cembs[i] = c.Embedding
		}
		t1 := time.Now()
		hits, rerr := s.Fast.HybridRank(ctx, query, texts, emb, cembs, topK)
		rankMS = time.Since(t1).Milliseconds()
		if rerr == nil && len(hits) > 0 {
			ordered := make([]graph.ChunkEvidence, 0, len(hits))
			for _, h := range hits {
				if h.Index >= 0 && h.Index < len(bundle.Chunks) {
					ordered = append(ordered, bundle.Chunks[h.Index])
				}
			}
			if len(ordered) > 0 {
				bundle.Chunks = ordered
				ranker = "rust"
			}
		}
	} else if len(bundle.Chunks) > topK {
		bundle.Chunks = bundle.Chunks[:topK]
	}

	bundle.RankMS = rankMS
	bundle.Ranker = ranker
	if s.Cache != nil {
		s.Cache.Put(orgID, query, bundle)
	}
	return bundle, nil
}

func useHashQueryEmbed() bool {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("RIPPLEOPS_EMBEDDING_MODE")))
	switch mode {
	case "gemini", "google":
		return false
	default:
		return true // mock / auto / empty — hash path matches MockEmbedder
	}
}
