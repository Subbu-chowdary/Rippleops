import { useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { getRelationshipSummary, type RelationshipGroup } from "../lib/api";
import { filterTypes } from "../lib/relationshipFlow";
import { ErrorNotice } from "../components/ErrorNotice";
import { RelationshipFlow, groupKey, kindColor } from "../components/graph/RelationshipFlow";
import { Button, EmptyState, Skeleton, cx } from "../components/ui";

type Mode = "flow" | "chord";

/** How the kinds of things in the organisation relate to each other, over the whole graph (not just a sample). */
export function Relationships() {
  const [groups, setGroups] = useState<RelationshipGroup[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [mode, setMode] = useState<Mode>("flow");
  const [hidden, setHidden] = useState<Set<string>>(new Set());
  const [active, setActive] = useState<string | null>(null);

  useEffect(() => {
    getRelationshipSummary().then((r) => setGroups(r.groups ?? [])).catch((e) => {
      setError(String(e));
      setGroups([]);
    });
  }, []);

  const types = useMemo(() => [...new Set((groups ?? []).map((g) => g.type))].sort(), [groups]);
  const shown = useMemo(() => filterTypes(groups ?? [], hidden), [groups, hidden]);
  const total = shown.reduce((s, g) => s + g.count, 0);
  const toggle = (t: string) =>
    setHidden((h) => {
      const n = new Set(h);
      if (n.has(t)) n.delete(t);
      else n.add(t);
      return n;
    });

  return (
    <div className="flex h-[calc(100dvh-7.5rem)] min-h-0 flex-col sm:h-[calc(100dvh-3.5rem)]" data-testid="relationships">
      <div className="flex flex-wrap items-center gap-3 border-b border-line px-4 py-3 md:px-6">
        <h1 className="mr-2 text-lg font-semibold text-fg">Relationships</h1>
        <p className="min-w-0 flex-1 basis-64 text-sm text-muted">How kinds of things relate across the whole graph. Band width is the number of relationships.</p>
        <div role="radiogroup" aria-label="View" className="grid grid-cols-2 gap-0.5 rounded-md bg-fg/[0.06] p-0.5 text-sm">
          {(["flow", "chord"] as const).map((m) => (
            <button key={m} type="button" role="radio" aria-checked={mode === m} onClick={() => setMode(m)} className={cx("touch rounded-[4px] px-3 font-semibold capitalize", mode === m ? "bg-surface text-fg shadow-sm" : "text-muted hover:text-fg")}>
              {m}
            </button>
          ))}
        </div>
      </div>

      {types.length > 0 && (
        <ul aria-label="Show relationship types" className="flex flex-wrap gap-1.5 border-b border-line px-4 py-2 md:px-6">
          {types.map((t) => (
            <li key={t}>
              <button type="button" aria-pressed={!hidden.has(t)} onClick={() => toggle(t)} className={cx("pressable inline-flex min-h-8 items-center rounded-full border border-line px-3 font-mono text-xs", hidden.has(t) ? "text-subtle line-through" : "text-fg")}>
                {t}
              </button>
            </li>
          ))}
        </ul>
      )}

      {error && <ErrorNotice error={error} className="m-4" />}

      <div className="flex min-h-0 flex-1 flex-col lg:flex-row">
        <div className="min-h-[360px] min-w-0 flex-1">
          {groups === null ? (
            <Skeleton className="h-full w-full" />
          ) : groups.length === 0 ? (
            <EmptyState title="No relationships yet" description="Connect a source and RippleOps builds the graph from it." action={<Link to="/app/knowledge/connectors" className="pressable touch inline-flex items-center rounded-md bg-primary px-5 text-sm font-semibold text-on-primary">Connect a source</Link>} />
          ) : shown.length === 0 ? (
            <EmptyState title="Every type is hidden" action={<Button onClick={() => setHidden(new Set())}>Show all</Button>} />
          ) : (
            <RelationshipFlow groups={shown} mode={mode} active={active} onActive={setActive} />
          )}
        </div>

        <aside aria-label="Relationship groups" className="max-h-[40vh] shrink-0 overflow-y-auto border-t border-line bg-surface lg:max-h-none lg:w-[380px] lg:border-l lg:border-t-0">
          <table className="w-full text-left text-sm">
            <caption className="sr-only">Relationship groups and their counts</caption>
            <thead>
              <tr className="border-b border-line text-xs uppercase tracking-wide text-subtle">
                <th scope="col" className="px-4 py-2 font-semibold">Relationship</th>
                <th scope="col" className="px-4 py-2 text-right font-semibold">Count</th>
              </tr>
            </thead>
            <tbody>
              {shown.map((g) => {
                const key = groupKey(g);
                return (
                  <tr key={key} onPointerEnter={() => setActive(key)} onPointerLeave={() => setActive(null)} className={cx("border-b border-line last:border-0", active === key && "bg-blue/10")}>
                    <td className="px-4 py-2">
                      <span className="flex flex-wrap items-center gap-x-1.5 gap-y-0.5">
                        <span aria-hidden className="h-2.5 w-2.5 rounded-full" style={{ background: kindColor(g.source_kind) }} />
                        <span className="text-fg">{g.source_kind}</span>
                        <span className="font-mono text-xs text-subtle">{g.type}</span>
                        <span aria-hidden className="h-2.5 w-2.5 rounded-full" style={{ background: kindColor(g.target_kind) }} />
                        <span className="text-fg">{g.target_kind}</span>
                      </span>
                    </td>
                    <td className="px-4 py-2 text-right tabular-nums text-fg">{g.count}</td>
                  </tr>
                );
              })}
            </tbody>
            {shown.length > 0 && (
              <tfoot>
                <tr className="border-t border-line text-xs text-muted">
                  <th scope="row" className="px-4 py-2 text-left font-semibold">Total</th>
                  <td className="px-4 py-2 text-right tabular-nums">{total}</td>
                </tr>
              </tfoot>
            )}
          </table>
        </aside>
      </div>
    </div>
  );
}
