package graph

import (
	"context"
	"testing"
)

func TestMemorySeedSearchInventoryWO(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore(":memory-test:")
	if err := s.SeedDemo(ctx); err != nil {
		t.Fatal(err)
	}

	sum, err := s.Schema(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if sum.ChunkCount < 1 {
		t.Fatalf("expected chunks, got %#v", sum)
	}

	bundle, err := s.HybridSearch(ctx, "Line 3 compressor pressure drop seal", nil, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Chunks) == 0 {
		t.Fatal("expected search hits")
	}
	if len(bundle.TicketIDs) == 0 && len(bundle.PartCodes) == 0 {
		t.Fatalf("expected graph expansion, got %#v", bundle)
	}

	stock, err := s.CheckInventory(ctx, "SEAL-DV-22")
	if err != nil {
		t.Fatal(err)
	}
	if stock.Qty != 3 || stock.Bin != "B-14" {
		t.Fatalf("unexpected stock %#v", stock)
	}

	wo, err := s.CreateWorkOrder(ctx, WorkOrder{
		MachineCode: "LINE3-COMP", Assignee: "Ravi", Due: "today",
		Description: "Replace seal", IdempotencyKey: "test-wo-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if wo.ID == "" {
		t.Fatal("expected WO id")
	}

	// idempotent mutation
	wo2, err := s.CreateWorkOrder(ctx, WorkOrder{
		MachineCode: "LINE3-COMP", Assignee: "Ravi", Due: "today",
		Description: "Replace seal", IdempotencyKey: "test-wo-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if wo2.ID != wo.ID {
		t.Fatalf("idempotency failed: %s vs %s", wo.ID, wo2.ID)
	}

	fix, err := s.CaptureFix(ctx, "LINE3-COMP", "pressure drop", "Replaced seal again", "Ravi")
	if err != nil {
		t.Fatal(err)
	}
	if fix.ID == "" {
		t.Fatal("expected fix id")
	}
}

func TestMemoryLineage(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore(":memory:")
	if err := s.SeedDemo(ctx); err != nil {
		t.Fatal(err)
	}
	bundle, err := s.Lineage(ctx, "LINE3-COMP", "both", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Nodes) < 2 {
		t.Fatalf("expected neighborhood, got %#v", bundle)
	}
}

func TestMemoryUpsertBatchMutation(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore(":memory-batch:")
	err := s.UpsertBatch(ctx, IngestBatch{
		Documents: []Node{{ID: "doc-x", Labels: []string{"Document"}, Properties: map[string]any{"title": "X"}}},
		Chunks: []ChunkEvidence{{
			ID: "chunk-x", DocID: "doc-x", Text: "pressure drop seal test chunk", Language: "en", Page: 1,
			Mentions: []string{}, Embedding: demoEmbed("pressure drop seal"),
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := s.HybridSearch(ctx, "pressure seal", nil, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Chunks) == 0 {
		t.Fatal("expected ingested chunk")
	}
}

// Vectors of different sizes come from different models; they must not be compared by truncating one of them.
func TestCosineRefusesVectorsOfDifferentSizes(t *testing.T) {
	if c := cosine([]float32{1, 0}, []float32{1, 0, 5}); c != 0 {
		t.Fatalf("different sizes must score 0, got %v", c)
	}
	if c := cosine([]float32{1, 0}, []float32{1, 0}); c < 0.99 {
		t.Fatalf("same vector should score 1, got %v", c)
	}
}
