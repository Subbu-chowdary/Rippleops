package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/rippleops/rippleops/packages/go/authz"
)

// ErrLastManager is returned when a change would leave an organisation with nobody who can manage its members.
var ErrLastManager = errors.New("at least one person must keep the right to manage members")

// rolesSQL is the same schema as migrations/009_roles_capabilities.sql, embedded for containers where the file is not on disk.
const rolesSQL = `
CREATE TABLE IF NOT EXISTS roles (
  id TEXT PRIMARY KEY,
  org_id TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  capabilities TEXT[] NOT NULL DEFAULT '{}',
  preset TEXT CHECK (preset IS NULL OR preset IN ('admin', 'manager', 'worker')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS roles_org_name ON roles (org_id, lower(name));
CREATE UNIQUE INDEX IF NOT EXISTS roles_org_preset ON roles (org_id, preset) WHERE preset IS NOT NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS role_id TEXT REFERENCES roles(id) ON DELETE SET NULL;
CREATE TABLE IF NOT EXISTS user_capabilities (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  graph_id TEXT NOT NULL DEFAULT '',
  capability TEXT NOT NULL,
  granted BOOLEAN NOT NULL,
  updated_by TEXT,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, graph_id, capability)
);
`

func (s *Store) migrateRoles(ctx context.Context, dir string) error {
	sql := rolesSQL
	if b, err := os.ReadFile(dir + "/009_roles_capabilities.sql"); err == nil {
		sql = string(b)
	}
	if _, err := s.pool.Exec(ctx, sql); err != nil {
		return fmt.Errorf("migrate 009_roles_capabilities: %w", err)
	}
	return nil
}

// Role is a named set of capabilities in one organisation.
type Role struct {
	ID           string             `json:"id"`
	OrgID        string             `json:"org_id"`
	Name         string             `json:"name"`
	Description  string             `json:"description"`
	Capabilities []authz.Capability `json:"capabilities"`
	Preset       string             `json:"preset,omitempty"` // admin, manager or worker for the built-in roles
	CreatedAt    time.Time          `json:"created_at"`
	UpdatedAt    time.Time          `json:"updated_at"`
}

// Built-in role names and descriptions, written once per organisation. The admin may rename them later.
var presetRoles = []struct{ preset, name, description string }{
	{authz.PresetAdmin, "Admin", "Everything, including people, access, API keys and the audit trail."},
	{authz.PresetManager, "Manager", "The whole console except people, access, API keys and the audit trail."},
	{authz.PresetWorker, "Worker", "The voice page: ask questions, raise work orders, see their own history."},
}

func newRoleID() (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "r" + hex.EncodeToString(b), nil
}

// capsFor is what a role grants. The Admin preset always grants everything, whatever is stored, so nobody can lock
// the organisation out by editing it.
func capsFor(r Role) []authz.Capability {
	if r.Preset == authz.PresetAdmin {
		return authz.PresetCapabilities(authz.PresetAdmin)
	}
	return r.Capabilities
}

func toStrings(cs []authz.Capability) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = string(c)
	}
	return out
}

const roleCols = `id, org_id, name, description, capabilities, COALESCE(preset,''), created_at, updated_at`

func scanRole(row pgx.Row) (Role, error) {
	var r Role
	var caps []string
	err := row.Scan(&r.ID, &r.OrgID, &r.Name, &r.Description, &caps, &r.Preset, &r.CreatedAt, &r.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Role{}, ErrNotFound
	}
	r.Capabilities = authz.ParseCapabilities(caps)
	r.Capabilities = capsFor(r)
	return r, err
}

// EnsurePresetRoles creates the three built-in roles for an organisation if they are missing. Safe to call often.
func (s *Store) EnsurePresetRoles(ctx context.Context, orgID string) error {
	for _, p := range presetRoles {
		id, err := newRoleID()
		if err != nil {
			return err
		}
		_, err = s.pool.Exec(ctx, `
			INSERT INTO roles (id, org_id, name, description, capabilities, preset)
			VALUES ($1,$2,$3,$4,$5,$6)
			ON CONFLICT DO NOTHING`, id, orgID, p.name, p.description, toStrings(authz.PresetCapabilities(p.preset)), p.preset)
		if err != nil {
			return err
		}
	}
	return nil
}

