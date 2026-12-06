package store

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"
)

// Every change to an agent is kept as a version, in the same transaction as the change, with who made it and why.
func TestAgentVersionsAgainstPostgres(t *testing.T) {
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
	orgA, adminA := register(t, ctx, st, "avA")
	orgB, adminB := register(t, ctx, st, "avB")

	as := func(by, note string) context.Context { return WithChange(ctx, Change{By: by, Note: note}) }
	a, err := st.CreateAgent(as(adminA, ""), Agent{OrgID: orgA, GraphID: "default", Name: "Stores", Instructions: "first", Tools: []string{"search_knowledge"}, TextModel: "m", CreatedBy: adminA})
	if err != nil {
		t.Fatal(err)
	}
	a.Instructions, a.Tools = "second", []string{"search_knowledge", "check_inventory"}
	if a, err = st.UpdateAgent(as(adminA, ""), a); err != nil {
		t.Fatal(err)
	}
	if a, err = st.SetAgentStatus(as(adminA, ""), a.ID, "published"); err != nil {
		t.Fatal(err)
	}
	a.Instructions = "third"
	if a, err = st.UpdateAgent(as(adminA, "Restored from v1"), a); err != nil {
		t.Fatal(err)
	}
	if a, err = st.SetAgentStatus(ctx, a.ID, "draft"); err != nil { // no change context: still recorded, as nobody's
		t.Fatal(err)
	}

	vs, err := st.ListAgentVersions(ctx, orgA, a.ID, 50)
	if err != nil || len(vs) != 5 {
		t.Fatalf("want five versions, got %d: %v", len(vs), err)
	}
	for i, want := range []struct {
		v            int
		note, status string
		instructions string
		by           string
	}{
		{5, "Unpublished", "draft", "third", ""},
		{4, "Restored from v1", "published", "third", adminA},
		{3, "Published", "published", "second", adminA},
		{2, "Edited", "draft", "second", adminA},
		{1, "Created", "draft", "first", adminA},
	} {
		g := vs[i]
		if g.Version != want.v || g.Note != want.note || g.Status != want.status || g.Instructions != want.instructions || g.CreatedBy != want.by {
			t.Errorf("row %d: got v%d %q %q %q by %q, want %+v", i, g.Version, g.Note, g.Status, g.Instructions, g.CreatedBy, want)
		}
	}
	if len(vs[2].Tools) != 2 || len(vs[4].Tools) != 1 {
		t.Fatalf("each version keeps the whole definition as it stood: %v / %v", vs[2].Tools, vs[4].Tools)
	}

	// A note is cut to 120 characters, and another organisation sees nothing of this agent's history.
	long := make([]byte, 300)
	for i := range long {
		long[i] = 'x'
	}
	a.Name = "Stores v2"
	if _, err := st.UpdateAgent(as(adminA, string(long)), a); err != nil {
		t.Fatal(err)
	}
	if latest, _ := st.ListAgentVersions(ctx, orgA, a.ID, 1); len(latest) != 1 || len(latest[0].Note) != 120 {
		t.Fatalf("note length: %+v", latest)
	}
	if other, err := st.ListAgentVersions(ctx, orgB, a.ID, 50); err != nil || len(other) != 0 {
		t.Fatalf("another organisation must see no versions: %v %v", other, err)
	}
	_ = adminB

	// Editing at the same moment never gives two versions the same number or loses one.
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			cur, err := st.GetAgent(ctx, a.ID)
			if err != nil {
				t.Error(err)
				return
			}
			cur.Description = string(rune('a' + i))
			if _, err := st.UpdateAgent(as(adminA, ""), cur); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	all, err := st.ListAgentVersions(ctx, orgA, a.ID, 200)
	if err != nil || len(all) != 6+8 {
		t.Fatalf("want 14 versions after eight concurrent edits, got %d %v", len(all), err)
	}
	seen := map[int]bool{}
	for _, v := range all {
		if seen[v.Version] {
			t.Fatalf("version %d twice", v.Version)
		}
		seen[v.Version] = true
	}

	// Deleting the agent takes its versions with it.
	if err := st.DeleteAgent(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
}
