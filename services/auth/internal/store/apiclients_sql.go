package store

// apiClientsSQL is the same schema as migrations/008_api_clients.sql, embedded for containers where the file is not on disk.
const apiClientsSQL = `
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
`
