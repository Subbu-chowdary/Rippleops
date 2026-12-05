package agent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Product flow without Live/Gemini: search → inventory → propose → confirm → interrupt.
func TestProductFlowEndToEnd(t *testing.T) {
	t.Setenv("RIPPLEOPS_VOICE_LLM_SPEAK", "off")
	t.Setenv("RIPPLEOPS_SEARCH_TIMEOUT_MS", "2000")

	mux := http.NewServeMux()
	mux.HandleFunc("/v1/search", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-RippleOps-Org") == "" {
			t.Error("missing org header on search")
		}
		if r.Header.Get("X-RippleOps-Store-Key") == "" {
			t.Error("missing store key on search")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"query": "pressure", "cache_hit": false, "ranker": "builtin",
			"chunks": []map[string]any{{
				"id": "c1", "text": "Replaced discharge valve seal", "doc_id": "sop-1", "page": 4,
			}},
			"graph_path": []string{"Machine:LINE3-COMP", "Part:SEAL-DV-22"},
			"ticket_ids": []string{"MT-1042"},
			"part_codes": []string{"SEAL-DV-22"},
		})
	})
	mux.HandleFunc("/v1/inventory/SEAL-DV-22", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"part_code": "SEAL-DV-22", "qty": 3, "bin": "B-14"})
	})
	mux.HandleFunc("/v1/actions/propose", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-RippleOps-Store-Key") == "" {
			t.Error("missing store key on propose")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"proposal":  map[string]any{"id": "prop-1", "machine_code": "LINE3-COMP", "assignee": "Ravi", "due": "today"},
			"read_back": "Create work order for LINE3-COMP?",
		})
	})
	mux.HandleFunc("/v1/work-orders", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-RippleOps-Store-Key") == "" {
			t.Error("missing store key on confirm")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "WO-E2E-1"})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	r := &Runner{GraphURL: srv.URL, ActionsURL: srv.URL, Mode: "text_turn", HTTP: srv.Client()}

	search, err := r.Handle(TurnRequest{Text: "Line 3 compressor lo pressure drop vastundi", Language: "te-IN", OrgID: "org-demo", StoreKey: "store-demo"})
	if err != nil || search.Intent != "search_knowledge" || search.SpokenText == "" {
		t.Fatalf("search %#v err=%v", search, err)
	}
	if search.IntentMS < 0 || search.RetrieveMS <= 0 || search.LatencyMS <= 0 {
		t.Fatalf("latency breakdown %#v", search)
	}
	if !containsAll(search.SpokenText, "LINE3-COMP", "SEAL-DV-22", "MT-1042") {
		t.Fatalf("spoken not grounded: %q", search.SpokenText)
	}

	inv, err := r.Handle(TurnRequest{Text: "Wait — seal stock unda?", Language: "te-IN", Interrupted: true, OrgID: "org-demo", StoreKey: "store-demo"})
	if err != nil || inv.Intent != "check_inventory" || !inv.Interrupted {
		t.Fatalf("inventory interrupt %#v err=%v", inv, err)
	}

	prop, err := r.Handle(TurnRequest{Text: "work order create cheyyi Ravi ki", Language: "te-IN", OrgID: "org-demo", StoreKey: "store-demo"})
	if err != nil || !prop.NeedsConfirm {
		t.Fatalf("propose %#v err=%v", prop, err)
	}

	conf, err := r.Handle(TurnRequest{Text: "Haan", Confirm: true, ProposalID: "prop-1", TraceID: "prod-1", OrgID: "org-demo", StoreKey: "store-demo"})
	if err != nil || conf.Intent != "confirm_action" {
		t.Fatalf("confirm %#v err=%v", conf, err)
	}
	if !containsAll(conf.SpokenText, "WO-E2E-1") {
		t.Fatalf("confirm speech %q", conf.SpokenText)
	}
}
