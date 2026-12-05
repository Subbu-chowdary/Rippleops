import type { Turn } from "../../lib/api";
import { latencySegments, turnTotalMs } from "../../lib/askModel";

const COLORS: Record<string, string> = {
  intent: "var(--kind-ticket)",
  retrieve: "var(--blue-soft)",
  speak: "var(--kind-part)",
  model: "var(--blue)",
  other: "var(--subtle)",
};

function seconds(ms: number): string {
  return ms < 1000 ? `${ms} ms` : `${(ms / 1000).toFixed(1)} s`;
}

/** "Took 2.2 s", quietly; the breakdown (understand, retrieve, Gemini, other) opens on request. */
export function LatencyStrip({ turn }: { turn: Turn }) {
  const segs = latencySegments(turn);
  const total = turnTotalMs(turn);
  const ranker = turn.evidence?.ranker;
  if (total <= 0) return null;
  return (
    <details className="group text-xs text-subtle">
      <summary className="pressable inline-flex min-h-8 cursor-pointer list-none items-center gap-1 rounded-md px-2 hover:bg-fg/[0.05] hover:text-fg">
        Took <span className="font-mono tabular-nums text-fg">{seconds(total)}</span>
      </summary>
      <div className="mt-2 w-64 space-y-1.5 rounded-lg border border-line bg-surface p-3 text-muted">
        <div className="flex h-1.5 overflow-hidden rounded-full bg-fg/10" aria-hidden>
          {segs.map((s) => (
            <div key={s.key} style={{ width: `${(s.ms / total) * 100}%`, background: COLORS[s.key] ?? "var(--subtle)" }} />
          ))}
        </div>
        <ul className="space-y-0.5">
          {segs.map((s) => (
            <li key={s.key} className="flex items-center gap-1.5">
              <span aria-hidden className="h-2 w-2 rounded-full" style={{ background: COLORS[s.key] ?? "var(--subtle)" }} />
              <span className="flex-1">{s.label}</span>
              <span className="font-mono tabular-nums text-fg">{s.ms} ms</span>
            </li>
          ))}
          <li className="flex justify-between border-t border-line pt-1 font-semibold text-fg">
            Total <span className="font-mono tabular-nums">{total} ms</span>
          </li>
        </ul>
        {(turn.cache_hit || ranker) && (
          <p>
            {turn.cache_hit ? "From cache. " : ""}
            {ranker ? `Ranker: ${ranker}.` : ""}
          </p>
        )}
      </div>
    </details>
  );
}
