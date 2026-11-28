// Package connector defines the ADR-010 connector SDK contract.
// Adapters implement Capability flags; callers must not assume every
// provider supports every operation.
package connector

import (
	"context"
	"time"
)

// Capability flags — expose what a provider can do.
type Capability uint64

const (
	CapValidate Capability = 1 << iota
	CapDiscover
	CapFetch
	CapListChanges
	CapGetPermissions
	CapHealthCheck
	CapWebhook
	CapCDC
	CapBinaryDownload
)

func (c Capability) Has(flag Capability) bool { return c&flag == flag }

// ChangeType for incremental sync events (instructions to process, not payloads).
type ChangeType string

const (
	ChangeCreated  ChangeType = "CREATED"
	ChangeUpdated  ChangeType = "UPDATED"
	ChangeDeleted  ChangeType = "DELETED"
	ChangeMoved    ChangeType = "MOVED"
	ChangeACL      ChangeType = "ACL_CHANGED"
	ChangeArchived ChangeType = "ARCHIVED"
)

// Config is opaque provider configuration (secrets are references only).
type Config map[string]any

// SourceObject is a discovered external item.
type SourceObject struct {
	ExternalID   string            `json:"external_id"`
	URI          string            `json:"uri,omitempty"`
	Name         string            `json:"name,omitempty"`
	MIMEType     string            `json:"mime_type,omitempty"`
	ParentID     string            `json:"parent_id,omitempty"`
	Owner        string            `json:"owner,omitempty"`
	Version      string            `json:"version,omitempty"`
	ContentHash  string            `json:"content_hash,omitempty"`
	ModifiedAt   *time.Time        `json:"modified_at,omitempty"`
	Metadata     map[string]string `json:"metadata,omitempty"`
}

// RawObject is fetched content or a pointer to immutable object storage.
type RawObject struct {
	Object       SourceObject `json:"object"`
	Body         []byte       `json:"-"`
	StorageKey   string       `json:"storage_key,omitempty"`
	ContentType  string       `json:"content_type,omitempty"`
	ContentHash  string       `json:"content_hash,omitempty"`
	Permissions  PermissionSet `json:"permissions,omitempty"`
}

// Cursor is a durable incremental sync position (never advance before record).
type Cursor struct {
	Token     string    `json:"token"`
	Watermark time.Time `json:"watermark,omitempty"`
}

// ChangeEvent instructs the ETL pipeline to process one object.
type ChangeEvent struct {
	SourceID      string     `json:"source_id"`
	ExternalID    string     `json:"external_id"`
	ChangeType    ChangeType `json:"change_type"`
	SourceVersion string     `json:"source_version,omitempty"`
	ContentHash   string     `json:"content_hash,omitempty"`
	ChangedAt     time.Time  `json:"changed_at"`
}

// ChangePage is one page of incremental changes plus the next cursor.
type ChangePage struct {
	Changes    []ChangeEvent `json:"changes"`
	NextCursor Cursor        `json:"next_cursor"`
	HasMore    bool          `json:"has_more"`
}

// PermissionSet captured at the connector boundary.
type PermissionSet struct {
	Principals []string          `json:"principals,omitempty"`
	Groups     []string          `json:"groups,omitempty"`
	Deny       []string          `json:"deny,omitempty"`
	PolicyHint map[string]string `json:"policy_hint,omitempty"`
	SyncedAt   time.Time         `json:"synced_at,omitempty"`
}

// Connector is the common adapter contract (conceptual SDK surface).
type Connector interface {
	Capabilities() Capability
	Validate(ctx context.Context, cfg Config) error
	Discover(ctx context.Context) ([]SourceObject, error)
	Fetch(ctx context.Context, obj SourceObject) (*RawObject, error)
	ListChanges(ctx context.Context, cursor Cursor) (ChangePage, error)
	GetPermissions(ctx context.Context, obj SourceObject) (PermissionSet, error)
	HealthCheck(ctx context.Context) error
}

// IdempotencyKey builds the ADR-010 at-least-once processing key.
func IdempotencyKey(tenantID, sourceID, externalID, sourceVersion, transformVersion, stage string) string {
	return tenantID + "|" + sourceID + "|" + externalID + "|" + sourceVersion + "|" + transformVersion + "|" + stage
}

// Stages mirror the production ETL queues.
const (
	StageDiscovery   = "connector-discovery"
	StageFetch       = "connector-fetch"
	StageParse       = "document-parse"
	StageChunk       = "document-chunk"
	StageEmbed       = "embedding-generate"
	StageExtract     = "knowledge-extract"
	StageResolve     = "entity-resolve"
	StageValidate    = "knowledge-validate"
	StageGraphWrite  = "graph-write"
	StageReconcile   = "reconciliation"
)
