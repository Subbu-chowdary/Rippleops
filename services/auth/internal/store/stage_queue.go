package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// EnqueueStage inserts a queued stage run (or refreshes an existing idempotency key to queued).
func (s *Store) EnqueueStage(ctx context.Context, orgID, jobID, connectorID, externalID, sourceVersion, stage, idempotencyKey string, payload []byte, nextStage string, maxAttempts int) (*StageRun, error) {
	if maxAttempts < 1 {
		maxAttempts = 5
	}
	if len(payload) == 0 {
		payload = []byte("{}")
	}
	var r StageRun
	err := s.pool.QueryRow(ctx, `
		INSERT INTO ingestion_stage_runs (
			job_id, org_id, connector_id, external_id, source_version,
			stage, status, idempotency_key, attempt, detail, payload, next_stage, max_attempts, available_at
		) VALUES (
			$1,$2,NULLIF($3,''),NULLIF($4,''),NULLIF($5,''),
			$6,'queued',$7,1,'{}'::jsonb,$8::jsonb,NULLIF($9,''),$10,now()
		)
		ON CONFLICT (idempotency_key) DO UPDATE SET
			status = CASE
				WHEN ingestion_stage_runs.status IN ('completed','dead_letter','running') THEN ingestion_stage_runs.status
				ELSE 'queued'
			END,
			payload = EXCLUDED.payload,
			next_stage = COALESCE(EXCLUDED.next_stage, ingestion_stage_runs.next_stage),
			available_at = CASE
				WHEN ingestion_stage_runs.status IN ('completed','dead_letter','running') THEN ingestion_stage_runs.available_at
				ELSE now()
			END,
			updated_at = now()
		RETURNING id, job_id, org_id, COALESCE(connector_id,''), COALESCE(external_id,''),
			COALESCE(source_version,''), stage, status, idempotency_key, attempt, error, detail, created_at, updated_at`,
		jobID, orgID, connectorID, externalID, sourceVersion, stage, idempotencyKey, string(payload), nextStage, maxAttempts,
	).Scan(
		&r.ID, &r.JobID, &r.OrgID, &r.ConnectorID, &r.ExternalID, &r.SourceVersion,
		&r.Stage, &r.Status, &r.IdempotencyKey, &r.Attempt, &r.Error, &r.Detail, &r.CreatedAt, &r.UpdatedAt,
	)
	return &r, err
}

// ClaimStages leases up to limit queued/retryable runs for a stage (SKIP LOCKED).
func (s *Store) ClaimStages(ctx context.Context, stage, owner string, limit int, lease time.Duration) ([]StageRun, error) {
	if limit <= 0 {
		limit = 10
	}
	if lease <= 0 {
		lease = 2 * time.Minute
	}
	if owner == "" {
		owner = "worker"
	}
	until := time.Now().UTC().Add(lease)
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
		SELECT id FROM ingestion_stage_runs
		WHERE stage = $1
		  AND status IN ('queued', 'failed')
		  AND available_at <= now()
		  AND (leased_until IS NULL OR leased_until < now())
		ORDER BY available_at ASC
		FOR UPDATE SKIP LOCKED
		LIMIT $2`, stage, limit)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, tx.Commit(ctx)
	}

	out := make([]StageRun, 0, len(ids))
	for _, id := range ids {
		var r StageRun
		err := tx.QueryRow(ctx, `
			UPDATE ingestion_stage_runs SET
				status='running',
				lease_owner=$2,
				leased_until=$3,
				attempt = attempt,
				updated_at=now()
			WHERE id=$1
			RETURNING id, job_id, org_id, COALESCE(connector_id,''), COALESCE(external_id,''),
				COALESCE(source_version,''), stage, status, idempotency_key, attempt, error, detail,
				COALESCE(payload,'{}'::jsonb), COALESCE(next_stage,''), created_at, updated_at`,
			id, owner, until,
		).Scan(
			&r.ID, &r.JobID, &r.OrgID, &r.ConnectorID, &r.ExternalID, &r.SourceVersion,
			&r.Stage, &r.Status, &r.IdempotencyKey, &r.Attempt, &r.Error, &r.Detail,
			&r.Payload, &r.NextStage, &r.CreatedAt, &r.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

// CompleteStage marks a run completed and optionally enqueues next_stage.
func (s *Store) CompleteStage(ctx context.Context, id int64, detail []byte) (*StageRun, error) {
	if len(detail) == 0 {
		detail = []byte("{}")
	}
	var r StageRun
	var nextStage *string
	var payload []byte
	var orgID, jobID, connectorID, externalID, sourceVersion, idem string
	err := s.pool.QueryRow(ctx, `
		UPDATE ingestion_stage_runs SET
			status='completed', leased_until=NULL, lease_owner=NULL,
			detail=$2::jsonb, error=NULL, updated_at=now()
		WHERE id=$1
		RETURNING id, job_id, org_id, COALESCE(connector_id,''), COALESCE(external_id,''),
			COALESCE(source_version,''), stage, status, idempotency_key, attempt, error, detail,
			created_at, updated_at, next_stage, payload`,
		id, string(detail),
	).Scan(
		&r.ID, &r.JobID, &r.OrgID, &r.ConnectorID, &r.ExternalID, &r.SourceVersion,
		&r.Stage, &r.Status, &r.IdempotencyKey, &r.Attempt, &r.Error, &r.Detail,
		&r.CreatedAt, &r.UpdatedAt, &nextStage, &payload,
	)
	if err != nil {
		return nil, err
	}
	orgID, jobID, connectorID, externalID, sourceVersion, idem = r.OrgID, r.JobID, r.ConnectorID, r.ExternalID, r.SourceVersion, r.IdempotencyKey
	if nextStage != nil && *nextStage != "" {
		nextKey := idem + "|" + *nextStage
		_, _ = s.EnqueueStage(ctx, orgID, jobID, connectorID, externalID, sourceVersion, *nextStage, nextKey, payload, "", 5)
	}
	return &r, nil
}

// FailStage increments attempt; dead-letters when max_attempts exceeded.
func (s *Store) FailStage(ctx context.Context, id int64, errMsg string, detail []byte, backoff time.Duration) (*StageRun, bool, error) {
	if len(detail) == 0 {
		detail = []byte("{}")
	}
	if backoff <= 0 {
		backoff = 30 * time.Second
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback(ctx)

	var r StageRun
	var maxAttempts int
	var payload []byte
	err = tx.QueryRow(ctx, `
		UPDATE ingestion_stage_runs SET
			attempt = attempt + 1,
			error = $2,
			detail = $3::jsonb,
			leased_until = NULL,
			lease_owner = NULL,
			updated_at = now()
		WHERE id = $1
		RETURNING id, job_id, org_id, COALESCE(connector_id,''), COALESCE(external_id,''),
			COALESCE(source_version,''), stage, status, idempotency_key, attempt, error, detail,
			created_at, updated_at, max_attempts, payload`,
		id, errMsg, string(detail),
	).Scan(
		&r.ID, &r.JobID, &r.OrgID, &r.ConnectorID, &r.ExternalID, &r.SourceVersion,
		&r.Stage, &r.Status, &r.IdempotencyKey, &r.Attempt, &r.Error, &r.Detail,
		&r.CreatedAt, &r.UpdatedAt, &maxAttempts, &payload,
	)
	if err != nil {
		return nil, false, err
	}

	dead := r.Attempt >= maxAttempts
	if dead {
		_, err = tx.Exec(ctx, `
			UPDATE ingestion_stage_runs SET status='dead_letter', available_at=now() WHERE id=$1`, id)
		if err != nil {
			return nil, false, err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO ingestion_dead_letters (
				stage_run_id, job_id, org_id, connector_id, external_id, stage,
				idempotency_key, attempts, last_error, payload, detail
			) VALUES ($1,$2,$3,NULLIF($4,''),NULLIF($5,''),$6,$7,$8,$9,$10::jsonb,$11::jsonb)`,
			r.ID, r.JobID, r.OrgID, r.ConnectorID, r.ExternalID, r.Stage,
			r.IdempotencyKey, r.Attempt, errMsg, string(payload), string(detail),
		)
		if err != nil {
			return nil, false, err
		}
		r.Status = "dead_letter"
	} else {
		avail := time.Now().UTC().Add(backoff * time.Duration(r.Attempt))
		_, err = tx.Exec(ctx, `
			UPDATE ingestion_stage_runs SET status='failed', available_at=$2 WHERE id=$1`, id, avail)
		if err != nil {
			return nil, false, err
		}
		r.Status = "failed"
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, false, err
	}
	return &r, dead, nil
}

