import { API, authHeaders } from "./api";
import { DEFAULT_GRAPH, isGraphId } from "./graphs";

export type AgentTool = { id: string; label: string; description: string; writes: boolean };
export type AgentOptions = { tools: AgentTool[]; text_models: string[]; live_models: string[] };
export type AgentTemplate = { id: string; name: string; description: string; instructions: string; tools: string[]; audience: string };
export type Agent = {
  id: string;
  graph_id: string;
  name: string;
  description: string;
  instructions: string;
  tools: string[];
  text_model: string;
  live_model: string;
  status: "draft" | "published";
  template_id?: string;
  updated_at?: string;
};
export type AgentInput = {
  name: string;
  description: string;
  instructions: string;
  tools: string[];
  text_model: string;
  live_model: string;
  graph_id: string;
  template_id?: string;
};
export type AgentRun = {
  id: number;
  agent_id?: string;
  agent_name?: string;
  user_id?: string;
  channel: "text" | "voice";
  question: string;
  answer: string;
  intent: string;
  tools_used: string[];
  latency_ms: number;
  outcome: string;
  trace?: { name: string; ms: number; detail?: string }[];
  created_at: string;
};

export const INSTRUCTIONS_LIMIT = 4000;

/** Only organisation admins build agents; everyone else uses the published ones. */

/** The agents a person can pick in Ask for the selected graph: published ones, plus drafts for admins to try. */
export function pickableAgents(all: Agent[], graphId: string, isAdmin: boolean): Agent[] {
  return all.filter((a) => a.graph_id === graphId && (a.status === "published" || isAdmin));
}

export function toolLabels(ids: string[], tools: AgentTool[]): string[] {
  return ids.map((id) => tools.find((t) => t.id === id)?.label ?? id);
}

/** Does this definition ask for anything that changes data? Used to show the confirmation notice. */
export function writesData(ids: string[], tools: AgentTool[]): boolean {
  return ids.some((id) => tools.find((t) => t.id === id)?.writes);
}

export function emptyInput(graphId: string): AgentInput {
  return { name: "", description: "", instructions: "", tools: ["search_knowledge"], text_model: "", live_model: "", graph_id: isGraphId(graphId) ? graphId : DEFAULT_GRAPH };
}

export function inputFromTemplate(t: AgentTemplate, graphId: string): AgentInput {
  return { ...emptyInput(graphId), name: t.name, description: t.description, instructions: t.instructions, tools: [...t.tools], template_id: t.id };
}

export function inputFromAgent(a: Agent): AgentInput {
  return { name: a.name, description: a.description, instructions: a.instructions, tools: [...a.tools], text_model: a.text_model, live_model: a.live_model, graph_id: a.graph_id };
}

/** What the builder can tell the user before the server does. The server still decides. */
export function validateInput(i: AgentInput): string | null {
  const name = i.name.trim();
  if (name.length < 2 || name.length > 60) return "Give the agent a name of 2 to 60 characters.";
  if (i.tools.length === 0) return "Choose at least one tool.";
  if (i.instructions.length > INSTRUCTIONS_LIMIT) return `Instructions are limited to ${INSTRUCTIONS_LIMIT} characters.`;
  if (i.description.length > 200) return "The description is limited to 200 characters.";
  return null;
}

// --- which agent is selected in Ask, remembered per graph ---

const KEY = (graph: string) => `rippleops.agent.${graph || DEFAULT_GRAPH}`;

export function selectedAgentId(graph: string): string {
  try {
    return localStorage.getItem(KEY(graph)) ?? "";
  } catch {
    return "";
  }
}

export function selectAgent(graph: string, id: string): void {
  try {
    if (id) localStorage.setItem(KEY(graph), id);
    else localStorage.removeItem(KEY(graph));
  } catch {
    /* the choice then lasts for this page view only */
  }
}

// --- API ---

async function json<T>(r: Response): Promise<T> {
  if (!r.ok) throw new Error((await r.text()).trim() || `HTTP ${r.status}`);
  return r.json() as Promise<T>;
}
const jsonHeaders = () => authHeaders({ "Content-Type": "application/json" });

