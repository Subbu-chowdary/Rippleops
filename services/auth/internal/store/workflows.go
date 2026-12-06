package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// workflowsSQL is the same schema as migrations/011_workflows.sql, embedded for containers where the file is not on disk.
const workflowsSQL = `
CREATE TABLE IF NOT EXISTS workflows (
  id TEXT PRIMARY KEY,
  org_id TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  graph_id TEXT NOT NULL DEFAULT 'default',
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  definition JSONB NOT NULL,
  created_by TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  deleted_at TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS workflows_org_name_live ON workflows (org_id, graph_id, lower(name)) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS workflows_org ON workflows (org_id) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS workflow_runs (
  id BIGSERIAL PRIMARY KEY,
  workflow_id TEXT NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
  org_id TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  graph_id TEXT NOT NULL DEFAULT 'default',
  user_id TEXT,
  status TEXT NOT NULL,
  message TEXT NOT NULL DEFAULT '',
  inputs JSONB NOT NULL DEFAULT '{}',
  trace JSONB NOT NULL DEFAULT '[]',
  proposals TEXT[] NOT NULL DEFAULT '{}',
  duration_ms INT NOT NULL DEFAULT 0,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS workflow_runs_wf ON workflow_runs (org_id, workflow_id, id DESC);
`

func (s *Store) migrateWorkflows(ctx context.Context, dir string) error {
	sql := workflowsSQL
	if b, err := os.ReadFile(dir + "/011_workflows.sql"); err == nil {
		sql = string(b)
	}
	if _, err := s.pool.Exec(ctx, sql); err != nil {
		return fmt.Errorf("migrate 011_workflows: %w", err)
	}
	return nil
}

// Workflow is a stored plan. Its definition is validated by the caller (the workflow package) before it gets here.
type Workflow struct {
	ID          string          `json:"id"`
	OrgID       string          `json:"org_id"`
	GraphID     string          `json:"graph_id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Definition  json.RawMessage `json:"definition"`
	CreatedBy   string          `json:"created_by,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

// WorkflowRun is what one execution did, written by the voice service.
type WorkflowRun struct {
	ID         int64           `json:"id"`
	WorkflowID string          `json:"workflow_id"`
	OrgID      string          `json:"org_id"`
	GraphID    string          `json:"graph_id"`
	UserID     string          `json:"user_id,omitempty"`
	Status     string          `json:"status"`
	Message    string          `json:"message"`
	Inputs     json.RawMessage `json:"inputs"`
	Trace      json.RawMessage `json:"trace"`
	Proposals  []string        `json:"proposals"`
	DurationMS int             `json:"duration_ms"`
	CreatedAt  time.Time       `json:"created_at"`
}

func newWorkflowID() (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "w" + hex.EncodeToString(b), nil
}

const workflowCols = `id, org_id, graph_id, name, description, definition, created_by, created_at, updated_at`

func scanWorkflow(row pgx.Row) (Workflow, error) {
	var w Workflow
	var by *string
	if err := row.Scan(&w.ID, &w.OrgID, &w.GraphID, &w.Name, &w.Description, &w.Definition, &by, &w.CreatedAt, &w.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Workflow{}, ErrNotFound
		}
		return Workflow{}, err
	}
	if by != nil {
		w.CreatedBy = *by
	}
	return w, nil
}

func (s *Store) CreateWorkflow(ctx context.Context, w Workflow) (Workflow, error) {
	id, err := newWorkflowID()
	if err != nil {
		return Workflow{}, err
	}
	out, err := scanWorkflow(s.pool.QueryRow(ctx, `INSERT INTO workflows (id, org_id, graph_id, name, description, definition, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,NULLIF($7,'')) RETURNING `+workflowCols,
		id, w.OrgID, w.GraphID, strings.TrimSpace(w.Name), w.Description, []byte(w.Definition), w.CreatedBy))
	if isUnique(err) {
		return Workflow{}, ErrConflict
	}
	return out, err
}

func (s *Store) GetWorkflow(ctx context.Context, id string) (Workflow, error) {
	return scanWorkflow(s.pool.QueryRow(ctx, `SELECT `+workflowCols+` FROM workflows WHERE id=$1 AND deleted_at IS NULL`, id))
}

func (s *Store) ListWorkflows(ctx context.Context, orgID string) ([]Workflow, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+workflowCols+` FROM workflows WHERE org_id=$1 AND deleted_at IS NULL ORDER BY created_at DESC, id`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Workflow{}
	for rows.Next() {
		w, err := scanWorkflow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *Store) UpdateWorkflow(ctx context.Context, w Workflow) (Workflow, error) {
	out, err := scanWorkflow(s.pool.QueryRow(ctx, `UPDATE workflows SET name=$2, description=$3, definition=$4, graph_id=$5, updated_at=now()
		WHERE id=$1 AND deleted_at IS NULL RETURNING `+workflowCols,
		w.ID, strings.TrimSpace(w.Name), w.Description, []byte(w.Definition), w.GraphID))
	if isUnique(err) {
		return Workflow{}, ErrConflict
	}
	return out, err
}

// DeleteWorkflow hides a workflow. Its run history is kept.
func (s *Store) DeleteWorkflow(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE workflows SET deleted_at=now() WHERE id=$1 AND deleted_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RecordWorkflowRun stores one execution. The trace and inputs are clipped so a run cannot fill the table.
func (s *Store) RecordWorkflowRun(ctx context.Context, r WorkflowRun) error {
	clipJSON := func(b json.RawMessage, def string, n int) []byte {
		if len(b) == 0 {
			return []byte(def)
		}
		if len(b) > n {
			return []byte(def)
		}
		return b
	}
	if r.Proposals == nil {
		r.Proposals = []string{} // a run that proposed nothing is the usual case; the column does not accept NULL
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO workflow_runs (workflow_id, org_id, graph_id, user_id, status, message, inputs, trace, proposals, duration_ms)
		VALUES ($1,$2,$3,NULLIF($4,''),$5,$6,$7,$8,$9,$10)`,
		r.WorkflowID, r.OrgID, r.GraphID, r.UserID, clip(r.Status, 20), clip(r.Message, maxRunText),
		clipJSON(r.Inputs, "{}", 20000), clipJSON(r.Trace, "[]", 100000), r.Proposals, r.DurationMS)
	return err
}

// ListWorkflowRuns returns a workflow's runs, newest first, only when it belongs to the organisation.
func (s *Store) ListWorkflowRuns(ctx context.Context, orgID, workflowID string, limit int) ([]WorkflowRun, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	rows, err := s.pool.Query(ctx, `SELECT id, workflow_id, org_id, graph_id, COALESCE(user_id,''), status, message, inputs, trace, proposals, duration_ms, created_at
		FROM workflow_runs WHERE org_id=$1 AND workflow_id=$2 ORDER BY id DESC LIMIT $3`, orgID, workflowID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WorkflowRun{}
	for rows.Next() {
		var r WorkflowRun
		if err := rows.Scan(&r.ID, &r.WorkflowID, &r.OrgID, &r.GraphID, &r.UserID, &r.Status, &r.Message, &r.Inputs, &r.Trace, &r.Proposals, &r.DurationMS, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
