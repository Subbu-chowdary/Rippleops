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
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrConflict      = errors.New("conflict")
	ErrInvalidInvite = errors.New("invalid invite")
	ErrForbidden     = errors.New("forbidden")
	ErrSeatLimit     = errors.New("seat limit reached")
)

// CheckSeatLimit returns ErrSeatLimit when used >= limit (limit<=0 means unlimited).
func CheckSeatLimit(used, limit int) error {
	if limit > 0 && used >= limit {
		return fmt.Errorf("%w: %d/%d", ErrSeatLimit, used, limit)
	}
	return nil
}

type Store struct {
	pool                *pgxpool.Pool
	alwaysAllowedInvite string // from RIPPLEOPS_REFERRAL_CODE (e.g. LETMEIN)
}

type Org struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Slug      string `json:"slug"`
	SeatLimit int    `json:"seat_limit,omitempty"`
	StoreKey  string `json:"store_key,omitempty"`
}

type User struct {
	ID           string    `json:"id"`
	OrgID        string    `json:"org_id"`
	Email        string    `json:"email"`
	Name         string    `json:"name"`
	Role         string    `json:"role"`
	CreatedAt    time.Time `json:"created_at"`
	PasswordHash string    `json:"-"`
}

type Invite struct {
	Code      string     `json:"code"`
	OrgID     string     `json:"org_id"`
	Role      string     `json:"role"`
	MaxUses   int        `json:"max_uses"`
	Uses      int        `json:"uses"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

type IngestJob struct {
	ID         string          `json:"id"`
	OrgID      string          `json:"org_id"`
	WorkflowID string          `json:"workflow_id,omitempty"`
	Status     string          `json:"status"`
	Stage      string          `json:"stage"`
	Detail     json.RawMessage `json:"detail,omitempty"` // JSON, not base64: the console reads it
	CreatedAt  time.Time       `json:"created_at"`
	UpdatedAt  time.Time       `json:"updated_at"`
}

func Open(ctx context.Context, dsn string) (*Store, error) {
	if dsn == "" {
		return nil, errors.New("DATABASE_URL / RIPPLEOPS_METADATA_DSN required")
	}
	// Accept sqlite-style prefix from older docs by rejecting clearly.
	if strings.HasPrefix(dsn, "sqlite:") {
		return nil, errors.New("sqlite no longer supported; use postgres DSN")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	s := &Store{pool: pool}
	if err := s.Migrate(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() { s.pool.Close() }

func (s *Store) Migrate(ctx context.Context) error {
	path := os.Getenv("AUTH_MIGRATIONS_PATH")
	if path == "" {
		path = "migrations/001_init.sql"
	}
	b, err := os.ReadFile(path)
	if err != nil {
		// embedded fallback for container where cwd differs
		b = []byte(fallbackSQL)
	}
	if _, err = s.pool.Exec(ctx, string(b)); err != nil {
		return err
	}
	// Additive seat / store_key columns (idempotent).
	_, _ = s.pool.Exec(ctx, `
		ALTER TABLE orgs ADD COLUMN IF NOT EXISTS seat_limit INT NOT NULL DEFAULT 25;
		ALTER TABLE orgs ADD COLUMN IF NOT EXISTS store_key TEXT;
		ALTER TABLE orgs ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'active';
		UPDATE orgs SET store_key = id WHERE store_key IS NULL;
	`)
	// ADR-010 control plane (connectors, cursors, stage runs, outbox).
	ctrlPath := strings.Replace(path, "001_init.sql", "003_control_plane.sql", 1)
	if ctrlPath == path {
		ctrlPath = "migrations/003_control_plane.sql"
	}
	if cb, err := os.ReadFile(ctrlPath); err == nil {
		if _, err = s.pool.Exec(ctx, string(cb)); err != nil {
			return fmt.Errorf("migrate 003_control_plane: %w", err)
		}
	} else {
		if _, err = s.pool.Exec(ctx, controlPlaneSQL); err != nil {
			return fmt.Errorf("migrate controlPlaneSQL fallback: %w", err)
		}
	}
	// P2 stage queue leases + DLQ.
	qPath := strings.Replace(path, "001_init.sql", "004_stage_queue.sql", 1)
	if qPath == path {
		qPath = "migrations/004_stage_queue.sql"
	}
	if qb, err := os.ReadFile(qPath); err == nil {
		if _, err = s.pool.Exec(ctx, string(qb)); err != nil {
			return fmt.Errorf("migrate 004_stage_queue: %w", err)
		}
	} else {
		if _, err = s.pool.Exec(ctx, stageQueueSQL); err != nil {
			return fmt.Errorf("migrate stageQueueSQL fallback: %w", err)
		}
	}
	// Multiple graphs per organisation.
	dir := "migrations"
	if i := strings.LastIndex(path, "/"); i >= 0 {
		dir = path[:i]
	}
	if err := s.migrateGraphs(ctx, dir); err != nil {
		return err
	}
	if err := s.migrateAgents(ctx, dir); err != nil {
		return err
	}
	if err := s.migrateAgentVersions(ctx, dir); err != nil {
		return err
	}
	if err := s.migrateWorkflows(ctx, dir); err != nil {
		return err
	}
	if err := s.migrateMemory(ctx, dir); err != nil {
		return err
	}
	if err := s.migrateAPIClients(ctx, dir); err != nil {
		return err
	}
	if err := s.migrateRoles(ctx, dir); err != nil {
		return err
	}
	return nil
}

func (s *Store) BootstrapInvite(ctx context.Context, code, orgName string) error {
	if code == "" {
		return nil
	}
	var exists string
	err := s.pool.QueryRow(ctx, `SELECT code FROM invite_codes WHERE code=$1`, code).Scan(&exists)
	if err == nil {
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	// RIPPLEOPS_BOOTSTRAP_ORG_ID pins the bootstrap org (and its graph store_key) so the
	// demo workspace opens the committed data/rippleops-store/<id> store.
	orgID := strings.TrimSpace(os.Getenv("RIPPLEOPS_BOOTSTRAP_ORG_ID"))
	if orgID == "" {
		orgID = "org-" + shortID(6)
	}
	slug := slugify(orgName)
	_, err = s.pool.Exec(ctx, `
		INSERT INTO orgs (id, name, slug, seat_limit, store_key, status)
		VALUES ($1,$2,$3,25,$1,'active')
		ON CONFLICT (id) DO NOTHING`, orgID, orgName, slug)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO invite_codes (code, org_id, role, max_uses)
		VALUES ($1,$2,'admin',100)`, code, orgID)
	return err
}