// ListRoles returns an organisation's roles, built-in ones first.
func (s *Store) ListRoles(ctx context.Context, orgID string) ([]Role, error) {
	if err := s.EnsurePresetRoles(ctx, orgID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT `+roleCols+` FROM roles WHERE org_id=$1
		ORDER BY CASE COALESCE(preset,'') WHEN 'admin' THEN 0 WHEN 'manager' THEN 1 WHEN 'worker' THEN 2 ELSE 3 END, lower(name)`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Role
	for rows.Next() {
		r, err := scanRole(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetRole returns one role of an organisation. A role of another organisation is not found.
func (s *Store) GetRole(ctx context.Context, orgID, id string) (Role, error) {
	return scanRole(s.pool.QueryRow(ctx, `SELECT `+roleCols+` FROM roles WHERE id=$1 AND org_id=$2`, id, orgID))
}

// PresetRole returns an organisation's built-in role, creating the presets first if needed.
func (s *Store) PresetRole(ctx context.Context, orgID, preset string) (Role, error) {
	if err := s.EnsurePresetRoles(ctx, orgID); err != nil {
		return Role{}, err
	}
	return scanRole(s.pool.QueryRow(ctx, `SELECT `+roleCols+` FROM roles WHERE org_id=$1 AND preset=$2`, orgID, preset))
}

// ValidateRoleInput checks a role's name and capabilities before it is stored.
func ValidateRoleInput(name string, caps []string) (string, []authz.Capability, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 60 {
		return "", nil, fmt.Errorf("a role needs a name of 1 to 60 characters")
	}
	for _, c := range caps {
		if !authz.Capability(strings.TrimSpace(c)).Valid() {
			return "", nil, fmt.Errorf("unknown capability %q", c)
		}
	}
	return name, authz.ParseCapabilities(caps), nil
}

// CreateRole adds a custom role.
func (s *Store) CreateRole(ctx context.Context, orgID, name, description string, caps []authz.Capability) (Role, error) {
	id, err := newRoleID()
	if err != nil {
		return Role{}, err
	}
	r, err := scanRole(s.pool.QueryRow(ctx, `
		INSERT INTO roles (id, org_id, name, description, capabilities) VALUES ($1,$2,$3,$4,$5)
		RETURNING `+roleCols, id, orgID, name, strings.TrimSpace(description), toStrings(caps)))
	if isUniqueViolation(err) {
		return Role{}, ErrConflict
	}
	return r, err
}

// UpdateRole renames a role or changes what it grants. The Admin preset's capabilities cannot change; any change that
// would leave nobody able to manage members is refused.
func (s *Store) UpdateRole(ctx context.Context, orgID, id, name, description string, caps []authz.Capability) (Role, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Role{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	cur, err := scanRole(tx.QueryRow(ctx, `SELECT `+roleCols+` FROM roles WHERE id=$1 AND org_id=$2 FOR UPDATE`, id, orgID))
	if err != nil {
		return Role{}, err
	}
	if cur.Preset == authz.PresetAdmin {
		caps = authz.PresetCapabilities(authz.PresetAdmin)
	}
	r, err := scanRole(tx.QueryRow(ctx, `
		UPDATE roles SET name=$3, description=$4, capabilities=$5, updated_at=now() WHERE id=$1 AND org_id=$2
		RETURNING `+roleCols, id, orgID, name, strings.TrimSpace(description), toStrings(caps)))
	if isUniqueViolation(err) {
		return Role{}, ErrConflict
	}
	if err != nil {
		return Role{}, err
	}
	if err := s.requireMembersManager(ctx, tx, orgID); err != nil {
		return Role{}, err
	}
	return r, tx.Commit(ctx)
}

// DeleteRole removes a custom role. Built-in roles and roles still assigned to someone cannot be deleted.
func (s *Store) DeleteRole(ctx context.Context, orgID, id string) error {
	r, err := s.GetRole(ctx, orgID, id)
	if err != nil {
		return err
	}
	if r.Preset != "" {
		return ErrForbidden
	}
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE role_id=$1`, id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return ErrConflict
	}
	_, err = s.pool.Exec(ctx, `DELETE FROM roles WHERE id=$1 AND org_id=$2`, id, orgID)
	return err
}

// legacyRoleFor keeps the old users.role column meaningful for code and tokens that still read it.
func legacyRoleFor(r Role) string {
	switch {
	case r.Preset == authz.PresetAdmin:
		return "admin"
	case authz.Effective(r.Capabilities, nil, "").Has(authz.CapWorkOrders):
		return "operator"
	default:
		return "viewer"
	}
}

