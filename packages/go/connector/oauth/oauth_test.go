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

func TestFileVaultRoundTrip(t *testing.T) {
	dir := t.TempDir()
	v := &FileVault{Dir: dir}
	ref := CredentialRef{SecretRef: "oauth_google_abc"}
	tok := TokenSet{AccessToken: "tok-1", RefreshToken: "ref-1", TokenType: "Bearer"}
	if err := v.Put(context.Background(), ref, tok); err != nil {
		t.Fatal(err)
	}
	got, err := v.Resolve(context.Background(), ref)
	if err != nil {
		t.Fatal(err)
	}
	if got.AccessToken != "tok-1" || got.RefreshToken != "ref-1" {
		t.Fatalf("got %+v", got)
	}
	comp := CompositeResolver{File: v, Env: EnvResolver{Getenv: func(string) string { return "" }}}
	got2, err := comp.Resolve(context.Background(), ref)
	if err != nil || got2.AccessToken != "tok-1" {
		t.Fatalf("composite: %v %+v", err, got2)
	}
}
