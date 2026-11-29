package oauth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// ExchangeCode swaps an authorization code for tokens (RFC 6749 + PKCE).
// Pass code_verifier via ref.Metadata["code_verifier"] when PKCE was used at start.
func (a AuthCodeLifecycle) ExchangeCode(ctx context.Context, ref CredentialRef, code, redirectURI string) (TokenSet, error) {
	return a.tokenRequest(ctx, ref, url.Values{
		"grant_type":   {"authorization_code"},
		"code":         {code},
		"redirect_uri": {redirectURI},
	})
}

// Refresh renews access tokens using the refresh_token grant.
func (a AuthCodeLifecycle) Refresh(ctx context.Context, ref CredentialRef, tokens TokenSet) (TokenSet, error) {
	if tokens.RefreshToken == "" {
		return TokenSet{}, fmt.Errorf("oauth: no refresh_token for %s", a.Provider)
	}
	return a.tokenRequest(ctx, ref, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {tokens.RefreshToken},
	})
}

func (a AuthCodeLifecycle) tokenRequest(ctx context.Context, ref CredentialRef, form url.Values) (TokenSet, error) {
	cid := a.Config.ClientID
	if cid == "" {
		cid = os.Getenv(strings.ToUpper(a.Provider) + "_OAUTH_CLIENT_ID")
	}
	sec := a.Config.ClientSecret
	if sec == "" {
		sec = os.Getenv(strings.ToUpper(a.Provider) + "_OAUTH_CLIENT_SECRET")
	}
	if cid == "" {
		return TokenSet{}, fmt.Errorf("oauth: missing client_id for %s", a.Provider)
	}
	tenant := ""
	if ref.Metadata != nil {
		tenant = ref.Metadata["tenant"]
		if v := ref.Metadata["code_verifier"]; v != "" {
			form.Set("code_verifier", v)
		}
	}
	endpoint := TokenEndpoint(a.Provider, tenant)
	if endpoint == "" {
		return TokenSet{}, fmt.Errorf("oauth: unknown token endpoint for %s", a.Provider)
	}
	form.Set("client_id", cid)
	if sec != "" {
		form.Set("client_secret", sec)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return TokenSet{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return TokenSet{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return TokenSet{}, err
	}
	if resp.StatusCode >= 300 {
		return TokenSet{}, fmt.Errorf("oauth: token exchange HTTP %d: %s", resp.StatusCode, truncate(string(body), 240))
	}

	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return TokenSet{}, fmt.Errorf("oauth: decode token response: %w", err)
	}
	// Slack wraps tokens under "authed_user" / top-level access_token for bot.
	access, _ := raw["access_token"].(string)
	if access == "" {
		if nested, ok := raw["authed_user"].(map[string]any); ok {
			access, _ = nested["access_token"].(string)
		}
	}
	if access == "" {
		return TokenSet{}, fmt.Errorf("oauth: no access_token in response")
	}
	refresh, _ := raw["refresh_token"].(string)
	tt, _ := raw["token_type"].(string)
	if tt == "" {
		tt = "Bearer"
	}
	var exp time.Time
	switch v := raw["expires_in"].(type) {
	case float64:
		exp = time.Now().UTC().Add(time.Duration(v) * time.Second)
	case json.Number:
		n, _ := v.Int64()
		exp = time.Now().UTC().Add(time.Duration(n) * time.Second)
	}
	return TokenSet{AccessToken: access, RefreshToken: refresh, TokenType: tt, ExpiresAt: exp}, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