type RegisterInput struct {
	Email      string
	Password   string
	Name       string
	InviteCode string
}

type RegisterResult struct {
	User              User   `json:"user"`
	Org               Org    `json:"org"`
	InviteCodeToShare string `json:"invite_code_to_share,omitempty"`
}

func (s *Store) Register(ctx context.Context, in RegisterInput) (*RegisterResult, error) {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Name = strings.TrimSpace(in.Name)
	in.InviteCode = strings.TrimSpace(in.InviteCode)
	if s.IsAlwaysAllowedInvite(in.InviteCode) {
		in.InviteCode = s.AlwaysAllowedInvite()
	}
	if in.Email == "" || in.Password == "" || in.Name == "" || in.InviteCode == "" {
		return nil, fmt.Errorf("%w: email, password, name, invite_code required", ErrInvalidInvite)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var inv Invite
	err = tx.QueryRow(ctx, `
		SELECT code, org_id, role, max_uses, uses, expires_at, created_at
		FROM invite_codes WHERE code=$1 FOR UPDATE`, in.InviteCode).Scan(
		&inv.Code, &inv.OrgID, &inv.Role, &inv.MaxUses, &inv.Uses, &inv.ExpiresAt, &inv.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrInvalidInvite
	}
	if err != nil {
		return nil, err
	}
	always := s.IsAlwaysAllowedInvite(inv.Code)
	if !always {
		if inv.Uses >= inv.MaxUses {
			return nil, fmt.Errorf("%w: invite exhausted", ErrInvalidInvite)
		}
		if inv.ExpiresAt != nil && inv.ExpiresAt.Before(time.Now()) {
			return nil, fmt.Errorf("%w: invite expired", ErrInvalidInvite)
		}
	}

	var org Org
	if err := tx.QueryRow(ctx, `
		SELECT id, name, slug, COALESCE(seat_limit,25), COALESCE(store_key, id)
		FROM orgs WHERE id=$1`, inv.OrgID).Scan(&org.ID, &org.Name, &org.Slug, &org.SeatLimit, &org.StoreKey); err != nil {
		return nil, err
	}
	var seatCount int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE org_id=$1`, org.ID).Scan(&seatCount); err != nil {
		return nil, err
	}
	if err := CheckSeatLimit(seatCount, org.SeatLimit); err != nil {
		return nil, err
	}

	userID := "usr-" + shortID(8)
	_, err = tx.Exec(ctx, `
		INSERT INTO users (id, org_id, email, name, password_hash, role)
		VALUES ($1,$2,$3,$4,$5,$6)`, userID, org.ID, in.Email, in.Name, string(hash), inv.Role)
	if err != nil {
		if strings.Contains(err.Error(), "unique") || strings.Contains(err.Error(), "duplicate") {
			return nil, ErrConflict
		}
		return nil, err
	}
	if !always {
		_, err = tx.Exec(ctx, `UPDATE invite_codes SET uses = uses + 1 WHERE code=$1`, inv.Code)
		if err != nil {
			return nil, err
		}
	}

	share := ""
	if inv.Role == "admin" {
		share = "INV-" + strings.ToUpper(shortID(8))
		_, err = tx.Exec(ctx, `
			INSERT INTO invite_codes (code, org_id, role, created_by, max_uses)
			VALUES ($1,$2,'operator',$3,25)`, share, org.ID, userID)
		if err != nil {
			return nil, err
		}
	}

	// Pass JSON as a bound param — nested $N inside jsonb_build_object can abort the
	// tx while a discarded Exec error surfaces only as "commit unexpectedly resulted in rollback".
	detail, _ := json.Marshal(map[string]string{"email": in.Email})
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_events (org_id, user_id, action, detail)
		VALUES ($1,$2,'user.register',$3::jsonb)`,
		org.ID, userID, detail); err != nil {
		return nil, fmt.Errorf("audit register: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	u, err := s.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &RegisterResult{User: *u, Org: org, InviteCodeToShare: share}, nil
}

func (s *Store) Authenticate(ctx context.Context, email, password string) (*User, *Org, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	u, err := s.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, nil, ErrNotFound
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return nil, nil, ErrForbidden
	}
	var org Org
	if err := s.pool.QueryRow(ctx, `
		SELECT id, name, slug, COALESCE(seat_limit,25), COALESCE(store_key, id)
		FROM orgs WHERE id=$1`, u.OrgID).Scan(&org.ID, &org.Name, &org.Slug, &org.SeatLimit, &org.StoreKey); err != nil {
		return nil, nil, err
	}
	return u, &org, nil
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `
		SELECT id, org_id, email, name, password_hash, role, created_at
		FROM users WHERE email=$1`, email).Scan(
		&u.ID, &u.OrgID, &u.Email, &u.Name, &u.PasswordHash, &u.Role, &u.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &u, err
}

func (s *Store) GetUserByID(ctx context.Context, id string) (*User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `
		SELECT id, org_id, email, name, password_hash, role, created_at
		FROM users WHERE id=$1`, id).Scan(
		&u.ID, &u.OrgID, &u.Email, &u.Name, &u.PasswordHash, &u.Role, &u.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &u, err
}

func (s *Store) GetOrgByID(ctx context.Context, id string) (*Org, error) {
	var org Org
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, slug, COALESCE(seat_limit,25), COALESCE(store_key, id)
		FROM orgs WHERE id=$1`, id).Scan(&org.ID, &org.Name, &org.Slug, &org.SeatLimit, &org.StoreKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &org, err
}

func (s *Store) ListUsers(ctx context.Context, orgID string) ([]User, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, org_id, email, name, role, created_at
		FROM users WHERE org_id=$1 ORDER BY created_at`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.OrgID, &u.Email, &u.Name, &u.Role, &u.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// SeatUsage returns how many seats an org uses vs its limit (+ store_key for graph dir).
func (s *Store) SeatUsage(ctx context.Context, orgID string) (used, limit int, storeKey string, err error) {
	err = s.pool.QueryRow(ctx, `
		SELECT COALESCE(o.seat_limit,25), COALESCE(o.store_key, o.id),
		       (SELECT COUNT(*) FROM users u WHERE u.org_id=o.id)
		FROM orgs o WHERE o.id=$1`, orgID).Scan(&limit, &storeKey, &used)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, "", ErrNotFound
	}
	return used, limit, storeKey, err
}

func (s *Store) CreateInvite(ctx context.Context, orgID, role, createdBy string, maxUses int) (*Invite, error) {
	if role == "" {
		role = "operator"
	}
	if maxUses <= 0 {
		maxUses = 25
	}
	code := "INV-" + strings.ToUpper(shortID(8))
	_, err := s.pool.Exec(ctx, `
		INSERT INTO invite_codes (code, org_id, role, created_by, max_uses)
		VALUES ($1,$2,$3,$4,$5)`, code, orgID, role, createdBy, maxUses)
	if err != nil {
		return nil, err
	}
	return &Invite{Code: code, OrgID: orgID, Role: role, MaxUses: maxUses, CreatedAt: time.Now()}, nil
}

func (s *Store) ListInvites(ctx context.Context, orgID string) ([]Invite, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT code, org_id, role, max_uses, uses, expires_at, created_at
		FROM invite_codes WHERE org_id=$1 ORDER BY created_at DESC`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Invite
	for rows.Next() {
		var inv Invite
		if err := rows.Scan(&inv.Code, &inv.OrgID, &inv.Role, &inv.MaxUses, &inv.Uses, &inv.ExpiresAt, &inv.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

func (s *Store) CreateIngestJob(ctx context.Context, orgID, userID, workflowID string) (*IngestJob, error) {
	id := "job-" + shortID(10)
	_, err := s.pool.Exec(ctx, `
		INSERT INTO ingest_jobs (id, org_id, workflow_id, status, stage, created_by)
		VALUES ($1,$2,$3,'queued','queued',$4)`, id, orgID, workflowID, userID)
	if err != nil {
		return nil, err
	}
	return s.GetIngestJob(ctx, id)
}

func (s *Store) UpdateIngestJob(ctx context.Context, id, status, stage string, detail []byte) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE ingest_jobs SET status=$2, stage=$3, detail=$4::jsonb, updated_at=now()
		WHERE id=$1`, id, status, stage, string(detail))
	return err
}

