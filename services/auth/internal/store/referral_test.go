package store

import "testing"

func TestAlwaysAllowedInviteFromConfig(t *testing.T) {
	s := &Store{}
	if s.IsAlwaysAllowedInvite("LETMEIN") {
		t.Fatal("empty config must not allow")
	}
	s.SetAlwaysAllowedInvite("LETMEIN")
	if !s.IsAlwaysAllowedInvite("LETMEIN") || !s.IsAlwaysAllowedInvite("letmein") || !s.IsAlwaysAllowedInvite(" LetMeIn ") {
		t.Fatal("env referral LETMEIN must match case-insensitively")
	}
	if s.IsAlwaysAllowedInvite("RIPPLE-DEMO") {
		t.Fatal("other codes must not match")
	}
	if s.AlwaysAllowedInvite() != "LETMEIN" {
		t.Fatal(s.AlwaysAllowedInvite())
	}
	if DefaultReferralCode != "LETMEIN" {
		t.Fatal(DefaultReferralCode)
	}
}
