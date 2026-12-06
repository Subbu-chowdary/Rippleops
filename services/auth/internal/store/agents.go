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
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/rippleops/rippleops/packages/go/agentpolicy"
)

type Agent struct {
	ID           string    `json:"id"`
	OrgID        string    `json:"org_id"`
	GraphID      string    `json:"graph_id"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	Instructions string    `json:"instructions"`
	Tools        []string  `json:"tools"`
	TextModel    string    `json:"text_model"`
	LiveModel    string    `json:"live_model"`
	Status       string    `json:"status"`
	TemplateID   string    `json:"template_id,omitempty"`
	CreatedBy    string    `json:"created_by,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type AgentRun struct {
	ID        int64           `json:"id"`
	OrgID     string          `json:"org_id"`
	GraphID   string          `json:"graph_id"`
	AgentID   string          `json:"agent_id,omitempty"`
	AgentName string          `json:"agent_name,omitempty"`
	UserID    string          `json:"user_id,omitempty"`
	Channel   string          `json:"channel"`
	Question  string          `json:"question"`
	Answer    string          `json:"answer"`
	Intent    string          `json:"intent"`
	ToolsUsed []string        `json:"tools_used"`
	LatencyMS int             `json:"latency_ms"`
	Outcome   string          `json:"outcome"`
	Trace     json.RawMessage `json:"trace"`
	CreatedAt time.Time       `json:"created_at"`
}

func (s *Store) migrateAgents(ctx context.Context, dir string) error {
	if b, err := os.ReadFile(dir + "/006_agents.sql"); err == nil {
		if _, err := s.pool.Exec(ctx, string(b)); err != nil {
			return fmt.Errorf("migrate 006_agents: %w", err)
		}
		return nil
	}
	if _, err := s.pool.Exec(ctx, agentsSQL); err != nil {
		return fmt.Errorf("migrate agentsSQL fallback: %w", err)
	}
	return nil
}

func newAgentID() (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "a" + hex.EncodeToString(b), nil
}

const agentCols = `id, org_id, graph_id, name, description, instructions, tools, text_model, live_model, status, template_id, created_by, created_at, updated_at`

func scanAgent(row pgx.Row) (Agent, error) {
	var a Agent
	var by *string
	if err := row.Scan(&a.ID, &a.OrgID, &a.GraphID, &a.Name, &a.Description, &a.Instructions, &a.Tools, &a.TextModel, &a.LiveModel, &a.Status, &a.TemplateID, &by, &a.CreatedAt, &a.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Agent{}, ErrNotFound
		}
		return Agent{}, err
	}
	if by != nil {
		a.CreatedBy = *by
	}
	return a, nil
}

