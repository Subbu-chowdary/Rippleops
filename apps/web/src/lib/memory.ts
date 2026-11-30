import { API, authHeaders } from "./api";

export type MemoryKind = "preference" | "working_style" | "shortcut";
export type MemoryItem = { id: string; kind: MemoryKind; text: string; created_at: string };
export type MemoryState = { enabled: boolean; consented_at?: string | null; items: MemoryItem[]; max_items: number; max_chars: number };

export const KIND_LABEL: Record<MemoryKind, string> = { preference: "Preference", working_style: "Working style", shortcut: "Shortcut" };

/** A few starting points, so an empty page shows what is worth saving. */
export const EXAMPLES = ["Keep answers to one or two sentences", "Use metric units", "When I mix Hindi and English, answer the same way", "Start with the machine code, then the fix"];

async function json<T>(r: Response): Promise<T> {
  if (!r.ok) throw new Error((await r.text()).trim() || `HTTP ${r.status}`);
  return r.json() as Promise<T>;
}
const jsonHeaders = () => authHeaders({ "Content-Type": "application/json" });

export async function getMemory(): Promise<MemoryState> {
  return json<MemoryState>(await fetch(`${API}/api/me/memory`, { headers: authHeaders() }));
}
export async function setMemoryEnabled(enabled: boolean): Promise<void> {
  await json(await fetch(`${API}/api/me/memory/settings`, { method: "PUT", headers: jsonHeaders(), body: JSON.stringify({ enabled }) }));
}
export async function addMemory(text: string, kind: MemoryKind = "preference"): Promise<MemoryItem> {
  return json<MemoryItem>(await fetch(`${API}/api/me/memory`, { method: "POST", headers: jsonHeaders(), body: JSON.stringify({ text, kind }) }));
}
export async function deleteMemory(id: string): Promise<void> {
  const r = await fetch(`${API}/api/me/memory/${encodeURIComponent(id)}`, { method: "DELETE", headers: authHeaders() });
  if (!r.ok) throw new Error((await r.text()).trim() || `HTTP ${r.status}`);
}
export async function deleteAllMemory(): Promise<number> {
  return (await json<{ deleted: number }>(await fetch(`${API}/api/me/memory`, { method: "DELETE", headers: authHeaders() }))).deleted;
}

/** Cheap check before sending: the server decides, this only saves a round trip. */
export function validateMemoryText(text: string, max: number): string | null {
  const t = text.trim().replace(/\s+/g, " ");
  if (!t) return "Write what you want the assistant to remember.";
  if ([...t].length > max) return `Keep it under ${max} characters.`;
  return null;
}
