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

export type DayBucket = { day: string; answered: number; refused: number; errors: number; total: number };

const dayKey = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;

/**
 * Runs per local day, ending on the day of the newest run and reaching back at most `maxDays` days. Days with no
 * runs are included as zeros so the gaps show. Outcomes fold into three groups: answered (answered, confirmed,
 * waiting for a confirm), refused (refused, blocked) and errors.
 */
export function bucketRunsByDay(runs: AgentRun[], maxDays = 14): DayBucket[] {
  const dated = runs.map((r) => ({ r, t: new Date(r.created_at) })).filter((x) => !Number.isNaN(x.t.getTime()));
  if (dated.length === 0) return [];
  const newest = new Date(Math.max(...dated.map((x) => x.t.getTime())));
  const oldest = new Date(Math.min(...dated.map((x) => x.t.getTime())));
  const end = new Date(newest.getFullYear(), newest.getMonth(), newest.getDate());
  let start = new Date(oldest.getFullYear(), oldest.getMonth(), oldest.getDate());
  const floor = new Date(end);
  floor.setDate(floor.getDate() - (maxDays - 1));
  if (start < floor) start = floor;

  const buckets = new Map<string, DayBucket>();
  for (const d = new Date(start); d <= end; d.setDate(d.getDate() + 1)) {
    const k = dayKey(d);
    buckets.set(k, { day: k, answered: 0, refused: 0, errors: 0, total: 0 });
  }
  for (const { r, t } of dated) {
    const b = buckets.get(dayKey(t));
    if (!b) continue; // older than the window
    if (r.outcome === "refused" || r.outcome === "blocked") b.refused++;
    else if (r.outcome === "error") b.errors++;
    else b.answered++;
    b.total++;
  }
  return [...buckets.values()];
}
