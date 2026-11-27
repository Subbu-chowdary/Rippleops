//go:build relate

package graph

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

func TestRelateSeedSearchInventoryWO(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "rippleops-relate-test")
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))

	store, err := OpenRelate(ctx, dir, log)
	if err != nil {
		t.Fatalf("OpenRelate: %v", err)
	}
	defer func() { _ = store.Close(ctx) }()

	if err := store.SeedDemo(ctx); err != nil {
		t.Fatalf("SeedDemo: %v", err)
	}

	sum, err := store.Schema(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Backend != "relate" {
		t.Fatalf("backend=%s", sum.Backend)
	}
	if sum.ChunkCount < 1 {
		t.Fatalf("expected chunks in relate store: %#v", sum)
	}

	emb := demoEmbed("Line 3 compressor pressure drop seal")
	bundle, err := store.HybridSearch(ctx, "Line 3 compressor pressure drop", emb, 5)
	if err != nil {
		t.Fatalf("HybridSearch: %v", err)
	}
	if len(bundle.Chunks) == 0 {
		t.Fatalf("expected vector/keyword hits: %#v", bundle)
	}

	stock, err := store.CheckInventory(ctx, "SEAL-DV-22")
	if err != nil {
		t.Fatalf("CheckInventory: %v", err)
	}
	if stock.Qty < 1 {
		t.Fatalf("stock %#v", stock)
	}

	wo, err := store.CreateWorkOrder(ctx, WorkOrder{
		MachineCode: "LINE3-COMP", Assignee: "Ravi", Due: "today",
		Description: "Replace seal", IdempotencyKey: "relate-test-wo-1",
	})
	if err != nil {
		t.Fatalf("CreateWorkOrder: %v", err)
	}
	if wo.ID == "" {
		t.Fatal("empty WO id")
	}

	wo2, err := store.CreateWorkOrder(ctx, WorkOrder{
		MachineCode: "LINE3-COMP", Assignee: "Ravi", Due: "today",
		Description: "Replace seal", IdempotencyKey: "relate-test-wo-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if wo2.ID != wo.ID {
		t.Fatalf("idempotent mutation failed %s != %s", wo.ID, wo2.ID)
	}
}
