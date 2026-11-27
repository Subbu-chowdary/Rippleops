/** Same-origin in dev (Vite proxies /api + /v1 → gateway). */
export const API = import.meta.env.DEV ? "" : import.meta.env.VITE_API_BASE || "";

const API_KEY = import.meta.env.VITE_API_KEY || "";

function authHeaders(extra?: HeadersInit): HeadersInit {
  const h: Record<string, string> = {
    ...(extra as Record<string, string> | undefined),
  };
  if (API_KEY) {
    h["X-API-Key"] = API_KEY;
  }
  return h;
}

export type Schema = {
  backend: string;
  chunk_count: number;
  node_counts?: Record<string, number>;
};

export type Turn = {
  spoken_text: string;
  latency_ms: number;
  intent: string;
  interrupted?: boolean;
  needs_confirm?: boolean;
  graph_path?: string[];
  citations?: { id: string; text: string; page?: number; doc_id?: string }[];
  action?: unknown;
  evidence?: { chunks?: { id: string; text: string; page?: number; doc_id?: string }[] };
};

export async function getSchema(): Promise<Schema> {
  const r = await fetch(`${API}/api/schema`, { headers: authHeaders() });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export async function getLiveStatus(): Promise<Record<string, unknown>> {
  const r = await fetch(`${API}/api/live/status`, { headers: authHeaders() });
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

export async function postTurn(body: {
  text: string;
  language?: string;
  interrupted?: boolean;
  confirm?: boolean;
  proposal_id?: string;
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

export async function runWorkers(): Promise<Record<string, unknown>> {
  const r = await fetch(`${API}/v1/workers/run`, {
    method: "POST",
    headers: authHeaders(),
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
