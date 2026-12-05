import { describe, expect, it } from "vitest";
import type { Capability } from "./capabilities";
import { attentionItems, canSeeSignals } from "./overview";

const all = () => true;
const only = (...caps: Capability[]) => (c: Capability) => caps.includes(c);

describe("overview", () => {
  it("lists only what has something in it, failures before disagreements", () => {
    const items = attentionItems({ conflicts: 2, awaiting: 1, failedOrders: 3, brokenSources: 0, failedIngest: undefined }, all);
    expect(items.map((i) => i.id)).toEqual(["failed-orders", "conflicts", "awaiting"]);
    expect(items[0]).toMatchObject({ label: "3 work orders failed", tone: "danger", to: "/app/actions" });
    expect(items[2].label).toBe("A work order awaits confirmation");
  });

  it("leaves out what the person may not act on", () => {
    const signals = { conflicts: 1, awaiting: 1, failedOrders: 1, brokenSources: 1, failedIngest: 1 };
    expect(attentionItems(signals, only("conflicts_review")).map((i) => i.id)).toEqual(["conflicts"]);
    expect(attentionItems(signals, only("activity_view", "sources_manage")).map((i) => i.id)).toEqual(["failed-orders", "broken-sources", "failed-ingest", "awaiting"]);
    expect(attentionItems(signals, only("ask"))).toEqual([]);
  });

  it("does not turn something unread into good news", () => {
    expect(attentionItems({}, all)).toEqual([]);
    expect(canSeeSignals(only("knowledge_explore"))).toBe(false);
    expect(canSeeSignals(only("conflicts_review"))).toBe(true);
  });
});
