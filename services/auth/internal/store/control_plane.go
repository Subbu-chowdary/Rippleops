package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type ConnectorRow struct {
	ID           string          `json:"id"`
	OrgID        string          `json:"org_id"`
	Provider     string          `json:"provider"`
	DisplayName  string          `json:"display_name"`
	Status       string          `json:"status"`
	Config       json.RawMessage `json:"config"`
	Capabilities int64           `json:"capabilities"`
	LastSyncAt   *time.Time      `json:"last_sync_at,omitempty"`
	LastError    *string         `json:"last_error,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

type StageRun struct {
	ID             int64           `json:"id"`
	JobID          string          `json:"job_id"`
	OrgID          string          `json:"org_id"`
	ConnectorID    string          `json:"connector_id,omitempty"`
	ExternalID     string          `json:"external_id,omitempty"`
	SourceVersion  string          `json:"source_version,omitempty"`
	Stage          string          `json:"stage"`
	Status         string          `json:"status"`
	IdempotencyKey string          `json:"idempotency_key"`
	Attempt        int             `json:"attempt"`
	Error          *string         `json:"error,omitempty"`
	Detail         json.RawMessage `json:"detail"`
	Payload        json.RawMessage `json:"payload,omitempty"`
	NextStage      string          `json:"next_stage,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

// UpsertConnector registers or updates a connector in the control plane.
func (s *Store) UpsertConnector(ctx context.Context, orgID, id, provider, displayName, status string, capabilities int64, config []byte) error {
	if status == "" {
		status = "active"
	}
	if len(config) == 0 {
		config = []byte("{}")
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO connectors (id, org_id, provider, display_name, status, capabilities, config)
		VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb)
		ON CONFLICT (id) DO UPDATE SET
			provider=EXCLUDED.provider,
			display_name=EXCLUDED.display_name,
			status=EXCLUDED.status,
			capabilities=EXCLUDED.capabilities,
			config=EXCLUDED.config,
			updated_at=now()`,
		id, orgID, provider, displayName, status, capabilities, string(config))
	return err
}

// GetCursor returns the durable sync cursor (empty if none).
func (s *Store) GetCursor(ctx context.Context, connectorID, stream string) (token string, watermark *time.Time, err error) {
	if stream == "" {
		stream = "default"
	}
	err = s.pool.QueryRow(ctx, `
		SELECT token, watermark FROM connector_cursors
		WHERE connector_id=$1 AND stream=$2`, connectorID, stream).Scan(&token, &watermark)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, nil
	}
	return token, watermark, err
}

// SetCursor advances the durable cursor only after changes are recorded.
func (s *Store) SetCursor(ctx context.Context, connectorID, stream, token string, watermark *time.Time) error {
	if stream == "" {
		stream = "default"
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO connector_cursors (connector_id, stream, token, watermark, updated_at)
		VALUES ($1,$2,$3,$4,now())
		ON CONFLICT (connector_id, stream) DO UPDATE SET
			token=EXCLUDED.token, watermark=EXCLUDED.watermark, updated_at=now()`,
		connectorID, stream, token, watermark)
	return err
}

// RecordStageRun upserts by idempotency_key (at-least-once safe).
func (s *Store) RecordStageRun(ctx context.Context, orgID, jobID, connectorID, externalID, sourceVersion, stage, status, idempotencyKey string, attempt int, errMsg *string, detail []byte) (*StageRun, error) {
	if attempt < 1 {
		attempt = 1
	}
	if len(detail) == 0 {
		detail = []byte("{}")
	}
	var r StageRun
	err := s.pool.QueryRow(ctx, `
		INSERT INTO ingestion_stage_runs (
			job_id, org_id, connector_id, external_id, source_version,
			stage, status, idempotency_key, attempt, error, detail
		) VALUES ($1,$2,NULLIF($3,''),NULLIF($4,''),NULLIF($5,''),$6,$7,$8,$9,$10,$11::jsonb)
		ON CONFLICT (idempotency_key) DO UPDATE SET
			status=EXCLUDED.status,
			attempt=GREATEST(ingestion_stage_runs.attempt, EXCLUDED.attempt),
			error=EXCLUDED.error,
			detail=EXCLUDED.detail,
			updated_at=now()
		RETURNING id, job_id, org_id, COALESCE(connector_id,''), COALESCE(external_id,''),
			COALESCE(source_version,''), stage, status, idempotency_key, attempt, error, detail, created_at, updated_at`,
		jobID, orgID, connectorID, externalID, sourceVersion, stage, status, idempotencyKey, attempt, errMsg, string(detail),
	).Scan(
		&r.ID, &r.JobID, &r.OrgID, &r.ConnectorID, &r.ExternalID, &r.SourceVersion,
		&r.Stage, &r.Status, &r.IdempotencyKey, &r.Attempt, &r.Error, &r.Detail, &r.CreatedAt, &r.UpdatedAt,
	)
	return &r, err
}

// ListStageRunsForJob returns stage history for one of this organisation's jobs. Another organisation's job id
// returns nothing.
func (s *Store) ListStageRunsForJob(ctx context.Context, orgID, jobID string) ([]StageRun, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, job_id, org_id, COALESCE(connector_id,''), COALESCE(external_id,''),
			COALESCE(source_version,''), stage, status, idempotency_key, attempt, error, detail, created_at, updated_at
		FROM ingestion_stage_runs WHERE job_id=$1 AND org_id=$2 ORDER BY id ASC`, jobID, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StageRun
	for rows.Next() {
		var r StageRun
		if err := rows.Scan(
			&r.ID, &r.JobID, &r.OrgID, &r.ConnectorID, &r.ExternalID, &r.SourceVersion,
			&r.Stage, &r.Status, &r.IdempotencyKey, &r.Attempt, &r.Error, &r.Detail, &r.CreatedAt, &r.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// EnqueueOutbox writes a transactional outbox event.
func (s *Store) EnqueueOutbox(ctx context.Context, orgID, eventType string, payload []byte) (int64, error) {
	if len(payload) == 0 {
		payload = []byte("{}")
	}
	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO outbox_events (org_id, event_type, payload)
		VALUES ($1,$2,$3::jsonb) RETURNING id`, orgID, eventType, string(payload)).Scan(&id)
	return id, err
}

// UpsertSourceObject records external object identity + version metadata.
func (s *Store) UpsertSourceObject(ctx context.Context, orgID, connectorID, externalID, sourceVersion, contentHash, uri, mimeType string, metadata []byte) error {
	if len(metadata) == 0 {
		metadata = []byte("{}")
	}
	id := orgID + ":" + connectorID + ":" + externalID
	_, err := s.pool.Exec(ctx, `
		INSERT INTO source_objects (id, org_id, connector_id, external_id, source_version, content_hash, uri, mime_type, metadata, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,now())
		ON CONFLICT (org_id, connector_id, external_id) DO UPDATE SET
			source_version=EXCLUDED.source_version,
			content_hash=EXCLUDED.content_hash,
			uri=EXCLUDED.uri,
			mime_type=EXCLUDED.mime_type,
			metadata=EXCLUDED.metadata,
			deleted_at=NULL,
			updated_at=now()`,
		id, orgID, connectorID, externalID, sourceVersion, contentHash, uri, mimeType, string(metadata))
	return err
}