// AssignRole gives a person a role of their own organisation.
func (s *Store) AssignRole(ctx context.Context, orgID, userID, roleID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	r, err := scanRole(tx.QueryRow(ctx, `SELECT `+roleCols+` FROM roles WHERE id=$1 AND org_id=$2`, roleID, orgID))
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE users SET role_id=$3, role=$4 WHERE id=$1 AND org_id=$2`, userID, orgID, roleID, legacyRoleFor(r))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := s.requireMembersManager(ctx, tx, orgID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// SetOverrides replaces all of a person's capability overrides. Graph overrides must name the default graph or a live
// graph of the same organisation.
func (s *Store) SetOverrides(ctx context.Context, orgID, userID, by string, overrides []authz.Override) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var owner string
	if err := tx.QueryRow(ctx, `SELECT org_id FROM users WHERE id=$1`, userID).Scan(&owner); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if owner != orgID {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, `DELETE FROM user_capabilities WHERE user_id=$1`, userID); err != nil {
		return err
	}
	for _, o := range overrides {
		if !o.Capability.Valid() {
			return fmt.Errorf("unknown capability %q", o.Capability)
		}
		if o.GraphID != "" && o.GraphID != authz.DefaultGraphID {
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM graphs WHERE id=$1 AND org_id=$2 AND deleted_at IS NULL`, o.GraphID, orgID).Scan(&n); err != nil {
				return err
			}
			if n == 0 {
				return ErrNotFound
			}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO user_capabilities (user_id, graph_id, capability, granted, updated_by) VALUES ($1,$2,$3,$4,$5)
			ON CONFLICT (user_id, graph_id, capability) DO UPDATE SET granted=EXCLUDED.granted, updated_by=EXCLUDED.updated_by, updated_at=now()`,
			userID, o.GraphID, string(o.Capability), o.Granted, by); err != nil {
			return err
		}
	}
	if err := s.requireMembersManager(ctx, tx, orgID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// UserAccess is everything that decides what one person may do.
type UserAccess struct {
	UserID     string           `json:"user_id"`
	OrgID      string           `json:"org_id"`
	Email      string           `json:"email"`
	Name       string           `json:"name"`
	LegacyRole string           `json:"legacy_role"`
	Role       *Role            `json:"role,omitempty"`
	Overrides  []authz.Override `json:"overrides"`
}

// RoleCapabilities is what the person's role grants before overrides.
func (a UserAccess) RoleCapabilities() []authz.Capability {
	if a.Role != nil {
		return capsFor(*a.Role)
	}
	return authz.LegacyRoleCapabilities(a.LegacyRole)
}

// Capabilities is what the person may do in one graph ("" outside any graph).
func (a UserAccess) Capabilities(graphID string) authz.CapSet {
	return authz.Effective(a.RoleCapabilities(), a.Overrides, graphID)
}

type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func loadAccess(ctx context.Context, q queryer, where string, arg any) ([]UserAccess, error) {
	rows, err := q.Query(ctx, `
		SELECT u.id, u.org_id, u.email, u.name, u.role,
		       r.id, r.org_id, r.name, r.description, r.capabilities, COALESCE(r.preset,''), r.created_at, r.updated_at
		FROM users u LEFT JOIN roles r ON r.id = u.role_id AND r.org_id = u.org_id
		WHERE `+where+` ORDER BY lower(u.email)`, arg)
	if err != nil {
		return nil, err
	}
	var out []UserAccess
	index := map[string]int{}
	for rows.Next() {
		var a UserAccess
		var rid, rorg, rname, rdesc, rpreset *string
		var rcaps []string
		var rc, ru *time.Time
		if err := rows.Scan(&a.UserID, &a.OrgID, &a.Email, &a.Name, &a.LegacyRole, &rid, &rorg, &rname, &rdesc, &rcaps, &rpreset, &rc, &ru); err != nil {
			rows.Close()
			return nil, err
		}
		if rid != nil {
			r := Role{ID: *rid, OrgID: *rorg, Name: *rname, Description: *rdesc, Preset: *rpreset, Capabilities: authz.ParseCapabilities(rcaps)}
			if rc != nil {
				r.CreatedAt = *rc
			}
			if ru != nil {
				r.UpdatedAt = *ru
			}
			r.Capabilities = capsFor(r)
			a.Role = &r
		}
		a.Overrides = []authz.Override{}
		index[a.UserID] = len(out)
		out = append(out, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	ids := make([]string, 0, len(out))
	for _, a := range out {
		ids = append(ids, a.UserID)
	}
	orows, err := q.Query(ctx, `SELECT user_id, graph_id, capability, granted FROM user_capabilities WHERE user_id = ANY($1) ORDER BY graph_id, capability`, ids)
	if err != nil {
		return nil, err
	}
	defer orows.Close()
	for orows.Next() {
		var uid, gid, cp string
		var granted bool
		if err := orows.Scan(&uid, &gid, &cp, &granted); err != nil {
			return nil, err
		}
		if i, ok := index[uid]; ok && authz.Capability(cp).Valid() {
			out[i].Overrides = append(out[i].Overrides, authz.Override{Capability: authz.Capability(cp), Granted: granted, GraphID: gid})
		}
	}
	return out, orows.Err()
}

// Access returns what decides one person's capabilities. This is read live on every check, so a change made by the
// admin applies to the next request instead of waiting for the person's token to expire.
func (s *Store) Access(ctx context.Context, userID string) (UserAccess, error) {
	all, err := loadAccess(ctx, s.pool, "u.id = $1", userID)
	if err != nil {
		return UserAccess{}, err
	}
	if len(all) == 0 {
		return UserAccess{}, ErrNotFound
	}
	return all[0], nil
}

// ListAccess returns every person of an organisation with their role and overrides, for the members screen.
func (s *Store) ListAccess(ctx context.Context, orgID string) ([]UserAccess, error) {
	if err := s.EnsurePresetRoles(ctx, orgID); err != nil {
		return nil, err
	}
	return loadAccess(ctx, s.pool, "u.org_id = $1", orgID)
}

// requireMembersManager refuses a change (inside its transaction) that leaves nobody able to manage members.
func (s *Store) requireMembersManager(ctx context.Context, tx pgx.Tx, orgID string) error {
	all, err := loadAccess(ctx, tx, "u.org_id = $1", orgID)
	if err != nil {
		return err
	}
	for _, a := range all {
		if a.Capabilities("").Has(authz.CapMembersManage) {
			return nil
		}
	}
	return ErrLastManager
}

func isUniqueViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}
