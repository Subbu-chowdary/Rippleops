package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/rippleops/rippleops/packages/go/authz"
)

func TestConcurrentConfirmOnlyOneWins(t *testing.T) {
	const svc = "svc-test"
	var hits atomic.Int32
	graph := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"WO-RACE"}`))
	}))
	defer graph.Close()

	srv := NewServer(graph.URL, svc, "", slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})))
	h := srv.Handler()

	body, _ := json.Marshal(map[string]any{"machine_code": "M1", "assignee": "A", "due": "today"})
	req := httptest.NewRequest(http.MethodPost, "/v1/actions/propose", bytes.NewReader(body))
	req.Header.Set(authz.HeaderServiceToken, svc)
	req.Header.Set(authz.HeaderOrgID, "org-a")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	var propResp struct {
		Proposal proposal `json:"proposal"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &propResp)
	pid := propResp.Proposal.ID

	var ok, conflict atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cBody, _ := json.Marshal(map[string]any{"confirm": true, "proposal_id": pid})
			r := httptest.NewRequest(http.MethodPost, "/v1/work-orders", bytes.NewReader(cBody))
			r.Header.Set(authz.HeaderServiceToken, svc)
			r.Header.Set(authz.HeaderOrgID, "org-a")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			switch rec.Code {
			case http.StatusCreated:
				ok.Add(1)
			case http.StatusConflict:
				conflict.Add(1)
			}
		}()
	}
	wg.Wait()
	if ok.Load() != 1 {
		t.Fatalf("want exactly 1 success, got ok=%d conflict=%d hits=%d", ok.Load(), conflict.Load(), hits.Load())
	}
	if hits.Load() != 1 {
		t.Fatalf("graph writes %d", hits.Load())
	}
}

func TestCrossOrgConfirmForbidden(t *testing.T) {
	const svc = "svc-test"
	graph := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("graph must not be called")
	}))
	defer graph.Close()
	srv := NewServer(graph.URL, svc, "", slog.Default())
	h := srv.Handler()

	body, _ := json.Marshal(map[string]any{"machine_code": "M1", "assignee": "A", "due": "today"})
	req := httptest.NewRequest(http.MethodPost, "/v1/actions/propose", bytes.NewReader(body))
	req.Header.Set(authz.HeaderServiceToken, svc)
	req.Header.Set(authz.HeaderOrgID, "org-a")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	var propResp struct {
		Proposal proposal `json:"proposal"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &propResp)

	cBody, _ := json.Marshal(map[string]any{"confirm": true, "proposal_id": propResp.Proposal.ID})
	req = httptest.NewRequest(http.MethodPost, "/v1/work-orders", bytes.NewReader(cBody))
	req.Header.Set(authz.HeaderServiceToken, svc)
	req.Header.Set(authz.HeaderOrgID, "org-b")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("want 403 got %d %s", rr.Code, rr.Body.String())
	}
}
