//go:build relate

package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/rippleops/rippleops/services/graph/internal/graph"
)

// The explorer endpoints must work on the real Relate store, not only the in-memory one.
func TestExploreEndpointsOnRelate(t *testing.T) {
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	store, err := graph.OpenRelate(ctx, filepath.Join(t.TempDir(), "explore-relate"), log)
	if err != nil {
		t.Fatalf("OpenRelate: %v", err)
	}
	defer func() { _ = store.Close(ctx) }()
	if err := store.SeedDemo(ctx); err != nil {
		t.Fatal(err)
	}
	h := (&Server{Store: store, Cache: graph.NewTenantCaches(0, 32), DefaultOrg: "demo", Log: log, ServiceToken: "t"}).Handler()

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/store/stats", nil))
	var st StoreStats
	if rr.Code != http.StatusOK || json.Unmarshal(rr.Body.Bytes(), &st) != nil {
		t.Fatalf("stats %d %s", rr.Code, rr.Body.String())
	}
	if st.Mode != "relate" || st.Nodes == 0 || st.Edges == 0 || st.Chunks == 0 {
		t.Fatalf("unexpected stats: %+v", st)
	}

	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/graph/neighborhood?seed=LINE3-COMP&hops=2", nil))
	var nb NeighborhoodResponse
	if rr.Code != http.StatusOK || json.Unmarshal(rr.Body.Bytes(), &nb) != nil {
		t.Fatalf("neighborhood %d %s", rr.Code, rr.Body.String())
	}
	if len(nb.Nodes) < 3 || len(nb.Edges) < 2 {
		t.Fatalf("expected a connected neighborhood, got %d nodes %d edges", len(nb.Nodes), len(nb.Edges))
	}
	for _, n := range nb.Nodes {
		for _, l := range n.Labels {
			if l == "Chunk" {
				t.Fatalf("chunk node leaked: %s", n.ID)
			}
		}
		if _, ok := n.Properties["text"]; ok {
			t.Fatalf("node %s leaks text", n.ID)
		}
	}
	t.Logf("relate: %d nodes %d edges %d chunks; neighborhood %d nodes %d edges", st.Nodes, st.Edges, st.Chunks, len(nb.Nodes), len(nb.Edges))
}

func TestOverviewOnRelate(t *testing.T) {
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	store, err := graph.OpenRelate(ctx, filepath.Join(t.TempDir(), "overview-relate"), log)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close(ctx) }()
	if err := store.SeedDemo(ctx); err != nil {
		t.Fatal(err)
	}
	h := (&Server{Store: store, Cache: graph.NewTenantCaches(0, 32), DefaultOrg: "demo", Log: log, ServiceToken: "t"}).Handler()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/graph/overview", nil))
	var ov OverviewResponse
	if rr.Code != http.StatusOK || json.Unmarshal(rr.Body.Bytes(), &ov) != nil {
		t.Fatalf("overview %d %s", rr.Code, rr.Body.String())
	}
	if len(ov.Nodes) < 10 || len(ov.Edges) < 8 {
		t.Fatalf("want the whole small org graph, got %d nodes %d edges", len(ov.Nodes), len(ov.Edges))
	}
	var machine *graph.Node
	for i := range ov.Nodes {
		if ov.Nodes[i].ID == "machine-l3-comp" {
			machine = &ov.Nodes[i]
		}
		for _, l := range ov.Nodes[i].Labels {
			if l == "Chunk" {
				t.Fatalf("chunk leaked: %s", ov.Nodes[i].ID)
			}
		}
	}
	if machine == nil || machine.Properties["type"] != "screw_compressor" {
		t.Fatalf("the machine must come back with its real properties, got %+v", machine)
	}
	if ov.Nodes[0].ID != "machine-l3-comp" {
		t.Fatalf("most connected entity should lead, got %s", ov.Nodes[0].ID)
	}
	if len(ov.Edges) < ov.TotalEdges {
		t.Fatalf("for a graph this small the view shows every relationship: edges %d < total %d", len(ov.Edges), ov.TotalEdges)
	}
	linked := map[string]bool{}
	for _, e := range ov.Edges {
		linked[e.From], linked[e.To] = true, true
	}
	for _, n := range ov.Nodes {
		if !linked[n.ID] {
			t.Fatalf("entity %s is isolated in the overview: documents must link to what they mention", n.ID)
		}
	}
	t.Logf("overview: %d nodes (total %d), %d edges (total %d), first=%s", len(ov.Nodes), ov.TotalNodes, len(ov.Edges), ov.TotalEdges, ov.Nodes[0].ID)
}

func TestRelationshipSummaryOnRelate(t *testing.T) {
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	store, err := graph.OpenRelate(ctx, filepath.Join(t.TempDir(), "summary-relate"), log)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close(ctx) }()
	if err := store.SeedDemo(ctx); err != nil {
		t.Fatal(err)
	}
	groups, err := store.RelationshipSummary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"Ticket REPORTED_ON Machine": false, "Machine ON_LINE Line": false, "Document MENTIONS Machine": false}
	for _, g := range groups {
		if g.SourceKind == "Chunk" || g.TargetKind == "Chunk" {
			t.Fatalf("chunk leaked: %+v", g)
		}
		want[g.SourceKind+" "+g.Type+" "+g.TargetKind] = true
	}
	for k, ok := range want {
		if !ok {
			t.Fatalf("missing group %q in %+v", k, groups)
		}
	}
	t.Logf("relationship groups: %d", len(groups))
}
