-- Roles are data: named sets of capabilities per organisation, defined by its admin. Every organisation gets three
-- built-in presets (admin, manager, worker) on first use; the admin can add more. A person has one role and may have
-- overrides that grant or remove single capabilities, everywhere (graph_id '') or in one graph.
-- A user with no role_id falls back to their legacy organisation role (admin, operator, viewer), so nothing breaks
-- for accounts created before this migration.
CREATE TABLE IF NOT EXISTS roles (
  id TEXT PRIMARY KEY,
  org_id TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  capabilities TEXT[] NOT NULL DEFAULT '{}',
  preset TEXT CHECK (preset IS NULL OR preset IN ('admin', 'manager', 'worker')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS roles_org_name ON roles (org_id, lower(name));
CREATE UNIQUE INDEX IF NOT EXISTS roles_org_preset ON roles (org_id, preset) WHERE preset IS NOT NULL;

ALTER TABLE users ADD COLUMN IF NOT EXISTS role_id TEXT REFERENCES roles(id) ON DELETE SET NULL;

CREATE TABLE IF NOT EXISTS user_capabilities (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  graph_id TEXT NOT NULL DEFAULT '',
  capability TEXT NOT NULL,
  granted BOOLEAN NOT NULL,
  updated_by TEXT,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, graph_id, capability)
);
