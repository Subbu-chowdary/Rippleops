import type { ConflictRef } from "./api";

const STATES: Record<string, string> = {
  source_asserted: "Stated by the source",
  human_reviewed: "Reviewed by a person",
  human_verified: "Verified by a person",
  superseded: "Replaced",
  escalated: "Escalated",
};

export type SideDetail = { value: string; title?: string; docId?: string; state?: string; seenAt?: string; excerpt?: string };

/** One side of a conflict: the value, the document it came from (by name when known), its state and what it said. */
export function sideDetail(c: ConflictRef, i: number): SideDetail {
  const p = c.claims?.[i]?.properties ?? {};
  const str = (k: string) => (typeof p[k] === "string" && p[k] ? (p[k] as string) : undefined);
  const raw = c.values?.[i];
  return {
    value: raw === null || raw === undefined || raw === "" ? "(no value)" : typeof raw === "object" ? JSON.stringify(raw) : String(raw),
    title: str("doc_title"),
    docId: str("doc_id"),
    state: str("verification_state") ? STATES[str("verification_state")!] ?? str("verification_state") : undefined,
    seenAt: str("observed_at"),
    excerpt: str("text") ?? str("excerpt") ?? str("evidence"),
  };
}

export type Decision = { headline: string; kept: (0 | 1)[]; blocking: boolean; by?: string; at?: string; note?: string };

/** What was decided about a conflict, in plain words, and which values stand afterwards. */
export function decisionOf(c: ConflictRef): Decision | null {
  if (!c.resolution) return null;
  const a = sideDetail(c, 0).value;
  const b = sideDetail(c, 1).value;
  const base = { by: c.resolved_by, at: c.resolved_at, note: c.resolution_note };
  switch (c.resolution) {
    case "prefer_a":
      return { ...base, headline: `Preferred ${a}`, kept: [0], blocking: false };
    case "prefer_b":
      return { ...base, headline: `Preferred ${b}`, kept: [1], blocking: false };
    case "scope_both":
      return { ...base, headline: "Kept both values", kept: [0, 1], blocking: false };
    case "escalate":
      return { ...base, headline: "Escalated to the owner", kept: [0, 1], blocking: true };
  }
  return null;
}

/** Who decided: "You" for the signed-in person, otherwise a teammate (the id is only a tooltip: there is no name list). */
export function whoDecided(by: string | undefined, me: string | undefined): string {
  if (!by) return "Someone";
  return by === me ? "You" : "A teammate";
}

/** A conflict is open while it is unresolved; an escalated one stays open, so it keeps blocking work orders. */
export function isOpen(c: ConflictRef): boolean {
  return (c.status ?? "unresolved") === "unresolved";
}
