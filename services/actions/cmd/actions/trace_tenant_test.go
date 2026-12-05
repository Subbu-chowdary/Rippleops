package main

import (
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/rippleops/rippleops/packages/go/authz"
)

// The trace ring is shared by every organisation in the process; each one must see only its own events.
func TestTraceIsPerOrganisation(t *testing.T) {
	srv := NewServer("http://127.0.0.1:1", "svc", "jwt-test", slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})))
	srv.Exec.Record("propose", "org-a", "p-a", "work_order", nil)
	srv.Exec.Record("propose", "org-b", "p-b", "work_order", nil)
	h := srv.Handler()
	get := func(org string) []map[string]any {
		req := httptest.NewRequest("GET", "/v1/actions/trace", nil)
		if org != "" {
			req.Header.Set(authz.HeaderOrgID, org)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		var out struct {
			Events []map[string]any `json:"events"`
		}
		if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode %s: %v", rr.Body.String(), err)
		}
		return out.Events
	}
	a := get("org-a")
	if len(a) != 1 || a[0]["proposal_id"] != "p-a" {
		t.Fatalf("org-a should see only its own event, got %v", a)
	}
	if ev := get(""); len(ev) != 0 {
		t.Fatalf("no organisation must see nothing, got %v", ev)
	}
}
