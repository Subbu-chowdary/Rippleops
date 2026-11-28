package agent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClassifyIntent(t *testing.T) {
	cases := map[string]string{
		"Line 3 compressor lo pressure drop vastundi": "search_knowledge",
		"Wait — seal stock unda?":                     "check_inventory",
		"Work order create cheyyi, Ravi ki assign":    "propose_work_order",
		"Haan": "confirm_action",
	}
	for in, want := range cases {
		if got := ClassifyIntent(in, false, ""); got != want {
			t.Fatalf("%q: got %s want %s", in, got, want)
		}
	}
	if ClassifyIntent("x", true, "") != "confirm_action" {
		t.Fatal("confirm flag")
	}
}

func TestRunnerSearchAndInventory(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/search", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"chunks":     []map[string]any{{"id": "c1", "text": "seal"}},
			"graph_path": []string{"Machine:LINE3-COMP"},
		})
	})
	mux.HandleFunc("/v1/inventory/SEAL-DV-22", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"part_code": "SEAL-DV-22", "qty": 3, "bin": "B-14"})
	})
	mux.HandleFunc("/v1/actions/propose", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"proposal": map[string]any{"id": "p1"}, "read_back": "Create WO?"})
	})
	mux.HandleFunc("/v1/work-orders", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "WO-1"})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	r := &Runner{GraphURL: srv.URL, ActionsURL: srv.URL, Mode: "text_turn", HTTP: srv.Client()}

	out, err := r.Handle(TurnRequest{Text: "pressure drop vastundi", Language: "te-IN"})
	if err != nil || out.Intent != "search_knowledge" || out.LatencyMS < 0 {
		t.Fatalf("search %#v err=%v", out, err)
	}
	if out.SpokenText == "" || out.SpokenText == "ok" {
		t.Fatalf("spoken text must be evidence-grounded, got %q", out.SpokenText)
	}
	if out.Evidence == nil {
		t.Fatal("expected evidence on search turn")
	}
	out, err = r.Handle(TurnRequest{Text: "seal stock unda?"})
	if err != nil || out.Intent != "check_inventory" {
		t.Fatalf("inventory %#v err=%v", out, err)
	}
	out, err = r.Handle(TurnRequest{Text: "work order create cheyyi"})
	if err != nil || !out.NeedsConfirm {
		t.Fatalf("propose %#v err=%v", out, err)
	}
	out, err = r.Handle(TurnRequest{Text: "Haan", Confirm: true, ProposalID: "p1"})
	if err != nil || out.Intent != "confirm_action" {
		t.Fatalf("confirm %#v err=%v", out, err)
	}
	out, err = r.Handle(TurnRequest{Text: "Haan", Confirm: true})
	if err != nil || out.SpokenText == "" || !out.NeedsConfirm {
		t.Fatalf("confirm without proposal_id should clarify, got %#v err=%v", out, err)
	}
	if ClassifyIntent("shaadi celebration", false, "") == "confirm_action" {
		t.Fatal("haa substring must not force confirm")
	}
	if ClassifyIntent("who is assigned to line 3", false, "") != "search_knowledge" {
		t.Fatal("assigned-to alone must not propose")
	}
}
