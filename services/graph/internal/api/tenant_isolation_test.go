package api

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/services/graph/internal/graph"
)

func TestTenantSearchIsolation(t *testing.T) {
	t.Setenv("RIPPLEOPS_GRAPH_BACKEND", "memory")
	t.Setenv("RIPPLEOPS_AUTO_SEED", "false")
	ctx := context.Background()
	tenants := graph.NewTenantStores(t.TempDir(), 4, slog.Default())
	defer func() { _ = tenants.Close(ctx) }()
	srv := &Server{Tenants: tenants, Cache: graph.NewTenantCaches(0, 8), DefaultOrg: "demo", Log: slog.New(slog.NewTextHandler(os.Stderr, nil))}
	h := srv.Handler()

	seed := func(org, marker string) {
		st, err := tenants.ForOrg(ctx, org)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.UpsertBatch(ctx, graph.IngestBatch{
			Chunks: []graph.ChunkEvidence{{ID: "c-" + org, DocID: "d-" + org, Text: marker + " plant note", Language: "en"}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	seed("org-a", "ALPHA-ONLY-MARKER")
	seed("org-b", "BETA-ONLY-MARKER")

	search := func(org, q string) map[string]any {
		body, _ := json.Marshal(map[string]any{"query": q, "top_k": 5})
		req := httptest.NewRequest(http.MethodPost, "/v1/search", bytes.NewReader(body))
		req.Header.Set(authz.HeaderOrgID, org)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != 200 {
			t.Fatalf("%s search %d %s", org, rr.Code, rr.Body.String())
		}
		var out map[string]any
		_ = json.Unmarshal(rr.Body.Bytes(), &out)
		return out
	}

	a := search("org-a", "ALPHA-ONLY-MARKER")
	b := search("org-b", "BETA-ONLY-MARKER")
	rawA, _ := json.Marshal(a)
	rawB, _ := json.Marshal(b)
	if !bytes.Contains(rawA, []byte("ALPHA-ONLY-MARKER")) {
		t.Fatalf("org-a miss: %s", rawA)
	}
	if bytes.Contains(rawA, []byte("BETA-ONLY-MARKER")) {
		t.Fatal("org-a leaked beta")
	}
	if !bytes.Contains(rawB, []byte("BETA-ONLY-MARKER")) {
		t.Fatalf("org-b miss: %s", rawB)
	}
	if bytes.Contains(rawB, []byte("ALPHA-ONLY-MARKER")) {
		t.Fatal("org-b leaked alpha")
	}
}

// Every explorer endpoint must answer from the caller's own organisation only, even when the caller guesses another
// organisation's entity id or names no organisation-specific data at all.
func TestTenantIsolationExplorerEndpoints(t *testing.T) {
	t.Setenv("RIPPLEOPS_GRAPH_BACKEND", "memory")
	t.Setenv("RIPPLEOPS_AUTO_SEED", "false")
	ctx := context.Background()
	tenants := graph.NewTenantStores(t.TempDir(), 4, slog.Default())
	defer func() { _ = tenants.Close(ctx) }()
	srv := &Server{Tenants: tenants, Cache: graph.NewTenantCaches(0, 8), DefaultOrg: "demo", Log: slog.New(slog.NewTextHandler(os.Stderr, nil))}
	h := srv.Handler()

	seed := func(org, machine, person string) {
		st, err := tenants.ForOrg(ctx, org)
		if err != nil {
			t.Fatal(err)
		}
		err = st.UpsertBatch(ctx, graph.IngestBatch{
			Entities: []graph.Node{
				{ID: machine, Labels: []string{"Machine"}, Properties: map[string]any{"code": machine}},
				{ID: person, Labels: []string{"Person"}, Properties: map[string]any{"name": person}},
			},
			Edges: []graph.Edge{{ID: machine + "-owner", Type: "OWNED_BY", From: machine, To: person}},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	seed("org-a", "ALPHA-MACHINE", "ALPHA-PERSON")
	seed("org-b", "BETA-MACHINE", "BETA-PERSON")

	get := func(org, path string) string {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set(authz.HeaderOrgID, org)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("%s %s: %d %s", org, path, rr.Code, rr.Body.String())
		}
		return rr.Body.String()
	}
	for _, c := range []struct{ org, own, other string }{
		{"org-a", "ALPHA-MACHINE", "BETA-"},
		{"org-b", "BETA-MACHINE", "ALPHA-"},
	} {
		overview := get(c.org, "/v1/graph/overview")
		if !bytes.Contains([]byte(overview), []byte(c.own)) {
			t.Fatalf("%s overview misses its own data: %s", c.org, overview)
		}
		if bytes.Contains([]byte(overview), []byte(c.other)) {
			t.Fatalf("%s overview leaked the other organisation: %s", c.org, overview)
		}
		var nb NeighborhoodResponse // the response echoes the guessed seed, so check the data, not the text
		if err := json.Unmarshal([]byte(get(c.org, "/v1/graph/neighborhood?seed="+c.other+"MACHINE&hops=3")), &nb); err != nil {
			t.Fatal(err)
		}
		if len(nb.Nodes) != 0 || len(nb.Edges) != 0 {
			t.Fatalf("%s guessed the other organisation's entity id and got data: %+v", c.org, nb)
		}
		if st := get(c.org, "/v1/store/stats"); bytes.Contains([]byte(st), []byte(c.other)) {
			t.Fatalf("%s stats leaked: %s", c.org, st)
		}
		sum := get(c.org, "/v1/graph/relationships/summary")
		if !bytes.Contains([]byte(sum), []byte("OWNED_BY")) || bytes.Contains([]byte(sum), []byte(c.other)) {
			t.Fatalf("%s relationship summary wrong: %s", c.org, sum)
		}
	}
}
