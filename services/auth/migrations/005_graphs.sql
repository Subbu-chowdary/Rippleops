-- Multiple graphs per organisation. The default graph is virtual: it is the organisation's own store key and has no row.
CREATE TABLE IF NOT EXISTS graphs (
  id TEXT PRIMARY KEY,
  org_id TEXT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  created_by TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  deleted_at TIMESTAMPTZ
);
-- A name is unique within an organisation among graphs that still exist.
CREATE UNIQUE INDEX IF NOT EXISTS graphs_org_name_live ON graphs (org_id, lower(name)) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS graphs_org ON graphs (org_id) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS graph_members (
  graph_id TEXT NOT NULL REFERENCES graphs(id) ON DELETE CASCADE,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  role TEXT NOT NULL CHECK (role IN ('viewer','editor','admin')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (graph_id, user_id)
);
