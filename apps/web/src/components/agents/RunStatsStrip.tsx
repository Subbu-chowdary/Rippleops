import { summarizeRuns } from "../../lib/runStats";
import type { AgentRun } from "../../lib/agents";

const pct = (n: number) => `${Math.round(n * 100)}%`;

/** Headline numbers for the runs below, so a change in behaviour shows up before anyone reads rows. */
export function RunStatsStrip({ runs }: { runs: AgentRun[] }) {
  if (runs.length === 0) return null;
  const s = summarizeRuns(runs);
  const items = [
    { label: "Runs", value: String(s.total) },
    { label: "Refused", value: pct(s.refusalRate) },
    { label: "Errors", value: pct(s.errorRate) },
    { label: "Median time", value: `${s.p50} ms` },
    { label: "Slowest 5%", value: `${s.p95} ms` },
  ];
  return (
    <section aria-label="Run summary" className="space-y-2">
      <dl className="grid grid-cols-[repeat(auto-fit,minmax(104px,1fr))] gap-2">
        {items.map((i) => (
          <div key={i.label} className="rounded-md border border-line p-3">
            <dt className="text-xs text-subtle">{i.label}</dt>
            <dd className="whitespace-nowrap text-lg font-semibold tabular-nums text-fg">{i.value}</dd>
          </div>
        ))}
      </dl>
      <p className="text-xs text-subtle">
        Based on the {s.total} most recent runs shown below.
        {s.tools.length > 0 && <> Tools used: {s.tools.map((t) => `${t.name} (${t.count})`).join(", ")}.</>}
      </p>
    </section>
  );
}
