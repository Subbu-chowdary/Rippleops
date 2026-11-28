// Package jira implements Atlassian Jira Cloud/Server connector adapters.
// Incremental sync uses updated-watermark JQL (delta); webhooks are CapWebhook later.
package jira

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

// Adapter talks to Jira REST API v3 (Cloud) / v2-compatible search.
type Adapter struct {
	BaseURL  string
	Email    string
	APIToken string
	Project  string // optional JQL project filter
	Client   *http.Client
}

func (a *Adapter) Capabilities() connector.Capability {
	return connector.CapValidate | connector.CapDiscover | connector.CapFetch |
		connector.CapListChanges | connector.CapGetPermissions | connector.CapHealthCheck
}

func (a *Adapter) client() *http.Client {
	if a.Client != nil {
		return a.Client
	}
	return http.DefaultClient
}

func (a *Adapter) Validate(_ context.Context, cfg connector.Config) error {
	if base, _ := cfg["base_url"].(string); base != "" {
		a.BaseURL = strings.TrimRight(base, "/")
	}
	if email, _ := cfg["email"].(string); email != "" {
		a.Email = email
	}
	if tok, _ := cfg["api_token"].(string); tok != "" {
		a.APIToken = tok
	}
	if proj, _ := cfg["project"].(string); proj != "" {
		a.Project = proj
	}
	if a.BaseURL == "" {
		return fmt.Errorf("jira: base_url required")
	}
	if a.Email == "" || a.APIToken == "" {
		return fmt.Errorf("jira: email and api_token required (resolve api_token from secret_ref upstream)")
	}
	return nil
}

func (a *Adapter) HealthCheck(ctx context.Context) error {
	_, err := a.doJSON(ctx, http.MethodGet, "/rest/api/3/myself", nil)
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
			ExternalID:  ch.ExternalID,
			URI:         a.BaseURL + "/browse/" + ch.ExternalID,
			Name:        ch.ExternalID,
			MIMEType:    "application/vnd.atlassian.jira.issue+json",
			Version:     ch.SourceVersion,
			ContentHash: ch.ContentHash,
			ModifiedAt:  &ch.ChangedAt,
		})
	}
	return out, nil
}

func (a *Adapter) Fetch(ctx context.Context, obj connector.SourceObject) (*connector.RawObject, error) {
	key := obj.ExternalID
	body, err := a.doJSON(ctx, http.MethodGet, "/rest/api/3/issue/"+url.PathEscape(key), nil)
	if err != nil {
		return nil, err
	}
	var issue map[string]any
	if err := json.Unmarshal(body, &issue); err != nil {
		return nil, err
	}
	updated, _ := issue["fields"].(map[string]any)
	ver := ""
	if updated != nil {
		if u, ok := updated["updated"].(string); ok {
			ver = u
		}
	}
	obj.Version = ver
	obj.URI = a.BaseURL + "/browse/" + key
	obj.MIMEType = "application/vnd.atlassian.jira.issue+json"
	return &connector.RawObject{
		Object:      obj,
		Body:        body,
		ContentType: obj.MIMEType,
		ContentHash: "sha256-pending", // hash computed by fetch workers
		Permissions: connector.PermissionSet{Principals: []string{"*"}},
	}, nil
}

func (a *Adapter) ListChanges(ctx context.Context, cursor connector.Cursor) (connector.ChangePage, error) {
	jql := a.buildJQL(cursor)
	q := url.Values{}
	q.Set("jql", jql)
	q.Set("maxResults", "50")
	q.Set("fields", "summary,updated,status,assignee,issuetype,project")
	raw, err := a.doJSON(ctx, http.MethodGet, "/rest/api/3/search?"+q.Encode(), nil)
	if err != nil {
		return connector.ChangePage{}, err
	}
	var resp searchResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return connector.ChangePage{}, err
	}
	changes := make([]connector.ChangeEvent, 0, len(resp.Issues))
	var maxUpdated time.Time
	for _, iss := range resp.Issues {
		changed := parseJiraTime(iss.Fields.Updated)
		if changed.After(maxUpdated) {
			maxUpdated = changed
		}
		changes = append(changes, connector.ChangeEvent{
			ExternalID:    iss.Key,
			ChangeType:    connector.ChangeUpdated,
			SourceVersion: iss.Fields.Updated,
			ChangedAt:     changed,
		})
	}
	next := cursor
	if !maxUpdated.IsZero() {
		next.Watermark = maxUpdated
		next.Token = maxUpdated.UTC().Format(time.RFC3339Nano)
	}
	start := resp.StartAt + len(resp.Issues)
	hasMore := start < resp.Total
	return connector.ChangePage{Changes: changes, NextCursor: next, HasMore: hasMore}, nil
}

