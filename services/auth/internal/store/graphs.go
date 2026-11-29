package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/rippleops/rippleops/packages/go/authz"
)

var ErrGraphLimit = errors.New("graph limit reached")

// graphsSQL is the same schema as migrations/005_graphs.sql, embedded for containers where the file is not on disk.
const graphsSQL = `
CREATE TABLE IF NOT EXISTS graphs (
  id TEXT PRIMARY KEY,
  org_id TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  created_by TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  deleted_at TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS graphs_org_name_live ON graphs (org_id, lower(name)) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS graphs_org ON graphs (org_id) WHERE deleted_at IS NULL;
CREATE TABLE IF NOT EXISTS graph_members (
  graph_id TEXT NOT NULL REFERENCES graphs(id) ON DELETE CASCADE,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  role TEXT NOT NULL CHECK (role IN ('viewer','editor','admin')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (graph_id, user_id)
);
`

type Graph struct {
	ID          string    `json:"id"`
	OrgID       string    `json:"org_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedBy   string    `json:"created_by,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	IsDefault   bool      `json:"is_default"`
}

type GraphMember struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	Name   string `json:"name"`
	Role   string `json:"role"`
}

// maxGraphsPerOrg caps non-default graphs: each one is a separate embedded store held in memory.
func maxGraphsPerOrg() int {
	if n, err := strconv.Atoi(os.Getenv("RIPPLEOPS_MAX_GRAPHS_PER_ORG")); err == nil && n > 0 {
		return n
	}
	return 10
}

func newGraphID() (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "g" + hex.EncodeToString(b), nil
}

// DefaultGraph is the virtual graph every organisation has.
func DefaultGraph(orgID string) Graph {
	return Graph{ID: authz.DefaultGraphID, OrgID: orgID, Name: "Default", Description: "The organisation's original knowledge graph", IsDefault: true}
}

func (s *Store) migrateGraphs(ctx context.Context, dir string) error {
	if b, err := os.ReadFile(dir + "/005_graphs.sql"); err == nil {
		if _, err := s.pool.Exec(ctx, string(b)); err != nil {
			return fmt.Errorf("migrate 005_graphs: %w", err)
		}
		return nil
	}
	if _, err := s.pool.Exec(ctx, graphsSQL); err != nil {
		return fmt.Errorf("migrate graphsSQL fallback: %w", err)
	}
	return nil
}