export async function listAgents(): Promise<Agent[]> {
  return (await json<{ agents: Agent[] }>(await fetch(`${API}/api/agents`, { headers: authHeaders() }))).agents ?? [];
}
export async function getAgentOptions(): Promise<AgentOptions> {
  return json<AgentOptions>(await fetch(`${API}/api/agents/options`, { headers: authHeaders() }));
}
export async function listTemplates(): Promise<AgentTemplate[]> {
  return (await json<{ templates: AgentTemplate[] }>(await fetch(`${API}/api/agents/templates`, { headers: authHeaders() }))).templates ?? [];
}
export async function createAgent(input: AgentInput): Promise<Agent> {
  return json<Agent>(await fetch(`${API}/api/agents`, { method: "POST", headers: jsonHeaders(), body: JSON.stringify(input) }));
}
/** Save a change. The note (for example "Restored from v3") is kept with the version it creates. */
export async function updateAgent(id: string, input: AgentInput, note?: string): Promise<Agent> {
  return json<Agent>(await fetch(`${API}/api/agents/${id}`, { method: "PUT", headers: jsonHeaders(), body: JSON.stringify(note ? { ...input, note } : input) }));
}

/** One saved state of an agent: the whole definition after a change, and who made it. */
export type AgentVersion = Omit<Agent, "id" | "updated_at"> & { agent_id: string; version: number; note: string; created_by?: string; created_at: string };

export async function listAgentVersions(id: string): Promise<AgentVersion[]> {
  return (await json<{ versions: AgentVersion[] }>(await fetch(`${API}/api/agents/${id}/versions`, { headers: authHeaders() }))).versions ?? [];
}

export function inputFromVersion(v: AgentVersion): AgentInput {
  return { name: v.name, description: v.description, instructions: v.instructions, tools: [...v.tools], text_model: v.text_model, live_model: v.live_model, graph_id: v.graph_id };
}

type Definition = Pick<Agent, "name" | "description" | "instructions" | "tools" | "text_model" | "live_model" | "graph_id" | "status">;

/** What differs between two states of an agent, in the words the builder uses. */
export function changedFields(now: Definition, before?: Definition): string[] {
  if (!before) return [];
  const out: string[] = [];
  if (now.name !== before.name) out.push("name");
  if (now.description !== before.description) out.push("description");
  if (now.instructions !== before.instructions) out.push("instructions");
  if ([...now.tools].sort().join() !== [...before.tools].sort().join()) out.push("tools");
  if (now.text_model !== before.text_model || now.live_model !== before.live_model) out.push("models");
  if (now.graph_id !== before.graph_id) out.push("graph");
  if (now.status !== before.status) out.push("status");
  return out;
}

/** Whether restoring a version would change anything: its definition against the agent's own (status is not restored). */
export function differsFrom(v: AgentVersion, current: Definition): boolean {
  return changedFields({ ...v, status: current.status }, current).length > 0;
}
export async function setAgentPublished(id: string, published: boolean): Promise<Agent> {
  return json<Agent>(await fetch(`${API}/api/agents/${id}/${published ? "publish" : "unpublish"}`, { method: "POST", headers: authHeaders() }));
}
export async function deleteAgent(id: string): Promise<void> {
  const r = await fetch(`${API}/api/agents/${id}`, { method: "DELETE", headers: authHeaders() });
  if (!r.ok) throw new Error((await r.text()).trim() || `HTTP ${r.status}`);
}
export async function listRuns(agentId?: string, limit = 50): Promise<AgentRun[]> {
  const qs = new URLSearchParams({ limit: String(limit) });
  if (agentId) qs.set("agent", agentId);
  return (await json<{ runs: AgentRun[] }>(await fetch(`${API}/api/agent-runs?${qs}`, { headers: authHeaders() }))).runs ?? [];
}

/** Download the organisation's agent runs (last 30 days) as a CSV file. Admins only. */
export async function downloadRunsCsv(): Promise<void> {
  const r = await fetch(`${API}/api/agent-runs/export`, { headers: authHeaders() });
  if (!r.ok) throw new Error((await r.text()).trim() || `HTTP ${r.status}`);
  const url = URL.createObjectURL(await r.blob());
  const a = document.createElement("a");
  a.href = url;
  a.download = "agent-runs.csv";
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}
