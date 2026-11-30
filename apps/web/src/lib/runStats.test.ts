import { describe, expect, it } from "vitest";
import type { AgentRun } from "./agents";
import { bucketRunsByDay, percentile, summarizeRuns } from "./runStats";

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

describe("runs per day", () => {
  const at = (iso: string, outcome = "answered") => run({ created_at: iso, outcome });
  it("is empty without dated runs", () => {
    expect(bucketRunsByDay([])).toEqual([]);
    expect(bucketRunsByDay([run({ created_at: "not a date" })])).toEqual([]);
  });
  it("groups outcomes, fills quiet days with zeros and ends on the newest run", () => {
    const days = bucketRunsByDay([at("2026-11-26T10:00:00"), at("2026-11-26T12:00:00", "refused"), at("2026-11-28T09:00:00", "error"), at("2026-11-28T10:00:00", "confirmed"), at("2026-11-28T11:00:00", "needs_confirm"), at("2026-11-28T11:30:00", "blocked")]);
    expect(days.map((d) => d.day)).toEqual(["2026-11-26", "2026-11-27", "2026-11-28"]);
    expect(days[0]).toMatchObject({ answered: 1, refused: 1, errors: 0, total: 2 });
    expect(days[1]).toMatchObject({ answered: 0, refused: 0, errors: 0, total: 0 });
    expect(days[2]).toMatchObject({ answered: 2, refused: 1, errors: 1, total: 4 });
  });
  it("keeps only the last 14 days and drops older runs", () => {
    const days = bucketRunsByDay([at("2026-11-01T10:00:00"), at("2026-11-30T10:00:00")]);
    expect(days).toHaveLength(14);
    expect(days[0].day).toBe("2026-11-17");
    expect(days.reduce((n, d) => n + d.total, 0)).toBe(1);
  });
  it("counts every run exactly once", () => {
    const runs = Array.from({ length: 25 }, (_, i) => at(`2026-11-${String(10 + (i % 5)).padStart(2, "0")}T08:00:00`, i % 3 === 0 ? "refused" : "answered"));
    expect(bucketRunsByDay(runs).reduce((n, d) => n + d.total, 0)).toBe(25);
  });
});