func isUnique(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

// CreateAgent saves a new draft agent. Validation is the caller's job (agentpolicy.Validate) because it needs the environment's model lists.
func (s *Store) CreateAgent(ctx context.Context, a Agent) (Agent, error) {
	id, err := newAgentID()
	if err != nil {
		return Agent{}, err
	}
	a.ID = id
	a.Status = "draft"
	a.Name = strings.TrimSpace(a.Name)
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Agent{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row := tx.QueryRow(ctx, `INSERT INTO agents (id, org_id, graph_id, name, description, instructions, tools, text_model, live_model, status, template_id, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,'draft',$10,NULLIF($11,'')) RETURNING `+agentCols,
		a.ID, a.OrgID, a.GraphID, a.Name, a.Description, a.Instructions, a.Tools, a.TextModel, a.LiveModel, a.TemplateID, a.CreatedBy)
	out, err := scanAgent(row)
	if isUnique(err) {
		return Agent{}, ErrConflict
	}
	if err != nil {
		return out, err
	}
	if err := snapshotAgent(ctx, tx, out.ID, "Created"); err != nil {
		return Agent{}, err
	}
	return out, tx.Commit(ctx)
}

func (s *Store) GetAgent(ctx context.Context, id string) (Agent, error) {
	return scanAgent(s.pool.QueryRow(ctx, `SELECT `+agentCols+` FROM agents WHERE id=$1 AND deleted_at IS NULL`, id))
}

// ListAgents returns an organisation's agents, newest first. publishedOnly hides drafts (what non-admins see).
func (s *Store) ListAgents(ctx context.Context, orgID string, publishedOnly bool) ([]Agent, error) {
	q := `SELECT ` + agentCols + ` FROM agents WHERE org_id=$1 AND deleted_at IS NULL`
	if publishedOnly {
		q += ` AND status='published'`
	}
	rows, err := s.pool.Query(ctx, q+` ORDER BY created_at DESC, id`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Agent
	for rows.Next() {
		a, err := scanAgent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) UpdateAgent(ctx context.Context, a Agent) (Agent, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Agent{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row := tx.QueryRow(ctx, `UPDATE agents SET name=$2, description=$3, instructions=$4, tools=$5, text_model=$6, live_model=$7, graph_id=$8, updated_at=now()
		WHERE id=$1 AND deleted_at IS NULL RETURNING `+agentCols,
		a.ID, strings.TrimSpace(a.Name), a.Description, a.Instructions, a.Tools, a.TextModel, a.LiveModel, a.GraphID)
	out, err := scanAgent(row)
	if isUnique(err) {
		return Agent{}, ErrConflict
	}
	if err != nil {
		return out, err
	}
	if err := snapshotAgent(ctx, tx, out.ID, "Edited"); err != nil {
		return Agent{}, err
	}
	return out, tx.Commit(ctx)
}

func (s *Store) SetAgentStatus(ctx context.Context, id, status string) (Agent, error) {
	if status != "draft" && status != "published" {
		return Agent{}, fmt.Errorf("status must be draft or published")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Agent{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	out, err := scanAgent(tx.QueryRow(ctx, `UPDATE agents SET status=$2, updated_at=now() WHERE id=$1 AND deleted_at IS NULL RETURNING `+agentCols, id, status))
	if err != nil {
		return out, err
	}
	note := "Published"
	if status == "draft" {
		note = "Unpublished"
	}
	if err := snapshotAgent(ctx, tx, out.ID, note); err != nil {
		return Agent{}, err
	}
	return out, tx.Commit(ctx)
}

// DeleteAgent hides an agent. Its run history is kept.
func (s *Store) DeleteAgent(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE agents SET deleted_at=now() WHERE id=$1 AND deleted_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

const maxRunText = 4000

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// RecordRun stores one turn. Text is clipped so a runaway reply cannot fill the table.
func (s *Store) RecordRun(ctx context.Context, r AgentRun) error {
	if len(r.Trace) == 0 || len(r.Trace) > 32*1024 {
		r.Trace = json.RawMessage("[]")
	}
	if r.ToolsUsed == nil {
		r.ToolsUsed = []string{}
	}
	if r.Channel != "voice" {
		r.Channel = "text"
	}
	if r.Outcome == "" {
		r.Outcome = "answered"
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO agent_runs (org_id, graph_id, agent_id, user_id, channel, question, answer, intent, tools_used, latency_ms, outcome, trace)
		VALUES ($1,$2,NULLIF($3,''),NULLIF($4,''),$5,$6,$7,$8,$9,$10,$11,$12)`,
		r.OrgID, r.GraphID, r.AgentID, r.UserID, r.Channel, clip(r.Question, maxRunText), clip(r.Answer, maxRunText), clip(r.Intent, 60), r.ToolsUsed, r.LatencyMS, clip(r.Outcome, 30), r.Trace)
	return err
}

// PurgeRunsBefore deletes runs older than the cutoff across all organisations and returns how many went.
func (s *Store) PurgeRunsBefore(ctx context.Context, before time.Time) (int64, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM agent_runs WHERE created_at < $1`, before)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ExportRuns returns an organisation's runs in a time range, oldest first, up to limit (at most 10000).
func (s *Store) ExportRuns(ctx context.Context, orgID string, from, to time.Time, limit int) ([]AgentRun, error) {
	if limit <= 0 || limit > 10000 {
		limit = 10000
	}
	rows, err := s.pool.Query(ctx, `SELECT r.id, r.org_id, r.graph_id, COALESCE(r.agent_id,''), COALESCE(a.name,''), COALESCE(r.user_id,''), r.channel, r.question, r.answer, r.intent, r.tools_used, r.latency_ms, r.outcome, r.trace, r.created_at
		FROM agent_runs r LEFT JOIN agents a ON a.id = r.agent_id
		WHERE r.org_id=$1 AND r.created_at >= $2 AND r.created_at < $3 ORDER BY r.created_at, r.id LIMIT $4`, orgID, from, to, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AgentRun{}
	for rows.Next() {
		var r AgentRun
		if err := rows.Scan(&r.ID, &r.OrgID, &r.GraphID, &r.AgentID, &r.AgentName, &r.UserID, &r.Channel, &r.Question, &r.Answer, &r.Intent, &r.ToolsUsed, &r.LatencyMS, &r.Outcome, &r.Trace, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListRuns returns an organisation's most recent runs, optionally for one agent.
func (s *Store) ListRuns(ctx context.Context, orgID, agentID string, limit int) ([]AgentRun, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := `SELECT r.id, r.org_id, r.graph_id, COALESCE(r.agent_id,''), COALESCE(a.name,''), COALESCE(r.user_id,''), r.channel, r.question, r.answer, r.intent, r.tools_used, r.latency_ms, r.outcome, r.trace, r.created_at
		FROM agent_runs r LEFT JOIN agents a ON a.id = r.agent_id WHERE r.org_id=$1`
	args := []any{orgID}
	if agentID != "" {
		q += ` AND r.agent_id=$2`
		args = append(args, agentID)
	}
	q += fmt.Sprintf(` ORDER BY r.created_at DESC, r.id DESC LIMIT %d`, limit)
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AgentRun{}
	for rows.Next() {
		var r AgentRun
		if err := rows.Scan(&r.ID, &r.OrgID, &r.GraphID, &r.AgentID, &r.AgentName, &r.UserID, &r.Channel, &r.Question, &r.Answer, &r.Intent, &r.ToolsUsed, &r.LatencyMS, &r.Outcome, &r.Trace, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// AgentFromInput builds the stored shape from a validated input.
func AgentFromInput(orgID, createdBy string, in agentpolicy.Input, templateID string) Agent {
	return Agent{OrgID: orgID, GraphID: in.GraphID, Name: in.Name, Description: in.Description, Instructions: in.Instructions,
		Tools: in.Tools, TextModel: in.TextModel, LiveModel: in.LiveModel, TemplateID: templateID, CreatedBy: createdBy}
}
