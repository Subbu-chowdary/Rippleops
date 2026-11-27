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
	srv := &Server{Store: store, Log: slog.New(slog.NewTextHandler(os.Stderr, nil))}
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
	if rr.Code != http.StatusCreated && rr.Code != http.StatusOK {
		t.Fatalf("wo status %d: %s", rr.Code, rr.Body.String())
	}
}
