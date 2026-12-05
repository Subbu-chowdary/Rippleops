// Package loader is the Context Loader — hybrid retrieve + rank + org cache.
// It is the retrieval face of Ripple Engine; Safe filters tenant before call,
// Trace attaches a DecisionTrace on every EvidenceBundle.
package loader

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/rippleops/rippleops/services/graph/internal/fast"
	"github.com/rippleops/rippleops/services/graph/internal/graph"
)

// FastClient is the rust-fast surface used by Context Loader.
type FastClient interface {
	Enabled() bool
	HashEmbed(ctx context.Context, texts []string) ([][]float32, error)
	HybridRank(ctx context.Context, query string, texts []string, qEmb []float32, cEmbs [][]float32, topK int) ([]fast.RankHit, error)
}

// Loader is Context Loader (cache → embed → hybrid → optional Rust re-rank).
type Loader struct {
	Cache *graph.TenantCaches
	Fast  FastClient
	// Embed, when set, embeds the question with the documents' model (local embeddings); it wins over the hash.
	Embed QueryEmbedder
}

// Retrieve runs the hot retrieval path and stamps Ripple Trace decision metadata.
func (l *Loader) Retrieve(ctx context.Context, store graph.Store, orgID, query string, embedding []float32, topK int) (graph.EvidenceBundle, error) {
	return l.RetrieveACL(ctx, store, orgID, query, embedding, topK, nil)
}

// RetrieveACL filters chunks by principals before model context (P4 / S11).
func (l *Loader) RetrieveACL(ctx context.Context, store graph.Store, orgID, query string, embedding []float32, topK int, principals []string) (graph.EvidenceBundle, error) {
	if topK <= 0 {
		topK = 5
	}
	filters := []string{"tenant:" + orgID}
	if len(principals) > 0 {
		filters = append(filters, "acl:principals")
	}

	if l.Cache != nil {
		if hit, ok := l.Cache.Get(orgID, query); ok {
			hit.OrgID = orgID
			hit.Ranker = "cache"
			hit.CacheHit = true
			hit.Decision = decisionFrom(orgID, "cache", true, hit.Chunks, filters)
			return hit, nil
		}
	}

	var embedMS, rankMS int64
	emb := embedding
	ranker := "builtin"

	if len(emb) == 0 && l.Embed != nil {
		t0 := time.Now()
		if v, err := l.Embed.EmbedQuery(ctx, query); err == nil {
			emb = v
		}
		embedMS = time.Since(t0).Milliseconds()
	}
	if len(emb) == 0 && l.Fast != nil && l.Fast.Enabled() && useHashQueryEmbed() {
		t0 := time.Now()
		vecs, err := l.Fast.HashEmbed(ctx, []string{query})
		embedMS = time.Since(t0).Milliseconds()
		if err == nil && len(vecs) > 0 {
			emb = vecs[0]
		}
	}

	var bundle graph.EvidenceBundle
	var err error
	if ms, ok := store.(interface {
		HybridSearchACL(context.Context, string, []float32, int, []string) (graph.EvidenceBundle, error)
	}); ok && principals != nil {
		bundle, err = ms.HybridSearchACL(ctx, query, emb, topK*2, principals)
	} else {
		bundle, err = store.HybridSearch(ctx, query, emb, topK*2)
		if err == nil && principals != nil {
			filtered := make([]graph.ChunkEvidence, 0, len(bundle.Chunks))
			for _, c := range bundle.Chunks {
				if graph.PrincipalAllowed(c.Principals, principals) {
					filtered = append(filtered, c)
				}
			}
			bundle.Chunks = filtered
		}
	}
	if err != nil {
		return bundle, err
	}
	bundle.EmbedMS = embedMS
	bundle.OrgID = orgID

	if l.Fast != nil && l.Fast.Enabled() && len(bundle.Chunks) > 1 {
		texts := make([]string, len(bundle.Chunks))
		cembs := make([][]float32, len(bundle.Chunks))
		for i, c := range bundle.Chunks {
			texts[i] = c.Text
			cembs[i] = c.Embedding
		}
		t1 := time.Now()
		hits, rerr := l.Fast.HybridRank(ctx, query, texts, emb, cembs, topK)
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

	// Re-apply ACL after ranking / truncation (per-hop filter — Retrieval Pivot defense).
	if principals != nil {
		bundle.Chunks = graph.FilterChunksACL(bundle.Chunks, principals)
	}
	bundle.RankMS = rankMS
	bundle.Ranker = ranker
	bundle.Decision = decisionFrom(orgID, ranker, false, bundle.Chunks, filters)
	if l.Cache != nil {
		l.Cache.Put(orgID, query, bundle)
	}
	return bundle, nil
}

func decisionFrom(orgID, ranker string, cacheHit bool, chunks []graph.ChunkEvidence, filters []string) *graph.DecisionTrace {
	why := make([]string, 0, len(chunks))
	for _, c := range chunks {
		if c.ID != "" {
			why = append(why, "chunk:"+c.ID)
		}
	}
	return &graph.DecisionTrace{
		OrgID:       orgID,
		Ranker:      ranker,
		CacheHit:    cacheHit,
		WhySelected: why,
		Filters:     filters,
	}
}

func useHashQueryEmbed() bool {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("RIPPLEOPS_EMBEDDING_MODE")))
	switch mode {
	case "gemini", "google":
		return false
	default:
		return true
	}
}
