// Package gdrive implements Google Drive file listing with modifiedTime watermark.
package gdrive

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

// Adapter uses Drive API v3 with an OAuth access token (resolved upstream).
type Adapter struct {
	AccessToken string
	FolderID    string
	Client      *http.Client
}

func (a *Adapter) Capabilities() connector.Capability {
	return connector.CapValidate | connector.CapDiscover | connector.CapFetch |
		connector.CapListChanges | connector.CapGetPermissions | connector.CapHealthCheck |
		connector.CapBinaryDownload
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
	if f, _ := cfg["folder_id"].(string); f != "" {
		a.FolderID = f
	}
	if a.AccessToken == "" {
		return fmt.Errorf("gdrive: access_token required (resolve from secret_ref / OAuth)")
	}
	return nil
}

func (a *Adapter) HealthCheck(ctx context.Context) error {
	_, err := a.do(ctx, "https://www.googleapis.com/drive/v3/about?fields=user")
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
			Name:        ch.ExternalID,
			MIMEType:    "application/octet-stream",
			Version:     ch.SourceVersion,
			ModifiedAt:  &ch.ChangedAt,
			ContentHash: ch.ContentHash,
		})
	}
	return out, nil
}

func (a *Adapter) Fetch(ctx context.Context, obj connector.SourceObject) (*connector.RawObject, error) {
	u := "https://www.googleapis.com/drive/v3/files/" + url.PathEscape(obj.ExternalID) + "?alt=media"
	body, err := a.do(ctx, u)
	if err != nil {
		return nil, err
	}
	return &connector.RawObject{
		Object:      obj,
		Body:        body,
		ContentType: obj.MIMEType,
		Permissions: connector.PermissionSet{Principals: []string{"*"}},
	}, nil
}

func (a *Adapter) ListChanges(ctx context.Context, cursor connector.Cursor) (connector.ChangePage, error) {
	q := []string{"trashed = false"}
	if a.FolderID != "" {
		q = append(q, fmt.Sprintf("'%s' in parents", a.FolderID))
	}
	if !cursor.Watermark.IsZero() {
		q = append(q, fmt.Sprintf("modifiedTime > '%s'", cursor.Watermark.UTC().Format(time.RFC3339)))
	}
	params := url.Values{}
	params.Set("q", strings.Join(q, " and "))
	params.Set("pageSize", "50")
	params.Set("fields", "nextPageToken,files(id,name,mimeType,modifiedTime,md5Checksum)")
	params.Set("orderBy", "modifiedTime")
	raw, err := a.do(ctx, "https://www.googleapis.com/drive/v3/files?"+params.Encode())
	if err != nil {
		return connector.ChangePage{}, err
	}
	var resp struct {
		NextPageToken string `json:"nextPageToken"`
		Files         []struct {
			ID           string `json:"id"`
			Name         string `json:"name"`
			MIMEType     string `json:"mimeType"`
			ModifiedTime string `json:"modifiedTime"`
			MD5          string `json:"md5Checksum"`
		} `json:"files"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return connector.ChangePage{}, err
	}
	var changes []connector.ChangeEvent
	var maxMod time.Time
	for _, f := range resp.Files {
		mod, _ := time.Parse(time.RFC3339, f.ModifiedTime)
		if mod.After(maxMod) {
			maxMod = mod
		}
		hash := ""
		if f.MD5 != "" {
			hash = "md5:" + f.MD5
		}
		changes = append(changes, connector.ChangeEvent{
			ExternalID:    f.ID,
			ChangeType:    connector.ChangeUpdated,
			SourceVersion: f.ModifiedTime,
			ContentHash:   hash,
			ChangedAt:     mod.UTC(),
		})
	}
	next := cursor
	if !maxMod.IsZero() {
		next.Watermark = maxMod
		next.Token = maxMod.UTC().Format(time.RFC3339)
	}
	return connector.ChangePage{Changes: changes, NextCursor: next, HasMore: resp.NextPageToken != ""}, nil
}

func (a *Adapter) GetPermissions(_ context.Context, _ connector.SourceObject) (connector.PermissionSet, error) {
	return connector.PermissionSet{Principals: []string{"*"}, SyncedAt: time.Now().UTC()}, nil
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
		return nil, fmt.Errorf("gdrive: HTTP %d: %s", resp.StatusCode, string(b[:min(200, len(b))]))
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
