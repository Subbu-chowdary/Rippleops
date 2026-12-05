import type { Capability } from "./capabilities";

export type Signals = {
  /** Each is undefined when the person may not see it or it could not be read: it is then left out, never shown as zero. */
  conflicts?: number;
  awaiting?: number;
  failedOrders?: number;
  brokenSources?: number;
  failedIngest?: number;
};

export type AttentionItem = { id: string; label: string; count: number; to: string; tone: "warn" | "danger" };

/** What needs a person, most urgent first. Only things with something in them, only what they may act on. */
export function attentionItems(s: Signals, can: (c: Capability) => boolean): AttentionItem[] {
  const out: AttentionItem[] = [];
  const add = (id: string, count: number | undefined, one: string, many: string, to: string, tone: AttentionItem["tone"], cap: Capability) => {
    if (count && count > 0 && can(cap)) out.push({ id, label: count === 1 ? one : many.replace("{n}", String(count)), count, to, tone });
  };
  add("failed-orders", s.failedOrders, "A work order failed", "{n} work orders failed", "/app/actions", "danger", "activity_view");
  add("broken-sources", s.brokenSources, "A source needs attention", "{n} sources need attention", "/app/knowledge/connectors", "danger", "sources_manage");
  add("failed-ingest", s.failedIngest, "Some ingest work failed", "{n} pieces of ingest work failed", "/app/knowledge/runs", "danger", "sources_manage");
  add("conflicts", s.conflicts, "Two sources disagree", "{n} conflicts between sources", "/app/knowledge/conflicts", "warn", "conflicts_review");
  add("awaiting", s.awaiting, "A work order awaits confirmation", "{n} work orders await confirmation", "/app/actions", "warn", "activity_view");
  return out;
}

/** Whether the person can see any signal at all, so a person who can see none is not told "all clear". */
export function canSeeSignals(can: (c: Capability) => boolean): boolean {
  return can("activity_view") || can("conflicts_review") || can("sources_manage");
}
