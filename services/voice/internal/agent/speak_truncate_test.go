package agent

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTruncatePrefersSentenceThenWordBoundary(t *testing.T) {
	text := "Ticket MT-1042: Line 3 compressor pressure drop. Resolved by replacing discharge valve seal. Part SEAL-DV-22 used. Handled by Ravi."
	got := truncate(text, 100)
	if !strings.HasSuffix(got, ".") || strings.Contains(got, "Ravi") {
		t.Fatalf("want a clean sentence end before the limit, got %q", got)
	}
	long := "Step 4: For compressor pressure drop isolate the discharge line remove the discharge valve seal and replace with part SEAL-DV-22 then verify pressure recovers"
	got = truncate(long, 60)
	if !strings.HasSuffix(got, "…") || len(got) > 64 {
		t.Fatalf("want a word-boundary cut with an ellipsis, got %q", got)
	}
	if strings.Contains(got, "disch…") || strings.HasSuffix(strings.TrimSuffix(got, "…"), "dischar") {
		t.Fatalf("must not cut mid-word: %q", got)
	}
}

func TestTruncateIsRuneSafe(t *testing.T) {
	te := strings.Repeat("ఈ యంత్రం ఒత్తిడి తగ్గింది ", 12)
	got := truncate(te, 40)
	if !utf8.ValidString(got) {
		t.Fatalf("truncate produced invalid UTF-8: %q", got)
	}
	if utf8.RuneCountInString(got) > 41 {
		t.Fatalf("too long: %d runes", utf8.RuneCountInString(got))
	}
}

func TestTruncateShortTextUnchanged(t *testing.T) {
	if got := truncate("  Seal in bin B-14.  ", 160); got != "Seal in bin B-14." {
		t.Fatalf("got %q", got)
	}
}

func TestSearchAnswerHasOneFullStopAndNoCutWords(t *testing.T) {
	ev := map[string]any{
		"chunks":     []any{map[string]any{"text": "Ticket MT-1042: Line 3 compressor pressure drop. Resolved by replacing discharge valve seal. Part SEAL-DV-22 used. Handled by Ravi.", "doc_id": "doc-ticket-log", "page": 1}},
		"graph_path": []any{"Machine:LINE3-COMP"},
	}
	for _, lang := range []string{"en-IN", "te-IN", "hi-IN"} {
		got := speakFromEvidence(lang, ev)
		if strings.Contains(got, "..") || strings.Contains(got, ".…") {
			t.Fatalf("%s: doubled punctuation in %q", lang, got)
		}
	}
}
