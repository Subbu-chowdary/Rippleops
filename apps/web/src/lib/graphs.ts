import { API, authHeaders, setScopeHeaders } from "./api";
import { setConversationScope } from "./conversations";

export const DEFAULT_GRAPH = "default";
const KEY = "rippleops.graph";

export type GraphRole = "viewer" | "editor" | "admin";
export type GraphInfo = {
  id: string;
  name: string;
  description: string;
  is_default: boolean;
  role: GraphRole;
  created_at?: string;
};
export type GraphMember = { user_id: string; email: string; name: string; role: GraphRole };

/** A generated graph id: "g" and twelve hex digits. Anything else is never sent to the server. */
export function isGraphId(id: string): boolean {
  return id === DEFAULT_GRAPH || /^g[0-9a-f]{12}$/.test(id);
}

let current = DEFAULT_GRAPH;

function readStored(): string {
  try {
    const v = localStorage.getItem(KEY) ?? DEFAULT_GRAPH;
    return isGraphId(v) ? v : DEFAULT_GRAPH;
  } catch {
    return DEFAULT_GRAPH;
  }
}

export function currentGraphId(): string {
  return current;
}

/** Select a graph. Every request sent after this call is scoped to it. */
export function setCurrentGraph(id: string): void {
  current = isGraphId(id) ? id : DEFAULT_GRAPH;
  setConversationScope(current);
  try {
    localStorage.setItem(KEY, current);
  } catch {
    /* the choice then lasts for this page view only */
  }
}

/** The header that scopes a request to the selected graph. Nothing is sent for the default graph. */
export function graphHeader(id: string = current): Record<string, string> {
  return id && id !== DEFAULT_GRAPH && isGraphId(id) ? { "X-RippleOps-Graph": id } : {};
}

// Start from the remembered choice so the very first requests are already scoped.
setScopeHeaders(() => graphHeader());
setCurrentGraph(readStored());

/** Which graph to show after the list loads: the remembered one if it still exists, else the default. */
export function pickGraph(wanted: string, available: GraphInfo[]): string {
  return available.some((g) => g.id === wanted) ? wanted : DEFAULT_GRAPH;
}

export function canWrite(role: GraphRole | undefined): boolean {
  return role === "editor" || role === "admin";
}

async function json<T>(r: Response): Promise<T> {
  if (!r.ok) throw new Error((await r.text()).trim() || `HTTP ${r.status}`);
  return r.json() as Promise<T>;
}

const jsonHeaders = () => authHeaders({ "Content-Type": "application/json" });

export async function listGraphs(): Promise<GraphInfo[]> {
  return (await json<{ graphs: GraphInfo[] }>(await fetch(`${API}/api/graphs`, { headers: authHeaders() }))).graphs ?? [];
}

export async function createGraph(name: string, description: string): Promise<GraphInfo> {
  return json<GraphInfo>(await fetch(`${API}/api/graphs`, { method: "POST", headers: jsonHeaders(), body: JSON.stringify({ name, description }) }));
}

export async function deleteGraph(id: string): Promise<void> {
  const r = await fetch(`${API}/api/graphs/${id}`, { method: "DELETE", headers: authHeaders() });
  if (!r.ok) throw new Error((await r.text()).trim() || `HTTP ${r.status}`);
}

export async function listMembers(id: string): Promise<GraphMember[]> {
  return (await json<{ members: GraphMember[] }>(await fetch(`${API}/api/graphs/${id}/members`, { headers: authHeaders() }))).members ?? [];
}

export async function setMember(id: string, userId: string, role: GraphRole): Promise<void> {
  const r = await fetch(`${API}/api/graphs/${id}/members/${encodeURIComponent(userId)}`, { method: "PUT", headers: jsonHeaders(), body: JSON.stringify({ role }) });
  if (!r.ok) throw new Error((await r.text()).trim() || `HTTP ${r.status}`);
}

export async function removeMember(id: string, userId: string): Promise<void> {
  const r = await fetch(`${API}/api/graphs/${id}/members/${encodeURIComponent(userId)}`, { method: "DELETE", headers: authHeaders() });
  if (!r.ok) throw new Error((await r.text()).trim() || `HTTP ${r.status}`);
}
