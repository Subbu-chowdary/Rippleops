package graph

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

func TestTenantStoresIsolatesOrgs(t *testing.T) {
	t.Setenv("RIPPLEOPS_GRAPH_BACKEND", "memory")
	t.Setenv("RIPPLEOPS_AUTO_SEED", "false")

	ctx := context.Background()
	root := t.TempDir()
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	tenants := NewTenantStores(root, 0, log) // unlimited
	defer func() { _ = tenants.Close(ctx) }()

	a, err := tenants.ForOrg(ctx, "org-alpha")
	if err != nil {
		t.Fatal(err)
	}
	b, err := tenants.ForOrg(ctx, "org-beta")
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("expected distinct store instances per org")
	}

	if _, err := os.Stat(filepath.Join(root, "org-alpha")); err != nil {
		// memory backend may not create dirs until relate; path is still joined for open
		_ = err
	}

	if _, err := tenants.ForOrg(ctx, "../evil"); err == nil {
		t.Fatal("expected sanitize reject for path traversal org id")
	}
	if _, err := tenants.ForOrg(ctx, ""); err == nil {
		t.Fatal("expected reject empty org")
	}

	if _, err := tenants.ForOrg(ctx, "org-gamma"); err != nil {
		t.Fatal(err)
	}
	stats := tenants.Stats()
	if n := stats["open_tenants"].(int); n != 3 {
		t.Fatalf("unlimited open_tenants=%d want 3", n)
	}
}

func TestTenantStoresLRUEviction(t *testing.T) {
	t.Setenv("RIPPLEOPS_GRAPH_BACKEND", "memory")
	t.Setenv("RIPPLEOPS_AUTO_SEED", "false")

	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	tenants := NewTenantStores(t.TempDir(), 2, log)
	defer func() { _ = tenants.Close(ctx) }()

	if _, err := tenants.ForOrg(ctx, "org-alpha"); err != nil {
		t.Fatal(err)
	}
	if _, err := tenants.ForOrg(ctx, "org-beta"); err != nil {
		t.Fatal(err)
	}
	if _, err := tenants.ForOrg(ctx, "org-gamma"); err != nil {
		t.Fatal(err)
	}
	if n := tenants.Stats()["open_tenants"].(int); n != 2 {
		t.Fatalf("after eviction open_tenants=%d want 2", n)
	}
}

func TestSanitizeOrgID(t *testing.T) {
	if sanitizeOrgID("org_1") == "" {
		t.Fatal("org_1 should be valid")
	}
	if sanitizeOrgID("a") != "" {
		t.Fatal("too short")
	}
	if sanitizeOrgID("org/../x") != "" {
		t.Fatal("slash should fail")
	}
}
