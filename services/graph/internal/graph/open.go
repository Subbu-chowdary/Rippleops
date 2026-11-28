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
			// Soft-fail for local/dev: a corrupt on-disk store should not take down the process.
			if strings.EqualFold(os.Getenv("RIPPLEOPS_RELATE_REQUIRED"), "1") ||
				strings.EqualFold(os.Getenv("RIPPLEOPS_RELATE_REQUIRED"), "true") {
				log.Error("Relate backend failed", "error", err)
				return nil, err
			}
			log.Warn("Relate backend failed — falling back to memory", "error", err, "path", storePath)
			ms := NewMemoryStore(storePath)
			if autoSeed(false) {
				if err := ms.SeedDemo(ctx); err != nil {
					return nil, err
				}
				log.Info("memory graph seeded with demo plant data (relate fallback)")
			}
			return ms, nil
		}
		// Seed only when explicitly enabled (avoid polluting every tenant dir).
		sum, _ := s.Schema(ctx)
		if sum.ChunkCount == 0 && autoSeed(true) {
			log.Info("seeding demo plant graph into Relate")
			if err := s.SeedDemo(ctx); err != nil {
				log.Warn("seed failed", "error", err)
			}
		}
		return s, nil
	default:
		ms := NewMemoryStore(storePath)
		if autoSeed(false) {
			if err := ms.SeedDemo(ctx); err != nil {
				return nil, err
			}
			log.Info("memory graph seeded with demo plant data")
		}
		return ms, nil
	}
}

// autoSeed: RIPPLEOPS_AUTO_SEED=true|false overrides.
// Default: memory backends seed for local tests; relate does not (multi-tenant safe).
func autoSeed(relateBackend bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("RIPPLEOPS_AUTO_SEED")))
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return !relateBackend
	}
}
