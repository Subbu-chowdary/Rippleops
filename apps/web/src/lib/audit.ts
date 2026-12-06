import { API, authHeaders } from "./api";

export type AuditEvent = {
  id: number;
  user_id?: string;
  action: string;
  detail?: Record<string, string>;
  created_at: string;
};

/** Newest first. `before` continues from an earlier page (the server gives next_before). */
export async function listAudit(before?: number, limit = 50): Promise<{ events: AuditEvent[]; nextBefore?: number }> {
  const q = new URLSearchParams({ limit: String(limit) });
  if (before) q.set("before", String(before));
  const r = await fetch(`${API}/api/audit-events?${q}`, { headers: authHeaders() });
  if (!r.ok) throw new Error((await r.text()) || `audit trail unavailable (${r.status})`);
  const body = (await r.json()) as { events?: AuditEvent[]; next_before?: number };
  return { events: body.events ?? [], nextBefore: body.next_before || undefined };
}

/** Downloads the last 90 days as CSV (the request carries the sign-in, so a plain link would not work). */
export async function downloadAuditCsv(): Promise<void> {
  const r = await fetch(`${API}/api/audit-events/export`, { headers: authHeaders() });
  if (!r.ok) throw new Error((await r.text()) || `export failed (${r.status})`);
  const url = URL.createObjectURL(await r.blob());
  const a = document.createElement("a");
  a.href = url;
  a.download = "rippleops-audit.csv";
  a.click();
  URL.revokeObjectURL(url);
}

const LABELS: Record<string, string> = {
  "auth.login": "Signed in",
  "auth.lockout": "Account locked after failed sign-ins",
  "user.register": "Joined",
  "invite.create": "Created an invite",
  "graph.create": "Created a graph",
  "graph.delete": "Deleted a graph",
  "graph.member.set": "Changed a graph member",
  "graph.member.remove": "Removed a graph member",
  "agent.create": "Created an agent",
  "agent.update": "Edited an agent",
  "agent.publish": "Published an agent",
  "agent.unpublish": "Unpublished an agent",
  "agent.delete": "Deleted an agent",
  "apikey.create": "Created an API key",
  "apikey.revoke": "Revoked an API key",
  "ingest.requeue": "Requeued an ingest job",
  "role.create": "Created a role",
  "role.update": "Edited a role",
  "role.delete": "Deleted a role",
  "member.role.set": "Changed someone's role",
  "member.capabilities.set": "Changed someone's access",
};

/** A plain sentence for an action; unknown actions fall back to their code so nothing is hidden. */
export function describeAction(action: string): string {
  return LABELS[action] ?? action;
}
