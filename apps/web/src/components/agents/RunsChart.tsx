import { useEffect, useRef, useState } from "react";
import type { AgentRun } from "../../lib/agents";
import { bucketRunsByDay, type DayBucket } from "../../lib/runStats";
import { Button } from "../ui";

const SERIES = [
  { key: "answered", label: "Answered", color: "var(--chart-answered)" },
  { key: "refused", label: "Refused", color: "var(--chart-refused)" },
  { key: "errors", label: "Errors", color: "var(--chart-error)" },
] as const;

const H = 200;
const M = { top: 44, right: 8, bottom: 26, left: 34 }; // the band above the plot holds the readout, so it never covers a column
const MAX_BAR = 24; // columns never fill their slot
const GAP = 2; // surface gap between stacked segments
const RADIUS = 4; // rounded data end, square at the baseline

const dayLabel = (iso: string) => {
  const [y, m, d] = iso.split("-").map(Number);
  return new Date(y, m - 1, d).toLocaleDateString(undefined, { month: "short", day: "numeric" });
};

/** A round-topped column segment: square at the baseline, rounded at the data end when it is the top one. */
function segmentPath(x: number, y: number, w: number, h: number, roundTop: boolean): string {
  const r = roundTop ? Math.min(RADIUS, h / 2, w / 2) : 0;
  return `M${x},${y + h} L${x},${y + r} Q${x},${y} ${x + r},${y} L${x + w - r},${y} Q${x + w},${y} ${x + w},${y + r} L${x + w},${y + h} Z`;
}

function niceMax(n: number): number {
  if (n <= 4) return Math.max(n, 1);
  const pow = 10 ** Math.floor(Math.log10(n));
  for (const m of [1, 2, 2.5, 5, 10]) if (m * pow >= n) return m * pow;
  return n;
}

function summary(b: DayBucket): string {
  const parts = [`${b.answered} answered`, `${b.refused} refused`, `${b.errors} ${b.errors === 1 ? "error" : "errors"}`];
  return `${dayLabel(b.day)}: ${b.total} ${b.total === 1 ? "run" : "runs"} (${parts.join(", ")})`;
}

/**
 * Runs per day, stacked by outcome (the last 14 days of the loaded runs). A table of the same numbers is one click
 * away, and every column can be reached with the keyboard, so nothing depends on hovering or on colour alone.
 */
