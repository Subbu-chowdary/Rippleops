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

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/services/graph/internal/graph"
)

// The focused exploration endpoints answer for the caller's organisation only: another organisation's entity is
// not found, and its names never appear in a search.
func TestFocusedExplorationIsPerOrganisation(t *testing.T) {
	t.Setenv("RIPPLEOPS_GRAPH_BACKEND", "memory")
	t.Setenv("RIPPLEOPS_AUTO_SEED", "false")
	ctx := context.Background()
	tenants := graph.NewTenantStores(t.TempDir(), 4, slog.Default())
	defer func() { _ = tenants.Close(ctx) }()
	srv := &Server{Tenants: tenants, Cache: graph.NewTenantCaches(0, 8), DefaultOrg: "demo", Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))}
	h := srv.Handler()
	a, err := tenants.ForOrg(ctx, "org-a")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.SeedDemo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := tenants.ForOrg(ctx, "org-b"); err != nil {
		t.Fatal(err)
	}
	get := func(org, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set(authz.HeaderOrgID, org)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}

	if rr := get("org-a", "/v1/graph/entity?id=LINE3-COMP"); rr.Code != 200 || !strings.Contains(rr.Body.String(), "machine-l3-comp") {
		t.Fatalf("org-a entity: %d %s", rr.Code, rr.Body.String())
	}
	for _, p := range []string{"/v1/graph/entity?id=LINE3-COMP", "/v1/graph/hierarchy?id=line-3", "/v1/graph/path?from=machine-l3-comp&to=bin-b14"} {
		if rr := get("org-b", p); rr.Code != 404 {
			t.Fatalf("org-b %s: want 404, got %d %s", p, rr.Code, rr.Body.String())
		}
	}
	if rr := get("org-b", "/v1/graph/entities?q=seal"); rr.Code != 200 || strings.Contains(rr.Body.String(), "SEAL") {
		t.Fatalf("org-b search leaked org-a: %d %s", rr.Code, rr.Body.String())
	}

	// Path and search work end to end for the owner.
	rr := get("org-a", "/v1/graph/path?from=machine-l3-comp&to=bin-b14")
	var p graph.PathResult
	if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &p) != nil || !p.Found {
		t.Fatalf("path: %d %s", rr.Code, rr.Body.String())
	}
	if rr := get("org-a", "/v1/graph/entities?q=pump&kind=Machine"); rr.Code != 200 || !strings.Contains(rr.Body.String(), "machine-pump-7") || strings.Contains(rr.Body.String(), "comp-pump7-bearing") {
		t.Fatalf("kind filter: %d %s", rr.Code, rr.Body.String())
	}
	if rr := get("org-a", "/v1/graph/entity"); rr.Code != 400 {
		t.Fatalf("missing id: want 400, got %d", rr.Code)
	}

	// Neighbourhood filters: only parts (and the seed), joined by USES_PART or STOCKED_IN.
	rr = get("org-a", "/v1/graph/neighborhood?seed=fix-seal-replace&hops=1&kind=Part")
	var nb NeighborhoodResponse
	if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &nb) != nil {
		t.Fatalf("neighborhood: %d %s", rr.Code, rr.Body.String())
	}
	for _, n := range nb.Nodes {
		if n.ID != "fix-seal-replace" && n.Labels[0] != "Part" {
			t.Fatalf("kind filter let %s %v through", n.ID, n.Labels)
		}
	}
	if len(nb.Nodes) != 2 || len(nb.Edges) != 1 || nb.Edges[0].Type != "USES_PART" {
		t.Fatalf("want the fix and its part: %+v", nb)
	}
}
