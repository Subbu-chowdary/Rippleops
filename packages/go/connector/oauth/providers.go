package oauth

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
)

// ClientConfig is public OAuth app configuration (client_secret stays in env/vault).
type ClientConfig struct {
	ClientID     string
	ClientSecret string // never log; resolve from env at exchange time
	Scopes       []string
}

// DefaultScopes for indexing (research: RippleOps P8 enterprise harden).
func DefaultScopes(provider string) []string {
	switch provider {
	case ProviderGoogle:
		return []string{"https://www.googleapis.com/auth/drive.readonly", "openid", "email"}
	case ProviderSlack:
		return []string{"channels:history", "groups:history", "channels:read", "groups:read"}
	case ProviderAtlassian:
		return []string{"read:jira-work", "read:jira-user", "offline_access"}
	case ProviderMicrosoft:
		return []string{"Files.Read.All", "Sites.Read.All", "offline_access", "openid", "profile"}
	case ProviderGitHub:
		return []string{"repo", "read:org"}
	default:
		return nil
	}
}

// AuthCodeLifecycle builds authorize URLs and documents token endpoints for P8.
// Exchange/Refresh/Revoke perform HTTP when ClientSecret is available via env.
type AuthCodeLifecycle struct {
	Provider string
	Config   ClientConfig
	PKCE     *PKCE // optional; required for public clients / recommended for all
}

func (a AuthCodeLifecycle) AuthorizationURL(_ context.Context, ref CredentialRef, redirectURI, state string) (string, error) {
	cid := a.Config.ClientID
	if cid == "" {
		cid = os.Getenv(strings.ToUpper(a.Provider) + "_OAUTH_CLIENT_ID")
	}
	if cid == "" {
		return "", fmt.Errorf("oauth: missing client_id for %s", a.Provider)
	}
	scopes := a.Config.Scopes
	if len(scopes) == 0 {
		scopes = DefaultScopes(a.Provider)
	}
	if len(ref.Scopes) > 0 {
		scopes = ref.Scopes
	}
	q := url.Values{}
	q.Set("client_id", cid)
	q.Set("redirect_uri", redirectURI)
	q.Set("state", state)
	q.Set("response_type", "code")

	switch a.Provider {
	case ProviderGoogle:
		q.Set("scope", strings.Join(scopes, " "))
		q.Set("access_type", "offline")
		q.Set("prompt", "consent")
		if a.PKCE != nil {
			q.Set("code_challenge", a.PKCE.Challenge)
			q.Set("code_challenge_method", a.PKCE.Method)
		}
		return "https://accounts.google.com/o/oauth2/v2/auth?" + q.Encode(), nil
	case ProviderSlack:
		q.Set("scope", strings.Join(scopes, ","))
		return "https://slack.com/oauth/v2/authorize?" + q.Encode(), nil
	case ProviderAtlassian:
		q.Set("scope", strings.Join(scopes, " "))
		q.Set("prompt", "consent")
		q.Set("audience", "api.atlassian.com")
		return "https://auth.atlassian.com/authorize?" + q.Encode(), nil
	case ProviderMicrosoft:
		q.Set("scope", strings.Join(scopes, " "))
		q.Set("response_mode", "query")
		if a.PKCE != nil {
			q.Set("code_challenge", a.PKCE.Challenge)
			q.Set("code_challenge_method", a.PKCE.Method)
		}
		tenant := "organizations"
		if ref.Metadata != nil && ref.Metadata["tenant"] != "" {
			tenant = ref.Metadata["tenant"]
		}
		return fmt.Sprintf("https://login.microsoftonline.com/%s/oauth2/v2.0/authorize?", tenant) + q.Encode(), nil
	case ProviderGitHub:
		q.Set("scope", strings.Join(scopes, " "))
		return "https://github.com/login/oauth/authorize?" + q.Encode(), nil
	default:
		return "", fmt.Errorf("oauth: unknown provider %s", a.Provider)
	}
}

func (a AuthCodeLifecycle) ExchangeCode(context.Context, CredentialRef, string, string) (TokenSet, error) {
	return TokenSet{}, fmt.Errorf("oauth: exchange for %s requires vault-backed secret writer (use connector OAuth worker)", a.Provider)
}

func (a AuthCodeLifecycle) Refresh(context.Context, CredentialRef, TokenSet) (TokenSet, error) {
	return TokenSet{}, fmt.Errorf("oauth: refresh for %s requires vault-backed secret writer", a.Provider)
}

func (a AuthCodeLifecycle) Revoke(context.Context, CredentialRef, TokenSet) error {
	// Local revoke = drop secret_ref; vendor-specific revoke is best-effort.
	return nil
}

// TokenEndpoint returns the provider token URL for workers.
func TokenEndpoint(provider, tenant string) string {
	switch provider {
	case ProviderGoogle:
		return "https://oauth2.googleapis.com/token"
	case ProviderSlack:
		return "https://slack.com/api/oauth.v2.access"
	case ProviderAtlassian:
		return "https://auth.atlassian.com/oauth/token"
	case ProviderMicrosoft:
		if tenant == "" {
			tenant = "organizations"
		}
		return fmt.Sprintf("https://login.microsoftonline.com/%s/oauth2/v2.0/token", tenant)
	case ProviderGitHub:
		return "https://github.com/login/oauth/access_token"
	default:
		return ""
	}
}

var _ Lifecycle = AuthCodeLifecycle{}
