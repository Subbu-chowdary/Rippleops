package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/rippleops/rippleops/packages/go/authz"
)

// Workers see only the proposals they raised; people who may see the organisation's activity see all of them. The
// gateway decides which by setting the own-only mark; this service applies it and records who proposed.
func TestOwnOnlyProposals(t *testing.T) {
	const svc = "svc-test"
	srv := NewServer("http://127.0.0.1:1", svc, "jwt-secret", slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})))
	h := srv.Handler()
	send := func(method, path, user string, ownOnly bool, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set(authz.HeaderServiceToken, svc)
		req.Header.Set(authz.HeaderOrgID, "org-a")
		if user != "" {
			req.Header.Set(authz.HeaderUserID, user)
		}
		if ownOnly {
			req.Header.Set(headerOwnOnly, "1")
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}
	propose := func(user string) string {
		rr := send("POST", "/v1/actions/propose", user, false, map[string]any{"machine_code": "LINE3-COMP", "assignee": "Ravi", "due": "today", "proposed_by": "someone-else"})
		var out struct {
			Proposal proposal `json:"proposal"`
		}
		if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil || out.Proposal.ID == "" {
			t.Fatalf("propose: %d %s", rr.Code, rr.Body.String())
		}
		if out.Proposal.ProposedBy != user {
			t.Fatalf("proposed_by = %q, want %q (it comes from the gateway's header, never the body)", out.Proposal.ProposedBy, user)
		}
		return out.Proposal.ID
	}
	mine := propose("u-ravi")
	theirs := propose("u-sita")

	list := func(user string, ownOnly bool) []proposal {
		rr := send("GET", "/v1/actions/proposals", user, ownOnly, nil)
		var out struct {
			Proposals []proposal `json:"proposals"`
		}
		_ = json.Unmarshal(rr.Body.Bytes(), &out)
		return out.Proposals
	}
	if got := list("u-ravi", true); len(got) != 1 || got[0].ID != mine {
		t.Fatalf("own-only list: %+v", got)
	}
	if got := list("", true); len(got) != 0 {
		t.Fatalf("own-only with no person must be empty, got %d", len(got))
	}
	if got := list("u-manager", false); len(got) != 2 {
		t.Fatalf("someone with activity_view sees all, got %d", len(got))
	}
	if rr := send("GET", "/v1/actions/proposals/"+theirs, "u-ravi", true, nil); rr.Code != http.StatusNotFound {
		t.Fatalf("someone else's proposal must be hidden: %d", rr.Code)
	}
	if rr := send("GET", "/v1/actions/proposals/"+mine, "u-ravi", true, nil); rr.Code != http.StatusOK {
		t.Fatalf("your own proposal: %d", rr.Code)
	}
}
