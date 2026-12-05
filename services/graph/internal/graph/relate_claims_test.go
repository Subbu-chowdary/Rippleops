//go:build relate

package graph

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

func TestRelateContradictionLifecycle(t *testing.T) {
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	store, err := OpenRelate(ctx, filepath.Join(t.TempDir(), "claims"), log)
	if err != nil {
		t.Fatalf("OpenRelate: %v", err)
	}
	defer func() { _ = store.Close(ctx) }()
	cs, ok := store.(contradictionStore)
	if !ok {
		t.Fatal("RelateStore must implement contradiction listing and resolution")
	}
	runContradictionLifecycle(t, cs)
}

func TestRelateExplorerContract(t *testing.T) {
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	store, err := OpenRelate(ctx, filepath.Join(t.TempDir(), "explore"), log)
	if err != nil {
		t.Fatalf("OpenRelate: %v", err)
	}
	defer func() { _ = store.Close(ctx) }()
	es, ok := store.(explorerStore)
	if !ok {
		t.Fatal("RelateStore must implement Explorer")
	}
	runExplorerContract(t, es)
}
