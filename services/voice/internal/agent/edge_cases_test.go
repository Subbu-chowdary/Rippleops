package agent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestConfirmWithoutProposalClarifies(t *testing.T) {
	r := &Runner{Mode: "text_turn"}
	out, err := r.Handle(TurnRequest{Text: "Haan", Language: "te-IN"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Intent != "confirm_action" || !out.NeedsConfirm {
		t.Fatalf("%#v", out)
	}
	if out.SpokenText == "" {
		t.Fatal("expected clarify speech")
	}
}

func TestEmptyTextDoesNotPanic(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/search", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"chunks": []any{}})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	r := &Runner{GraphURL: srv.URL, Mode: "text_turn", HTTP: srv.Client()}
	out, err := r.Handle(TurnRequest{Text: "   ", OrgID: "demo"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Intent != "search_knowledge" {
		t.Fatalf("intent %s", out.Intent)
	}
}

func TestFalsePositiveIntents(t *testing.T) {
	cases := map[string]string{
		"shaadi plans":                     "search_knowledge",
		"who is assigned to line 3":        "search_knowledge",
		"bin layout diagram":               "search_knowledge",
		"Haan":                             "confirm_action",
		"Haan confirm":                     "confirm_action",
		"Create work order assign to Ravi": "propose_work_order",
		"Bin B-14 spare seal qty":          "check_inventory",
	}
	for in, want := range cases {
		if got := ClassifyIntent(in, false, ""); got != want {
			t.Fatalf("%q: got %s want %s", in, got, want)
		}
	}
}

func TestSlotsLineAliasAndEmpty(t *testing.T) {
	s := applySlotDefaults(ExtractSlotsFromText(""))
	if s.MachineCode == "" || s.PartCode == "" {
		t.Fatalf("defaults %#v", s)
	}
	s = ExtractSlotsFromText("LINE 3 COMPRESSOR seal SEAL-DV-99")
	if s.MachineCode != "LINE3-COMP" {
		t.Fatalf("machine %q", s.MachineCode)
	}
	if s.PartCode != "SEAL-DV-99" {
		t.Fatalf("part %q", s.PartCode)
	}
}
