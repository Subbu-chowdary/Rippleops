// Package filesystem implements a local-path connector (MVP / demo).
package filesystem

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rippleops/rippleops/packages/go/connector"
)

// Adapter walks a rooted directory tree.
type Adapter struct {
	Root string
}

func (a *Adapter) Capabilities() connector.Capability {
	return connector.CapValidate | connector.CapDiscover | connector.CapFetch |
		connector.CapListChanges | connector.CapGetPermissions | connector.CapHealthCheck |
		connector.CapBinaryDownload
}

func (a *Adapter) Validate(_ context.Context, cfg connector.Config) error {
	root, _ := cfg["root"].(string)
	if root == "" {
		root = a.Root
	}
	if root == "" {
		return fmt.Errorf("filesystem: root required")
	}
	st, err := os.Stat(root)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return fmt.Errorf("filesystem: root is not a directory")
	}
	a.Root = root
	return nil
}

func (a *Adapter) Discover(ctx context.Context) ([]connector.SourceObject, error) {
	var out []connector.SourceObject
	err := filepath.WalkDir(a.Root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(a.Root, path)
		mod := info.ModTime().UTC()
		out = append(out, connector.SourceObject{
			ExternalID: rel,
			URI:        "file://" + path,
			Name:       d.Name(),
			MIMEType:   guessMIME(d.Name()),
			Version:    fmt.Sprintf("%d", info.ModTime().UnixNano()),
			ModifiedAt: &mod,
		})
		return nil
	})
	return out, err
}

func (a *Adapter) Fetch(_ context.Context, obj connector.SourceObject) (*connector.RawObject, error) {
	path := obj.URI
	if strings.HasPrefix(path, "file://") {
		path = strings.TrimPrefix(path, "file://")
	}
	if path == "" {
		path = filepath.Join(a.Root, obj.ExternalID)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	body, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(body)
	hash := "sha256:" + hex.EncodeToString(sum[:])
	obj.ContentHash = hash
	return &connector.RawObject{
		Object:      obj,
		Body:        body,
		ContentType: obj.MIMEType,
		ContentHash: hash,
		Permissions: connector.PermissionSet{Principals: []string{"*"}},
	}, nil
}

func (a *Adapter) ListChanges(ctx context.Context, cursor connector.Cursor) (connector.ChangePage, error) {
	objs, err := a.Discover(ctx)
	if err != nil {
		return connector.ChangePage{}, err
	}
	var changes []connector.ChangeEvent
	for _, o := range objs {
		if o.ModifiedAt != nil && !cursor.Watermark.IsZero() && !o.ModifiedAt.After(cursor.Watermark) {
			continue
		}
		changed := time.Now().UTC()
		if o.ModifiedAt != nil {
			changed = *o.ModifiedAt
		}
		changes = append(changes, connector.ChangeEvent{
			ExternalID:    o.ExternalID,
			ChangeType:    connector.ChangeUpdated,
			SourceVersion: o.Version,
			ContentHash:   o.ContentHash,
			ChangedAt:     changed,
		})
	}
	next := cursor
	if len(objs) > 0 {
		var max time.Time
		for _, o := range objs {
			if o.ModifiedAt != nil && o.ModifiedAt.After(max) {
				max = *o.ModifiedAt
			}
		}
		next.Watermark = max
		next.Token = max.Format(time.RFC3339Nano)
	}
	return connector.ChangePage{Changes: changes, NextCursor: next, HasMore: false}, nil
}

func (a *Adapter) GetPermissions(_ context.Context, _ connector.SourceObject) (connector.PermissionSet, error) {
	return connector.PermissionSet{Principals: []string{"*"}, SyncedAt: time.Now().UTC()}, nil
}

func (a *Adapter) HealthCheck(_ context.Context) error {
	if a.Root == "" {
		return fmt.Errorf("filesystem: no root")
	}
	_, err := os.Stat(a.Root)
	return err
}

func guessMIME(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown":
		return "text/markdown"
	case ".txt":
		return "text/plain"
	case ".json":
		return "application/json"
	case ".pdf":
		return "application/pdf"
	case ".html", ".htm":
		return "text/html"
	default:
		return "application/octet-stream"
	}
}

var _ connector.Connector = (*Adapter)(nil)
