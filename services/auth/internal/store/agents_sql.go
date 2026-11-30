package store

// agentsSQL is the same schema as migrations/006_agents.sql, embedded for containers where the file is not on disk.
const agentsSQL = `
CREATE TABLE IF NOT EXISTS agents (
  id TEXT PRIMARY KEY,
  org_id TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  graph_id TEXT NOT NULL DEFAULT 'default',
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  instructions TEXT NOT NULL DEFAULT '',
  tools TEXT[] NOT NULL,
  text_model TEXT NOT NULL DEFAULT '',
  live_model TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','published')),
  template_id TEXT NOT NULL DEFAULT '',
  created_by TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  deleted_at TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS agents_org_name_live ON agents (org_id, graph_id, lower(name)) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS agents_org ON agents (org_id) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS agent_runs (
  id BIGSERIAL PRIMARY KEY,
  org_id TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  graph_id TEXT NOT NULL DEFAULT 'default',
  agent_id TEXT,
  user_id TEXT,
  channel TEXT NOT NULL DEFAULT 'text',
  question TEXT NOT NULL DEFAULT '',
  answer TEXT NOT NULL DEFAULT '',
  intent TEXT NOT NULL DEFAULT '',
  tools_used TEXT[] NOT NULL DEFAULT '{}',
  latency_ms INT NOT NULL DEFAULT 0,
  outcome TEXT NOT NULL DEFAULT 'answered',
  trace JSONB NOT NULL DEFAULT '[]',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS agent_runs_org_time ON agent_runs (org_id, created_at DESC);
CREATE INDEX IF NOT EXISTS agent_runs_agent_time ON agent_runs (agent_id, created_at DESC);
`
