package graph

import (
	"context"
	"log/slog"
	"os"
	"strings"
)

// OpenStore opens the configured graph backend.
// RIPPLEOPS_GRAPH_BACKEND=memory|relate (default memory until Relate FFI is linked).
func OpenStore(ctx context.Context, storePath string, log *slog.Logger) (Store, error) {
	backend := strings.ToLower(strings.TrimSpace(os.Getenv("RIPPLEOPS_GRAPH_BACKEND")))
	if backend == "" {
		backend = "memory"
	}
	log.Info("opening graph store", "backend", backend, "path", storePath)

	switch backend {
	case "relate":
		s, err := OpenRelate(ctx, storePath, log)
		if err != nil {
			log.Warn("Relate backend failed; falling back to memory", "error", err)
			ms := NewMemoryStore(storePath)
			_ = ms.SeedDemo(ctx)
			return ms, nil
		}
		return s, nil
	default:
		ms := NewMemoryStore(storePath)
		if err := ms.SeedDemo(ctx); err != nil {
			return nil, err
		}
		log.Info("memory graph seeded with demo plant data")
		return ms, nil
	}
}
