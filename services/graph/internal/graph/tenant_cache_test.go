package graph

import (
	"testing"
	"time"
)

func TestTenantCacheHitMiss(t *testing.T) {
	c := NewTenantCaches(time.Minute, 8)
	_, ok := c.Get("org-a", "pressure drop")
	if ok {
		t.Fatal("expected miss")
	}
	c.Put("org-a", "pressure drop", EvidenceBundle{Query: "pressure drop", Chunks: []ChunkEvidence{{ID: "c1", Text: "seal"}}})
	hit, ok := c.Get("org-a", "  Pressure   Drop ")
	if !ok || !hit.CacheHit || len(hit.Chunks) != 1 {
		t.Fatalf("expected normalized cache hit %#v", hit)
	}
	_, ok = c.Get("org-b", "pressure drop")
	if ok {
		t.Fatal("org isolation")
	}
}

func TestTenantCacheEvict(t *testing.T) {
	c := NewTenantCaches(time.Minute, 2)
	c.Put("o", "q1", EvidenceBundle{Query: "q1"})
	c.Put("o", "q2", EvidenceBundle{Query: "q2"})
	c.Put("o", "q3", EvidenceBundle{Query: "q3"})
	stats := c.Stats()
	if stats["entries"].(int) != 2 {
		t.Fatalf("entries=%v", stats["entries"])
	}
}
