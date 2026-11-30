package store

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestAPIClientsAgainstPostgres(t *testing.T) {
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
	orgA, adminA := register(t, ctx, st, "keyA")
	orgB, _ := register(t, ctx, st, "keyB")

	c, key, err := st.CreateAPIClient(ctx, APIClient{OrgID: orgA, Name: "ci", GraphID: "default", Scopes: []string{"search"}, CreatedBy: adminA})
	if err != nil || !strings.HasPrefix(key, KeyPrefix) || c.ID == "" {
		t.Fatalf("%+v %q %v", c, key, err)
	}
	got, err := st.VerifyAPIKey(ctx, key)
	if err != nil || got.ID != c.ID || got.OrgID != orgA {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := st.VerifyAPIKey(ctx, key+"x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("wrong key: %v", err)
	}
	if err := st.RevokeAPIClient(ctx, orgB, c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another organisation revoking: %v", err)
	}
	if list, _ := st.ListAPIClients(ctx, orgB); len(list) != 0 {
		t.Fatal("another organisation's list must be empty")
	}
	if err := st.RevokeAPIClient(ctx, orgA, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.VerifyAPIKey(ctx, key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("revoked key: %v", err)
	}
}
