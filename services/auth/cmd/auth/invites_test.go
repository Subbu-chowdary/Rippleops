package main

import (
	"strings"
	"testing"
)

func TestReferralCodeInDevelopmentKeepsTheDocumentedDefault(t *testing.T) {
	for raw, want := range map[string]string{"": "LETMEIN", "LETMEIN": "LETMEIN", "demo-code": "demo-code", "  spaced  ": "spaced"} {
		got, notice, err := referralFor(raw, false)
		if err != nil || got != want || notice != "" {
			t.Errorf("%q -> %q %q %v, want %q", raw, got, notice, err, want)
		}
	}
}

func TestTheReferralCodeCanBeSwitchedOffInAnyMode(t *testing.T) {
	for _, raw := range []string{"off", "OFF", "none", "disabled", "false", "0", " off "} {
		for _, prod := range []bool{false, true} {
			got, notice, err := referralFor(raw, prod)
			if err != nil || got != "" || notice == "" {
				t.Errorf("%q production=%v -> %q %q %v", raw, prod, got, notice, err)
			}
		}
	}
}

func TestProductionIgnoresThePublishedReferralCode(t *testing.T) {
	for _, raw := range []string{"", "LETMEIN", "letmein", " LetMeIn "} {
		got, notice, err := referralFor(raw, true)
		if err != nil || got != "" {
			t.Errorf("%q: production must not accept the default code, got %q %v", raw, got, err)
		}
		if !strings.Contains(notice, "ignored in production") || strings.Contains(strings.ToLower(notice), "letmein=") {
			t.Errorf("%q: notice %q", raw, notice)
		}
	}
}

func TestProductionNeedsALongCustomReferralCode(t *testing.T) {
	if _, _, err := referralFor("short-code", true); err == nil {
		t.Fatal("a short code must stop the service from starting in production")
	}
	long := strings.Repeat("k", 16)
	if got, notice, err := referralFor(long, true); err != nil || got != long || notice != "" {
		t.Fatalf("%q %q %v", got, notice, err)
	}
	if _, _, err := referralFor(strings.Repeat("k", 15), true); err == nil {
		t.Fatal("15 characters is below the minimum")
	}
}

func TestProductionRefusesAPublishedOrShortBootstrapInvite(t *testing.T) {
	for _, bad := range []string{"", "RIPPLE-DEMO", "ripple-demo", " Ripple-Demo ", "LETMEIN", "RIPPLE-AB12", "short"} {
		if err := checkBootstrapInvite(bad, true); err == nil {
			t.Errorf("%q accepted in production", bad)
		}
	}
	for _, good := range []string{"RIPPLE-0123456789ABCDEF", "a-long-random-invite"} {
		if err := checkBootstrapInvite(good, true); err != nil {
			t.Errorf("%q refused: %v", good, err)
		}
	}
	for _, any := range []string{"", "RIPPLE-DEMO", "x"} {
		if err := checkBootstrapInvite(any, false); err != nil {
			t.Errorf("development must keep its defaults: %q %v", any, err)
		}
	}
}

func TestMessagesNeverRepeatACodeThatWasSet(t *testing.T) {
	_, notice, _ := referralFor("LETMEIN", true)
	if strings.Contains(strings.ToLower(notice), "letmein") {
		t.Fatalf("the notice names the code: %q", notice)
	}
	if _, _, err := referralFor("tiny-code-x", true); err == nil || strings.Contains(err.Error(), "tiny-code-x") {
		t.Fatalf("the error must exist and must not repeat the code: %v", err)
	}
	for _, code := range []string{"RIPPLE-DEMO", "RIPPLE-AB12", "x-short"} {
		if err := checkBootstrapInvite(code, true); err == nil || strings.Contains(err.Error(), code) {
			t.Fatalf("%q: error %v", code, err)
		}
	}
}
