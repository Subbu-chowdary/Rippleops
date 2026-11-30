package main

import (
	"strings"
	"testing"
	"time"
)

func TestValidatePassword(t *testing.T) {
	for _, c := range []struct {
		pw, email string
		ok        bool
	}{
		{"rippleops-demo", "demo@rippleops.dev", true},
		{"e2e-pass-12", "e2e@x.dev", true},
		{"short1", "a@b.co", false},
		{"password12345", "a@b.co", false},
		{"aaaaaaaaaaaa", "a@b.co", false},
		{"1111111111111", "a@b.co", false},
		{"maria.lopez2024", "maria.lopez@x.dev", false},
		{strings.Repeat("a1", 70), "a@b.co", false},
		{"correct horse battery", "a@b.co", true},
	} {
		if err := ValidatePassword(c.pw, c.email); (err == nil) != c.ok {
			t.Errorf("%q / %q: ok=%v err=%v", c.pw, c.email, c.ok, err)
		}
	}
}

func TestLockoutAfterRepeatedFailures(t *testing.T) {
	l := newLockout(5, 10*time.Minute, 15*time.Minute)
	now := time.Now()
	for i := 0; i < 4; i++ {
		if l.Fail("A@x.dev", now) {
			t.Fatalf("locked too early at %d", i)
		}
	}
	if locked, _ := l.Locked("a@x.dev", now); locked {
		t.Fatal("locked before the limit (and key is case-insensitive)")
	}
	if !l.Fail("a@x.dev", now) {
		t.Fatal("fifth failure should lock")
	}
	if locked, wait := l.Locked("a@x.dev", now.Add(time.Minute)); !locked || wait > 14*time.Minute {
		t.Fatalf("locked=%v wait=%v", locked, wait)
	}
	if locked, _ := l.Locked("b@x.dev", now); locked {
		t.Fatal("another account must not be locked")
	}
	if locked, _ := l.Locked("a@x.dev", now.Add(16*time.Minute)); locked {
		t.Fatal("lock must expire")
	}
}

func TestOldFailuresAgeOutAndSuccessResets(t *testing.T) {
	l := newLockout(3, time.Minute, time.Hour)
	now := time.Now()
	l.Fail("a@x.dev", now)
	l.Fail("a@x.dev", now)
	if l.Fail("a@x.dev", now.Add(2*time.Minute)) {
		t.Fatal("failures outside the window must not add up")
	}
	l.Fail("a@x.dev", now.Add(2*time.Minute))
	l.Success("a@x.dev")
	if l.Fail("a@x.dev", now.Add(2*time.Minute)) {
		t.Fatal("success must clear the count")
	}
}

func TestLockoutMemoryIsBounded(t *testing.T) {
	l := newLockout(5, time.Minute, time.Minute)
	l.maxKeys = 100
	now := time.Now()
	for i := 0; i < 1000; i++ {
		l.Fail(string(rune('a'+i%26))+strings.Repeat("x", i), now)
	}
	if len(l.entries) > 100 {
		t.Fatalf("entries grew to %d", len(l.entries))
	}
}
