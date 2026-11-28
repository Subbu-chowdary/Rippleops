-- P2: durable stage queue leases + dead-letter queue

ALTER TABLE ingestion_stage_runs
  ADD COLUMN IF NOT EXISTS available_at TIMESTAMPTZ NOT NULL DEFAULT now();

ALTER TABLE ingestion_stage_runs
  ADD COLUMN IF NOT EXISTS leased_until TIMESTAMPTZ;

ALTER TABLE ingestion_stage_runs
  ADD COLUMN IF NOT EXISTS lease_owner TEXT;

ALTER TABLE ingestion_stage_runs
  ADD COLUMN IF NOT EXISTS max_attempts INT NOT NULL DEFAULT 5;

ALTER TABLE ingestion_stage_runs
  ADD COLUMN IF NOT EXISTS next_stage TEXT;

ALTER TABLE ingestion_stage_runs
  ADD COLUMN IF NOT EXISTS payload JSONB NOT NULL DEFAULT '{}';

CREATE INDEX IF NOT EXISTS idx_stage_runs_claim
  ON ingestion_stage_runs (stage, available_at)
  WHERE status IN ('queued', 'failed');

CREATE TABLE IF NOT EXISTS ingestion_dead_letters (
  id              BIGSERIAL PRIMARY KEY,
  stage_run_id    BIGINT,
  job_id          TEXT NOT NULL,
  org_id          TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  connector_id    TEXT,
  external_id     TEXT,
  stage           TEXT NOT NULL,
  idempotency_key TEXT NOT NULL,
  attempts        INT NOT NULL DEFAULT 1,
  last_error      TEXT,
  payload         JSONB NOT NULL DEFAULT '{}',
  detail          JSONB NOT NULL DEFAULT '{}',
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  resolved_at     TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_dlq_org ON ingestion_dead_letters(org_id, created_at DESC)
  WHERE resolved_at IS NULL;

CREATE TABLE IF NOT EXISTS oauth_credential_refs (
  id              TEXT PRIMARY KEY,
  org_id          TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  connector_id    TEXT REFERENCES connectors(id) ON DELETE CASCADE,
  provider        TEXT NOT NULL,
  secret_ref      TEXT NOT NULL,
  scopes          TEXT[] NOT NULL DEFAULT '{}',
  expires_at      TIMESTAMPTZ,
  metadata        JSONB NOT NULL DEFAULT '{}',
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_oauth_refs_org ON oauth_credential_refs(org_id, provider);
