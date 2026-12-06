package store

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

// A job's stage history belongs to the job's organisation: another organisation asking by the same job id gets
// nothing back.
func TestStageRunsAreScopedAgainstPostgres(t *testing.T) {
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
	orgA, adminA := register(t, ctx, st, "stagesA")
	orgB, _ := register(t, ctx, st, "stagesB")

	job, err := st.CreateIngestJob(ctx, orgA, adminA, "wf-scope")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.RecordStageRun(ctx, orgA, job.ID, "", "doc-1", "v1", "parse", "succeeded", "scope-"+job.ID, 1, nil, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	mine, err := st.ListStageRunsForJob(ctx, orgA, job.ID)
	if err != nil || len(mine) != 1 {
		t.Fatalf("owner should see its stage run: %v %v", mine, err)
	}
	theirs, err := st.ListStageRunsForJob(ctx, orgB, job.ID)
	if err != nil || len(theirs) != 0 {
		t.Fatalf("another organisation must see nothing: %v %v", theirs, err)
	}

	// A job's detail goes to the console as JSON, not as base64 text.
	if err := st.UpdateIngestJob(ctx, job.ID, "succeeded", "done", []byte(`{"documents":3}`)); err != nil {
		t.Fatal(err)
	}
	jobs, err := st.ListIngestJobs(ctx, orgA, 5)
	if err != nil || len(jobs) == 0 {
		t.Fatalf("jobs: %v %v", jobs, err)
	}
	raw, _ := json.Marshal(jobs[0])
	if !strings.Contains(string(raw), `"detail":{"documents":3}`) {
		t.Fatalf("detail should be JSON: %s", raw)
	}
}