func (s *Store) GetIngestJob(ctx context.Context, id string) (*IngestJob, error) {
	var j IngestJob
	err := s.pool.QueryRow(ctx, `
		SELECT id, org_id, COALESCE(workflow_id,''), status, stage, detail, created_at, updated_at
		FROM ingest_jobs WHERE id=$1`, id).Scan(
		&j.ID, &j.OrgID, &j.WorkflowID, &j.Status, &j.Stage, &j.Detail, &j.CreatedAt, &j.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &j, err
}

func (s *Store) ListIngestJobs(ctx context.Context, orgID string, limit int) ([]IngestJob, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, org_id, COALESCE(workflow_id,''), status, stage, detail, created_at, updated_at
		FROM ingest_jobs WHERE org_id=$1 ORDER BY created_at DESC LIMIT $2`, orgID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IngestJob
	for rows.Next() {
		var j IngestJob
		if err := rows.Scan(&j.ID, &j.OrgID, &j.WorkflowID, &j.Status, &j.Stage, &j.Detail, &j.CreatedAt, &j.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func shortID(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)[:n]
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "-")
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if out == "" {
		return "org-" + shortID(4)
	}
	return out + "-" + shortID(3)
}

const fallbackSQL = `
CREATE TABLE IF NOT EXISTS orgs (
  id TEXT PRIMARY KEY, name TEXT NOT NULL, slug TEXT NOT NULL UNIQUE,
  seat_limit INT NOT NULL DEFAULT 25, store_key TEXT, status TEXT NOT NULL DEFAULT 'active',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS users (
  id TEXT PRIMARY KEY, org_id TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  email TEXT NOT NULL UNIQUE, name TEXT NOT NULL, password_hash TEXT NOT NULL,
  role TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS invite_codes (
  code TEXT PRIMARY KEY, org_id TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  role TEXT NOT NULL, created_by TEXT, max_uses INT NOT NULL DEFAULT 25, uses INT NOT NULL DEFAULT 0,
  expires_at TIMESTAMPTZ, created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS audit_events (
  id BIGSERIAL PRIMARY KEY, org_id TEXT, user_id TEXT, action TEXT NOT NULL,
  detail JSONB NOT NULL DEFAULT '{}', created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS ingest_jobs (
  id TEXT PRIMARY KEY, org_id TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  workflow_id TEXT, status TEXT NOT NULL DEFAULT 'queued', stage TEXT NOT NULL DEFAULT 'queued',
  detail JSONB NOT NULL DEFAULT '{}', created_by TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
`

// controlPlaneSQL is embedded when 003_control_plane.sql is not on disk.
const controlPlaneSQL = `
CREATE TABLE IF NOT EXISTS connectors (
  id TEXT PRIMARY KEY, org_id TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  provider TEXT NOT NULL, display_name TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'active',
  config JSONB NOT NULL DEFAULT '{}', capabilities BIGINT NOT NULL DEFAULT 0,
  last_sync_at TIMESTAMPTZ, last_error TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS connector_credentials (
  connector_id TEXT PRIMARY KEY REFERENCES connectors(id) ON DELETE CASCADE,
  secret_ref TEXT NOT NULL, updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS connector_cursors (
  connector_id TEXT NOT NULL REFERENCES connectors(id) ON DELETE CASCADE,
  stream TEXT NOT NULL DEFAULT 'default', token TEXT NOT NULL DEFAULT '',
  watermark TIMESTAMPTZ, updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (connector_id, stream)
);
CREATE TABLE IF NOT EXISTS connector_sync_runs (
  id TEXT PRIMARY KEY, connector_id TEXT NOT NULL REFERENCES connectors(id) ON DELETE CASCADE,
  org_id TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE, status TEXT NOT NULL DEFAULT 'running',
  detail JSONB NOT NULL DEFAULT '{}', started_at TIMESTAMPTZ NOT NULL DEFAULT now(), finished_at TIMESTAMPTZ
);
CREATE TABLE IF NOT EXISTS source_objects (
  id TEXT PRIMARY KEY, org_id TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  connector_id TEXT NOT NULL REFERENCES connectors(id) ON DELETE CASCADE,
  external_id TEXT NOT NULL, source_version TEXT NOT NULL DEFAULT '', content_hash TEXT,
  uri TEXT, mime_type TEXT, metadata JSONB NOT NULL DEFAULT '{}', deleted_at TIMESTAMPTZ,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (org_id, connector_id, external_id)
);
CREATE TABLE IF NOT EXISTS ingestion_stage_runs (
  id BIGSERIAL PRIMARY KEY, job_id TEXT NOT NULL, org_id TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  connector_id TEXT, external_id TEXT, source_version TEXT, stage TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'queued', idempotency_key TEXT NOT NULL, attempt INT NOT NULL DEFAULT 1,
  error TEXT, detail JSONB NOT NULL DEFAULT '{}',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (idempotency_key)
);
CREATE TABLE IF NOT EXISTS outbox_events (
  id BIGSERIAL PRIMARY KEY, org_id TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  event_type TEXT NOT NULL, payload JSONB NOT NULL DEFAULT '{}',
  published_at TIMESTAMPTZ, created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS permission_policies (
  id TEXT PRIMARY KEY, org_id TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  source_object_id TEXT, principals JSONB NOT NULL DEFAULT '[]', groups JSONB NOT NULL DEFAULT '[]',
  deny JSONB NOT NULL DEFAULT '[]', policy_version INT NOT NULL DEFAULT 1,
  synced_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
`

const stageQueueSQL = `
ALTER TABLE ingestion_stage_runs ADD COLUMN IF NOT EXISTS available_at TIMESTAMPTZ NOT NULL DEFAULT now();
ALTER TABLE ingestion_stage_runs ADD COLUMN IF NOT EXISTS leased_until TIMESTAMPTZ;
ALTER TABLE ingestion_stage_runs ADD COLUMN IF NOT EXISTS lease_owner TEXT;
ALTER TABLE ingestion_stage_runs ADD COLUMN IF NOT EXISTS max_attempts INT NOT NULL DEFAULT 5;
ALTER TABLE ingestion_stage_runs ADD COLUMN IF NOT EXISTS next_stage TEXT;
ALTER TABLE ingestion_stage_runs ADD COLUMN IF NOT EXISTS payload JSONB NOT NULL DEFAULT '{}';
CREATE TABLE IF NOT EXISTS ingestion_dead_letters (
  id BIGSERIAL PRIMARY KEY, stage_run_id BIGINT, job_id TEXT NOT NULL,
  org_id TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE, connector_id TEXT, external_id TEXT,
  stage TEXT NOT NULL, idempotency_key TEXT NOT NULL, attempts INT NOT NULL DEFAULT 1,
  last_error TEXT, payload JSONB NOT NULL DEFAULT '{}', detail JSONB NOT NULL DEFAULT '{}',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(), resolved_at TIMESTAMPTZ
);
CREATE TABLE IF NOT EXISTS oauth_credential_refs (
  id TEXT PRIMARY KEY, org_id TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  connector_id TEXT REFERENCES connectors(id) ON DELETE CASCADE, provider TEXT NOT NULL,
  secret_ref TEXT NOT NULL, scopes TEXT[] NOT NULL DEFAULT '{}', expires_at TIMESTAMPTZ,
  metadata JSONB NOT NULL DEFAULT '{}',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
`
