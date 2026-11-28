// Package github implements REST issues/PR delta sync (updated_at watermark).
package github

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/rippleops/rippleops/packages/go/connector"
)

// Adapter lists repository issues (incl. PRs) with since= watermark.
type Adapter struct {
	Token string
	Owner string
	Repo  string
	Client *http.Client
}

func (a *Adapter) Capabilities() connector.Capability {
	return connector.CapValidate | connector.CapDiscover | connector.CapFetch |
		connector.CapListChanges | connector.CapGetPermissions | connector.CapHealthCheck | connector.CapWebhook
}

func (a *Adapter) client() *http.Client {
	if a.Client != nil {
		return a.Client
	}
	return http.DefaultClient
}

func (a *Adapter) Validate(_ context.Context, cfg connector.Config) error {
	if t, _ := cfg["access_token"].(string); t != "" {
		a.Token = t
	}
	if o, _ := cfg["owner"].(string); o != "" {
		a.Owner = o
	}
	if r, _ := cfg["repo"].(string); r != "" {
		a.Repo = r
	}
	if a.Token == "" || a.Owner == "" || a.Repo == "" {
		return fmt.Errorf("github: access_token, owner, repo required")
	}
	return nil
}

func (a *Adapter) HealthCheck(ctx context.Context) error {
	_, err := a.do(ctx, "https://api.github.com/rate_limit")
	return err
}

func (a *Adapter) Discover(ctx context.Context) ([]connector.SourceObject, error) {
	page, err := a.ListChanges(ctx, connector.Cursor{})
	if err != nil {
		return nil, err
	}
	out := make([]connector.SourceObject, 0, len(page.Changes))
	for _, ch := range page.Changes {
		out = append(out, connector.SourceObject{
			ExternalID: ch.ExternalID,
			URI:        fmt.Sprintf("https://github.com/%s/%s/issues/%s", a.Owner, a.Repo, strings.TrimPrefix(ch.ExternalID, "issue-")),
			Version:    ch.SourceVersion,
			ModifiedAt: &ch.ChangedAt,
			MIMEType:   "application/vnd.github.issue+json",
		})
	}
	return out, nil
}

func (a *Adapter) Fetch(ctx context.Context, obj connector.SourceObject) (*connector.RawObject, error) {
	num := strings.TrimPrefix(obj.ExternalID, "issue-")
	u := fmt.Sprintf("https://api.github.com/repos/%s/%s/issues/%s", a.Owner, a.Repo, url.PathEscape(num))
	body, err := a.do(ctx, u)
	if err != nil {
		return nil, err
	}
	return &connector.RawObject{Object: obj, Body: body, ContentType: "application/json", Permissions: connector.PermissionSet{Principals: []string{"*"}}}, nil
}

func (a *Adapter) ListChanges(ctx context.Context, cursor connector.Cursor) (connector.ChangePage, error) {
	q := url.Values{}
	q.Set("state", "all")
	q.Set("sort", "updated")
	q.Set("direction", "asc")
	q.Set("per_page", "50")
	if !cursor.Watermark.IsZero() {
		q.Set("since", cursor.Watermark.UTC().Format(time.RFC3339))
	}
	u := fmt.Sprintf("https://api.github.com/repos/%s/%s/issues?%s", a.Owner, a.Repo, q.Encode())
	raw, err := a.do(ctx, u)
	if err != nil {
		return connector.ChangePage{}, err
	}
	var issues []struct {
		Number    int    `json:"number"`
		UpdatedAt string `json:"updated_at"`
		Title     string `json:"title"`
		PullRequest *struct{} `json:"pull_request"`
	}
	if err := json.Unmarshal(raw, &issues); err != nil {
		return connector.ChangePage{}, err
	}
	var changes []connector.ChangeEvent
	var max time.Time
	for _, iss := range issues {
		upd, _ := time.Parse(time.RFC3339, iss.UpdatedAt)
		if upd.After(max) {
			max = upd
		}
		changes = append(changes, connector.ChangeEvent{
			ExternalID:    fmt.Sprintf("issue-%d", iss.Number),
			ChangeType:    connector.ChangeUpdated,
			SourceVersion: iss.UpdatedAt,
			ChangedAt:     upd.UTC(),
		})
	}
	next := cursor
	if !max.IsZero() {
		next.Watermark = max
		next.Token = max.UTC().Format(time.RFC3339)
	}
	return connector.ChangePage{Changes: changes, NextCursor: next, HasMore: len(issues) == 50}, nil
}

func (a *Adapter) GetPermissions(_ context.Context, _ connector.SourceObject) (connector.PermissionSet, error) {
	return connector.PermissionSet{Principals: []string{"*"}, SyncedAt: time.Now().UTC()}, nil
}

func (a *Adapter) do(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+a.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := a.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("github: HTTP %d: %s", resp.StatusCode, string(b[:min(200, len(b))]))
	}
	return b, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

var _ connector.Connector = (*Adapter)(nil)
