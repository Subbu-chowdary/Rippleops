package redact

import (
	"strings"
	"testing"
)

func TestRedactsEachKind(t *testing.T) {
	for _, c := range []struct {
		name, in string
		kind     Kind
	}{
		{"email", "mail ravi.kumar@plant-co.example now", Email},
		{"card", "card 4111 1111 1111 1111 expires", Card},
		{"card dashes", "4111-1111-1111-1111", Card},
		{"aadhaar", "id 2345 6789 0123 ok", Aadhaar},
		{"pan", "PAN ABCDE1234F filed", PAN},
		{"ssn", "ssn 123-45-6789", SSN},
		{"phone intl", "call +91 9876543210", Phone},
		{"phone local", "call 9876543210", Phone},
		{"google key", "key AIza" + strings.Repeat("a", 35), Secret},
		{"github token", "t ghp_" + strings.Repeat("A", 36), Secret},
		{"bearer", "Authorization: Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.abcde12345", Secret},
		{"private key", "-----BEGIN RSA PRIVATE KEY-----", Secret},
	} {
		got, kinds := Text(c.in)
		if len(kinds) == 0 || kinds[0] != c.kind || !strings.Contains(got, "[redacted:"+string(c.kind)+"]") {
			t.Errorf("%s: %q -> %q (%v)", c.name, c.in, got, kinds)
		}
	}
}

func TestLeavesOrdinaryMaintenanceTextAlone(t *testing.T) {
	for _, s := range []string{
		"Replace discharge valve seal SEAL-DV-22 on LINE3-COMP, bin B-14, qty 3",
		"Pressure dropped from 8.2 bar to 6.9 bar at 14:05 on 2026-11-29",
		"Work order WO-20261129-0042 for Ravi, due today",
		"Part 4111 1111 1111 1112 is not a card number", // fails the Luhn check
		"Compressor serial 1234567890123456 in bay 4",   // 16 digits, fails Luhn
		"Ticket MT-1042 fixed by replacing the seal",
		"मशीन की मरम्मत हो गई",
	} {
		if got, kinds := Text(s); got != s || kinds != nil {
			t.Errorf("changed %q -> %q (%v)", s, got, kinds)
		}
	}
}

func TestMultipleAndOverlappingFindings(t *testing.T) {
	got, kinds := Text("a@b.example and c@d.example, call 9876543210")
	if strings.Count(got, "[redacted:email]") != 2 || !strings.Contains(got, "[redacted:phone]") || len(kinds) != 2 {
		t.Fatalf("%q %v", got, kinds)
	}
	// a key that also looks like other things is reported once
	if fs := Find("sk-" + strings.Repeat("9", 40)); len(fs) != 1 || fs[0].Kind != Secret {
		t.Fatalf("%v", fs)
	}
}

func TestFindingsNeverHoldTheValue(t *testing.T) {
	fs := Find("x ravi@plant.example y")
	if len(fs) != 1 || fs[0].Start != 2 || fs[0].End != 20 {
		t.Fatalf("%+v", fs)
	}
}

func TestRedactingTwiceChangesNothing(t *testing.T) {
	once, _ := Text("ravi@plant.example 9876543210")
	twice, kinds := Text(once)
	if once != twice || kinds != nil {
		t.Fatalf("%q -> %q", once, twice)
	}
}
