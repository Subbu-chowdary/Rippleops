package oauth

import (
	"context"
	"testing"
	"time"
)

func TestEnvResolver(t *testing.T) {
	r := EnvResolver{Getenv: func(k string) string {
		if k == "RIPPLEOPS_SECRET_jira_tok" {
			return "secret-value"
		}
		return ""
	}}
	tok, err := r.Resolve(context.Background(), CredentialRef{SecretRef: "jira_tok"})
	if err != nil {
		t.Fatal(err)
	}
	if tok.AccessToken != "secret-value" {
		t.Fatalf("got %q", tok.AccessToken)
	}
}

func TestTokenExpired(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	alive := TokenSet{ExpiresAt: now.Add(2 * time.Minute)}
	if alive.Expired(now) {
		t.Fatal("should not be expired")
	}
	dead := TokenSet{ExpiresAt: now.Add(10 * time.Second)}
	if !dead.Expired(now) {
		t.Fatal("should be expired (30s skew)")
	}
}