type DeadLetter struct {
	ID             int64           `json:"id"`
	StageRunID     *int64          `json:"stage_run_id,omitempty"`
	JobID          string          `json:"job_id"`
	OrgID          string          `json:"org_id"`
	ConnectorID    string          `json:"connector_id,omitempty"`
	ExternalID     string          `json:"external_id,omitempty"`
	Stage          string          `json:"stage"`
	IdempotencyKey string          `json:"idempotency_key"`
	Attempts       int             `json:"attempts"`
	LastError      *string         `json:"last_error,omitempty"`
	Payload        json.RawMessage `json:"payload"`
	Detail         json.RawMessage `json:"detail"`
	CreatedAt      time.Time       `json:"created_at"`
	ResolvedAt     *time.Time      `json:"resolved_at,omitempty"`
}

func (s *Store) ListDeadLetters(ctx context.Context, orgID string, limit int) ([]DeadLetter, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, stage_run_id, job_id, org_id, COALESCE(connector_id,''), COALESCE(external_id,''),
			stage, idempotency_key, attempts, last_error, payload, detail, created_at, resolved_at
		FROM ingestion_dead_letters
		WHERE org_id=$1 AND resolved_at IS NULL
		ORDER BY created_at DESC LIMIT $2`, orgID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DeadLetter
	for rows.Next() {
		var d DeadLetter
		if err := rows.Scan(
			&d.ID, &d.StageRunID, &d.JobID, &d.OrgID, &d.ConnectorID, &d.ExternalID,
			&d.Stage, &d.IdempotencyKey, &d.Attempts, &d.LastError, &d.Payload, &d.Detail, &d.CreatedAt, &d.ResolvedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// RequeueDeadLetter marks DLQ resolved and resets the stage run to queued.
func (s *Store) RequeueDeadLetter(ctx context.Context, orgID string, dlqID int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var stageRunID *int64
	err = tx.QueryRow(ctx, `
		UPDATE ingestion_dead_letters SET resolved_at=now()
		WHERE id=$1 AND org_id=$2 AND resolved_at IS NULL
		RETURNING stage_run_id`, dlqID, orgID).Scan(&stageRunID)
	if err != nil {
		return fmt.Errorf("dlq: %w", err)
	}
	if stageRunID != nil {
		_, err = tx.Exec(ctx, `
			UPDATE ingestion_stage_runs SET
				status='queued', attempt=1, error=NULL, available_at=now(),
				leased_until=NULL, lease_owner=NULL, updated_at=now()
			WHERE id=$1`, *stageRunID)
		if err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
