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

// A decision is recorded against the person the gateway signed in. A name in the request body must never be taken
// for who decided, and the record is readable afterwards in the resolved list.
func TestAConflictDecisionRecordsWhoMadeItFromTheGatewaysHeader(t *testing.T) {
	ctx := context.Background()
	store := graph.NewMemoryStore(":conflict-record:")
	claim := func(id, obj string) graph.Node {
		return graph.Node{ID: id, Labels: []string{"Claim"}, Properties: map[string]any{"id": id, "subject": "LINE3-COMP", "predicate": "REQUIRES", "object": obj}}
	}
	edge := func(id, from, to string) graph.Edge {
		return graph.Edge{ID: id, Type: "CONTRADICTS", From: from, To: to, Properties: map[string]any{"status": "unresolved"}}
	}
	if err := store.UpsertBatch(ctx, graph.IngestBatch{
		Claims: []graph.Node{claim("c-a", "45 Nm"), claim("c-b", "52 Nm")},
		Edges:  []graph.Edge{edge("e1", "c-a", "c-b"), edge("e2", "c-b", "c-a")},
	}); err != nil {
		t.Fatal(err)
	}
	const svc = "graph-svc"
	h := (&Server{Store: store, DefaultOrg: "demo", Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})), ServiceToken: svc}).Handler()

	body, _ := json.Marshal(map[string]any{"conflict_id": "conflict:c-a:c-b", "resolution": "prefer_b", "note": "OEM bulletin is current", "resolved_by": "u-attacker"})
	req := httptest.NewRequest(http.MethodPost, "/v1/claims/conflicts/resolve", bytes.NewReader(body))
	req.Header.Set(authz.HeaderServiceToken, svc)
	req.Header.Set(authz.HeaderUserID, "u-ravi")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("resolve: %d %s", rr.Code, rr.Body.String())
	}

	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/claims/contradictions?status=all", nil))
	var out struct {
		Conflicts []map[string]any `json:"conflicts"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil || len(out.Conflicts) != 1 {
		t.Fatalf("list: %s %v", rr.Body.String(), err)
	}
	c := out.Conflicts[0]
	if c["resolved_by"] != "u-ravi" || c["resolution"] != "prefer_b" || c["resolution_note"] != "OEM bulletin is current" {
		t.Fatalf("the record should name the signed-in person, not the body's claim: %v", c)
	}
}
