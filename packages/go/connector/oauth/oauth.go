// Package oauth defines credential references for connector auth.
// Secrets stay in a vault/secret manager; only refs live in Postgres.
package oauth

import (
	"context"
	"fmt"
	"time"
)

// Provider identifiers used across connectors.
const (
	ProviderGoogle    = "google"
	ProviderMicrosoft = "microsoft"
	ProviderSlack     = "slack"
	ProviderAtlassian = "atlassian"
	ProviderGitHub    = "github"
	ProviderCustom    = "custom"
)

// CredentialRef points at a secret; never stores plaintext tokens in the DB.
type CredentialRef struct {
	ID          string            `json:"id"`
	OrgID       string            `json:"org_id"`
	ConnectorID string            `json:"connector_id,omitempty"`
	Provider    string            `json:"provider"`
	SecretRef   string            `json:"secret_ref"`
	Scopes      []string          `json:"scopes,omitempty"`
	ExpiresAt   *time.Time        `json:"expires_at,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

// TokenSet is the short-lived material resolved from a CredentialRef.
type TokenSet struct {
	AccessToken  string    `json:"-"`
	RefreshToken string    `json:"-"`
	TokenType    string    `json:"token_type,omitempty"`
	ExpiresAt    time.Time `json:"expires_at,omitempty"`
}

// Expired reports whether the access token should be refreshed.
func (t TokenSet) Expired(now time.Time) bool {
	if t.ExpiresAt.IsZero() {
		return false
	}
	return !t.ExpiresAt.After(now.Add(30 * time.Second))
}

// Resolver loads tokens from a secret backend (env, vault, etc.).
type Resolver interface {
	Resolve(ctx context.Context, ref CredentialRef) (TokenSet, error)
}

// EnvResolver reads RIPPLEOPS_SECRET_<ref> or the raw secret_ref as an env key.
type EnvResolver struct {
	Getenv func(string) string
}

func (e EnvResolver) Resolve(_ context.Context, ref CredentialRef) (TokenSet, error) {
	get := e.Getenv
	if get == nil {
		return TokenSet{}, fmt.Errorf("oauth: getenv not configured")
	}
	keys := []string{
		"RIPPLEOPS_SECRET_" + ref.SecretRef,
		ref.SecretRef,
	}
	for _, k := range keys {
		if v := get(k); v != "" {
			return TokenSet{AccessToken: v, TokenType: "Bearer"}, nil
		}
	}
	return TokenSet{}, fmt.Errorf("oauth: secret not found for ref %q", ref.SecretRef)
}

// BasicAuth holds email+API-token style auth (Jira Cloud, etc.).
type BasicAuth struct {
	Username string
	APIToken string
}

// Lifecycle describes connector OAuth steps (stubs for P2 wiring).
type Lifecycle interface {
	AuthorizationURL(ctx context.Context, ref CredentialRef, redirectURI, state string) (string, error)
	ExchangeCode(ctx context.Context, ref CredentialRef, code, redirectURI string) (TokenSet, error)
	Refresh(ctx context.Context, ref CredentialRef, tokens TokenSet) (TokenSet, error)
	Revoke(ctx context.Context, ref CredentialRef, tokens TokenSet) error
}

// StubLifecycle returns not-implemented errors until provider SDKs land.
type StubLifecycle struct {
	Provider string
}

func (s StubLifecycle) AuthorizationURL(context.Context, CredentialRef, string, string) (string, error) {
	return "", fmt.Errorf("oauth: %s authorization URL not implemented yet", s.Provider)
}
func (s StubLifecycle) ExchangeCode(context.Context, CredentialRef, string, string) (TokenSet, error) {
	return TokenSet{}, fmt.Errorf("oauth: %s code exchange not implemented yet", s.Provider)
}
func (s StubLifecycle) Refresh(context.Context, CredentialRef, TokenSet) (TokenSet, error) {
	return TokenSet{}, fmt.Errorf("oauth: %s refresh not implemented yet", s.Provider)
}
func (s StubLifecycle) Revoke(context.Context, CredentialRef, TokenSet) error {
	return fmt.Errorf("oauth: %s revoke not implemented yet", s.Provider)
}
