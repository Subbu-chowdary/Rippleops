-- Per-client API keys for the public API and MCP endpoint. Only a hash of the key is stored; the key itself is
-- shown once when it is created.
CREATE TABLE IF NOT EXISTS api_clients (
  id TEXT PRIMARY KEY,
  org_id TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  key_prefix TEXT NOT NULL,
  key_hash TEXT NOT NULL UNIQUE,
  graph_id TEXT NOT NULL DEFAULT 'default',
  agent_id TEXT,
  scopes TEXT[] NOT NULL,
  created_by TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  last_used_at TIMESTAMPTZ,
  revoked_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS api_clients_org ON api_clients (org_id, created_at DESC);
