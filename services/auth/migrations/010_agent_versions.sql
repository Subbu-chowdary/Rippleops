-- Every change to an agent's definition is kept: who made it, when, and the whole definition as it stood after it.
-- Versions belong to the agent and go with it; the run history refers to the agent, not to a version.
CREATE TABLE IF NOT EXISTS agent_versions (
  agent_id TEXT NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
  version INT NOT NULL,
  org_id TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  graph_id TEXT NOT NULL DEFAULT 'default',
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  instructions TEXT NOT NULL DEFAULT '',
  tools TEXT[] NOT NULL,
  text_model TEXT NOT NULL DEFAULT '',
  live_model TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL CHECK (status IN ('draft','published')),
  note TEXT NOT NULL DEFAULT '',
  created_by TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (agent_id, version)
);
CREATE INDEX IF NOT EXISTS agent_versions_org ON agent_versions (org_id, agent_id);