func (a *Adapter) GetPermissions(_ context.Context, _ connector.SourceObject) (connector.PermissionSet, error) {
	return connector.PermissionSet{Principals: []string{"*"}, SyncedAt: time.Now().UTC()}, nil
}

func (a *Adapter) buildJQL(cursor connector.Cursor) string {
	parts := []string{}
	if a.Project != "" {
		parts = append(parts, fmt.Sprintf(`project = "%s"`, escapeJQL(a.Project)))
	}
	if !cursor.Watermark.IsZero() {
		// Jira JQL datetime: "yyyy/MM/dd HH:mm"
		wm := cursor.Watermark.UTC().Format("2006/01/02 15:04")
		parts = append(parts, fmt.Sprintf(`updated >= "%s"`, wm))
	}
	jql := strings.Join(parts, " AND ")
	if jql == "" {
		jql = "updated >= -30d"
	}
	return jql + " ORDER BY updated ASC"
}

func (a *Adapter) doJSON(ctx context.Context, method, path string, body io.Reader) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, a.BaseURL+path, body)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(a.Email, a.APIToken)
	req.Header.Set("Accept", "application/json")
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
		return nil, fmt.Errorf("jira: %s %s → %d: %s", method, path, resp.StatusCode, truncate(string(b), 200))
	}
	return b, nil
}

type searchResponse struct {
	StartAt int `json:"startAt"`
	Total   int `json:"total"`
	Issues  []struct {
		Key    string `json:"key"`
		Fields struct {
			Summary string `json:"summary"`
			Updated string `json:"updated"`
		} `json:"fields"`
	} `json:"issues"`
}

func parseJiraTime(s string) time.Time {
	formats := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.000-0700",
		"2006-01-02T15:04:05.000+0000",
	}
	for _, f := range formats {
		if t, err := time.Parse(f, s); err == nil {
			return t.UTC()
		}
	}
	return time.Now().UTC()
}

func escapeJQL(s string) string {
	return strings.ReplaceAll(s, `"`, `\"`)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// IssueText builds a chunkable document from a raw issue JSON body.
func IssueText(body []byte) (title, text string, err error) {
	var issue map[string]any
	if err = json.Unmarshal(body, &issue); err != nil {
		return "", "", err
	}
	key, _ := issue["key"].(string)
	fields, _ := issue["fields"].(map[string]any)
	summary, _ := fields["summary"].(string)
	title = key + ": " + summary
	var b strings.Builder
	b.WriteString("# ")
	b.WriteString(title)
	b.WriteString("\n\n")
	if desc := fields["description"]; desc != nil {
		b.WriteString(fmt.Sprintf("%v\n\n", flattenADF(desc)))
	}
	if st, ok := fields["status"].(map[string]any); ok {
		b.WriteString("Status: ")
		b.WriteString(fmt.Sprint(st["name"]))
		b.WriteString("\n")
	}
	if as, ok := fields["assignee"].(map[string]any); ok && as != nil {
		b.WriteString("Assignee: ")
		b.WriteString(fmt.Sprint(as["displayName"]))
		b.WriteString("\n")
	}
	if _, ok := fields["updated"].(string); ok {
		b.WriteString("Updated: ")
		b.WriteString(fmt.Sprint(fields["updated"]))
		b.WriteString("\n")
	}
	return title, b.String(), nil
}

func flattenADF(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case map[string]any:
		if typ, _ := t["type"].(string); typ == "doc" || typ == "paragraph" || typ == "heading" {
			var parts []string
			if content, ok := t["content"].([]any); ok {
				for _, c := range content {
					parts = append(parts, flattenADF(c))
				}
			}
			return strings.Join(parts, "\n")
		}
		if text, ok := t["text"].(string); ok {
			return text
		}
		if content, ok := t["content"].([]any); ok {
			var parts []string
			for _, c := range content {
				parts = append(parts, flattenADF(c))
			}
			return strings.Join(parts, "")
		}
	}
	return fmt.Sprint(v)
}

var _ connector.Connector = (*Adapter)(nil)
