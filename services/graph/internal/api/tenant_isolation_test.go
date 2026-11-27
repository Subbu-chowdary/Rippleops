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
