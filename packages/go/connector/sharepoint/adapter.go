// Package sharepoint implements Microsoft Graph driveItem delta sync.
package sharepoint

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

	"github.com/rippleops/rippleops/packages/go/connector"
)

// Adapter uses Graph driveItem:delta; Cursor.Token stores @odata.deltaLink.
type Adapter struct {
	AccessToken string
	DriveID     string // required for P8 MVP
	SiteID      string // optional; used to resolve default drive
	Client      *http.Client
}

func (a *Adapter) Capabilities() connector.Capability {
	return connector.CapValidate | connector.CapDiscover | connector.CapFetch |
		connector.CapListChanges | connector.CapGetPermissions | connector.CapHealthCheck |
		connector.CapBinaryDownload | connector.CapWebhook
}

func (a *Adapter) client() *http.Client {
	if a.Client != nil {
		return a.Client
	}
	return http.DefaultClient
}

func (a *Adapter) Validate(_ context.Context, cfg connector.Config) error {
	if t, _ := cfg["access_token"].(string); t != "" {
		a.AccessToken = t
	}
	if d, _ := cfg["drive_id"].(string); d != "" {
		a.DriveID = d
	}
	if s, _ := cfg["site_id"].(string); s != "" {
		a.SiteID = s
	}
	if a.AccessToken == "" {
		return fmt.Errorf("sharepoint: access_token required")
	}
	if a.DriveID == "" && a.SiteID == "" {
		return fmt.Errorf("sharepoint: drive_id or site_id required")
	}
	return nil
}

func (a *Adapter) HealthCheck(ctx context.Context) error {
	_, err := a.do(ctx, "https://graph.microsoft.com/v1.0/me")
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
			Version:     ch.SourceVersion,
			ModifiedAt:  &ch.ChangedAt,
			ContentHash: ch.ContentHash,
			MIMEType:    "application/octet-stream",
		})
	}
	return out, nil
}

func (a *Adapter) Fetch(ctx context.Context, obj connector.SourceObject) (*connector.RawObject, error) {
	drive := a.DriveID
	u := fmt.Sprintf("https://graph.microsoft.com/v1.0/drives/%s/items/%s/content", url.PathEscape(drive), url.PathEscape(obj.ExternalID))
	body, err := a.do(ctx, u)
	if err != nil {
		return nil, err
	}
	return &connector.RawObject{Object: obj, Body: body, ContentType: obj.MIMEType, Permissions: connector.PermissionSet{Principals: []string{"*"}}}, nil
}

