import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { getClaimConflicts, resolveClaimConflict, type ClaimConflict } from "../lib/api";
import { describeConflict } from "../lib/askModel";
import { PageHeader } from "../components/PageHeader";
import { ErrorNotice } from "../components/ErrorNotice";

type Resolution = "prefer_a" | "prefer_b" | "scope_both" | "escalate";

export function Conflicts() {
  const [conflicts, setConflicts] = useState<ClaimConflict[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState<string | null>(null);

  async function refresh() {
    setLoading(true);
    try {
      const r = await getClaimConflicts();
      setConflicts(r.conflicts || []);
      setError(null);
    } catch (e) {
      setError(String(e));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    void refresh();
  }, []);

  async function onResolve(c: ClaimConflict, resolution: Resolution, chosen?: string) {
    const view = describeConflict(c);
    setBusy(c.conflict_id + resolution);
    setError(null);
    setNotice(null);
    try {
      await resolveClaimConflict({ conflict_id: c.conflict_id, resolution });
      if (resolution === "escalate") {
        setNotice(`Escalated ${view.subject} to its owner. It is still unresolved, so work orders for it stay blocked.`);
      } else if (resolution === "scope_both") {
        setNotice(`Kept both values for ${view.subject}. Work orders for it are no longer blocked by this conflict.`);
      } else {
        setNotice(`Preferred "${chosen}" for ${view.subject}. Work orders for it are no longer blocked by this conflict.`);
      }
      await refresh();
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(null);
    }
  }

  return (
    <div>
      <PageHeader
        crumbs={[
          { label: "Console", to: "/app" },
          { label: "Knowledge", to: "/app/knowledge/graph" },
          { label: "Conflicts" },
        ]}
        title="Claim conflicts"
        description="Sources that disagree stay visible until an operator resolves them. Nothing is merged silently, and unresolved conflicts block work-order confirmation."
      />

      {error && <ErrorNotice error={error} />}
      {notice && (
        <p role="status" className="mb-3 rounded-xl border border-ok/40 bg-ok/10 px-4 py-2 text-[13px] text-ok">
          {notice}
        </p>
      )}
      {loading && <p className="text-[13px] text-subtle">Loading…</p>}

      {!loading && !error && conflicts.length === 0 && (
        <p className="mb-4 text-[13px] text-muted">
          No unresolved conflicts. They appear here when two sources make contradicting claims about the same thing.
        </p>
      )}

      <section className="grid gap-4">
        {conflicts.map((c) => {
          const v = describeConflict(c);
          return (
            <article key={c.conflict_id} className="rounded-2xl border border-line bg-surface p-4 shadow-sm">
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div>
                  <p className={`text-[11px] font-bold uppercase tracking-wider ${v.escalated ? "text-blue-soft" : "text-warn"}`}>
                    {v.escalated ? "Escalated: still blocking work orders" : "Unresolved: blocking work orders"}
                  </p>
                  <h2 className="mt-1 font-display text-[17px] font-semibold text-fg">
                    {v.subject}
                    {v.predicate ? ` · ${v.predicate}` : ""}
                  </h2>
                </div>
                <span className="font-mono text-[11px] text-subtle">{v.id}</span>
              </div>
              <div className="mt-4 grid gap-3 sm:grid-cols-2">
                {v.sides.map((side, i) => (
                  <div key={i} className="rounded-xl border border-line bg-fg/[0.03] p-3">
                    <p className="text-[11px] font-bold uppercase tracking-wider text-subtle">{side.source ?? `Source ${i + 1}`}</p>
                    <p className="mt-1 text-[15px] font-medium text-fg">{side.value}</p>
                    <button
                      type="button"
                      disabled={!!busy}
                      onClick={() => void onResolve(c, i === 0 ? "prefer_a" : "prefer_b", side.value)}
                      className="pressable touch mt-2 rounded-lg bg-blue px-3 py-1 text-[13px] font-semibold text-on-accent disabled:opacity-40"
                    >
                      Prefer this
                    </button>
                  </div>
                ))}
              </div>
              <div className="mt-3 flex flex-wrap gap-2">
                <button
                  type="button"
                  disabled={!!busy}
                  onClick={() => void onResolve(c, "scope_both")}
                  className="pressable touch rounded-lg border border-line px-3 py-1 text-[13px] font-semibold text-muted hover:bg-fg/[0.06] disabled:opacity-40"
                >
                  Keep both (reviewed)
                </button>
                <button
                  type="button"
                  disabled={!!busy || v.escalated}
                  onClick={() => void onResolve(c, "escalate")}
                  className="pressable touch rounded-lg border border-line px-3 py-1 text-[13px] font-semibold text-muted hover:bg-fg/[0.06] disabled:opacity-40"
                >
                  {v.escalated ? "Escalated" : "Escalate to owner"}
                </button>
                <Link
                  to="/app/knowledge/graph"
                  className="pressable touch inline-flex items-center rounded-lg border border-line px-3 py-1 text-[13px] font-semibold text-muted hover:bg-fg/[0.06]"
                >
                  Inspect in Graph
                </Link>
              </div>
            </article>
          );
        })}
      </section>
    </div>
  );
}
