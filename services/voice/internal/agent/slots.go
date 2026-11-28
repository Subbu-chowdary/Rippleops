package agent

import (
	"regexp"
	"strings"

	"github.com/rippleops/rippleops/services/voice/internal/llm"
)

var (
	reMachine  = regexp.MustCompile(`(?i)\b(LINE\s*\d+[-\s]?COMP(?:RESSOR)?|LINE\s*\d+\b|[A-Z]{2,}\d{0,3}-[A-Z0-9]+-COMP)\b`)
	rePart     = regexp.MustCompile(`(?i)\b(SEAL-[A-Z0-9-]+|SKU-[A-Z0-9-]+|PART-[A-Z0-9-]+)\b`)
	reTicket   = regexp.MustCompile(`(?i)\b(MT-\d{3,})\b`)
	reAssignee = regexp.MustCompile(`(?i)(?:assign(?:ed)?\s+to|cheyyi|ki)\s+([A-Z][a-z]+)|(?:^|\s)(Ravi|Priya|Suresh|Anil)\b`)
)

// ExtractSlotsFromText pulls plant IDs from the utterance before applying defaults.
func ExtractSlotsFromText(text string) llm.SlotResult {
	s := llm.SlotResult{Due: "today", Fault: "pressure drop"}
	if m := reMachine.FindString(text); m != "" {
		s.MachineCode = normalizeMachine(m)
	}
	if m := rePart.FindString(text); m != "" {
		s.PartCode = strings.ToUpper(m)
	}
	if m := reTicket.FindString(text); m != "" && s.Fault == "pressure drop" {
		s.Fault = m
	}
	if m := reAssignee.FindStringSubmatch(text); len(m) > 0 {
		for i := 1; i < len(m); i++ {
			if m[i] != "" {
				s.Assignee = strings.TrimSpace(m[i])
				break
			}
		}
	}
	t := strings.ToLower(text)
	if strings.Contains(t, "pressure") {
		s.Fault = "pressure drop"
	} else if strings.Contains(t, "vibration") || strings.Contains(t, "bearing") {
		s.Fault = "vibration"
	} else if strings.Contains(t, "leak") {
		s.Fault = "seal leak"
	}
	return s
}

func normalizeMachine(m string) string {
	m = strings.ToUpper(strings.TrimSpace(m))
	if loc := regexp.MustCompile(`LINE\s*(\d+)`).FindStringSubmatch(m); len(loc) == 2 {
		return "LINE" + loc[1] + "-COMP"
	}
	m = strings.ReplaceAll(m, " ", "-")
	m = strings.ReplaceAll(m, "COMPRESSOR", "COMP")
	if strings.HasPrefix(m, "LINE") && !strings.Contains(m, "COMP") {
		m += "-COMP"
	}
	return m
}

func applySlotDefaults(s llm.SlotResult) llm.SlotResult {
	if s.MachineCode == "" {
		s.MachineCode = "LINE3-COMP"
	}
	if s.PartCode == "" {
		s.PartCode = "SEAL-DV-22"
	}
	if s.Assignee == "" {
		s.Assignee = "Ravi"
	}
	if s.Due == "" {
		s.Due = "today"
	}
	if s.Fault == "" {
		s.Fault = "pressure drop"
	}
	return s
}
