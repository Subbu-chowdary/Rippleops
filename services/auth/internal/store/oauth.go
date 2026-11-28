package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// OAuthCredentialRef is a vault pointer — never stores plaintext tokens.
type OAuthCredentialRef struct {
	ID          string          `json:"id"`
	OrgID       string          `json:"org_id"`
	ConnectorID *string         `json:"connector_id,omitempty"`
	Provider    string          `json:"provider"`
	SecretRef   string          `json:"secret_ref"`
	Scopes      []string        `json:"scopes"`
	ExpiresAt   *time.Time      `json:"expires_at,omitempty"`
	Metadata    json.RawMessage `json:"metadata"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

// UpsertOAuthCredentialRef stores or updates a credential reference (refs-only).
func (s *Store) UpsertOAuthCredentialRef(ctx context.Context, ref OAuthCredentialRef) error {
	if ref.ID == "" || ref.OrgID == "" || ref.Provider == "" || ref.SecretRef == "" {
		return fmt.Errorf("id, org_id, provider, secret_ref required")
	}
	if ref.Scopes == nil {
		ref.Scopes = []string{}
	}
	meta := ref.Metadata
	if len(meta) == 0 {
		meta = []byte("{}")
	}
	_, err := s.pool.Exec(ctx, `
INSERT INTO oauth_credential_refs (id, org_id, connector_id, provider, secret_ref, scopes, expires_at, metadata, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now())
ON CONFLICT (id) DO UPDATE SET
  connector_id = EXCLUDED.connector_id,
  secret_ref = EXCLUDED.secret_ref,
  scopes = EXCLUDED.scopes,
  expires_at = EXCLUDED.expires_at,
  metadata = EXCLUDED.metadata,
  updated_at = now()`,
		ref.ID, ref.OrgID, ref.ConnectorID, ref.Provider, ref.SecretRef, ref.Scopes, ref.ExpiresAt, meta)
	return err
}

// ListOAuthCredentialRefs returns refs for an org (optionally filtered by provider).
func (s *Store) ListOAuthCredentialRefs(ctx context.Context, orgID, provider string) ([]OAuthCredentialRef, error) {
	q := `
SELECT id, org_id, connector_id, provider, secret_ref, scopes, expires_at, metadata, created_at, updated_at
FROM oauth_credential_refs WHERE org_id = $1`
	args := []any{orgID}
	if provider != "" {
		q += ` AND provider = $2`
		args = append(args, provider)
	}
	q += ` ORDER BY updated_at DESC`
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OAuthCredentialRef
	for rows.Next() {
		var r OAuthCredentialRef
		if err := rows.Scan(&r.ID, &r.OrgID, &r.ConnectorID, &r.Provider, &r.SecretRef,
			&r.Scopes, &r.ExpiresAt, &r.Metadata, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetOAuthCredentialRef loads one ref by id (org-scoped).
func (s *Store) GetOAuthCredentialRef(ctx context.Context, orgID, id string) (*OAuthCredentialRef, error) {
	var r OAuthCredentialRef
	err := s.pool.QueryRow(ctx, `
SELECT id, org_id, connector_id, provider, secret_ref, scopes, expires_at, metadata, created_at, updated_at
FROM oauth_credential_refs WHERE org_id = $1 AND id = $2`, orgID, id).
		Scan(&r.ID, &r.OrgID, &r.ConnectorID, &r.Provider, &r.SecretRef,
			&r.Scopes, &r.ExpiresAt, &r.Metadata, &r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &r, nil
}
