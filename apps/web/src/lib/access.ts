import { API, authHeaders } from "./api";
import { ALL_CAPABILITIES, needsConsole, parseCapabilities, type Capability } from "./capabilities";

/** One capability granted or removed for one person, everywhere ("" graph) or in one graph. */
export type Override = { capability: Capability; granted: boolean; graph_id?: string };

export type Role = {
  id: string;
  name: string;
  description: string;
  capabilities: Capability[];
  preset?: "admin" | "manager" | "worker" | "";
};

export type Person = {
  user_id: string;
  email: string;
  name: string;
  legacy_role: string;
  role?: Role | null;
  overrides: Override[];
  effective: Capability[];
  console: boolean;
};

async function ok<T>(r: Response): Promise<T> {
  if (!r.ok) throw new Error((await r.text()) || `request failed (${r.status})`);
  return (r.status === 204 ? undefined : await r.json()) as T;
}

export async function listRoles(): Promise<Role[]> {
  const body = await ok<{ roles?: Role[] }>(await fetch(`${API}/v1/admin/roles`, { headers: authHeaders() }));
  return (body.roles ?? []).map((r) => ({ ...r, capabilities: parseCapabilities(r.capabilities) }));
}

export async function listPeople(): Promise<Person[]> {
  const body = await ok<{ people?: Person[] }>(await fetch(`${API}/v1/admin/access`, { headers: authHeaders() }));
  return (body.people ?? []).map((p) => ({ ...p, overrides: p.overrides ?? [], effective: parseCapabilities(p.effective) }));
}

export async function assignRole(userId: string, roleId: string): Promise<void> {
  await ok(await fetch(`${API}/v1/admin/users/${encodeURIComponent(userId)}/role`, {
    method: "PUT",
    headers: authHeaders({ "Content-Type": "application/json" }),
    body: JSON.stringify({ role_id: roleId }),
  }));
}

export async function saveOverrides(userId: string, overrides: Override[]): Promise<void> {
  await ok(await fetch(`${API}/v1/admin/users/${encodeURIComponent(userId)}/capabilities`, {
    method: "PUT",
    headers: authHeaders({ "Content-Type": "application/json" }),
    body: JSON.stringify({ overrides }),
  }));
}

export async function saveRole(role: { id?: string; name: string; description: string; capabilities: Capability[] }): Promise<Role> {
  const url = role.id ? `${API}/v1/admin/roles/${encodeURIComponent(role.id)}` : `${API}/v1/admin/roles`;
  return ok<Role>(await fetch(url, {
    method: role.id ? "PUT" : "POST",
    headers: authHeaders({ "Content-Type": "application/json" }),
    body: JSON.stringify({ name: role.name, description: role.description, capabilities: role.capabilities }),
  }));
}

export async function deleteRole(id: string): Promise<void> {
  await ok(await fetch(`${API}/v1/admin/roles/${encodeURIComponent(id)}`, { method: "DELETE", headers: authHeaders() }));
}

/** What a person may do in one graph ("" outside any graph): their role, then overrides everywhere, then for that graph. Mirrors authz.Effective. */
export function effective(roleCaps: readonly Capability[], overrides: readonly Override[], graphId = ""): Capability[] {
  const s = new Set<Capability>(roleCaps);
  const apply = (o: Override) => (o.granted ? s.add(o.capability) : s.delete(o.capability));
  overrides.filter((o) => !o.graph_id).forEach(apply);
  if (graphId) overrides.filter((o) => o.graph_id === graphId).forEach(apply);
  return ALL_CAPABILITIES.filter((c) => s.has(c));
}

/**
 * The overrides after one switch is flipped. A switch that matches what the person would have anyway (their role,
 * or their everywhere setting for a graph switch) stores nothing, so the list only ever holds real differences.
 */
export function toggle(roleCaps: readonly Capability[], overrides: readonly Override[], cap: Capability, on: boolean, graphId = ""): Override[] {
  const rest = overrides.filter((o) => !(o.capability === cap && (o.graph_id ?? "") === graphId));
  const baseline = graphId ? effective(roleCaps, rest.filter((o) => !o.graph_id)) : [...roleCaps];
  if (baseline.includes(cap) === on) return rest;
  return [...rest, graphId ? { capability: cap, granted: on, graph_id: graphId } : { capability: cap, granted: on }];
}

/** Where a switch's value comes from, for the label next to it. */
export function sourceOf(roleCaps: readonly Capability[], overrides: readonly Override[], cap: Capability, graphId = ""): "role" | "person" | "graph" {
  if (graphId && overrides.some((o) => o.capability === cap && o.graph_id === graphId)) return "graph";
  if (overrides.some((o) => o.capability === cap && !o.graph_id)) return "person";
  return "role";
}

/** "Voice only" or "Console", from what the person may do everywhere. */
export function accessKind(caps: readonly Capability[]): "Console" | "Voice only" {
  return needsConsole(caps) ? "Console" : "Voice only";
}
