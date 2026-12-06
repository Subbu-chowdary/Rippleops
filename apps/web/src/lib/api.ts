/** Same-origin in dev (Vite proxies /api + /v1 → gateway). */
export const API = import.meta.env.DEV ? "" : import.meta.env.VITE_API_BASE || "";

const AUTH_KEY = "rippleops.auth";

// Which graph requests are scoped to. lib/graphs.ts registers this; keeping it here avoids a circular import.
let scopeHeaders: () => Record<string, string> = () => ({});
export function setScopeHeaders(fn: () => Record<string, string>): void {
  scopeHeaders = fn;
}

export function authHeaders(extra?: HeadersInit): HeadersInit {
  const h: Record<string, string> = {
    ...(extra as Record<string, string> | undefined),
  };
  const apiKey = import.meta.env.VITE_API_KEY || "";
  if (apiKey) h["X-API-Key"] = apiKey;
  Object.assign(h, scopeHeaders());
  try {
    const raw = localStorage.getItem(AUTH_KEY);
    if (raw) {
      const tok = (JSON.parse(raw) as { token?: string }).token;
      if (tok) h.Authorization = `Bearer ${tok}`;
    }
  } catch {
    /* ignore */
  }
  return h;
}

export type Schema = {
  backend: string;
  chunk_count: number;
  node_counts?: Record<string, number>;
};

export type TraceStep = { name: string; ms: number; detail?: string };

export type ConflictClaim = { id?: string; properties?: Record<string, unknown> };

export type ConflictRef = {
  conflict_id: string;
  subject?: string;
  predicate?: string;
  status?: string;
  values?: unknown[];
  claims?: ConflictClaim[];
  /** Once decided: what was decided, when, by whom (a user id) and the reason given. */
  resolution?: "prefer_a" | "prefer_b" | "scope_both" | "escalate";
  resolved_at?: string;
  resolved_by?: string;
  resolution_note?: string;
};

export type Citation = { id: string; text: string; page?: number; doc_id?: string; language?: string };

export type Proposal = {
  id: string;
  machine_code?: string;
  assignee?: string;
  due?: string;
  description?: string;
};

export type Turn = {
  spoken_text: string;
  latency_ms: number;
  intent_ms?: number;
  retrieve_ms?: number;
  speak_ms?: number;
  /** Live voice only: from the end of speech to the first audio, minus tool calls (Gemini listening, thinking and starting to speak). */
  model_ms?: number;
  cache_hit?: boolean;
  intent: string;
  intent_source?: string;
  language?: string;
  trace_id?: string;
  mode?: string; // the voice service's mode, not how this turn was produced
  via?: "live"; // set only on turns produced by a Gemini Live conversation
  agent_id?: string; // the configured agent that answered; absent for the default assistant
  agent_name?: string;
  refused?: boolean; // the agent is not set up for what was asked, so nothing was done
  interrupted?: boolean;
  needs_confirm?: boolean;
  blocked?: boolean;
  conflicts?: ConflictRef[];
  trace?: TraceStep[];
  graph_path?: string[];
  citations?: Citation[];
  action?: { proposal?: Proposal; read_back?: string; id?: string; conflict_warning?: boolean } & Record<string, unknown>;
  evidence?: { chunks?: Citation[]; cache_hit?: boolean; ranker?: string };
};

