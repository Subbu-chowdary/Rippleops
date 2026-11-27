package graph

import (
	"context"
	"log/slog"
	"os"
	"strings"
)

// OpenStore opens the configured graph backend.
// RIPPLEOPS_GRAPH_BACKEND=memory|relate (default: relate when built with -tags relate, else memory).
func OpenStore(ctx context.Context, storePath string, log *slog.Logger) (Store, error) {
	backend := strings.ToLower(strings.TrimSpace(os.Getenv("RIPPLEOPS_GRAPH_BACKEND")))
	if backend == "" {
		backend = defaultBackend()
	}
	log.Info("opening graph store", "backend", backend, "path", storePath)

	switch backend {
	case "relate":
		s, err := OpenRelate(ctx, storePath, log)
		if err != nil {
			log.Error("Relate backend failed", "error", err)
			return nil, err
		}
		// Seed if empty
		sum, _ := s.Schema(ctx)
		if sum.ChunkCount == 0 {
			log.Info("seeding demo plant graph into Relate")
			if err := s.SeedDemo(ctx); err != nil {
				log.Warn("seed failed", "error", err)
			}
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
