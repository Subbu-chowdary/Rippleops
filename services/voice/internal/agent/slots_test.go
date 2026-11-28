package agent

import "testing"

func TestExtractSlotsFromText(t *testing.T) {
	s := applySlotDefaults(ExtractSlotsFromText("Work order create cheyyi Ravi ki for LINE3-COMP seal SEAL-DV-22"))
	if s.MachineCode != "LINE3-COMP" {
		t.Fatalf("machine %q", s.MachineCode)
	}
	if s.PartCode != "SEAL-DV-22" {
		t.Fatalf("part %q", s.PartCode)
	}
	if s.Assignee != "Ravi" {
		t.Fatalf("assignee %q", s.Assignee)
	}

	s = applySlotDefaults(ExtractSlotsFromText("bearing vibration on line 3"))
	if s.Fault != "vibration" {
		t.Fatalf("fault %q", s.Fault)
	}
	if s.MachineCode != "LINE3-COMP" {
		t.Fatalf("line 3 should normalize to LINE3-COMP, got %q", s.MachineCode)
	}
}
