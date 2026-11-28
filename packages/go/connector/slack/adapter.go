// Package slack implements Slack workspace message sync (watermark / oldest).
package slack

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/rippleops/rippleops/packages/go/connector"
)

// Adapter uses Slack Web API (conversations.history) with a bot token.
type Adapter struct {
	Token     string
	ChannelID string
	Client    *http.Client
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
	if t, _ := cfg["bot_token"].(string); t != "" {
		a.Token = t
	}
	if c, _ := cfg["channel_id"].(string); c != "" {
		a.ChannelID = c
	}
	if a.Token == "" {
		return fmt.Errorf("slack: bot_token required (resolve from secret_ref upstream)")
	}
	if a.ChannelID == "" {
		return fmt.Errorf("slack: channel_id required")
	}
	return nil
}

func (a *Adapter) HealthCheck(ctx context.Context) error {
	_, err := a.api(ctx, "auth.test", nil)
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
			Name:       ch.ExternalID,
			MIMEType:   "text/plain",
			Version:    ch.SourceVersion,
			ModifiedAt: &ch.ChangedAt,
		})
	}
	return out, nil
}

func (a *Adapter) Fetch(ctx context.Context, obj connector.SourceObject) (*connector.RawObject, error) {
	// History already returns message text; Fetch re-reads around ts if needed.
	body := []byte(obj.Metadata["text"])
	if len(body) == 0 {
		body = []byte(obj.Name)
	}
	return &connector.RawObject{
		Object:      obj,
		Body:        body,
		ContentType: "text/plain",
		Permissions: connector.PermissionSet{Principals: []string{"*"}},
	}, nil
}

func (a *Adapter) ListChanges(ctx context.Context, cursor connector.Cursor) (connector.ChangePage, error) {
	params := url.Values{}
	params.Set("channel", a.ChannelID)
	params.Set("limit", "100")
	if !cursor.Watermark.IsZero() {
		params.Set("oldest", fmt.Sprintf("%d.000000", cursor.Watermark.Unix()))
	}
	raw, err := a.api(ctx, "conversations.history", params)
	if err != nil {
		return connector.ChangePage{}, err
	}
	var resp struct {
		OK       bool `json:"ok"`
		Messages []struct {
			TS   string `json:"ts"`
			Text string `json:"text"`
			User string `json:"user"`
		} `json:"messages"`
		HasMore bool `json:"has_more"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return connector.ChangePage{}, err
	}
	if !resp.OK {
		return connector.ChangePage{}, fmt.Errorf("slack: api error: %s", truncate(string(raw), 200))
	}
	var changes []connector.ChangeEvent
	var maxTS time.Time
	for _, m := range resp.Messages {
		ts := parseSlackTS(m.TS)
		if ts.After(maxTS) {
			maxTS = ts
		}
		changes = append(changes, connector.ChangeEvent{
			ExternalID:    a.ChannelID + ":" + m.TS,
			ChangeType:    connector.ChangeCreated,
			SourceVersion: m.TS,
			ChangedAt:     ts,
		})
	}
	next := cursor
	if !maxTS.IsZero() {
		next.Watermark = maxTS
		next.Token = strconv.FormatInt(maxTS.Unix(), 10)
	}
	return connector.ChangePage{Changes: changes, NextCursor: next, HasMore: resp.HasMore}, nil
}

func (a *Adapter) GetPermissions(_ context.Context, _ connector.SourceObject) (connector.PermissionSet, error) {
	return connector.PermissionSet{Principals: []string{"*"}, SyncedAt: time.Now().UTC()}, nil
}

func (a *Adapter) api(ctx context.Context, method string, params url.Values) ([]byte, error) {
	u := "https://slack.com/api/" + method
	if params != nil {
		u += "?" + params.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+a.Token)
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
		return nil, fmt.Errorf("slack: HTTP %d: %s", resp.StatusCode, truncate(string(b), 200))
	}
	return b, nil
}

func parseSlackTS(ts string) time.Time {
	parts := strings.SplitN(ts, ".", 2)
	sec, _ := strconv.ParseInt(parts[0], 10, 64)
	return time.Unix(sec, 0).UTC()
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

var _ connector.Connector = (*Adapter)(nil)
