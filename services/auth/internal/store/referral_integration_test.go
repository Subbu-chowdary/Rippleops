package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

// An open (unlimited) invite code written by an earlier run must stop working when production closes it, because
// registration looks the code up in the database. Ordinary limited invites must keep working.
func TestOpenReferralRevocationAgainstPostgres(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	st, err := Open(ctx, dsn)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	defer st.Close()

	n := time.Now().UnixNano() % 1_000_000_000
	ordinary, openA, openB := fmt.Sprintf("ORD-%d", n), fmt.Sprintf("OPEN-A-%d", n), fmt.Sprintf("OPEN-B-%d", n)
	if err := st.BootstrapInvite(ctx, ordinary, "Revoke Test Org"); err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{openA, openB} {
		st.SetAlwaysAllowedInvite(code)
		if err := st.EnsureAlwaysAllowedReferral(ctx, "Revoke Test Org"); err != nil {
			t.Fatal(err)
		}
	}
	register := func(code, tag string) error {
		_, err := st.Register(ctx, RegisterInput{Email: fmt.Sprintf("%s-%d@rippleops.local", tag, time.Now().UnixNano()), Password: "e2e-pass-12", Name: "Revoke Test", InviteCode: code})
		return err
	}
	for _, code := range []string{openA, openB, ordinary} {
		if err := register(code, "before"); err != nil {
			t.Fatalf("%s should work before revocation: %v", code, err)
		}
	}

	closed, err := st.RevokeOpenReferrals(ctx, openB)
	if err != nil || closed < 1 {
		t.Fatalf("closed %d: %v", closed, err)
	}
	if err := register(openA, "after-a"); !errors.Is(err, ErrInvalidInvite) {
		t.Fatalf("a revoked open code must stop working, got %v", err)
	}
	if err := register(openB, "after-b"); err != nil {
		t.Fatalf("the code that was kept must keep working: %v", err)
	}
	if err := register(ordinary, "after-ord"); err != nil {
		t.Fatalf("an ordinary invite must never be touched: %v", err)
	}

	// With nothing to keep, every open code closes; running it again closes nothing more. (A restart with the referral
	// switched off also stops configuring it, which is what the service does: a configured open code is always allowed.)
	st.SetAlwaysAllowedInvite("")
	if _, err := st.RevokeOpenReferrals(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if err := register(openB, "after-all"); !errors.Is(err, ErrInvalidInvite) {
		t.Fatalf("got %v", err)
	}
	if again, err := st.RevokeOpenReferrals(ctx, ""); err != nil || again != 0 {
		t.Fatalf("a second run should close nothing, closed %d: %v", again, err)
	}
	if err := register(ordinary, "after-ord-2"); err != nil {
		t.Fatalf("an ordinary invite must never be touched: %v", err)
	}
}
