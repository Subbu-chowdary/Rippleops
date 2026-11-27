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

	"github.com/rippleops/rippleops/services/graph/internal/graph"
)

func TestAPISearchAndInventory(t *testing.T) {
	ctx := context.Background()
	store := graph.NewMemoryStore(":api-test:")
	if err := store.SeedDemo(ctx); err != nil {
		t.Fatal(err)
	}
	const token = "test-svc-token"
	srv := &Server{Store: store, Log: slog.New(slog.NewTextHandler(os.Stderr, nil)), ServiceToken: token}
	h := srv.Handler()

	body, _ := json.Marshal(map[string]any{"query": "pressure drop seal", "top_k": 3})
	req := httptest.NewRequest(http.MethodPost, "/v1/search", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("search status %d: %s", rr.Code, rr.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/inventory/SEAL-DV-22", nil)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("inventory status %d: %s", rr.Code, rr.Body.String())
	}

	woBody, _ := json.Marshal(map[string]any{
		"machine_code": "LINE3-COMP", "assignee": "Ravi", "due": "today",
		"description": "seal", "idempotency_key": "api-wo-1",
	})
	req = httptest.NewRequest(http.MethodPost, "/v1/work-orders", bytes.NewReader(woBody))
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("wo without token want 401 got %d: %s", rr.Code, rr.Body.String())
	}

	req = httptest.NewRequest(http.MethodPost, "/v1/work-orders", bytes.NewReader(woBody))
	req.Header.Set("X-RippleOps-Service-Token", token)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated && rr.Code != http.StatusOK {
		t.Fatalf("wo status %d: %s", rr.Code, rr.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/lineage?seed=LINE3-COMP&dir=both&hops=2", nil)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("lineage status %d: %s", rr.Code, rr.Body.String())
	}
}
