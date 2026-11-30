package agentpolicy

import (
	"errors"
	"strings"
	"testing"
)

func TestNilPolicyAllowsEverything(t *testing.T) {
	var p *Policy
	for _, tool := range []string{ToolSearch, ToolInventory, ToolPropose, ToolCaptureFix} {
		if !p.Allows(tool) {
			t.Errorf("the default assistant must allow %s", tool)
		}
	}
	if len(p.AllowedTools()) != len(Tools()) {
		t.Error("the default assistant has every tool")
	}
}

func TestPolicyAllowsOnlyItsTools(t *testing.T) {
	p := &Policy{Tools: []string{ToolSearch, ToolInventory}}
	if !p.Allows(ToolSearch) || !p.Allows(ToolInventory) || p.Allows(ToolPropose) || p.Allows(ToolCaptureFix) || p.Allows("") || p.Allows("rm -rf") {
		t.Fatal("allow list not enforced")
	}
}

func TestEveryIntentMapsToATool(t *testing.T) {
	want := map[string]string{
		"search_knowledge": ToolSearch, "check_inventory": ToolInventory, "propose_work_order": ToolPropose,
		"confirm_action": ToolPropose, "capture_fix": ToolCaptureFix,
	}
	for intent, tool := range want {
		if got, ok := ToolForIntent(intent); !ok || got != tool {
			t.Errorf("%s -> %q, %v", intent, got, ok)
		}
	}
	if _, ok := ToolForIntent("something_new"); ok {
		t.Error("an unknown intent must not silently map to a tool")
	}
}

func TestConfirmingNeedsTheSamePermissionAsProposing(t *testing.T) {
	// An agent that cannot propose work orders must also be unable to confirm one.
	p := &Policy{Tools: []string{ToolSearch}}
	tool, _ := ToolForIntent("confirm_action")
	if p.Allows(tool) {
		t.Fatal("an agent without the work-order tool must not be able to confirm")
	}
}

func TestRefusalIsPlain(t *testing.T) {
	got := Refusal("Stores agent", ToolPropose)
	if !strings.Contains(got, "Stores agent") || !strings.Contains(got, "create work orders") {
		t.Fatal(got)
	}
	if !strings.Contains(Refusal("", ToolSearch), "This agent") {
		t.Fatal("an unnamed agent gets a generic name")
	}
}

func TestValidate(t *testing.T) {
	ok := Input{Name: "Stores", Tools: []string{ToolInventory}, GraphID: "default"}
	text, live := []string{"gemini-2.0-flash"}, []string{"live-1"}
	if err := Validate(ok, text, live); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*Input){
		"short name":     func(i *Input) { i.Name = "a" },
		"blank name":     func(i *Input) { i.Name = "   " },
		"no tools":       func(i *Input) { i.Tools = nil },
		"unknown tool":   func(i *Input) { i.Tools = []string{"delete_everything"} },
		"duplicate tool": func(i *Input) { i.Tools = []string{ToolSearch, ToolSearch} },
		"long text":      func(i *Input) { i.Instructions = strings.Repeat("x", 4001) },
		"bad graph":      func(i *Input) { i.GraphID = "../x" },
		"unlisted model": func(i *Input) { i.TextModel = "gpt-9" },
		"unlisted voice": func(i *Input) { i.LiveModel = "other" },
		"long desc":      func(i *Input) { i.Description = strings.Repeat("y", 201) },
	} {
		in := ok
		mutate(&in)
		if err := Validate(in, text, live); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s was accepted: %v", name, err)
		}
	}
	in := ok
	in.TextModel, in.LiveModel = "gemini-2.0-flash", "live-1"
	if err := Validate(in, text, live); err != nil {
		t.Errorf("listed models must be accepted: %v", err)
	}
}

func TestParseList(t *testing.T) {
	got := ParseList(" a, b ,,c ")
	if len(got) != 3 || got[0] != "a" || got[2] != "c" {
		t.Fatal(got)
	}
	if len(ParseList("")) != 0 {
		t.Fatal("empty list")
	}
}

func TestReadOnlyOnlyEverRemovesAbilities(t *testing.T) {
	d := ReadOnly(nil)
	if !d.Allows(ToolSearch) || !d.Allows(ToolInventory) || d.Allows(ToolPropose) || d.Allows(ToolCaptureFix) {
		t.Fatalf("default assistant, read-only: %v", d.Tools)
	}
	full := &Policy{AgentID: "a", Name: "Ops", Instructions: "x", Tools: []string{ToolSearch, ToolPropose, ToolCaptureFix}}
	r := ReadOnly(full)
	if r.Allows(ToolPropose) || r.Allows(ToolCaptureFix) || r.Allows(ToolInventory) || !r.Allows(ToolSearch) || r.AgentID != "a" || r.Instructions != "x" {
		t.Fatalf("%+v", r)
	}
	if !full.Allows(ToolPropose) {
		t.Fatal("the original policy must not be changed")
	}
	if len(ReadOnly(&Policy{Tools: []string{ToolPropose}}).Tools) != 0 {
		t.Fatal("a write-only agent becomes an agent that can do nothing")
	}
}
