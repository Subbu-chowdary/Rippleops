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

export type ActivityFilters = { q: string; group: ActivityFilter; machine: string; assignee: string; from: string; to: string };

export const NO_FILTERS: ActivityFilters = { q: "", group: "all", machine: "", assignee: "", from: "", to: "" };

/** How many filters narrow the list (the status tabs are not counted: they are always visible). */
export function narrowing(f: ActivityFilters): number {
  return [f.q.trim(), f.machine, f.assignee, f.from, f.to].filter(Boolean).length;
}
