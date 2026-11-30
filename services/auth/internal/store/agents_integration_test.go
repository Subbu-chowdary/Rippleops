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

func TestAgentsAgainstPostgres(t *testing.T) {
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
	orgA, adminA := register(t, ctx, st, "agA")
	orgB, adminB := register(t, ctx, st, "agB")

	mk := func(org, by, name, graph string) Agent {
		return Agent{OrgID: org, GraphID: graph, Name: name, Description: "d", Instructions: "i", Tools: []string{"search_knowledge", "check_inventory"}, TextModel: "m", CreatedBy: by}
	}
	a, err := st.CreateAgent(ctx, mk(orgA, adminA, "Stores", "default"))
	if err != nil {
		t.Fatal(err)
	}
	if a.Status != "draft" || len(a.Tools) != 2 || a.CreatedBy != adminA || a.ID == "" {
		t.Fatalf("%+v", a)
	}

	// Names are unique per organisation and graph, ignoring case; another graph or organisation may reuse one.
	if _, err := st.CreateAgent(ctx, mk(orgA, adminA, "stores", "default")); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate: %v", err)
	}
	if _, err := st.CreateAgent(ctx, mk(orgA, adminA, "Stores", "g0123456789ab")); err != nil {
		t.Fatalf("same name in another graph: %v", err)
	}
	if _, err := st.CreateAgent(ctx, mk(orgB, adminB, "Stores", "default")); err != nil {
		t.Fatalf("same name in another organisation: %v", err)
	}

	// Drafts are hidden when asked for published only.
	all, _ := st.ListAgents(ctx, orgA, false)
	pub, _ := st.ListAgents(ctx, orgA, true)
	if len(all) != 2 || len(pub) != 0 {
		t.Fatalf("all=%d published=%d", len(all), len(pub))
	}
	if a, err = st.SetAgentStatus(ctx, a.ID, "published"); err != nil || a.Status != "published" {
		t.Fatalf("publish: %+v %v", a, err)
	}
	if pub, _ = st.ListAgents(ctx, orgA, true); len(pub) != 1 {
		t.Fatalf("published=%d", len(pub))
	}
	if _, err := st.SetAgentStatus(ctx, a.ID, "hacked"); err == nil {
		t.Fatal("an unknown status must be refused")
	}

	a.Instructions = "changed"
	a.Tools = []string{"search_knowledge"}
	if a, err = st.UpdateAgent(ctx, a); err != nil || a.Instructions != "changed" || len(a.Tools) != 1 {
		t.Fatalf("update: %+v %v", a, err)
	}

	// Runs: stored, clipped, listed newest first with the agent's name; kept after the agent is deleted.
	long := strings.Repeat("x", 9000)
	for i, q := range []string{"first", "second"} {
		if err := st.RecordRun(ctx, AgentRun{OrgID: orgA, GraphID: "default", AgentID: a.ID, UserID: adminA, Channel: "voice", Question: q, Answer: long, Intent: "search_knowledge", ToolsUsed: []string{"search_knowledge"}, LatencyMS: 100 + i, Outcome: "answered", Trace: json.RawMessage(`[{"name":"x"}]`)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.RecordRun(ctx, AgentRun{OrgID: orgA, Question: "no agent", Channel: "bogus"}); err != nil {
		t.Fatalf("a default-assistant run has no agent: %v", err)
	}
	runs, err := st.ListRuns(ctx, orgA, "", 50)
	if err != nil || len(runs) != 3 {
		t.Fatalf("runs=%d %v", len(runs), err)
	}
	if runs[0].Question != "no agent" || runs[0].Channel != "text" || runs[0].AgentID != "" {
		t.Fatalf("newest first, bad channel coerced: %+v", runs[0])
	}
	if len(runs[1].Answer) != maxRunText || runs[1].AgentName != "Stores" || runs[1].Question != "second" {
		t.Fatalf("clip or join: len=%d name=%q q=%q", len(runs[1].Answer), runs[1].AgentName, runs[1].Question)
	}
	if one, _ := st.ListRuns(ctx, orgA, a.ID, 50); len(one) != 2 {
		t.Fatalf("per-agent filter: %d", len(one))
	}
	if other, _ := st.ListRuns(ctx, orgB, "", 50); len(other) != 0 {
		t.Fatalf("another organisation must see no runs: %d", len(other))
	}
	if err := st.DeleteAgent(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetAgent(ctx, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted agent: %v", err)
	}
	if err := st.DeleteAgent(ctx, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleting twice: %v", err)
	}
	if kept, _ := st.ListRuns(ctx, orgA, a.ID, 50); len(kept) != 2 {
		t.Fatalf("history must survive deleting the agent: %d", len(kept))
	}
	// Once deleted, the name is free again.
	if _, err := st.CreateAgent(ctx, mk(orgA, adminA, "Stores", "default")); err != nil {
		t.Fatalf("a deleted agent's name can be reused: %v", err)
	}
}

func TestRunExportAndRetentionAgainstPostgres(t *testing.T) {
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
	orgA, _ := register(t, ctx, st, "expA")
	orgB, _ := register(t, ctx, st, "expB")
	for _, q := range []string{"first", "second"} {
		if err := st.RecordRun(ctx, AgentRun{OrgID: orgA, GraphID: "default", Channel: "text", Question: q, Outcome: "answered"}); err != nil {
			t.Fatal(err)
		}
	}
	_ = st.RecordRun(ctx, AgentRun{OrgID: orgB, GraphID: "default", Channel: "text", Question: "other org", Outcome: "answered"})
	now := time.Now()
	got, err := st.ExportRuns(ctx, orgA, now.Add(-time.Hour), now.Add(time.Hour), 100)
	if err != nil || len(got) != 2 || got[0].Question != "first" || got[1].Question != "second" {
		t.Fatalf("export oldest first, own organisation only: %+v %v", got, err)
	}
	if none, _ := st.ExportRuns(ctx, orgA, now.Add(time.Hour), now.Add(2*time.Hour), 100); len(none) != 0 {
		t.Fatal("a range with no runs must be empty")
	}
	n, err := st.PurgeRunsBefore(ctx, now.Add(time.Hour))
	if err != nil || n < 3 {
		t.Fatalf("purge removed %d: %v", n, err)
	}
	if left, _ := st.ExportRuns(ctx, orgA, now.Add(-time.Hour), now.Add(time.Hour), 100); len(left) != 0 {
		t.Fatal("purged runs must be gone")
	}
}
