package graph

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestBenchRetrievalThroughput(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore(":bench:")
	if err := store.SeedDemo(ctx); err != nil {
		t.Fatal(err)
	}
	chunks := make([]ChunkEvidence, 0, 200)
	for i := 0; i < 200; i++ {
		chunks = append(chunks, ChunkEvidence{
			ID: fmt.Sprintf("b-%d", i), DocID: fmt.Sprintf("d-%d", i/10),
			Text:     fmt.Sprintf("Line 3 compressor pressure drop seal inventory spare part sample %d vibration bearing", i),
			Language: "en", Page: 1,
		})
	}
	if err := store.UpsertBatch(ctx, IngestBatch{Chunks: chunks}); err != nil {
		t.Fatal(err)
	}

	queries := []string{
		"pressure drop seal",
		"LINE3-COMP compressor",
		"SEAL-DV-22 inventory",
		"vibration bearing",
		"discharge valve leak",
	}

	const N = 200
	start := time.Now()
	totalChunks := 0
	for i := 0; i < N; i++ {
		q := queries[i%len(queries)]
		b, err := store.HybridSearch(ctx, q, nil, 5)
		if err != nil {
			t.Fatal(err)
		}
		totalChunks += len(b.Chunks)
	}
	elapsed := time.Since(start)
	t.Logf("memory HybridSearch(~203 chunks): n=%d elapsed=%s avg=%s qps=%.1f", N, elapsed, elapsed/N, float64(N)/elapsed.Seconds())

	cache := NewTenantCaches(60*time.Second, 32)
	for i := 0; i < len(queries); i++ {
		b, err := store.HybridSearch(ctx, queries[i], nil, 5)
		if err != nil {
			t.Fatal(err)
		}
		cache.Put("demo", queries[i], b)
	}
	start = time.Now()
	hits := 0
	for i := 0; i < N; i++ {
		if _, ok := cache.Get("demo", queries[i%len(queries)]); ok {
			hits++
		}
	}
	elapsed = time.Since(start)
	t.Logf("org semantic cache warm Get: n=%d hits=%d elapsed=%s avg=%s qps=%.0f", N, hits, elapsed, elapsed/N, float64(N)/elapsed.Seconds())
	t.Logf("chunks_returned_total=%d", totalChunks)
}