export async function getSchema(): Promise<Schema> {
  const r = await fetch(`${API}/api/schema`, { headers: authHeaders() });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export type ClaimConflict = ConflictRef;

/** Unresolved conflicts, or with status "all" every conflict including decided ones. */
export async function getClaimConflicts(subject?: string, status?: "all"): Promise<{
  org_id?: string;
  conflicts: ClaimConflict[];
  status?: string;
}> {
  const qs = new URLSearchParams();
  if (subject) qs.set("subject", subject);
  if (status) qs.set("status", status);
  const q = qs.size ? `?${qs}` : "";
  const r = await fetch(`${API}/api/claims/contradictions${q}`, { headers: authHeaders() });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export async function resolveClaimConflict(body: {
  conflict_id: string;
  resolution: "prefer_a" | "prefer_b" | "scope_both" | "escalate";
  note?: string;
}) {
  const r = await fetch(`${API}/api/claims/conflicts/resolve`, {
    method: "POST",
    headers: authHeaders({ "Content-Type": "application/json" }),
    body: JSON.stringify(body),
  });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export async function startOAuth(provider: string, body?: { redirect_uri?: string; connector_id?: string }) {
  const r = await fetch(`${API}/v1/auth/oauth/${encodeURIComponent(provider)}/start`, {
    method: "POST",
    headers: authHeaders({ "Content-Type": "application/json" }),
    body: JSON.stringify(body || {}),
  });
  if (!r.ok) throw new Error(await r.text());
  return r.json() as Promise<{ authorize_url: string; state: string; provider: string }>;
}

export type LiveStatus = {
  live_ready: boolean;
  missing?: string[];
  model?: string;
  confirm_mode?: string;
  mode?: string;
};

export async function getLiveStatus(): Promise<LiveStatus> {
  const r = await fetch(`${API}/api/live/status`, { headers: authHeaders() });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

/** Credentials for the Live WebSocket, which cannot send headers (see liveSession.ts). */
export function liveCredentials(): { token?: string; apiKey?: string } {
  let token: string | undefined;
  try {
    const raw = localStorage.getItem(AUTH_KEY);
    if (raw) token = (JSON.parse(raw) as { token?: string }).token;
  } catch {
    /* no stored session */
  }
  return { token, apiKey: import.meta.env.VITE_API_KEY || undefined };
}

export async function postTurn(body: {
  text: string;
  language?: string;
  interrupted?: boolean;
  confirm?: boolean;
  proposal_id?: string;
  agent_id?: string;
}): Promise<Turn> {
  const r = await fetch(`${API}/api/turn`, {
    method: "POST",
    headers: authHeaders({ "Content-Type": "application/json" }),
    body: JSON.stringify(body),
  });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export async function searchKnowledge(query: string, topK = 8) {
  const r = await fetch(`${API}/api/search`, {
    method: "POST",
    headers: authHeaders({ "Content-Type": "application/json" }),
    body: JSON.stringify({ query, top_k: topK }),
  });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export async function runWorkers(jobId?: string): Promise<Record<string, unknown>> {
  const r = await fetch(`${API}/v1/workers/run`, {
    method: "POST",
    headers: authHeaders({ "Content-Type": "application/json" }),
    body: JSON.stringify({ job_id: jobId, temporal: !!jobId }),
  });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export async function getInventory(partCode: string) {
  const r = await fetch(`${API}/api/inventory/${encodeURIComponent(partCode)}`, {
    headers: authHeaders(),
  });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export async function proposeWorkOrder(payload: Record<string, unknown>) {
  const r = await fetch(`${API}/api/actions/propose`, {
    method: "POST",
    headers: authHeaders({ "Content-Type": "application/json" }),
    body: JSON.stringify(payload),
  });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export async function createWorkOrder(payload: Record<string, unknown>) {
  const r = await fetch(`${API}/api/work-orders`, {
    method: "POST",
    headers: authHeaders({ "Content-Type": "application/json" }),
    body: JSON.stringify(payload),
  });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export async function healthGateway() {
  const r = await fetch(`${API}/healthz`);
  if (!r.ok) throw new Error("gateway down");
  return r.json();
}

export async function adminListUsers() {
  const r = await fetch(`${API}/v1/admin/users`, { headers: authHeaders() });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export async function adminListInvites() {
  const r = await fetch(`${API}/v1/admin/invites`, { headers: authHeaders() });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export async function adminCreateInvite(role = "operator") {
  const r = await fetch(`${API}/v1/admin/invites`, {
    method: "POST",
    headers: authHeaders({ "Content-Type": "application/json" }),
    body: JSON.stringify({ role, max_uses: 25 }),
  });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export async function adminListJobs() {
  const r = await fetch(`${API}/v1/admin/ingest-jobs`, { headers: authHeaders() });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export async function adminCreateJob() {
  const r = await fetch(`${API}/v1/admin/ingest-jobs`, {
    method: "POST",
    headers: authHeaders({ "Content-Type": "application/json" }),
    body: JSON.stringify({}),
  });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export type Connector = {
  id: string;
  name: string;
  kind: string;
  description?: string;
  mode?: string;
  transport?: string;
  endpoint?: string;
  status?: string;
  docs_ingested?: number;
  last_sync_at?: string | null;
  last_error?: string | null;
  capabilities?: { tools?: { name: string; description?: string }[]; resources?: { uri: string; name?: string }[] };
  metadata?: Record<string, unknown>;
  /** The last twenty syncs, newest first. */
  history?: SyncRun[];
  /** When the scheduler will sync next; absent when nothing is scheduled. */
  next_sync_at?: string | null;
  /** Where the approval of this source's MCP tools stands; absent for sources that do not use MCP tools. */
  tools_state?: ToolsState | null;
};

export type ToolsState = { state: "none" | "approved" | "needs_review"; approved: string[]; approved_by: string; approved_at: string; first_use: boolean; changed: string[]; removed: string[] };
export type ServerTool = { name: string; description: string; params: string[]; hint: "read_only" | "writes" | "unknown"; approvable: boolean; reason: string; approved: boolean; changed: boolean };

/** Ask the server what tools it offers now (nothing is called). */
export async function discoverTools(id: string): Promise<{ tools: ServerTool[]; tools_state: ToolsState }> {
  const r = await fetch(`${API}/api/connectors/${encodeURIComponent(id)}/tools/discover`, { method: "POST", headers: authHeaders({ "Content-Type": "application/json" }), body: "{}" });
  if (!r.ok) throw new Error(await errorText(r));
  return r.json();
}

/** Before anything is saved: can this address be reached, and what does it offer? Nothing is called or stored. */
export async function probeServer(endpoint: string, authorization?: string): Promise<{ reachable: boolean; tool_count: number; tools: ServerTool[] }> {
  const r = await fetch(`${API}/api/connectors/probe`, {
    method: "POST",
    headers: authHeaders({ "Content-Type": "application/json" }),
    body: JSON.stringify({ endpoint, ...(authorization ? { auth_headers: { Authorization: authorization } } : {}) }),
  });
  if (!r.ok) throw new Error(await errorText(r));
  return r.json();
}

/** Begin signing in to a remote MCP server that uses OAuth. Open `authorize_url`; the server sends the person back to `redirectUri`. */
export async function startMcpSignIn(id: string, redirectUri: string): Promise<{ authorize_url?: string; signed_in?: boolean }> {
  const r = await fetch(`${API}/api/connectors/${encodeURIComponent(id)}/oauth/start`, { method: "POST", headers: authHeaders({ "Content-Type": "application/json" }), body: JSON.stringify({ redirect_uri: redirectUri }) });
  if (!r.ok) throw new Error(await errorText(r));
  return r.json();
}

/** The browser is back from the server's sign-in page with a code (or a refusal). */
export async function completeMcpSignIn(p: { state: string; code?: string; error?: string }): Promise<{ signed_in: boolean; connector_id: string }> {
  const r = await fetch(`${API}/api/connectors/oauth/complete`, { method: "POST", headers: authHeaders({ "Content-Type": "application/json" }), body: JSON.stringify(p) });
  if (!r.ok) throw new Error(await errorText(r));
  return r.json();
}

/** Approve exactly these tools, as the server offers them now. */
export async function approveTools(id: string, tools: string[]): Promise<{ tools: ServerTool[]; tools_state: ToolsState }> {
  const r = await fetch(`${API}/api/connectors/${encodeURIComponent(id)}/tools/approve`, { method: "POST", headers: authHeaders({ "Content-Type": "application/json" }), body: JSON.stringify({ tools }) });
  if (!r.ok) throw new Error(await errorText(r));
  return r.json();
}

async function errorText(r: Response): Promise<string> {
  const t = await r.text();
  try {
    return String((JSON.parse(t) as { error?: string }).error || t);
  } catch {
    return t;
  }
}

export type SyncRun = { at: string; status: "ok" | "failed"; docs?: number; chunks?: number; seconds?: number; error?: string; job_id?: string };

/** Disconnect a source: its settings and stored sign-in details go; what it already taught the graph stays. */
export async function deleteConnector(id: string): Promise<{ note: string }> {
  const r = await fetch(`${API}/api/connectors/${encodeURIComponent(id)}`, { method: "DELETE", headers: authHeaders() });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export type CatalogItem = {
  id: string;
  name: string;
  kind: string;
  category: string;
  description: string;
  mode: string;
  transport: string;
  fields: string[];
  capabilities: { indexing?: boolean; tools?: boolean; poll?: boolean };
};

export async function listConnectors() {
  const r = await fetch(`${API}/api/connectors`, { headers: authHeaders() });
  if (!r.ok) throw new Error(await r.text());
  return r.json() as Promise<{ connectors: Connector[] }>;
}

export async function getConnectorCatalog() {
  const r = await fetch(`${API}/api/connectors/catalog`, { headers: authHeaders() });
  if (!r.ok) throw new Error(await r.text());
  return r.json() as Promise<{ catalog: CatalogItem[] }>;
}

export async function registerConnector(payload: Record<string, unknown>) {
  const r = await fetch(`${API}/api/connectors`, {
    method: "POST",
    headers: authHeaders({ "Content-Type": "application/json" }),
    body: JSON.stringify(payload),
  });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export async function testConnector(id: string) {
  const r = await fetch(`${API}/api/connectors/${encodeURIComponent(id)}/test`, {
    method: "POST",
    headers: authHeaders({ "Content-Type": "application/json" }),
    body: "{}",
  });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export async function syncConnector(id: string) {
  const r = await fetch(`${API}/api/connectors/${encodeURIComponent(id)}/sync`, {
    method: "POST",
    headers: authHeaders({ "Content-Type": "application/json" }),
    body: "{}",
  });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export async function ingestConnectorDocument(payload: {
  connector_id: string;
  title: string;
  text: string;
  language?: string;
  content_type?: string;
}) {
  const r = await fetch(`${API}/api/connectors/documents`, {
    method: "POST",
    headers: authHeaders({ "Content-Type": "application/json" }),
    body: JSON.stringify(payload),
  });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export async function getLineage(seed: string, dir = "both", hops = 2) {
  const qs = new URLSearchParams({ seed, dir, hops: String(hops) });
  const r = await fetch(`${API}/api/lineage?${qs}`, { headers: authHeaders() });
  if (!r.ok) throw new Error(await r.text());
  return r.json() as Promise<{
    seed: string;
    direction: string;
    hops: number;
    nodes: { id: string; labels?: string[]; properties?: Record<string, unknown> }[];
    edges: { id?: string; type: string; from: string; to: string }[];
  }>;
}

export type GraphBundle = {
  seed?: string;
  hops?: number;
  truncated?: boolean;
  omitted_chunks?: number;
  nodes: { id: string; labels?: string[]; properties?: Record<string, unknown> }[];
  edges: { id?: string; type: string; from: string; to: string }[];
};

/** A bounded view of the graph around one entity: no chunk text, capped size. */
export async function getNeighborhood(seed: string, hops = 2): Promise<GraphBundle> {
  const qs = new URLSearchParams({ seed, hops: String(hops) });
  const r = await fetch(`${API}/api/graph/neighborhood?${qs}`, { headers: authHeaders() });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export type StoreStats = {
  mode: string;
  store: string;
  org_id?: string;
  nodes: number;
  edges: number;
  chunks: number;
  node_counts: Record<string, number>;
  edge_counts: Record<string, number>;
};

export async function getStoreStats(): Promise<StoreStats> {
  const r = await fetch(`${API}/api/store/stats`, { headers: authHeaders() });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export type ProposalRow = {
  id: string;
  machine_code: string;
  assignee: string;
  due?: string;
  description?: string;
  confirmed: boolean;
  status?: string;
  external_id?: string;
  last_error?: string;
  created_at?: string;
};

export type ProposalFilters = { q?: string; group?: string; machine?: string; assignee?: string; from?: string; to?: string; before?: string; limit?: number };

export type ProposalPage = {
  proposals: ProposalRow[];
  /** Everything that matches the filters, not only this page. */
  total: number;
  /** Matches per status group with every filter except the status applied, for the tabs. */
  counts: { all: number; awaiting: number; done: number; attention: number };
  /** What the person can filter by, taken from everything they may see. */
  machines: string[];
  assignees: string[];
  /** Pass as `before` for the next page; absent on the last. */
  next_before?: string;
};

/** This organisation's work-order proposals and their outcomes, newest first, filtered and paged by the server. */
export async function listProposals(f: ProposalFilters = {}): Promise<ProposalPage> {
  const qs = new URLSearchParams();
  for (const [k, v] of Object.entries(f)) if (v !== undefined && v !== "" && v !== "all") qs.set(k, String(v));
  const r = await fetch(`${API}/api/actions/proposals${qs.size ? `?${qs}` : ""}`, { headers: authHeaders() });
  if (!r.ok) throw new Error(await r.text());
  const body = (await r.json()) as Partial<ProposalPage>;
  return {
    proposals: body.proposals ?? [],
    total: body.total ?? body.proposals?.length ?? 0,
    counts: body.counts ?? { all: body.proposals?.length ?? 0, awaiting: 0, done: 0, attention: 0 },
    machines: body.machines ?? [],
    assignees: body.assignees ?? [],
    next_before: body.next_before,
  };
}

export type OverviewResponse = GraphBundle & {
  total_nodes: number;
  total_edges: number;
  shown: number;
  kind_counts: Record<string, number>;
};

/** The organisation-level picture: the most connected entities and how they relate. */
export async function getOverview(limit = 120): Promise<OverviewResponse> {
  const r = await fetch(`${API}/api/graph/overview?limit=${limit}`, { headers: authHeaders() });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export type RelationshipGroup = { source_kind: string; type: string; target_kind: string; count: number };

/** Relationship counts by (source kind, type, target kind) over the whole graph. */
export async function getRelationshipSummary(): Promise<{ groups: RelationshipGroup[]; total: number }> {
  const r = await fetch(`${API}/api/graph/relationships/summary`, { headers: authHeaders() });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export type GNode = { id: string; labels?: string[]; properties?: Record<string, unknown> };
export type Relation = { type: string; direction: "out" | "in"; node: GNode; properties?: Record<string, unknown> };
export type SourceDoc = { id: string; title?: string; connector_id?: string; source_path?: string; chunks: number };
export type EntityDetail = { node: GNode; relations: Relation[]; documents: SourceDoc[] };
export type PathResult = { from: string; to: string; found: boolean; nodes: GNode[]; edges: { id?: string; type: string; from: string; to: string }[] };
export type Hierarchy = { node?: GNode; ancestors: GNode[]; children: GNode[] };

/** Thrown for an entity that does not exist or the person may not see (the server answers 404 for both). */
export class NotFoundError extends Error {}

async function graphGet<T>(path: string, qs: URLSearchParams): Promise<T> {
  const r = await fetch(`${API}/api/graph/${path}?${qs}`, { headers: authHeaders() });
  if (r.status === 404) throw new NotFoundError("not found");
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

/** One entity: its properties, relationships both ways and the documents that mention it. */
export function getEntity(id: string): Promise<EntityDetail> {
  return graphGet("entity", new URLSearchParams({ id }));
}

/** Entities by name, code or id, best match first; optionally only some kinds. */
export async function findEntities(q: string, kinds: string[] = [], limit = 8): Promise<GNode[]> {
  const qs = new URLSearchParams({ q, limit: String(limit) });
  for (const k of kinds) qs.append("kind", k);
  return (await graphGet<{ entities: GNode[] }>("entities", qs)).entities ?? [];
}

/** The shortest chain of relationships between two entities. */
export function findPath(from: string, to: string, maxHops = 6): Promise<PathResult> {
  return graphGet("path", new URLSearchParams({ from, to, max_hops: String(maxHops) }));
}

/** Where an entity sits in the plant tree (ancestors, children); with no id, the roots. */
export function getHierarchy(id = ""): Promise<Hierarchy> {
  return graphGet("hierarchy", new URLSearchParams(id ? { id } : {}));
}

export type CustomEntityType = { kind: string; label?: string; pattern: string; id_prefix: string };
export type SemanticsConfig = { part_prefixes: string[]; machine_prefixes: string[]; entities: CustomEntityType[]; updated_at?: string };
export type SemanticsInfo = {
  config: SemanticsConfig;
  builtin: {
    entity_kinds: { kind: string; how: string; prefixes: string[] }[];
    relationships: { type: string; from: string; to: string; when: string }[];
    never_linked: string;
  };
  limits: { entities: number; prefixes: number };
};

/** This organisation's own extraction rules, with the built-in ones for reference. */
export async function getSemantics(): Promise<SemanticsInfo> {
  const r = await fetch(`${API}/api/semantics`, { headers: authHeaders() });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

/** Save the organisation's rules; they apply to the next document ingested. A refused rule says why. */
export async function saveSemantics(config: SemanticsConfig): Promise<SemanticsConfig> {
  const r = await fetch(`${API}/api/semantics`, { method: "POST", headers: authHeaders({ "Content-Type": "application/json" }), body: JSON.stringify(config) });
  const text = await r.text();
  if (!r.ok) {
    let msg = text;
    try {
      msg = (JSON.parse(text) as { error?: string }).error ?? text;
    } catch {
      /* not JSON */
    }
    throw new Error(msg);
  }
  return (JSON.parse(text) as { config: SemanticsConfig }).config;
}

export type IngestJob = { id: string; workflow_id?: string; status: string; stage: string; detail?: unknown; created_at: string; updated_at: string };
export type StageRun = { id: number; job_id: string; stage: string; status: string; attempt: number; error?: string | null; connector_id?: string; external_id?: string; created_at: string; updated_at: string };
export type DeadLetter = { id: number; job_id: string; stage: string; attempts: number; last_error?: string | null; connector_id?: string; external_id?: string; created_at: string; resolved_at?: string | null };

/** This organisation's recent ingest runs, newest first. */
export async function listIngestJobs(): Promise<IngestJob[]> {
  const r = await fetch(`${API}/v1/admin/ingest-jobs`, { headers: authHeaders() });
  if (!r.ok) throw new Error(await r.text());
  return ((await r.json()) as { jobs?: IngestJob[] }).jobs ?? [];
}

/** What each stage of one run did: its status, attempts and the error when it failed. */
export async function getJobStages(id: string): Promise<StageRun[]> {
  const r = await fetch(`${API}/v1/admin/ingest-jobs/${encodeURIComponent(id)}/stages`, { headers: authHeaders() });
  if (!r.ok) throw new Error(await r.text());
  return ((await r.json()) as { stages?: StageRun[] }).stages ?? [];
}

/** Work that failed for good and waits for a person to retry it. */
export async function listDeadLetters(): Promise<DeadLetter[]> {
  const r = await fetch(`${API}/v1/admin/dead-letters`, { headers: authHeaders() });
  if (!r.ok) throw new Error(await r.text());
  return ((await r.json()) as { dead_letters?: DeadLetter[] }).dead_letters ?? [];
}

/** Put a failed piece of work back in the queue. */
export async function requeueDeadLetter(id: number): Promise<void> {
  const r = await fetch(`${API}/v1/admin/dead-letters/${id}/requeue`, { method: "POST", headers: authHeaders() });
  if (!r.ok) throw new Error(await r.text());
}