func (a *Adapter) ListChanges(ctx context.Context, cursor connector.Cursor) (connector.ChangePage, error) {
	var rawURL string
	if cursor.Token != "" && strings.Contains(cursor.Token, "http") {
		rawURL = cursor.Token // full deltaLink
	} else if a.DriveID != "" {
		rawURL = fmt.Sprintf("https://graph.microsoft.com/v1.0/drives/%s/root/delta", url.PathEscape(a.DriveID))
	} else {
		rawURL = fmt.Sprintf("https://graph.microsoft.com/v1.0/sites/%s/drive/root/delta", url.PathEscape(a.SiteID))
	}
	raw, err := a.do(ctx, rawURL)
	if err != nil {
		return connector.ChangePage{}, err
	}
	var resp struct {
		Value []struct {
			ID                   string `json:"id"`
			Name                 string `json:"name"`
			LastModifiedDateTime string `json:"lastModifiedDateTime"`
			Deleted              *struct {
				State string `json:"state"`
			} `json:"deleted"`
			File *struct {
				Hashes map[string]string `json:"hashes"`
			} `json:"file"`
		} `json:"value"`
		NextLink  string `json:"@odata.nextLink"`
		DeltaLink string `json:"@odata.deltaLink"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return connector.ChangePage{}, err
	}
	var changes []connector.ChangeEvent
	for _, it := range resp.Value {
		ct := connector.ChangeUpdated
		if it.Deleted != nil {
			ct = connector.ChangeDeleted
		}
		mod, _ := time.Parse(time.RFC3339, it.LastModifiedDateTime)
		hash := ""
		if it.File != nil && it.File.Hashes != nil {
			if h := it.File.Hashes["quickXorHash"]; h != "" {
				hash = "qx:" + h
			}
		}
		changes = append(changes, connector.ChangeEvent{
			ExternalID:    it.ID,
			ChangeType:    ct,
			SourceVersion: it.LastModifiedDateTime,
			ContentHash:   hash,
			ChangedAt:     mod.UTC(),
		})
	}
	next := cursor
	if resp.DeltaLink != "" {
		next.Token = resp.DeltaLink
	} else if resp.NextLink != "" {
		next.Token = resp.NextLink
	}
	return connector.ChangePage{
		Changes:    changes,
		NextCursor: next,
		HasMore:    resp.NextLink != "" && resp.DeltaLink == "",
	}, nil
}

func (a *Adapter) GetPermissions(ctx context.Context, obj connector.SourceObject) (connector.PermissionSet, error) {
	drive := a.DriveID
	u := fmt.Sprintf("https://graph.microsoft.com/v1.0/drives/%s/items/%s/permissions", url.PathEscape(drive), url.PathEscape(obj.ExternalID))
	raw, err := a.do(ctx, u)
	if err != nil {
		return connector.PermissionSet{Principals: []string{"*"}}, nil // best-effort
	}
	var resp struct {
		Value []struct {
			GrantedToV2 *struct {
				User *struct {
					ID string `json:"id"`
				} `json:"user"`
			} `json:"grantedToV2"`
		} `json:"value"`
	}
	_ = json.Unmarshal(raw, &resp)
	var principals []string
	for _, p := range resp.Value {
		if p.GrantedToV2 != nil && p.GrantedToV2.User != nil && p.GrantedToV2.User.ID != "" {
			principals = append(principals, p.GrantedToV2.User.ID)
		}
	}
	if len(principals) == 0 {
		principals = []string{"*"}
	}
	return connector.PermissionSet{Principals: principals, SyncedAt: time.Now().UTC()}, nil
}

func (a *Adapter) do(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+a.AccessToken)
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
		snip := b
		if len(snip) > 200 {
			snip = snip[:200]
		}
		return nil, fmt.Errorf("sharepoint: HTTP %d: %s", resp.StatusCode, string(snip))
	}
	return b, nil
}

// VerifyWebhook checks Graph clientState when MICROSOFT_WEBHOOK_CLIENT_STATE is set.
func (a *Adapter) VerifyWebhook(r *http.Request, body []byte) error {
	want := os.Getenv("MICROSOFT_WEBHOOK_CLIENT_STATE")
	if want == "" {
		return nil
	}
	var payload struct {
		Value []struct {
			ClientState string `json:"clientState"`
		} `json:"value"`
	}
	_ = json.Unmarshal(body, &payload)
	for _, v := range payload.Value {
		if v.ClientState != "" && v.ClientState != want {
			return fmt.Errorf("sharepoint: bad clientState")
		}
	}
	return nil
}

// HandleWebhook acknowledges Graph change notifications; does not advance deltaLink.
func (a *Adapter) HandleWebhook(_ context.Context, _ http.Header, body []byte) ([]connector.ChangeEvent, error) {
	var payload struct {
		Value []struct {
			Resource   string `json:"resource"`
			ChangeType string `json:"changeType"`
		} `json:"value"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	var out []connector.ChangeEvent
	for _, v := range payload.Value {
		ct := connector.ChangeUpdated
		if strings.EqualFold(v.ChangeType, "deleted") {
			ct = connector.ChangeDeleted
		}
		out = append(out, connector.ChangeEvent{
			ExternalID: v.Resource,
			ChangeType: ct,
			ChangedAt:  now,
		})
	}
	return out, nil
}

var _ connector.Connector = (*Adapter)(nil)