export function RunsChart({ runs }: { runs: AgentRun[] }) {
  const days = bucketRunsByDay(runs);
  const box = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(560);
  const [active, setActive] = useState<number | null>(null);
  const [asTable, setAsTable] = useState(false);

  useEffect(() => {
    const el = box.current;
    if (!el) return;
    const read = () => setWidth(Math.max(280, Math.floor(el.clientWidth)));
    read();
    if (typeof ResizeObserver === "undefined") return;
    const ro = new ResizeObserver(read);
    ro.observe(el);
    return () => ro.disconnect();
  }, [asTable, days.length]);

  if (days.length === 0) return null;

  const totals = SERIES.map((s) => ({ ...s, sum: days.reduce((n, d) => n + d[s.key], 0) }));
  const maxTotal = Math.max(...days.map((d) => d.total));
  const top = niceMax(maxTotal);
  const innerW = width - M.left - M.right;
  const innerH = H - M.top - M.bottom;
  const slot = innerW / days.length;
  const bar = Math.min(MAX_BAR, slot * 0.6);
  const y = (v: number) => M.top + innerH - (v / top) * innerH;
  const ticks = top <= 4 ? Array.from({ length: top + 1 }, (_, i) => i) : [0, top / 2, top];
  const every = Math.max(1, Math.ceil(days.length / Math.max(2, Math.floor(innerW / 64))));
  const last = days.length - 1;
  const act = active !== null ? days[active] : null;
  return (
    <section aria-label="Runs per day" className="space-y-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-sm font-semibold text-fg">Runs per day</h3>
        <Button variant="ghost" aria-pressed={asTable} onClick={() => setAsTable((v) => !v)}>
          {asTable ? "Show chart" : "Show as table"}
        </Button>
      </div>
      <ul aria-label="Legend" className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted">
        {totals.map((s) => (
          <li key={s.key} className="flex items-center gap-1.5">
            <span aria-hidden className="inline-block h-2.5 w-2.5 rounded-[2px]" style={{ background: s.color }} />
            {s.label} <span className="tabular-nums text-subtle">{s.sum}</span>
          </li>
        ))}
      </ul>

      {asTable ? (
        <div className="overflow-x-auto rounded-md border border-line">
          <table className="w-full text-sm">
            <caption className="sr-only">Runs per day by outcome</caption>
            <thead>
              <tr className="border-b border-line text-left text-xs text-subtle">
                <th scope="col" className="px-3 py-2 font-medium">Day</th>
                <th scope="col" className="px-3 py-2 text-right font-medium">Answered</th>
                <th scope="col" className="px-3 py-2 text-right font-medium">Refused</th>
                <th scope="col" className="px-3 py-2 text-right font-medium">Errors</th>
                <th scope="col" className="px-3 py-2 text-right font-medium">Total</th>
              </tr>
            </thead>
            <tbody>
              {[...days].reverse().map((d) => (
                <tr key={d.day} className="border-b border-line last:border-0">
                  <th scope="row" className="px-3 py-1.5 text-left font-normal text-fg">{dayLabel(d.day)}</th>
                  <td className="px-3 py-1.5 text-right tabular-nums">{d.answered}</td>
                  <td className="px-3 py-1.5 text-right tabular-nums">{d.refused}</td>
                  <td className="px-3 py-1.5 text-right tabular-nums">{d.errors}</td>
                  <td className="px-3 py-1.5 text-right tabular-nums text-fg">{d.total}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <div ref={box} className="relative w-full" onPointerLeave={() => setActive(null)}>
          <svg width={width} height={H} role="group" aria-label={`Runs per day, ${days.length} days, most ${maxTotal} in a day`} className="block">
            {ticks.map((t) => (
              <g key={t}>
                <line x1={M.left} x2={width - M.right} y1={y(t)} y2={y(t)} stroke="var(--line)" strokeWidth={1} />
                <text x={M.left - 6} y={y(t) + 4} textAnchor="end" fontSize={12} style={{ fill: "var(--subtle)" }} className="tabular-nums">
                  {t}
                </text>
              </g>
            ))}
            {days.map((d, i) => {
              const cx = M.left + slot * i + slot / 2;
              const x = cx - bar / 2;
              let acc = 0;
              const present = SERIES.filter((s) => d[s.key] > 0);
              return (
                <g key={d.day} opacity={active === null || active === i ? 1 : 0.55}>
                  {present.map((s, k) => {
                    const v = d[s.key];
                    const yTop = y(acc + v);
                    const h = y(acc) - yTop - (k > 0 ? GAP : 0);
                    const out = <path key={s.key} d={segmentPath(x, yTop, bar, Math.max(h, 1), k === present.length - 1)} fill={s.color} />;
                    acc += v;
                    return out;
                  })}
                  {i === last && d.total > 0 && (
                    <text x={cx} y={y(d.total) - 6} textAnchor="middle" fontSize={12} style={{ fill: "var(--fg)" }} className="font-semibold tabular-nums">
                      {d.total}
                    </text>
                  )}
                  {(i % every === 0 || i === last) && (
                    <text x={cx} y={H - 8} textAnchor="middle" fontSize={12} style={{ fill: "var(--subtle)" }}>
                      {dayLabel(d.day)}
                    </text>
                  )}
                </g>
              );
            })}
            <line x1={M.left} x2={width - M.right} y1={y(0)} y2={y(0)} stroke="var(--line-strong)" strokeWidth={1} />
            {days.map((d, i) => (
              <rect
                key={`hit-${d.day}`}
                x={M.left + slot * i}
                y={M.top}
                width={slot}
                height={innerH}
                fill="transparent"
                role="img"
                aria-label={summary(d)}
                tabIndex={0}
                onPointerEnter={() => setActive(i)}
                onPointerMove={() => setActive(i)}
                onFocus={() => setActive(i)}
                onBlur={() => setActive(null)}
                className="outline-none focus-visible:stroke-[var(--blue-soft)]"
                strokeWidth={2}
              />
            ))}
          </svg>
          {act && (
            <div
              role="status"
              className="pointer-events-none absolute left-0 top-0 flex max-w-full flex-wrap items-center gap-x-3 gap-y-0.5 rounded-md border border-line bg-surface px-2 py-1 text-xs shadow-[var(--shadow-pop)]"
              style={{ left: Math.min(Math.max(M.left + slot * (active ?? 0) + slot / 2 - 130, 0), Math.max(0, width - 270)) }}
            >
              <span className="text-muted">{dayLabel(act.day)}</span>
              {SERIES.map((s) => (
                <span key={s.key} className="flex items-center gap-1">
                  <span aria-hidden className="inline-block h-0.5 w-3" style={{ background: s.color }} />
                  <span className="font-semibold tabular-nums text-fg">{act[s.key]}</span>
                  <span className="text-muted">{s.key === "errors" && act[s.key] === 1 ? "error" : s.label.toLowerCase()}</span>
                </span>
              ))}
            </div>
          )}
        </div>
      )}
      <p className="text-xs text-subtle">The last {days.length} {days.length === 1 ? "day" : "days"} of the runs loaded below.</p>
    </section>
  );
}
