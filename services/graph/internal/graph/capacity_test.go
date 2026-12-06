package graph

import (
	"context"
	"errors"
	"testing"
)

func TestCapacityGateAdmit(t *testing.T) {
	g := CapacityGate{MaxChunks: 2, MaxEntities: 10}
	c := &Counter{}
	batch := IngestBatch{Chunks: []ChunkEvidence{{ID: "c1"}, {ID: "c2"}}}
	if err := g.Admit(c, batch); err != nil {
		t.Fatalf("expected admit: %v", err)
	}
	c.AddBatch(batch)
	err := g.Admit(c, IngestBatch{Chunks: []ChunkEvidence{{ID: "c3"}}})
	var capErr ErrCapacity
	if !errors.As(err, &capErr) || capErr.Kind != "chunks" {
		t.Fatalf("expected chunks capacity error, got %v", err)
	}
}

func TestMemoryStoreRejectsOverCapacity(t *testing.T) {
	t.Setenv("RIPPLEOPS_GRAPH_MAX_CHUNKS", "1")
	t.Setenv("RIPPLEOPS_GRAPH_MAX_ENTITIES", "100")
	s := NewMemoryStore(t.TempDir())
	ctx := context.Background()
	if err := s.UpsertBatch(ctx, IngestBatch{Chunks: []ChunkEvidence{{ID: "a", Text: "one"}}}); err != nil {
		t.Fatal(err)
	}
	err := s.UpsertBatch(ctx, IngestBatch{Chunks: []ChunkEvidence{{ID: "b", Text: "two"}}})
	var capErr ErrCapacity
	if !errors.As(err, &capErr) {
		t.Fatalf("expected ErrCapacity, got %v", err)
	}
}

func TestAdmitRSS(t *testing.T) {
	g := CapacityGate{MaxRSSBytes: 1} // 1 byte — always trip
	err := g.AdmitRSS()
	var capErr ErrCapacity
	if !errors.As(err, &capErr) || capErr.Kind != "rss" {
		t.Fatalf("expected rss capacity error, got %v", err)
	}
}

func TestResolveContradiction(t *testing.T) {
	t.Setenv("RIPPLEOPS_GRAPH_MAX_CHUNKS", "0")
	t.Setenv("RIPPLEOPS_GRAPH_MAX_ENTITIES", "0")
	s := NewMemoryStore(t.TempDir())
	ctx := context.Background()
	batch := IngestBatch{
		Claims: []Node{
			{ID: "cl-1", Labels: []string{"Claim"}, Properties: map[string]any{
				"subject": "Pump A", "predicate": "REQUIRES", "object": "oil X",
			}},
			{ID: "cl-2", Labels: []string{"Claim"}, Properties: map[string]any{
				"subject": "Pump A", "predicate": "REQUIRES", "object": "oil Y",
			}},
		},
		Edges: []Edge{
			{ID: "e1", Type: "CONTRADICTS", From: "cl-1", To: "cl-2", Properties: map[string]any{"status": "unresolved"}},
			{ID: "e2", Type: "CONTRADICTS", From: "cl-2", To: "cl-1", Properties: map[string]any{"status": "unresolved"}},
		},
	}
	if err := s.UpsertBatch(ctx, batch); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ResolveContradiction(ctx, "conflict:cl-1:cl-2", "prefer_a", "", ""); err != nil {
		t.Fatal(err)
	}
	groups, err := s.ListContradictions(ctx, "Pump A")
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 0 {
		t.Fatalf("expected resolved conflicts hidden, got %d", len(groups))
	}
}

func TestListContradictions(t *testing.T) {
	t.Setenv("RIPPLEOPS_GRAPH_MAX_CHUNKS", "0")
	t.Setenv("RIPPLEOPS_GRAPH_MAX_ENTITIES", "0")
	s := NewMemoryStore(t.TempDir())
	ctx := context.Background()
	batch := IngestBatch{
		Claims: []Node{
			{ID: "cl-1", Labels: []string{"Claim"}, Properties: map[string]any{
				"subject": "Pump A", "predicate": "REQUIRES", "object": "oil grade X",
			}},
			{ID: "cl-2", Labels: []string{"Claim"}, Properties: map[string]any{
				"subject": "Pump A", "predicate": "REQUIRES", "object": "oil grade Y",
			}},
		},
		Edges: []Edge{
			{ID: "e1", Type: "CONTRADICTS", From: "cl-1", To: "cl-2"},
			{ID: "e2", Type: "CONTRADICTS", From: "cl-2", To: "cl-1"},
		},
	}
	if err := s.UpsertBatch(ctx, batch); err != nil {
		t.Fatal(err)
	}
	groups, err := s.ListContradictions(ctx, "Pump A")
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 {
		t.Fatalf("expected 1 conflict group, got %d", len(groups))
	}
}
