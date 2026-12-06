package store

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// agentVersionsSQL is the same schema as migrations/010_agent_versions.sql, embedded for containers where the file
// is not on disk.
const agentVersionsSQL = `
CREATE TABLE IF NOT EXISTS agent_versions (
  agent_id TEXT NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
  version INT NOT NULL,
  org_id TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  graph_id TEXT NOT NULL DEFAULT 'default',
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  instructions TEXT NOT NULL DEFAULT '',
  tools TEXT[] NOT NULL,
  text_model TEXT NOT NULL DEFAULT '',
  live_model TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL CHECK (status IN ('draft','published')),
  note TEXT NOT NULL DEFAULT '',
  created_by TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (agent_id, version)
);
CREATE INDEX IF NOT EXISTS agent_versions_org ON agent_versions (org_id, agent_id);
`

func (s *Store) migrateAgentVersions(ctx context.Context, dir string) error {
	sql := agentVersionsSQL
	if b, err := os.ReadFile(dir + "/010_agent_versions.sql"); err == nil {
		sql = string(b)
	}
	if _, err := s.pool.Exec(ctx, sql); err != nil {
		return fmt.Errorf("migrate 010_agent_versions: %w", err)
	}
	return nil
}

// AgentVersion is one saved state of an agent: the full definition after a change, and who made it.
type AgentVersion struct {
	AgentID      string    `json:"agent_id"`
	Version      int       `json:"version"`
	GraphID      string    `json:"graph_id"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	Instructions string    `json:"instructions"`
	Tools        []string  `json:"tools"`
	TextModel    string    `json:"text_model"`
	LiveModel    string    `json:"live_model"`
	Status       string    `json:"status"`
	Note         string    `json:"note"`
	CreatedBy    string    `json:"created_by,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

// Change says who is changing an agent and, optionally, why. The handler puts it on the request's context, so the
// store interface stays as it was and a change made without it is still recorded (as nobody's).
type Change struct{ By, Note string }

type changeKey struct{}

func WithChange(ctx context.Context, c Change) context.Context {
	c.Note = strings.TrimSpace(c.Note)
	if len(c.Note) > 120 {
		c.Note = c.Note[:120]
	}
	return context.WithValue(ctx, changeKey{}, c)
}

func changeFrom(ctx context.Context) Change {
	c, _ := ctx.Value(changeKey{}).(Change)
	return c
}

// snapshotAgent records the agent as it now stands as its next version. Callers run it in the same transaction as the
// change; the lock keeps two edits of one agent from taking the same number.
func snapshotAgent(ctx context.Context, tx pgx.Tx, agentID, defaultNote string) error {
	ch := changeFrom(ctx)
	note := ch.Note
	if note == "" {
		note = defaultNote
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, agentID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO agent_versions (agent_id, version, org_id, graph_id, name, description, instructions, tools, text_model, live_model, status, note, created_by)
		SELECT a.id, COALESCE((SELECT MAX(v.version) FROM agent_versions v WHERE v.agent_id = a.id), 0) + 1,
		       a.org_id, a.graph_id, a.name, a.description, a.instructions, a.tools, a.text_model, a.live_model, a.status, $2, NULLIF($3, '')
		FROM agents a WHERE a.id = $1`, agentID, note, ch.By)
	return err
}

// ListAgentVersions returns an agent's versions, newest first, only when the agent belongs to the organisation.
func (s *Store) ListAgentVersions(ctx context.Context, orgID, agentID string, limit int) ([]AgentVersion, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT agent_id, version, graph_id, name, description, instructions, tools, text_model, live_model, status, note, COALESCE(created_by, ''), created_at
		FROM agent_versions WHERE agent_id = $1 AND org_id = $2 ORDER BY version DESC LIMIT $3`, agentID, orgID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AgentVersion{}
	for rows.Next() {
		var v AgentVersion
		if err := rows.Scan(&v.AgentID, &v.Version, &v.GraphID, &v.Name, &v.Description, &v.Instructions, &v.Tools, &v.TextModel, &v.LiveModel, &v.Status, &v.Note, &v.CreatedBy, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
