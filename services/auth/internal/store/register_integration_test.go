package store

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestRegisterAgainstPostgres(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	st, err := Open(ctx, dsn)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	defer st.Close()
	code := fmt.Sprintf("T-%d", time.Now().UnixNano()%1_000_000_000)
	if err := st.BootstrapInvite(ctx, code, "E2E Org"); err != nil {
		t.Fatal(err)
	}
	email := fmt.Sprintf("reg-%d@rippleops.local", time.Now().UnixNano())
	res, err := st.Register(ctx, RegisterInput{
		Email: email, Password: "e2e-pass-12", Name: "RegTest", InviteCode: code,
	})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if res.User.Email != email || res.InviteCodeToShare == "" {
		t.Fatalf("%#v", res)
	}
}