// CreateGraph makes a graph owned by orgID and makes its creator an admin of it.
func (s *Store) CreateGraph(ctx context.Context, orgID, name, description, createdBy string) (Graph, error) {
	name = strings.TrimSpace(name)
	if len(name) < 2 || len(name) > 60 {
		return Graph{}, fmt.Errorf("graph name must be 2 to 60 characters")
	}
	if len(description) > 300 {
		return Graph{}, fmt.Errorf("description is limited to 300 characters")
	}
	var live int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM graphs WHERE org_id=$1 AND deleted_at IS NULL`, orgID).Scan(&live); err != nil {
		return Graph{}, err
	}
	if live >= maxGraphsPerOrg() {
		return Graph{}, fmt.Errorf("%w: %d of %d", ErrGraphLimit, live, maxGraphsPerOrg())
	}
	id, err := newGraphID()
	if err != nil {
		return Graph{}, err
	}
	g := Graph{ID: id, OrgID: orgID, Name: name, Description: strings.TrimSpace(description), CreatedBy: createdBy}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Graph{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	err = tx.QueryRow(ctx, `INSERT INTO graphs (id, org_id, name, description, created_by) VALUES ($1,$2,$3,$4,NULLIF($5,'')) RETURNING created_at`,
		g.ID, g.OrgID, g.Name, g.Description, createdBy).Scan(&g.CreatedAt)
	if err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" {
			return Graph{}, ErrConflict
		}
		return Graph{}, err
	}
	if createdBy != "" {
		if _, err := tx.Exec(ctx, `INSERT INTO graph_members (graph_id, user_id, role) VALUES ($1,$2,'admin') ON CONFLICT DO NOTHING`, g.ID, createdBy); err != nil {
			return Graph{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Graph{}, err
	}
	return g, nil
}

func scanGraph(row pgx.Row) (Graph, error) {
	var g Graph
	var by *string
	if err := row.Scan(&g.ID, &g.OrgID, &g.Name, &g.Description, &by, &g.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Graph{}, ErrNotFound
		}
		return Graph{}, err
	}
	if by != nil {
		g.CreatedBy = *by
	}
	return g, nil
}

// GetGraph returns a graph that has not been deleted. The default graph is virtual and handled by the caller.
func (s *Store) GetGraph(ctx context.Context, id string) (Graph, error) {
	return scanGraph(s.pool.QueryRow(ctx, `SELECT id, org_id, name, description, created_by, created_at FROM graphs WHERE id=$1 AND deleted_at IS NULL`, id))
}

// ListGraphs returns the organisation's graphs that exist (not the virtual default), oldest first.
func (s *Store) ListGraphs(ctx context.Context, orgID string) ([]Graph, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, org_id, name, description, created_by, created_at FROM graphs WHERE org_id=$1 AND deleted_at IS NULL ORDER BY created_at, id`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Graph
	for rows.Next() {
		g, err := scanGraph(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// DeleteGraph hides a graph and its memberships. The graph's data directory is left in place, so deleting is
// recoverable by an operator and a mistaken click does not destroy knowledge.
func (s *Store) DeleteGraph(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE graphs SET deleted_at = now() WHERE id=$1 AND deleted_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// MemberRole returns the role a user was explicitly given in a graph, or GraphNone.
func (s *Store) MemberRole(ctx context.Context, graphID, userID string) (authz.GraphRole, error) {
	var role string
	err := s.pool.QueryRow(ctx, `SELECT role FROM graph_members WHERE graph_id=$1 AND user_id=$2`, graphID, userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return authz.GraphNone, nil
	}
	return authz.GraphRole(role), err
}

// MemberRoles returns every explicit role a user has, keyed by graph id.
func (s *Store) MemberRoles(ctx context.Context, userID string) (map[string]authz.GraphRole, error) {
	rows, err := s.pool.Query(ctx, `SELECT graph_id, role FROM graph_members WHERE user_id=$1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]authz.GraphRole{}
	for rows.Next() {
		var id, role string
		if err := rows.Scan(&id, &role); err != nil {
			return nil, err
		}
		out[id] = authz.GraphRole(role)
	}
	return out, rows.Err()
}

func (s *Store) ListMembers(ctx context.Context, graphID string) ([]GraphMember, error) {
	rows, err := s.pool.Query(ctx, `SELECT m.user_id, u.email, u.name, m.role FROM graph_members m JOIN users u ON u.id = m.user_id WHERE m.graph_id=$1 ORDER BY u.email`, graphID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []GraphMember
	for rows.Next() {
		var m GraphMember
		if err := rows.Scan(&m.UserID, &m.Email, &m.Name, &m.Role); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SetMember grants or changes a role. The user must belong to the graph's organisation, so a graph can never be
// shared across organisations by guessing a user id.
func (s *Store) SetMember(ctx context.Context, g Graph, userID string, role authz.GraphRole) error {
	if !role.Valid() {
		return fmt.Errorf("role must be viewer, editor or admin")
	}
	var org string
	if err := s.pool.QueryRow(ctx, `SELECT org_id FROM users WHERE id=$1`, userID).Scan(&org); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if org != g.OrgID {
		return ErrNotFound // do not reveal that the user exists in another organisation
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO graph_members (graph_id, user_id, role) VALUES ($1,$2,$3)
		ON CONFLICT (graph_id, user_id) DO UPDATE SET role = EXCLUDED.role`, g.ID, userID, string(role))
	return err
}

// RemoveMember removes a user from a graph, refusing to remove its last admin so a graph cannot be orphaned.
func (s *Store) RemoveMember(ctx context.Context, graphID, userID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var role string
	if err := tx.QueryRow(ctx, `SELECT role FROM graph_members WHERE graph_id=$1 AND user_id=$2 FOR UPDATE`, graphID, userID).Scan(&role); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if role == string(authz.GraphAdmin) {
		var admins int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM graph_members WHERE graph_id=$1 AND role='admin'`, graphID).Scan(&admins); err != nil {
			return err
		}
		if admins <= 1 {
			return fmt.Errorf("%w: a graph needs at least one admin", ErrConflict)
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM graph_members WHERE graph_id=$1 AND user_id=$2`, graphID, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
