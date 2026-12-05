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

func TestWorkflowsAgainstPostgres(t *testing.T) {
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
	orgA, adminA := register(t, ctx, st, "wfA")
	orgB, _ := register(t, ctx, st, "wfB")

	def := json.RawMessage(`{"inputs":[],"steps":[{"id":"s","type":"result","message":"hi"}]}`)
	w, err := st.CreateWorkflow(ctx, Workflow{OrgID: orgA, GraphID: "default", Name: "Reorder", Description: "d", Definition: def, CreatedBy: adminA})
	if err != nil || w.ID == "" || w.CreatedBy != adminA || !strings.Contains(string(w.Definition), `"result"`) {
		t.Fatalf("create: %+v %v", w, err)
	}

	// Names are unique per organisation and graph, ignoring case; another graph or organisation may reuse one.
	if _, err := st.CreateWorkflow(ctx, Workflow{OrgID: orgA, GraphID: "default", Name: "reorder", Definition: def}); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate: %v", err)
	}
	if _, err := st.CreateWorkflow(ctx, Workflow{OrgID: orgA, GraphID: "g0123456789ab", Name: "Reorder", Definition: def}); err != nil {
		t.Fatalf("same name in another graph: %v", err)
	}
	other, err := st.CreateWorkflow(ctx, Workflow{OrgID: orgB, GraphID: "default", Name: "Reorder", Definition: def})
	if err != nil {
		t.Fatalf("same name in another organisation: %v", err)
	}

	listA, _ := st.ListWorkflows(ctx, orgA)
	listB, _ := st.ListWorkflows(ctx, orgB)
	if len(listA) != 2 || len(listB) != 1 || listB[0].ID != other.ID {
		t.Fatalf("each organisation lists its own: %d %d", len(listA), len(listB))
	}

	w.Description = "changed"
	if w, err = st.UpdateWorkflow(ctx, w); err != nil || w.Description != "changed" {
		t.Fatalf("update: %+v %v", w, err)
	}

	// Runs: stored with their trace, listed newest first, and only for the organisation that owns the workflow.
	for i, status := range []string{"completed", "stopped", "failed"} {
		if err := st.RecordWorkflowRun(ctx, WorkflowRun{WorkflowID: w.ID, OrgID: orgA, GraphID: "default", UserID: adminA, Status: status, Message: status,
			Inputs: json.RawMessage(`{"part":"P"}`), Trace: json.RawMessage(`[{"id":"s","status":"completed"}]`), Proposals: []string{"p-1"}, DurationMS: 10 + i}); err != nil {
			t.Fatal(err)
		}
	}
	runs, err := st.ListWorkflowRuns(ctx, orgA, w.ID, 10)
	if err != nil || len(runs) != 3 || runs[0].Status != "failed" || runs[2].Status != "completed" || len(runs[0].Proposals) != 1 {
		t.Fatalf("runs: %+v %v", runs, err)
	}
	if !strings.Contains(string(runs[0].Trace), `"completed"`) || runs[0].UserID != adminA {
		t.Fatalf("a run keeps its trace and who ran it: %+v", runs[0])
	}
	if theirs, err := st.ListWorkflowRuns(ctx, orgB, w.ID, 10); err != nil || len(theirs) != 0 {
		t.Fatalf("another organisation must see no runs: %v %v", theirs, err)
	}
	// An oversized trace is dropped to an empty one rather than filling the table.
	big := json.RawMessage(`["` + strings.Repeat("x", 200000) + `"]`)
	if err := st.RecordWorkflowRun(ctx, WorkflowRun{WorkflowID: w.ID, OrgID: orgA, Status: "completed", Trace: big}); err != nil {
		t.Fatal(err)
	}
	if latest, _ := st.ListWorkflowRuns(ctx, orgA, w.ID, 1); len(latest) != 1 || string(latest[0].Trace) != "[]" {
		t.Fatalf("an oversized trace must be dropped: %.60s", string(latest[0].Trace))
	}

	// Delete hides the workflow and keeps its runs for the record.
	if err := st.DeleteWorkflow(ctx, w.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetWorkflow(ctx, w.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted workflow: %v", err)
	}
	if err := st.DeleteWorkflow(ctx, w.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleting twice: %v", err)
	}
	if kept, _ := st.ListWorkflowRuns(ctx, orgA, w.ID, 10); len(kept) != 4 {
		t.Fatalf("runs are kept after a delete: %d", len(kept))
	}
}
