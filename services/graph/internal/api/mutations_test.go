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

func TestMutationsRequireServiceToken(t *testing.T) {
	ctx := context.Background()
	store := graph.NewMemoryStore(":mut-test:")
	if err := store.SeedDemo(ctx); err != nil {
		t.Fatal(err)
	}
	const token = "graph-svc"
	srv := &Server{
		Store: store, DefaultOrg: "demo",
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})), ServiceToken: token,
	}
	h := srv.Handler()

	cases := []struct {
		method, path string
		body         string
	}{
		{http.MethodPost, "/v1/seed", `{}`},
		{http.MethodPost, "/v1/ingest/batch", `{"documents":[],"chunks":[],"entities":[],"edges":[]}`},
		{http.MethodPost, "/v1/fixes", `{"machine_code":"LINE3-COMP","fault_name":"pressure","description":"replaced seal","technician":"Ravi"}`},
		{http.MethodPost, "/v1/work-orders", `{"machine_code":"LINE3-COMP","assignee":"Ravi","due":"today","idempotency_key":"m1"}`},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.path, bytes.NewReader([]byte(tc.body)))
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s without token want 401 got %d %s", tc.method, tc.path, rr.Code, rr.Body.String())
		}
	}

	// seed with token succeeds
	req := httptest.NewRequest(http.MethodPost, "/v1/seed", bytes.NewReader([]byte(`{}`)))
	req.Header.Set(authz.HeaderServiceToken, token)
	req.Header.Set(authz.HeaderOrgID, "demo")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK && rr.Code != http.StatusCreated {
		t.Fatalf("seed with token %d %s", rr.Code, rr.Body.String())
	}

	fixBody, _ := json.Marshal(map[string]any{
		"machine_code": "LINE3-COMP", "fault_name": "pressure drop",
		"description": "replaced seal on discharge valve", "technician": "Ravi",
	})
	req = httptest.NewRequest(http.MethodPost, "/v1/fixes", bytes.NewReader(fixBody))
	req.Header.Set(authz.HeaderServiceToken, token)
	req.Header.Set(authz.HeaderOrgID, "demo")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK && rr.Code != http.StatusCreated {
		t.Fatalf("fix with token %d %s", rr.Code, rr.Body.String())
	}
}

func TestStoreKeyBinding(t *testing.T) {
	t.Setenv("RIPPLEOPS_GRAPH_BACKEND", "memory")
	t.Setenv("RIPPLEOPS_AUTO_SEED", "false")
	tenants := graph.NewTenantStores(t.TempDir(), 4, slog.Default())
	const token = "graph-svc"
	srv := &Server{
		Tenants: tenants, DefaultOrg: "demo", Cache: graph.NewTenantCaches(0, 8),
		Log: slog.Default(), ServiceToken: token,
	}
	h := srv.Handler()

	batch, _ := json.Marshal(map[string]any{
		"chunks": []map[string]any{{
			"id": "c-unique", "doc_id": "doc-unique", "text": "UNIQUE-STORE-KEY-MARKER seal",
			"language": "en", "page": 1,
		}},
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/ingest/batch", bytes.NewReader(batch))
	req.Header.Set(authz.HeaderServiceToken, token)
	req.Header.Set(authz.HeaderOrgID, "org-a")
	req.Header.Set(authz.HeaderStoreKey, "store-a")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("ingest a %d %s", rr.Code, rr.Body.String())
	}

	q, _ := json.Marshal(map[string]any{"query": "UNIQUE-STORE-KEY-MARKER", "top_k": 5})
	chunkTexts := func(org, store string) string {
		req := httptest.NewRequest(http.MethodPost, "/v1/search", bytes.NewReader(q))
		req.Header.Set(authz.HeaderOrgID, org)
		req.Header.Set(authz.HeaderStoreKey, store)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		var hit map[string]any
		_ = json.Unmarshal(rr.Body.Bytes(), &hit)
		raw, _ := json.Marshal(hit["chunks"])
		return string(raw)
	}
	if a := chunkTexts("org-a", "store-a"); !bytes.Contains([]byte(a), []byte("UNIQUE-STORE-KEY-MARKER")) {
		t.Fatalf("store-a missing marker: %s", a)
	}
	if b := chunkTexts("org-b", "store-b"); bytes.Contains([]byte(b), []byte("UNIQUE-STORE-KEY-MARKER")) {
		t.Fatalf("store-b leaked marker: %s", b)
	}
}
