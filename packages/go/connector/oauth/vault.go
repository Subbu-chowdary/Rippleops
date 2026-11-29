package oauth

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Writer persists token material for a CredentialRef (vault / SM / local file).
type Writer interface {
	Put(ctx context.Context, ref CredentialRef, tokens TokenSet) error
	Delete(ctx context.Context, ref CredentialRef) error
}

// FileVault stores tokens under Dir/{secret_ref}.json (dev / single-node).
// Production swaps this for HashiCorp Vault or cloud SM behind the same interface.
type FileVault struct {
	Dir string
	mu  sync.Mutex
}

type fileSecret struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	TokenType    string    `json:"token_type,omitempty"`
	ExpiresAt    time.Time `json:"expires_at,omitempty"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (v *FileVault) path(ref CredentialRef) string {
	safe := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			return r
		}
		return '_'
	}, ref.SecretRef)
	return filepath.Join(v.Dir, safe+".json")
}

func (v *FileVault) Put(_ context.Context, ref CredentialRef, tokens TokenSet) error {
	if v.Dir == "" {
		return fmt.Errorf("oauth: FileVault dir empty")
	}
	if ref.SecretRef == "" {
		return fmt.Errorf("oauth: secret_ref required")
	}
	if err := os.MkdirAll(v.Dir, 0o700); err != nil {
		return err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	b, err := json.MarshalIndent(fileSecret{
		AccessToken: tokens.AccessToken, RefreshToken: tokens.RefreshToken,
		TokenType: tokens.TokenType, ExpiresAt: tokens.ExpiresAt, UpdatedAt: time.Now().UTC(),
	}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(v.path(ref), b, 0o600)
}

func (v *FileVault) Delete(_ context.Context, ref CredentialRef) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	err := os.Remove(v.path(ref))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (v *FileVault) Resolve(_ context.Context, ref CredentialRef) (TokenSet, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	b, err := os.ReadFile(v.path(ref))
	if err != nil {
		return TokenSet{}, fmt.Errorf("oauth: vault miss for %q: %w", ref.SecretRef, err)
	}
	var s fileSecret
	if err := json.Unmarshal(b, &s); err != nil {
		return TokenSet{}, err
	}
	tt := s.TokenType
	if tt == "" {
		tt = "Bearer"
	}
	return TokenSet{AccessToken: s.AccessToken, RefreshToken: s.RefreshToken, TokenType: tt, ExpiresAt: s.ExpiresAt}, nil
}

// CompositeResolver tries FileVault then EnvResolver.
type CompositeResolver struct {
	File *FileVault
	Env  EnvResolver
}

func (c CompositeResolver) Resolve(ctx context.Context, ref CredentialRef) (TokenSet, error) {
	if c.File != nil && c.File.Dir != "" {
		if tok, err := c.File.Resolve(ctx, ref); err == nil && tok.AccessToken != "" {
			return tok, nil
		}
	}
	return c.Env.Resolve(ctx, ref)
}

// DefaultVaultDir returns RIPPLEOPS_SECRETS_DIR or ./data/secrets.
func DefaultVaultDir() string {
	if d := os.Getenv("RIPPLEOPS_SECRETS_DIR"); d != "" {
		return d
	}
	return "./data/secrets"
}

var _ Writer = (*FileVault)(nil)
var _ Resolver = (*FileVault)(nil)
var _ Resolver = CompositeResolver{}
