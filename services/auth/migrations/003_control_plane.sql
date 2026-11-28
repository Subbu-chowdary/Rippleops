-- ADR-010 control plane: connectors, cursors, stage runs, outbox, source objects

CREATE TABLE IF NOT EXISTS connectors (
  id              TEXT PRIMARY KEY,
  org_id          TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  provider        TEXT NOT NULL,
  display_name    TEXT NOT NULL DEFAULT '',
  status          TEXT NOT NULL DEFAULT 'active',
  config          JSONB NOT NULL DEFAULT '{}',
  capabilities    BIGINT NOT NULL DEFAULT 0,
  last_sync_at    TIMESTAMPTZ,
  last_error      TEXT,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_connectors_org ON connectors(org_id);

CREATE TABLE IF NOT EXISTS connector_credentials (
  connector_id    TEXT PRIMARY KEY REFERENCES connectors(id) ON DELETE CASCADE,
  secret_ref      TEXT NOT NULL,
  updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS connector_cursors (
  connector_id    TEXT NOT NULL REFERENCES connectors(id) ON DELETE CASCADE,
  stream          TEXT NOT NULL DEFAULT 'default',
  token           TEXT NOT NULL DEFAULT '',
  watermark       TIMESTAMPTZ,
  updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (connector_id, stream)
);

CREATE TABLE IF NOT EXISTS connector_sync_runs (
  id              TEXT PRIMARY KEY,
  connector_id    TEXT NOT NULL REFERENCES connectors(id) ON DELETE CASCADE,
  org_id          TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  status          TEXT NOT NULL DEFAULT 'running',
  detail          JSONB NOT NULL DEFAULT '{}',
  started_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  finished_at     TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_sync_runs_connector ON connector_sync_runs(connector_id, started_at DESC);

CREATE TABLE IF NOT EXISTS source_objects (
  id              TEXT PRIMARY KEY,
  org_id          TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  connector_id    TEXT NOT NULL REFERENCES connectors(id) ON DELETE CASCADE,
  external_id     TEXT NOT NULL,
  source_version  TEXT NOT NULL DEFAULT '',
  content_hash    TEXT,
  uri             TEXT,
  mime_type       TEXT,
  metadata        JSONB NOT NULL DEFAULT '{}',
  deleted_at      TIMESTAMPTZ,
  updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (org_id, connector_id, external_id)
);

CREATE INDEX IF NOT EXISTS idx_source_objects_connector ON source_objects(connector_id, external_id);

CREATE TABLE IF NOT EXISTS ingestion_stage_runs (
  id              BIGSERIAL PRIMARY KEY,
  job_id          TEXT NOT NULL,
  org_id          TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  connector_id    TEXT,
  external_id     TEXT,
  source_version  TEXT,
  stage           TEXT NOT NULL,
  status          TEXT NOT NULL DEFAULT 'queued',
  idempotency_key TEXT NOT NULL,
  attempt         INT NOT NULL DEFAULT 1,
  error           TEXT,
  detail          JSONB NOT NULL DEFAULT '{}',
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (idempotency_key)
);

CREATE INDEX IF NOT EXISTS idx_stage_runs_job ON ingestion_stage_runs(job_id, stage);
CREATE INDEX IF NOT EXISTS idx_stage_runs_org ON ingestion_stage_runs(org_id, created_at DESC);

CREATE TABLE IF NOT EXISTS outbox_events (
  id              BIGSERIAL PRIMARY KEY,
  org_id          TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  event_type      TEXT NOT NULL,
  payload         JSONB NOT NULL DEFAULT '{}',
  published_at    TIMESTAMPTZ,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_outbox_unpublished ON outbox_events(created_at) WHERE published_at IS NULL;

CREATE TABLE IF NOT EXISTS permission_policies (
  id              TEXT PRIMARY KEY,
  org_id          TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  source_object_id TEXT,
  principals      JSONB NOT NULL DEFAULT '[]',
  groups          JSONB NOT NULL DEFAULT '[]',
  deny            JSONB NOT NULL DEFAULT '[]',
  policy_version  INT NOT NULL DEFAULT 1,
  synced_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_permission_policies_org ON permission_policies(org_id);
