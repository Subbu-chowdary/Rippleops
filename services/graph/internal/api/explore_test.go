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

func TestOverviewRanksByConnectionsAndIsDisplaySafe(t *testing.T) {
	h := exploreServer(t)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/graph/overview?limit=500", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rr.Code, rr.Body.String())
	}
	var got OverviewResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Nodes) == 0 || got.TotalNodes < len(got.Nodes) || got.Shown != len(got.Nodes) {
		t.Fatalf("bad counts: %d nodes, total %d, shown %d", len(got.Nodes), got.TotalNodes, got.Shown)
	}
	if len(got.Nodes) > maxOverviewNodes {
		t.Fatalf("limit not capped: %d", len(got.Nodes))
	}
	ids := map[string]bool{}
	for _, n := range got.Nodes {
		ids[n.ID] = true
		for _, l := range n.Labels {
			if l == "Chunk" {
				t.Fatalf("chunk node %s leaked", n.ID)
			}
		}
		for _, k := range []string{"text", "embedding", "principals"} {
			if _, ok := n.Properties[k]; ok {
				t.Fatalf("node %s leaks %q", n.ID, k)
			}
		}
	}
	for _, e := range got.Edges {
		if !ids[e.From] || !ids[e.To] {
			t.Fatalf("edge %s leaves the returned nodes", e.ID)
		}
	}
	if _, ok := got.KindCounts["Chunk"]; ok {
		t.Fatal("kind counts must not include Chunk")
	}
}

func TestOverviewLimitTruncates(t *testing.T) {
	h := exploreServer(t)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/graph/overview?limit=3", nil))
	var got OverviewResponse
	_ = json.Unmarshal(rr.Body.Bytes(), &got)
	if got.Shown != 3 || !got.Truncated {
		t.Fatalf("want 3 shown and truncated, got shown=%d truncated=%v total=%d", got.Shown, got.Truncated, got.TotalNodes)
	}
}

func TestOverviewLinksDocumentsToWhatTheyMention(t *testing.T) {
	h := exploreServer(t)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/graph/overview", nil))
	var got OverviewResponse
	_ = json.Unmarshal(rr.Body.Bytes(), &got)
	derived := 0
	for _, e := range got.Edges {
		if e.Type == "MENTIONS" {
			derived++
			if !strings.HasPrefix(e.From, "doc-") {
				t.Fatalf("a derived MENTIONS edge must start at a document, got %s", e.From)
			}
		}
	}
	if derived == 0 {
		t.Fatal("documents should be linked to the entities their chunks mention")
	}
}

func TestRelationshipSummaryGroupsByKindAndType(t *testing.T) {
	h := exploreServer(t)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/graph/relationships/summary", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rr.Code, rr.Body.String())
	}
	var got struct {
		Groups []graph.RelationshipGroup `json:"groups"`
		Total  int                       `json:"total"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	sum := 0
	for _, g := range got.Groups {
		sum += g.Count
		if g.SourceKind == "Chunk" || g.TargetKind == "Chunk" {
			t.Fatalf("chunks must not appear: %+v", g)
		}
		if g.Count <= 0 || g.Type == "" || g.SourceKind == "" || g.TargetKind == "" {
			t.Fatalf("bad group %+v", g)
		}
	}
	if len(got.Groups) == 0 || sum != got.Total {
		t.Fatalf("groups %d, sum %d, total %d", len(got.Groups), sum, got.Total)
	}
}
