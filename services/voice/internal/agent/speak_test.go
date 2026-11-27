package agent

import "testing"

func TestSpeakFromEvidence(t *testing.T) {
	got := speakFromEvidence("en-US", map[string]any{
		"chunks": []map[string]any{
			{"text": "Replaced discharge valve seal with SEAL-DV-22", "doc_id": "sop-1", "page": 4},
		},
		"graph_path":  []string{"Machine:LINE3-COMP"},
		"ticket_ids":  []string{"MT-1042"},
		"part_codes":  []string{"SEAL-DV-22"},
	})
	if got == "" {
		t.Fatal("empty spoken text")
	}
	if !containsAll(got, "SEAL-DV-22", "MT-1042", "LINE3-COMP") {
		t.Fatalf("spoken text not grounded: %q", got)
	}
	empty := speakFromEvidence("en-US", map[string]any{})
	if empty == "" || !containsAll(empty, "No matching") {
		t.Fatalf("expected no-hit speech, got %q", empty)
	}
}

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		if p == "" {
			continue
		}
		found := false
		for i := 0; i+len(p) <= len(s); i++ {
			if s[i:i+len(p)] == p {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
