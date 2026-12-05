package graph

import (
	"context"
	"errors"
	"testing"
)

type explorerStore interface {
	Store
	Explorer
}

// runExplorerContract is shared by every backend so entity, search, path and hierarchy cannot drift between them.
func runExplorerContract(t *testing.T, store explorerStore) {
	t.Helper()
	ctx := context.Background()
	if err := store.SeedDemo(ctx); err != nil {
		t.Fatal(err)
	}

	// Entity: by id and by code, with relationships both ways, documents, and nothing private.
	d, err := store.Entity(ctx, "LINE3-COMP")
	if err != nil {
		t.Fatalf("entity by code: %v", err)
	}
	if d.Node.ID != "machine-l3-comp" {
		t.Fatalf("entity by code resolved to %q", d.Node.ID)
	}
	var out, in bool
	for _, r := range d.Relations {
		if r.Node.ID == "" {
			t.Fatalf("relation without a node: %+v", r)
		}
		for _, l := range r.Node.Labels {
			if l == "Chunk" {
				t.Fatalf("a chunk leaked into relations: %s", r.Node.ID)
			}
		}
		out = out || (r.Direction == "out" && r.Type == "ON_LINE" && r.Node.ID == "line-3")
		in = in || (r.Direction == "in" && r.Type == "REPORTED_ON")
	}
	if !out || !in {
		t.Fatalf("want ON_LINE out to line-3 and REPORTED_ON in, got %+v", d.Relations)
	}
	if len(d.Documents) == 0 || d.Documents[0].Chunks == 0 {
		t.Fatalf("the documents that mention the machine should be listed: %+v", d.Documents)
	}
	if _, err := store.Entity(ctx, "no-such-thing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown entity: want ErrNotFound, got %v", err)
	}
	if _, err := store.Entity(ctx, "chunk-sop-4"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a chunk is not an entity: want ErrNotFound, got %v", err)
	}

	// Stock quantity rides on the relationship.
	part, err := store.Entity(ctx, "ORING-24")
	if err != nil {
		t.Fatal(err)
	}
	qty := false
	for _, r := range part.Relations {
		if r.Type == "STOCKED_IN" && r.Properties["qty"] != nil {
			qty = true
		}
	}
	if !qty {
		t.Fatalf("STOCKED_IN should carry the quantity: %+v", part.Relations)
	}

	// Search: exact code first, kinds filter, chunks never.
	hits, err := store.FindEntities(ctx, "seal", nil, 10)
	if err != nil || len(hits) < 2 {
		t.Fatalf("search seal: %v %v", hits, err)
	}
	for _, h := range hits {
		if _, ok := h.Properties["text"]; ok {
			t.Fatalf("search returned text on %s", h.ID)
		}
		for _, l := range h.Labels {
			if l == "Chunk" {
				t.Fatalf("search returned a chunk: %s", h.ID)
			}
		}
	}
	hits, err = store.FindEntities(ctx, "BRG-6205", nil, 5)
	if err != nil || len(hits) == 0 || hits[0].ID != "part-brg-6205" {
		t.Fatalf("an exact code should rank first: %v %v", hits, err)
	}
	hits, err = store.FindEntities(ctx, "line", []string{"Line"}, 10)
	if err != nil || len(hits) != 3 {
		t.Fatalf("kind filter: want the 3 lines, got %v %v", hits, err)
	}

	// Path: machine to the bin its seal is kept in, through the fix that used the part.
	p, err := FindPath(ctx, store, "machine-l3-comp", "bin-b14", 6)
	if err != nil || !p.Found {
		t.Fatalf("path: %+v %v", p, err)
	}
	if p.Nodes[0].ID != "machine-l3-comp" || p.Nodes[len(p.Nodes)-1].ID != "bin-b14" || len(p.Edges) != len(p.Nodes)-1 {
		t.Fatalf("path must run from the machine to the bin with one edge per step: %+v", p)
	}
	for i, e := range p.Edges {
		a, b := p.Nodes[i].ID, p.Nodes[i+1].ID
		if !((e.From == a && e.To == b) || (e.From == b && e.To == a)) {
			t.Fatalf("edge %d (%s) does not join %s and %s", i, e.ID, a, b)
		}
	}
	if p, err := FindPath(ctx, store, "machine-l3-comp", "bin-b14", 1); err != nil || p.Found {
		t.Fatalf("one hop is not enough to reach the bin: %+v %v", p, err)
	}

	// Hierarchy: plant at the root, the component's chain up to it, the line's machines below it.
	h, err := Hierarchy(ctx, store, "")
	if err != nil || len(h.Children) != 1 || h.Children[0].ID != "plant-1" {
		t.Fatalf("roots: %+v %v", h, err)
	}
	h, err = Hierarchy(ctx, store, "comp-discharge-valve")
	if err != nil {
		t.Fatal(err)
	}
	chain := []string{}
	for _, a := range h.Ancestors {
		chain = append(chain, a.ID)
	}
	if len(chain) != 3 || chain[0] != "plant-1" || chain[1] != "line-3" || chain[2] != "machine-l3-comp" {
		t.Fatalf("ancestors want plant-1 > line-3 > machine-l3-comp, got %v", chain)
	}
	h, err = Hierarchy(ctx, store, "line-2")
	if err != nil || len(h.Children) != 3 {
		t.Fatalf("line 2 holds three machines: %+v %v", h.Children, err)
	}
}

func TestMemoryExplorerContract(t *testing.T) {
	runExplorerContract(t, NewMemoryStore(":explore-test:"))
}
