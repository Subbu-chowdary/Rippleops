package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
)

func TestProposeConfirmHTTP(t *testing.T) {
	const svc = "svc-test"
	var woHits atomic.Int32
	graph := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/work-orders" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get(authz.HeaderServiceToken) != svc {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.Header.Get(authz.HeaderOrgID) != "org-a" {
			http.Error(w, "org", http.StatusBadRequest)
			return
		}
		if r.Header.Get(authz.HeaderStoreKey) != "store-a" {
			http.Error(w, "store", http.StatusBadRequest)
			return
		}
		woHits.Add(1)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"WO-1"}`))
	}))
	defer graph.Close()

	srv := NewServer(graph.URL, svc, "jwt-secret", slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})))
	h := srv.Handler()

	// unauthenticated
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/actions/propose", bytes.NewReader([]byte(`{}`))))
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("propose no auth want 401 got %d", rr.Code)
	}

	// propose with service token + org + store
	body, _ := json.Marshal(map[string]any{
		"machine_code": "LINE3-COMP", "assignee": "Ravi", "due": "today", "description": "seal",
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/actions/propose", bytes.NewReader(body))
	req.Header.Set(authz.HeaderServiceToken, svc)
	req.Header.Set(authz.HeaderOrgID, "org-a")
	req.Header.Set(authz.HeaderStoreKey, "store-a")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("propose %d %s", rr.Code, rr.Body.String())
	}
	var propResp struct {
		Proposal proposal `json:"proposal"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &propResp); err != nil || propResp.Proposal.ID == "" {
		t.Fatalf("proposal decode %#v", propResp)
	}
	pid := propResp.Proposal.ID

	// confirm once
	cBody, _ := json.Marshal(map[string]any{"confirm": true, "proposal_id": pid, "idempotency_key": "k1"})
	req = httptest.NewRequest(http.MethodPost, "/v1/work-orders", bytes.NewReader(cBody))
	req.Header.Set(authz.HeaderServiceToken, svc)
	req.Header.Set(authz.HeaderOrgID, "org-a")
	req.Header.Set(authz.HeaderStoreKey, "store-a")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("confirm %d %s", rr.Code, rr.Body.String())
	}
	if woHits.Load() != 1 {
		t.Fatalf("graph hits %d", woHits.Load())
	}

	// double confirm rejected — no second graph write
	req = httptest.NewRequest(http.MethodPost, "/v1/work-orders", bytes.NewReader(cBody))
	req.Header.Set(authz.HeaderServiceToken, svc)
	req.Header.Set(authz.HeaderOrgID, "org-a")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusConflict {
		t.Fatalf("reuse want 409 got %d %s", rr.Code, rr.Body.String())
	}
	if woHits.Load() != 1 {
		t.Fatalf("graph should not be called again, hits=%d", woHits.Load())
	}
}

func TestConfirmRollsBackOnGraphFailure(t *testing.T) {
	const svc = "svc-test"
	graph := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusBadGateway)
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
	req.Header.Set(authz.HeaderOrgID, "org-a")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadGateway {
		t.Fatalf("want 502 got %d", rr.Code)
	}

	// retry should succeed after rollback
	graphOK := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":"WO-2"}`)
	}))
	defer graphOK.Close()
	srv.GraphURL = graphOK.URL

	req = httptest.NewRequest(http.MethodPost, "/v1/work-orders", bytes.NewReader(cBody))
	req.Header.Set(authz.HeaderServiceToken, svc)
	req.Header.Set(authz.HeaderOrgID, "org-a")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("retry after rollback want 201 got %d %s", rr.Code, rr.Body.String())
	}
}

func TestProposeRequiresOrg(t *testing.T) {
	srv := NewServer("http://example.invalid", "svc", "", slog.Default())
	h := srv.Handler()
	req := httptest.NewRequest(http.MethodPost, "/v1/actions/propose", bytes.NewReader([]byte(`{"machine_code":"M"}`)))
	req.Header.Set(authz.HeaderServiceToken, "svc")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("want 400 got %d", rr.Code)
	}
}

func TestJWTProposeSetsOrg(t *testing.T) {
	tok, err := authz.IssueJWT("jwt-secret", authz.Claims{UserID: "u1", OrgID: "org-jwt", StoreKey: "sk-jwt", Role: "operator"}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	graph := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"WO-J"}`))
	}))
	defer graph.Close()
	srv := NewServer(graph.URL, "svc", "jwt-secret", slog.Default())
	h := srv.Handler()

	body, _ := json.Marshal(map[string]any{"machine_code": "M", "assignee": "A", "due": "d"})
	req := httptest.NewRequest(http.MethodPost, "/v1/actions/propose", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+tok)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("jwt propose %d %s", rr.Code, rr.Body.String())
	}
	var propResp struct {
		Proposal proposal `json:"proposal"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &propResp)
	if propResp.Proposal.OrgID != "org-jwt" {
		t.Fatalf("org %q", propResp.Proposal.OrgID)
	}
}
