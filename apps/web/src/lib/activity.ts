import type { ProposalRow } from "./api";
import type { Tone } from "./connectorStatus";

export type ActivityFilter = "all" | "awaiting" | "done" | "attention";

/** Plain words for the action service's status codes. */
export function describeStatus(p: Pick<ProposalRow, "status" | "confirmed">): { label: string; tone: Tone; group: Exclude<ActivityFilter, "all"> } {
  switch (p.status) {
    case "SUCCEEDED":
      return { label: "Created", tone: "ok", group: "done" };
    case "EXECUTING":
      return { label: "Creating", tone: "info", group: "awaiting" };
    case "FAILED":
      return { label: "Failed", tone: "danger", group: "attention" };
    case "UNKNOWN_OUTCOME":
      return { label: "Check outcome", tone: "warn", group: "attention" };
    case "COMPENSATION_REQUIRED":
      return { label: "Needs undo", tone: "warn", group: "attention" };
    default:
      return { label: p.confirmed ? "Confirmed" : "Awaiting confirmation", tone: "neutral", group: "awaiting" };
  }
}

export function filterActivity(rows: ProposalRow[], filter: ActivityFilter, term: string): ProposalRow[] {
  const t = term.trim().toLowerCase();
  return rows.filter((r) => {
    if (filter !== "all" && describeStatus(r).group !== filter) return false;
    if (!t) return true;
    return [r.id, r.machine_code, r.assignee, r.description, r.external_id].some((v) => (v ?? "").toLowerCase().includes(t));
  });
}

export function countByFilter(rows: ProposalRow[]): Record<ActivityFilter, number> {
  const out: Record<ActivityFilter, number> = { all: rows.length, awaiting: 0, done: 0, attention: 0 };
  for (const r of rows) out[describeStatus(r).group]++;
  return out;
}
