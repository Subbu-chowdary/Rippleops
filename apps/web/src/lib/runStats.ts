import type { AgentRun } from "./agents";

export type RunStats = {
  total: number;
  answered: number;
  refused: number;
  errors: number;
  needsConfirm: number;
  /** share of runs, 0..1 */
  refusalRate: number;
  errorRate: number;
  p50: number;
  p95: number;
  tools: { name: string; count: number }[];
};

/** Nearest-rank percentile over unsorted numbers; 0 for no data. */
export function percentile(values: number[], p: number): number {
  if (values.length === 0) return 0;
  const s = [...values].sort((a, b) => a - b);
  const rank = Math.ceil((p / 100) * s.length);
  return s[Math.min(s.length - 1, Math.max(0, rank - 1))];
}

/** Summary of the runs the console loaded (the most recent ones), not of all time. */
export function summarizeRuns(runs: AgentRun[]): RunStats {
  const count = (o: string) => runs.filter((r) => r.outcome === o).length;
  const refused = count("refused") + count("blocked");
  const errors = count("error");
  const tools = new Map<string, number>();
  for (const r of runs) for (const t of r.tools_used ?? []) tools.set(t, (tools.get(t) ?? 0) + 1);
  const lat = runs.map((r) => r.latency_ms).filter((n) => Number.isFinite(n) && n >= 0);
  return {
    total: runs.length,
    answered: count("answered") + count("confirmed"),
    refused,
    errors,
    needsConfirm: count("needs_confirm"),
    refusalRate: runs.length ? refused / runs.length : 0,
    errorRate: runs.length ? errors / runs.length : 0,
    p50: percentile(lat, 50),
    p95: percentile(lat, 95),
    tools: [...tools].map(([name, c]) => ({ name, count: c })).sort((a, b) => b.count - a.count || a.name.localeCompare(b.name)),
  };
}
