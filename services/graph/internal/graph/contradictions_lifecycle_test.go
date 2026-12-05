package graph

import (
	"context"
	"testing"
)

type contradictionStore interface {
	Store
	ListContradictionsFilter(ctx context.Context, subject string, includeResolved bool) ([]map[string]any, error)
	ResolveContradiction(ctx context.Context, conflictID, resolution, note string) (map[string]any, error)
}

// runContradictionLifecycle is shared by every backend so list/resolve semantics cannot drift.
func runContradictionLifecycle(t *testing.T, store contradictionStore) {
	t.Helper()
	ctx := context.Background()
	claim := func(id, obj string) Node {
		return Node{ID: id, Labels: []string{"Claim"}, Properties: map[string]any{
			"id": id, "subject": "LINE3-COMP", "predicate": "REQUIRES", "object": obj,
		}}
	}
	edge := func(id, from, to string) Edge {
		return Edge{ID: id, Type: "CONTRADICTS", From: from, To: to, Properties: map[string]any{"status": "unresolved"}}
	}
	err := store.UpsertBatch(ctx, IngestBatch{
		Claims: []Node{claim("claim-a", "torque 45 Nm"), claim("claim-b", "torque 52 Nm")},
		Edges:  []Edge{edge("e-ab", "claim-a", "claim-b"), edge("e-ba", "claim-b", "claim-a")},
	})
	if err != nil {
		t.Fatalf("upsert claims: %v", err)
	}

	list := func(subject string, all bool) []map[string]any {
		t.Helper()
		got, err := store.ListContradictionsFilter(ctx, subject, all)
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		return got
	}

	got := list("line3-comp", false)
	if len(got) != 1 {
		t.Fatalf("want exactly one unresolved conflict (both edge directions collapse), got %d: %#v", len(got), got)
	}
	if id := got[0]["conflict_id"]; id != "conflict:claim-a:claim-b" {
		t.Fatalf("conflict_id=%v", id)
	}
	if n := len(list("some-other-machine", false)); n != 0 {
		t.Fatalf("subject filter must exclude other machines, got %d", n)
	}

	// A decision the system does not know is refused on every backend, and leaves the conflict open.
	if _, err := store.ResolveContradiction(ctx, "conflict:claim-a:claim-b", "prefer_newest", ""); err == nil {
		t.Fatal("an unknown resolution must be refused")
	}
	if n := len(list("LINE3-COMP", false)); n != 1 {
		t.Fatalf("a refused resolution must leave the conflict open, got %d open", n)
	}

	if _, err := store.ResolveContradiction(ctx, "conflict:claim-a:claim-b", "escalate", "ask the owner"); err != nil {
		t.Fatalf("escalate: %v", err)
	}
	if n := len(list("LINE3-COMP", false)); n != 1 {
		t.Fatalf("escalate must keep the conflict unresolved so confirm stays blocked, got %d", n)
	}

	out, err := store.ResolveContradiction(ctx, "conflict:claim-a:claim-b", "prefer_a", "SOP v3 is current")
	if err != nil || out["status"] != "resolved" {
		t.Fatalf("prefer_a: out=%v err=%v", out, err)
	}
	if n := len(list("LINE3-COMP", false)); n != 0 {
		t.Fatalf("a resolved conflict must stop blocking, got %d", n)
	}
	all := list("LINE3-COMP", true)
	if len(all) != 1 || all[0]["status"] != "resolved" {
		t.Fatalf("history must still show the resolved conflict: %#v", all)
	}

	if _, err := store.ResolveContradiction(ctx, "not-a-conflict-id", "prefer_a", ""); err == nil {
		t.Fatal("a malformed conflict id must be rejected")
	}
}

func TestMemoryContradictionLifecycle(t *testing.T) {
	runContradictionLifecycle(t, NewMemoryStore(t.TempDir()))
}
