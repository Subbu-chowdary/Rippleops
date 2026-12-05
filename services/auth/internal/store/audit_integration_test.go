package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestAuditAgainstPostgres(t *testing.T) {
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
	orgA, userA := register(t, ctx, st, "audA")
	orgB, _ := register(t, ctx, st, "audB")

	for i, a := range []string{"graph.create", "agent.create", "agent.publish", "apikey.create", "graph.delete"} {
		in := AuditInput{OrgID: orgA, UserID: userA, Action: a, Detail: map[string]string{"target": "t" + string(rune('0'+i)), "name": "Plant for ravi@plant.example", "password": "hunter2"}}
		if err := st.RecordAudit(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.RecordAudit(ctx, AuditInput{OrgID: orgB, Action: "graph.create", Detail: map[string]string{"name": "B only"}}); err != nil {
		t.Fatal(err) // no user: a system event is allowed
	}
	if err := st.RecordAudit(ctx, AuditInput{OrgID: orgA, Action: "Not A Valid Action"}); !errors.Is(err, ErrBadAudit) {
		t.Fatalf("a malformed action must be refused before it reaches the database: %v", err)
	}
	if err := st.RecordAudit(ctx, AuditInput{OrgID: "", Action: "graph.create"}); !errors.Is(err, ErrBadAudit) {
		t.Fatalf("an event without an organisation: %v", err)
	}

	all, err := st.ListAudit(ctx, orgA, 0, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	// registration wrote its own event first; ours follow, newest first
	if len(all) < 6 || all[0].Action != "graph.delete" || all[0].UserID != userA {
		t.Fatalf("%d events, newest %+v", len(all), all[0])
	}
	for i := 1; i < len(all); i++ {
		if all[i].ID >= all[i-1].ID {
			t.Fatal("newest first, strictly")
		}
	}
	raw, _ := json.Marshal(all)
	if strings.Contains(string(raw), "hunter2") || strings.Contains(string(raw), "ravi@plant.example") {
		t.Fatalf("sensitive values reached the database: %s", raw)
	}
	for _, e := range all {
		if e.OrgID != orgA {
			t.Fatalf("another organisation's event in the list: %+v", e)
		}
	}

	// paging backwards by id, and filtering by action
	page1, _ := st.ListAudit(ctx, orgA, 2, 0, "")
	page2, _ := st.ListAudit(ctx, orgA, 2, page1[len(page1)-1].ID, "")
	if len(page1) != 2 || len(page2) != 2 || page2[0].ID >= page1[1].ID {
		t.Fatalf("%+v %+v", page1, page2)
	}
	only, _ := st.ListAudit(ctx, orgA, 50, 0, "agent.publish")
	if len(only) != 1 || only[0].Action != "agent.publish" {
		t.Fatalf("%+v", only)
	}
	if other, _ := st.ListAudit(ctx, orgB, 50, 0, "agent.publish"); len(other) != 0 {
		t.Fatal("organisation B has no agent.publish events")
	}

	// export: a time range, oldest first, own organisation only
	now := time.Now()
	exp, err := st.ExportAudit(ctx, orgA, now.Add(-time.Hour), now.Add(time.Hour), 0)
	if err != nil || len(exp) != len(all) || exp[0].Action != "user.register" {
		t.Fatalf("%d vs %d, first %v, err %v", len(exp), len(all), exp[0].Action, err)
	}
	if none, _ := st.ExportAudit(ctx, orgA, now.Add(time.Hour), now.Add(2*time.Hour), 0); len(none) != 0 {
		t.Fatal("a range with no events must be empty")
	}
	expB, _ := st.ExportAudit(ctx, orgB, now.Add(-time.Hour), now.Add(time.Hour), 0)
	for _, e := range expB {
		if e.OrgID != orgB {
			t.Fatalf("export leaked: %+v", e)
		}
	}
}
