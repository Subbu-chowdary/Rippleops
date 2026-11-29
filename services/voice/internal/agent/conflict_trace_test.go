package agent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

var testConflicts = []map[string]any{{
	"conflict_id": "cf-1", "subject": "LINE3-COMP", "predicate": "REQUIRES",
	"values": []string{"torque 45 Nm", "torque 52 Nm"},
}}

func conflictServer(t *testing.T, confirmStatus int) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/search", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"cache_hit": true, "ranker": "builtin",
			"chunks":     []map[string]any{{"id": "c1", "text": "Replaced discharge valve seal", "doc_id": "sop-1", "page": 4}},
			"graph_path": []string{"Machine:LINE3-COMP", "Part:SEAL-DV-22"},
		})
	})
	mux.HandleFunc("/v1/actions/propose", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"proposal":         map[string]any{"id": "prop-1", "machine_code": "LINE3-COMP"},
			"read_back":        "Create work order for LINE3-COMP?",
			"conflict_warning": true,
			"conflicts":        testConflicts,
		})
	})
	mux.HandleFunc("/v1/work-orders", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(confirmStatus)
		if confirmStatus == http.StatusConflict {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": "unresolved_contradictions", "proposal_id": "prop-1", "conflicts": testConflicts,
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "WO-1"})
	})
	return httptest.NewServer(mux)
}

func TestProposeSpeaksConflictWarning(t *testing.T) {
	srv := conflictServer(t, http.StatusOK)
	defer srv.Close()
	r := &Runner{GraphURL: srv.URL, ActionsURL: srv.URL, Mode: "text_turn", HTTP: srv.Client()}

	out, err := r.Handle(TurnRequest{Text: "create work order for Ravi", Language: "en-IN", OrgID: "o"})
	if err != nil {
		t.Fatal(err)
	}
	if !out.NeedsConfirm || len(out.Conflicts) != 1 {
		t.Fatalf("want pending proposal with 1 conflict, got needs_confirm=%v conflicts=%d", out.NeedsConfirm, len(out.Conflicts))
	}
	if !strings.Contains(out.SpokenText, "sources disagree") {
		t.Fatalf("propose reply must warn about the conflict: %q", out.SpokenText)
	}
}

func TestConfirmBlockedByConflictIsNotAnError(t *testing.T) {
	srv := conflictServer(t, http.StatusConflict)
	defer srv.Close()
	r := &Runner{GraphURL: srv.URL, ActionsURL: srv.URL, Mode: "text_turn", HTTP: srv.Client()}

	out, err := r.Handle(TurnRequest{Text: "yes", Language: "hi-IN", OrgID: "o", Confirm: true, ProposalID: "prop-1"})
	if err != nil {
		t.Fatalf("a blocked confirm must be a normal turn, got error: %v", err)
	}
	if !out.Blocked || !out.NeedsConfirm || len(out.Conflicts) != 1 {
		t.Fatalf("want blocked+pending with conflicts, got %+v", out)
	}
	if !strings.Contains(out.SpokenText, "conflict") {
		t.Fatalf("spoken block must mention the conflict: %q", out.SpokenText)
	}
	last := out.Trace[len(out.Trace)-1]
	if last.Name != "conflict.check" || !strings.Contains(last.Detail, "blocked") {
		t.Fatalf("trace must record the block, got %+v", out.Trace)
	}
}

func TestOtherConfirmConflictStillErrors(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/work-orders", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "proposal already confirmed", http.StatusConflict)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	r := &Runner{GraphURL: srv.URL, ActionsURL: srv.URL, Mode: "text_turn", HTTP: srv.Client()}
	if _, err := r.Handle(TurnRequest{Text: "yes", OrgID: "o", Confirm: true, ProposalID: "prop-1"}); err == nil {
		t.Fatal("a non-contradiction 409 must still surface as an error")
	}
}

func TestSearchTraceUsesMeasuredSteps(t *testing.T) {
	srv := conflictServer(t, http.StatusOK)
	defer srv.Close()
	r := &Runner{GraphURL: srv.URL, ActionsURL: srv.URL, Mode: "text_turn", HTTP: srv.Client()}

	out, err := r.Handle(TurnRequest{Text: "Line 3 compressor pressure drop last time", Language: "en-IN", OrgID: "o", Interrupted: true})
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, s := range out.Trace {
		names = append(names, s.Name)
	}
	if strings.Join(names, ",") != "interrupt,intent,graph.search,speak" {
		t.Fatalf("unexpected trace steps: %v", names)
	}
	search := out.Trace[2]
	if search.MS != out.RetrieveMS || !strings.Contains(search.Detail, "cache hit") || !strings.Contains(search.Detail, "ranker=builtin") {
		t.Fatalf("search step must reflect measured retrieval: %+v", search)
	}
}
