import { describe, expect, it } from "vitest";
import type { AgentRun } from "./agents";
import { percentile, summarizeRuns } from "./runStats";

const run = (o: Partial<AgentRun>): AgentRun => ({ id: 1, channel: "text", question: "q", answer: "a", intent: "", tools_used: [], latency_ms: 100, outcome: "answered", created_at: "2026-11-29T10:00:00Z", ...o });

describe("run statistics", () => {
  it("handles no runs", () => {
    expect(summarizeRuns([])).toMatchObject({ total: 0, refusalRate: 0, errorRate: 0, p50: 0, p95: 0, tools: [] });
  });
  it("counts outcomes and rates", () => {
    const s = summarizeRuns([run({}), run({ outcome: "confirmed" }), run({ outcome: "refused" }), run({ outcome: "blocked" }), run({ outcome: "error" }), run({ outcome: "needs_confirm" })]);
    expect(s).toMatchObject({ total: 6, answered: 2, refused: 2, errors: 1, needsConfirm: 1 });
    expect(s.refusalRate).toBeCloseTo(2 / 6);
    expect(s.errorRate).toBeCloseTo(1 / 6);
  });
  it("uses nearest-rank percentiles and ignores bad latencies", () => {
    expect(percentile([10, 20, 30, 40, 50, 60, 70, 80, 90, 100], 50)).toBe(50);
    expect(percentile([10, 20, 30, 40, 50, 60, 70, 80, 90, 100], 95)).toBe(100);
    expect(summarizeRuns([run({ latency_ms: 10 }), run({ latency_ms: NaN }), run({ latency_ms: 30 })]).p50).toBe(10);
  });
  it("ranks tools by use, then name", () => {
    const s = summarizeRuns([run({ tools_used: ["search_knowledge", "check_inventory"] }), run({ tools_used: ["search_knowledge"] }), run({ tools_used: ["capture_fix"] })]);
    expect(s.tools.map((t) => `${t.name}:${t.count}`)).toEqual(["search_knowledge:2", "capture_fix:1", "check_inventory:1"]);
  });
});
