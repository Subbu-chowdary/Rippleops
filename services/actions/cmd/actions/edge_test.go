package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/rippleops/rippleops/packages/go/authz"
)

func TestConcurrentConfirmOnlyOneWins(t *testing.T) {
	const svc = "svc-test"
	var hits atomic.Int32
	graph := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet { // conflict lookups are reads
			_, _ = w.Write([]byte(`{"conflicts":[]}`))
			return
		}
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
		// Proposing may look up conflicts (a read); nothing may be written for a foreign organisation.
		if r.Method != http.MethodGet {
			t.Errorf("graph write must not be called: %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"conflicts":[]}`))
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

// A confirm blocked by a conflict writes nothing, so it must not use up the proposal.
func TestBlockedConfirmReleasesReservation(t *testing.T) {
	const svc = "svc-test"
	var blocked atomic.Bool
	var writes atomic.Int32
	graph := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			if blocked.Load() {
				_, _ = w.Write([]byte(`{"conflicts":[{"conflict_id":"c1","status":"unresolved"}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"conflicts":[]}`))
			return
		}
		writes.Add(1)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"WO-1"}`))
	}))
	defer graph.Close()
	h := NewServer(graph.URL, svc, "", slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))).Handler()

	call := func(path string, body map[string]any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
		r.Header.Set(authz.HeaderServiceToken, svc)
		r.Header.Set(authz.HeaderOrgID, "org-a")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	rec := call("/v1/actions/propose", map[string]any{"machine_code": "M1", "assignee": "A", "due": "today"})
	var pr struct{ Proposal proposal }
	_ = json.Unmarshal(rec.Body.Bytes(), &pr)

	blocked.Store(true)
	if c := call("/v1/work-orders", map[string]any{"confirm": true, "proposal_id": pr.Proposal.ID}).Code; c != http.StatusConflict {
		t.Fatalf("blocked confirm want 409, got %d", c)
	}
	blocked.Store(false)
	if c := call("/v1/work-orders", map[string]any{"confirm": true, "proposal_id": pr.Proposal.ID}).Code; c != http.StatusCreated {
		t.Fatalf("confirm after resolving want 201, got %d", c)
	}
	if writes.Load() != 1 {
		t.Fatalf("want exactly one work order write, got %d", writes.Load())
	}
}

// Two different proposals confirmed in the same second must not share an idempotency key.
func TestDefaultIdempotencyKeyIsPerProposal(t *testing.T) {
	const svc = "svc-test"
	var mu sync.Mutex
	keys := map[string]int{}
	graph := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"conflicts":[]}`))
			return
		}
		var b struct {
			Key string `json:"idempotency_key"`
		}
		_ = json.NewDecoder(r.Body).Decode(&b)
		mu.Lock()
		keys[b.Key]++
		mu.Unlock()
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"WO"}`))
	}))
	defer graph.Close()
	h := NewServer(graph.URL, svc, "", slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))).Handler()
	call := func(path string, body map[string]any) []byte {
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
		r.Header.Set(authz.HeaderServiceToken, svc)
		r.Header.Set(authz.HeaderOrgID, "org-a")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Body.Bytes()
	}
	for _, who := range []string{"Meena", "Suresh"} {
		var pr struct{ Proposal proposal }
		_ = json.Unmarshal(call("/v1/actions/propose", map[string]any{"machine_code": "M1", "assignee": who, "due": "today"}), &pr)
		call("/v1/work-orders", map[string]any{"confirm": true, "proposal_id": pr.Proposal.ID})
	}
	if len(keys) != 2 {
		t.Fatalf("want 2 distinct idempotency keys, got %v", keys)
	}
}

// One organisation can never list another's work orders, and a caller with no organisation gets an error, not everything.
func TestProposalListIsTenantIsolated(t *testing.T) {
	const svc = "svc-test"
	graph := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"conflicts":[]}`)) }))
	defer graph.Close()
	h := NewServer(graph.URL, svc, "", slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))).Handler()
	do := func(method, path, org string, body map[string]any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest(method, path, bytes.NewReader(raw))
		r.Header.Set(authz.HeaderServiceToken, svc)
		if org != "" {
			r.Header.Set(authz.HeaderOrgID, org)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	do(http.MethodPost, "/v1/actions/propose", "org-a", map[string]any{"machine_code": "ALPHA-ONLY", "assignee": "A", "due": "today"})
	do(http.MethodPost, "/v1/actions/propose", "org-b", map[string]any{"machine_code": "BETA-ONLY", "assignee": "B", "due": "today"})

	a := do(http.MethodGet, "/v1/actions/proposals", "org-a", nil).Body.String()
	b := do(http.MethodGet, "/v1/actions/proposals", "org-b", nil).Body.String()
	if !strings.Contains(a, "ALPHA-ONLY") || strings.Contains(a, "BETA-ONLY") {
		t.Fatalf("org-a list wrong: %s", a)
	}
	if !strings.Contains(b, "BETA-ONLY") || strings.Contains(b, "ALPHA-ONLY") {
		t.Fatalf("org-b list wrong: %s", b)
	}
	if rec := do(http.MethodGet, "/v1/actions/proposals", "", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("no organisation must be rejected, got %d %s", rec.Code, rec.Body.String())
	}
}
