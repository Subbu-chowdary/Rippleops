package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Scopes an API client may hold.
const (
	ScopeSearch = "search"
	ScopeChat   = "chat"
	ScopeMCP    = "mcp"
)

var validScopes = map[string]bool{ScopeSearch: true, ScopeChat: true, ScopeMCP: true}

// KeyPrefix starts every API key, so a leaked key is recognisable in a scan and cannot be mistaken for a session token.
const KeyPrefix = "rop_"

type APIClient struct {
	ID         string     `json:"id"`
	OrgID      string     `json:"org_id"`
	Name       string     `json:"name"`
	KeyPrefix  string     `json:"key_prefix"` // first characters only, to tell keys apart in a list
	GraphID    string     `json:"graph_id"`
	AgentID    string     `json:"agent_id,omitempty"`
	Scopes     []string   `json:"scopes"`
	CreatedBy  string     `json:"created_by,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
}

// ValidateScopes returns the scopes de-duplicated in a stable order, or an error naming a bad one.
func ValidateScopes(in []string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		s = strings.ToLower(strings.TrimSpace(s))
		if !validScopes[s] {
			return nil, fmt.Errorf("unknown scope %q (use search, chat or mcp)", s)
		}
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("choose at least one scope")
	}
	return out, nil
}

// HashKey is how a key is stored and looked up. Keys are 256 random bits, so a plain SHA-256 is enough.
func HashKey(key string) string {
	h := sha256.Sum256([]byte(key))
	return hex.EncodeToString(h[:])
}

// NewKey returns a fresh key and the prefix shown in lists.
func NewKey() (key, prefix string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	key = KeyPrefix + hex.EncodeToString(b)
	return key, key[:len(KeyPrefix)+6], nil
}

func (s *Store) migrateAPIClients(ctx context.Context, dir string) error {
	sql := apiClientsSQL
	if b, err := os.ReadFile(dir + "/008_api_clients.sql"); err == nil {
		sql = string(b)
	}
	if _, err := s.pool.Exec(ctx, sql); err != nil {
		return fmt.Errorf("migrate 008_api_clients: %w", err)
	}
	return nil
}

const apiClientCols = `id, org_id, name, key_prefix, graph_id, COALESCE(agent_id,''), scopes, COALESCE(created_by,''), created_at, last_used_at, revoked_at`

func scanAPIClient(row pgx.Row) (APIClient, error) {
	var c APIClient
	err := row.Scan(&c.ID, &c.OrgID, &c.Name, &c.KeyPrefix, &c.GraphID, &c.AgentID, &c.Scopes, &c.CreatedBy, &c.CreatedAt, &c.LastUsedAt, &c.RevokedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return APIClient{}, ErrNotFound
	}
	return c, err
}

// CreateAPIClient stores a client and returns it with its key. The key cannot be read again.
func (s *Store) CreateAPIClient(ctx context.Context, c APIClient) (APIClient, string, error) {
	key, prefix, err := NewKey()
	if err != nil {
		return APIClient{}, "", err
	}
	idb := make([]byte, 6)
	if _, err := rand.Read(idb); err != nil {
		return APIClient{}, "", err
	}
	c.ID, c.KeyPrefix = "k"+hex.EncodeToString(idb), prefix
	out, err := scanAPIClient(s.pool.QueryRow(ctx, `INSERT INTO api_clients (id, org_id, name, key_prefix, key_hash, graph_id, agent_id, scopes, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,NULLIF($7,''),$8,NULLIF($9,'')) RETURNING `+apiClientCols,
		c.ID, c.OrgID, c.Name, c.KeyPrefix, HashKey(key), c.GraphID, c.AgentID, c.Scopes, c.CreatedBy))
	return out, key, err
}

func (s *Store) ListAPIClients(ctx context.Context, orgID string) ([]APIClient, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+apiClientCols+` FROM api_clients WHERE org_id=$1 ORDER BY created_at DESC, id`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []APIClient{}
	for rows.Next() {
		c, err := scanAPIClient(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// RevokeAPIClient disables a key. It stops working on the next check.
func (s *Store) RevokeAPIClient(ctx context.Context, orgID, id string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE api_clients SET revoked_at=now() WHERE id=$1 AND org_id=$2 AND revoked_at IS NULL`, id, orgID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// VerifyAPIKey returns the client a key belongs to. An unknown or revoked key is ErrNotFound.
func (s *Store) VerifyAPIKey(ctx context.Context, key string) (APIClient, error) {
	if !strings.HasPrefix(key, KeyPrefix) || len(key) > 200 {
		return APIClient{}, ErrNotFound
	}
	c, err := scanAPIClient(s.pool.QueryRow(ctx, `SELECT `+apiClientCols+` FROM api_clients WHERE key_hash=$1 AND revoked_at IS NULL`, HashKey(key)))
	if err != nil {
		return APIClient{}, err
	}
	if c.LastUsedAt == nil || time.Since(*c.LastUsedAt) > time.Minute {
		_, _ = s.pool.Exec(ctx, `UPDATE api_clients SET last_used_at=now() WHERE id=$1`, c.ID)
	}
	return c, nil
}
