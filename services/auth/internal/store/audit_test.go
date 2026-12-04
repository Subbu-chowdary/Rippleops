package store

import (
	"errors"
	"strings"
	"testing"
)

func TestAuditDetailNeverHoldsSecretsOrContent(t *testing.T) {
	got := CleanAuditDetail(map[string]string{
		"name":         "Stores agent",
		"password":     "hunter2",
		"token":        "eyJhbGciOi",
		"api_key":      "rop_abc",
		"key":          "rop_abc",
		"secret":       "x",
		"text":         "what the user asked",
		"question":     "q",
		"answer":       "a",
		"memory":       "likes short answers",
		"instructions": "be brief",
		"email":        "ravi@plant.example",
		"code":         "RIPPLE-ABC",
		"invite_code":  "RIPPLE-ABC",
		"role":         "operator",
	})
	if len(got) != 2 || got["name"] != "Stores agent" || got["role"] != "operator" {
		t.Fatalf("only the harmless entries may survive: %v", got)
	}
}

func TestAuditDetailKeyNamesAreRestricted(t *testing.T) {
	got := CleanAuditDetail(map[string]string{"Name": "x", "has space": "x", "9lives": "x", "ok_name": "x", strings.Repeat("a", 33): "x", "": "x"})
	if len(got) != 1 || got["ok_name"] != "x" {
		t.Fatalf("%v", got)
	}
}

func TestAuditDetailValuesAreRedactedAndClipped(t *testing.T) {
	got := CleanAuditDetail(map[string]string{
		"name":  "Plant for ravi@plant.example",
		"card":  "4111 1111 1111 1111",
		"note":  "token AIza" + strings.Repeat("a", 35),
		"long":  strings.Repeat("é", 500),
		"phone": "call 9876543210",
	})
	for k, bad := range map[string]string{"name": "ravi@plant.example", "card": "4111", "note": "AIza", "phone": "9876543210"} {
		if strings.Contains(got[k], bad) {
			t.Errorf("%s still holds %q: %q", k, bad, got[k])
		}
	}
	if !strings.Contains(got["name"], "[redacted:email]") {
		t.Errorf("%q", got["name"])
	}
	if n := len([]rune(got["long"])); n != 200 {
		t.Errorf("values are clipped to 200 characters, got %d", n)
	}
}

func TestAuditDetailKeepsAtMostTwelveEntriesInAStableOrder(t *testing.T) {
	in := map[string]string{}
	for _, k := range "abcdefghijklmnopqrst" {
		in["k_"+string(k)] = "v"
	}
	first, second := CleanAuditDetail(in), CleanAuditDetail(in)
	if len(first) != 12 || len(second) != 12 {
		t.Fatalf("%d %d", len(first), len(second))
	}
	for k := range first {
		if _, ok := second[k]; !ok {
			t.Fatal("the same input must keep the same entries")
		}
	}
	if CleanAuditDetail(nil) == nil || len(CleanAuditDetail(nil)) != 0 {
		t.Fatal("no detail is an empty object, never null")
	}
}

func TestAuditInputValidation(t *testing.T) {
	good := []string{"agent.create", "graph.member.set", "auth.login", "apikey.revoke", "ingest.requeue", "a", "user.register"}
	bad := []string{"", "Agent.create", "agent..create", ".agent", "agent.", "agent create", "agent.create;drop", strings.Repeat("a", 65), "a.b.c.d.e", "9agent", "agent.Create"}
	for _, a := range good {
		if err := ValidateAuditInput(AuditInput{OrgID: "org-a", Action: a}); err != nil {
			t.Errorf("%q refused: %v", a, err)
		}
	}
	for _, a := range bad {
		if err := ValidateAuditInput(AuditInput{OrgID: "org-a", Action: a}); !errors.Is(err, ErrBadAudit) {
			t.Errorf("%q accepted", a)
		}
	}
	if err := ValidateAuditInput(AuditInput{OrgID: "  ", Action: "agent.create"}); !errors.Is(err, ErrBadAudit) {
		t.Error("an event without an organisation must be refused: it would belong to nobody and be readable by nobody")
	}
}
