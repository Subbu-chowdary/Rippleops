package store

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

func TestPersonalMemoryAgainstPostgres(t *testing.T) {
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
	_, u1 := register(t, ctx, st, "memA")
	_, u2 := register(t, ctx, st, "memB")

	if set, err := st.GetMemorySettings(ctx, u1); err != nil || set.Enabled {
		t.Fatalf("default must be off: %+v %v", set, err)
	}
	on, err := st.SetMemoryEnabled(ctx, u1, true)
	if err != nil || !on.Enabled || on.ConsentedAt == nil {
		t.Fatalf("%+v %v", on, err)
	}
	again, _ := st.SetMemoryEnabled(ctx, u1, true)
	if again.ConsentedAt == nil || !again.ConsentedAt.Equal(*on.ConsentedAt) {
		t.Fatal("turning it on twice must not move the consent time")
	}
	m, err := st.AddMemory(ctx, u1, "preference", "Short answers")
	if err != nil || m.ID == "" {
		t.Fatal(err)
	}
	if dup, _ := st.AddMemory(ctx, u1, "preference", "short ANSWERS"); dup.ID != m.ID {
		t.Fatal("duplicates (ignoring case) must return the existing item")
	}
	if items, _ := st.ListMemories(ctx, u2); len(items) != 0 {
		t.Fatal("another user's list must be empty")
	}
	if err := st.DeleteMemory(ctx, u2, m.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleting someone else's item: %v", err)
	}
	off, _ := st.SetMemoryEnabled(ctx, u1, false)
	if off.Enabled {
		t.Fatal("off")
	}
	if n, err := st.DeleteAllMemories(ctx, u1); err != nil || n != 1 {
		t.Fatalf("%d %v", n, err)
	}
}
