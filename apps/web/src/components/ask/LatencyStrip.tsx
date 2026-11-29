import type { Turn } from "../../lib/api";
import { latencySegments, turnTotalMs } from "../../lib/askModel";

const COLORS: Record<string, string> = {
  intent: "var(--kind-ticket)",
  retrieve: "var(--blue-soft)",
  speak: "var(--kind-part)",
  other: "var(--subtle)",
};

export function LatencyStrip({ turn }: { turn: Turn }) {
  const segs = latencySegments(turn);
  const total = turnTotalMs(turn);
  const ranker = turn.evidence?.ranker;
  return (
    <div className="space-y-1.5 text-[11px] text-muted">
      <div className="flex h-1.5 overflow-hidden rounded-full bg-fg/10" aria-hidden>
        {segs.map((s) => (
          <div key={s.key} style={{ width: `${(s.ms / total) * 100}%`, background: COLORS[s.key] }} />
        ))}
      </div>
      <ul className="flex flex-wrap items-center gap-x-3 gap-y-1">
        {segs.map((s) => (
          <li key={s.key} className="flex items-center gap-1.5">
            <span aria-hidden className="h-2 w-2 rounded-full" style={{ background: COLORS[s.key] }} />
            {s.label} <span className="font-mono text-fg">{s.ms} ms</span>
          </li>
        ))}
        <li className="font-semibold text-fg">
          Total <span className="font-mono">{total} ms</span>
        </li>
        {turn.cache_hit && <li className="rounded-full bg-ok/15 px-2 py-0.5 text-ok">cache hit</li>}
        {ranker && <li className="rounded-full bg-fg/[0.06] px-2 py-0.5">ranker: {ranker}</li>}
      </ul>
    </div>
  );
}
