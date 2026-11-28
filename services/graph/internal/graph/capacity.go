package graph

import (
	"fmt"
	"os"
	"strconv"
	"sync/atomic"
)

// CapacityGate rejects growth writes before OOM (P8 / Relate research).
// Logical caps are approximate (chunk+entity counts) until FFI exposes Relate logical size.
type CapacityGate struct {
	MaxChunks   int64 // 0 = unlimited
	MaxEntities int64
	MaxOpenHint int // documented for TenantStores; enforced there
}

func CapacityFromEnv() CapacityGate {
	return CapacityGate{
		MaxChunks:   envInt64("RIPPLEOPS_GRAPH_MAX_CHUNKS", 250_000),
		MaxEntities: envInt64("RIPPLEOPS_GRAPH_MAX_ENTITIES", 500_000),
		MaxOpenHint: int(envInt64("RIPPLEOPS_TENANT_MAX_OPEN", 16)),
	}
}

func envInt64(k string, def int64) int64 {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 {
		return def
	}
	return n
}

// ErrCapacity is returned when a store would exceed its budget (non-retryable).
type ErrCapacity struct {
	Kind  string
	Used  int64
	Limit int64
}

func (e ErrCapacity) Error() string {
	return fmt.Sprintf("capacity exceeded: kind=%s used=%d limit=%d", e.Kind, e.Used, e.Limit)
}

// Counter tracks approximate logical size for memory backend / admission.
type Counter struct {
	chunks   atomic.Int64
	entities atomic.Int64
}

func (c *Counter) AddBatch(batch IngestBatch) {
	c.chunks.Add(int64(len(batch.Chunks)))
	c.entities.Add(int64(len(batch.Entities) + len(batch.Claims) + len(batch.Documents) + len(batch.DocumentVersions)))
}

func (c *Counter) Chunks() int64   { return c.chunks.Load() }
func (c *Counter) Entities() int64 { return c.entities.Load() }

func (g CapacityGate) Admit(c *Counter, batch IngestBatch) error {
	if g.MaxChunks > 0 {
		next := c.Chunks() + int64(len(batch.Chunks))
		if next > g.MaxChunks {
			return ErrCapacity{Kind: "chunks", Used: next, Limit: g.MaxChunks}
		}
	}
	if g.MaxEntities > 0 {
		add := int64(len(batch.Entities) + len(batch.Claims) + len(batch.Documents) + len(batch.DocumentVersions))
		next := c.Entities() + add
		if next > g.MaxEntities {
			return ErrCapacity{Kind: "entities", Used: next, Limit: g.MaxEntities}
		}
	}
	return nil
}
