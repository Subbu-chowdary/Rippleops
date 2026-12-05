-- Workflows: a fixed plan of steps that can only propose. A definition per organisation and graph, and a record of
-- each run (what every step did). Runs are written only by the voice service, which executes them.
CREATE TABLE IF NOT EXISTS workflows (
  id TEXT PRIMARY KEY,
  org_id TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  graph_id TEXT NOT NULL DEFAULT 'default',
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  definition JSONB NOT NULL,
  created_by TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  deleted_at TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS workflows_org_name_live ON workflows (org_id, graph_id, lower(name)) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS workflows_org ON workflows (org_id) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS workflow_runs (
  id BIGSERIAL PRIMARY KEY,
  workflow_id TEXT NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
  org_id TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  graph_id TEXT NOT NULL DEFAULT 'default',
  user_id TEXT,
  status TEXT NOT NULL,
  message TEXT NOT NULL DEFAULT '',
  inputs JSONB NOT NULL DEFAULT '{}',
  trace JSONB NOT NULL DEFAULT '[]',
  proposals TEXT[] NOT NULL DEFAULT '{}',
  duration_ms INT NOT NULL DEFAULT 0,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS workflow_runs_wf ON workflow_runs (org_id, workflow_id, id DESC);
