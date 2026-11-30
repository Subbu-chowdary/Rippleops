import { API, authHeaders } from "./api";

export type Scope = "search" | "chat" | "mcp";
export const SCOPES: { id: Scope; label: string; help: string }[] = [
  { id: "search", label: "Search", help: "Search the knowledge and get cited excerpts." },
  { id: "chat", label: "Chat", help: "Ask questions and get grounded answers (read only)." },
  { id: "mcp", label: "MCP", help: "Let another AI tool use RippleOps through the Model Context Protocol." },
];

export type ApiClient = {
  id: string;
  name: string;
  key_prefix: string;
  graph_id: string;
  agent_id?: string;
  scopes: Scope[];
  created_at: string;
  last_used_at?: string | null;
  revoked_at?: string | null;
};
export type CreatedKey = { client: ApiClient; key: string };

async function json<T>(r: Response): Promise<T> {
  if (!r.ok) throw new Error((await r.text()).trim() || `HTTP ${r.status}`);
  return r.json() as Promise<T>;
}
const jsonHeaders = () => authHeaders({ "Content-Type": "application/json" });

export async function listApiClients(): Promise<ApiClient[]> {
  return (await json<{ clients: ApiClient[] }>(await fetch(`${API}/api/api-clients`, { headers: authHeaders() }))).clients ?? [];
}
export async function createApiClient(body: { name: string; graph_id: string; agent_id?: string; scopes: Scope[] }): Promise<CreatedKey> {
  return json<CreatedKey>(await fetch(`${API}/api/api-clients`, { method: "POST", headers: jsonHeaders(), body: JSON.stringify(body) }));
}
export async function revokeApiClient(id: string): Promise<void> {
  const r = await fetch(`${API}/api/api-clients/${encodeURIComponent(id)}`, { method: "DELETE", headers: authHeaders() });
  if (!r.ok) throw new Error((await r.text()).trim() || `HTTP ${r.status}`);
}

/** Example calls shown once next to a new key. The key is a placeholder in anything that is stored or logged. */
export function snippets(origin: string, key: string, scopes: Scope[]): { label: string; code: string }[] {
  const out: { label: string; code: string }[] = [];
  const base = `${origin.replace(/\/$/, "")}/v1/public`;
  if (scopes.includes("search")) {
    out.push({ label: "Search", code: `curl -s ${base}/search \\\n  -H "Authorization: Bearer ${key}" \\\n  -H "Content-Type: application/json" \\\n  -d '{"query": "Line 3 compressor pressure drop", "limit": 5}'` });
  }
  if (scopes.includes("chat")) {
    out.push({ label: "Chat", code: `curl -s ${base}/chat \\\n  -H "Authorization: Bearer ${key}" \\\n  -H "Content-Type: application/json" \\\n  -d '{"text": "What fixed the Line 3 compressor?", "language": "en-IN"}'` });
  }
  if (scopes.includes("mcp")) {
    out.push({ label: "MCP server (Claude Desktop, Cursor and others)", code: JSON.stringify({ mcpServers: { rippleops: { url: `${base}/mcp`, headers: { Authorization: `Bearer ${key}` } } } }, null, 2) });
  }
  return out;
}

export function validateClient(name: string, scopes: Scope[]): string | null {
  if (!name.trim()) return "Give the key a name, so you know what uses it.";
  if ([...name.trim()].length > 80) return "Keep the name under 80 characters.";
  if (scopes.length === 0) return "Choose at least one thing this key may do.";
  return null;
}
