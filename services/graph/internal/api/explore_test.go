package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/rippleops/rippleops/services/graph/internal/graph"
)

func exploreServer(t *testing.T) http.Handler {
	t.Helper()
	store := graph.NewMemoryStore(":explore-test:")
	if err := store.SeedDemo(context.Background()); err != nil {
		t.Fatal(err)
	}
	srv := &Server{Store: store, Cache: graph.NewTenantCaches(0, 32), DefaultOrg: "demo", Log: slog.New(slog.NewTextHandler(os.Stderr, nil)), ServiceToken: "t"}
	return srv.Handler()
}

func TestNeighborhoodIsBoundedAndDisplaySafe(t *testing.T) {
	h := exploreServer(t)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/graph/neighborhood?seed=LINE3-COMP&hops=99", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rr.Code, rr.Body.String())
	}
	var got NeighborhoodResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Hops > maxNeighborhoodHops {
		t.Fatalf("hops %d exceed cap %d", got.Hops, maxNeighborhoodHops)
	}
	if len(got.Nodes) == 0 {
		t.Fatal("expected nodes around the seed machine")
	}
	ids := map[string]bool{}
	for _, n := range got.Nodes {
		ids[n.ID] = true
		for _, l := range n.Labels {
			if l == "Chunk" {
				t.Fatalf("chunk node %s must not be returned", n.ID)
			}
		}
		for _, k := range []string{"text", "embedding", "principals"} {
			if _, ok := n.Properties[k]; ok {
				t.Fatalf("node %s leaks property %q", n.ID, k)
			}
		}
	}
	for _, e := range got.Edges {
		if !ids[e.From] || !ids[e.To] {
			t.Fatalf("edge %s points outside the returned nodes", e.ID)
		}
	}
}

func TestNeighborhoodRequiresSeed(t *testing.T) {
	h := exploreServer(t)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/graph/neighborhood", nil))
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", rr.Code)
	}
}

func TestStoreStatsAddUpAndHidePath(t *testing.T) {
	h := exploreServer(t)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/store/stats", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rr.Code, rr.Body.String())
	}
	var st StoreStats
	if err := json.Unmarshal(rr.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	sum := 0
	for _, n := range st.NodeCounts {
		sum += n
	}
	if st.Nodes != sum || st.Nodes == 0 {
		t.Fatalf("nodes %d != sum of node_counts %d", st.Nodes, sum)
	}
	if st.Mode == "" || strings.Contains(st.Store, "/") {
		t.Fatalf("mode %q store %q: store must be a bare name", st.Mode, st.Store)
	}
}
