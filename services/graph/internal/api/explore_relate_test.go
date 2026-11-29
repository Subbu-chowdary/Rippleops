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
