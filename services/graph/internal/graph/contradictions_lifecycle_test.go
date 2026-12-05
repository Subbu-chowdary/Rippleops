package graph

import (
	"context"
	"encoding/json"
	"testing"
)

type contradictionStore interface {
	Store
	ListContradictionsFilter(ctx context.Context, subject string, includeResolved bool) ([]map[string]any, error)
	ResolveContradiction(ctx context.Context, conflictID, resolution, note, by string) (map[string]any, error)
}

// runContradictionLifecycle is shared by every backend so list/resolve semantics cannot drift.
func runContradictionLifecycle(t *testing.T, store contradictionStore) {
	t.Helper()
	ctx := context.Background()
	claim := func(id, obj string) Node {
		return Node{ID: id, Labels: []string{"Claim"}, Properties: map[string]any{
			"id": id, "subject": "LINE3-COMP", "predicate": "REQUIRES", "object": obj,
			"doc_id": "doc-" + id, "text": "The flange needs " + obj + ".", "observed_at": "2026-12-01T09:00:00Z",
		}}
	}
	doc := func(id, title string) Node {
		return Node{ID: id, Labels: []string{"Document"}, Properties: map[string]any{"id": id, "title": title}}
	}
	edge := func(id, from, to string) Edge {
		return Edge{ID: id, Type: "CONTRADICTS", From: from, To: to, Properties: map[string]any{"status": "unresolved"}}
	}
	err := store.UpsertBatch(ctx, IngestBatch{
		Documents: []Node{doc("doc-claim-a", "Compressor SOP"), doc("doc-claim-b", "OEM bulletin 7")},
		Claims:    []Node{claim("claim-a", "torque 45 Nm"), claim("claim-b", "torque 52 Nm")},
		Edges:     []Edge{edge("e-ab", "claim-a", "claim-b"), edge("e-ba", "claim-b", "claim-a")},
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

	// Each side says which document it came from, what it said and when it was seen.
	open0 := list("LINE3-COMP", false)[0]
	for i, want := range []struct{ title, text string }{{"Compressor SOP", "The flange needs torque 45 Nm."}, {"OEM bulletin 7", "The flange needs torque 52 Nm."}} {
		p := claimProps(t, open0, i)
		if p["doc_title"] != want.title || p["text"] != want.text || p["observed_at"] != "2026-12-01T09:00:00Z" || p["doc_id"] == "" {
			t.Fatalf("side %d should carry its source: %v", i, p)
		}
	}
	if _, decided := open0["resolution"]; decided {
		t.Fatalf("an open conflict has no decision yet: %v", open0)
	}

	// A decision the system does not know is refused on every backend, and leaves the conflict open.
	if _, err := store.ResolveContradiction(ctx, "conflict:claim-a:claim-b", "prefer_newest", "", ""); err == nil {
		t.Fatal("an unknown resolution must be refused")
	}
	if n := len(list("LINE3-COMP", false)); n != 1 {
		t.Fatalf("a refused resolution must leave the conflict open, got %d open", n)
	}

	if _, err := store.ResolveContradiction(ctx, "conflict:claim-a:claim-b", "escalate", "ask the owner", ""); err != nil {
		t.Fatalf("escalate: %v", err)
	}
	if n := len(list("LINE3-COMP", false)); n != 1 {
		t.Fatalf("escalate must keep the conflict unresolved so confirm stays blocked, got %d", n)
	}

	out, err := store.ResolveContradiction(ctx, "conflict:claim-a:claim-b", "prefer_a", "SOP v3 is current", "u-ravi")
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
	// The record of the decision: what, why, who and when.
	if all[0]["resolution"] != "prefer_a" || all[0]["resolution_note"] != "SOP v3 is current" || all[0]["resolved_by"] != "u-ravi" {
		t.Fatalf("the decision must be recorded with its reason and who made it: %#v", all[0])
	}
	if at, _ := all[0]["resolved_at"].(string); at == "" {
		t.Fatalf("the decision must say when: %#v", all[0])
	}

	if _, err := store.ResolveContradiction(ctx, "not-a-conflict-id", "prefer_a", "", ""); err == nil {
		t.Fatal("a malformed conflict id must be rejected")
	}
}

func TestMemoryContradictionLifecycle(t *testing.T) {
	runContradictionLifecycle(t, NewMemoryStore(t.TempDir()))
}

// claimProps reads the properties of one side of a conflict, whichever shape the store returned it in.
func claimProps(t *testing.T, entry map[string]any, i int) map[string]any {
	t.Helper()
	raw, err := json.Marshal(entry["claims"])
	if err != nil {
		t.Fatal(err)
	}
	var sides []struct {
		Properties map[string]any `json:"properties"`
	}
	if err := json.Unmarshal(raw, &sides); err != nil || len(sides) != 2 {
		t.Fatalf("claims: %s %v", raw, err)
	}
	return sides[i].Properties
}
