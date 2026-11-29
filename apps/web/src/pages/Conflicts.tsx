import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { getClaimConflicts, resolveClaimConflict, type ClaimConflict } from "../lib/api";
import { PageHeader } from "../components/PageHeader";
import { ErrorNotice } from "../components/ErrorNotice";

export function Conflicts() {
  const [conflicts, setConflicts] = useState<ClaimConflict[]>([]);
  const [error, setError] = useState<string | null>(null);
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

  async function onResolve(id: string, resolution: "prefer_a" | "prefer_b" | "scope_both" | "escalate") {
    setBusy(id + resolution);
    setError(null);
    try {
      await resolveClaimConflict({ conflict_id: id, resolution });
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
        description="Dual-live contradictions stay visible until an operator resolves them — never silent merge. Unresolved conflicts block work-order confirm."
      />

      {error && <ErrorNotice error={error} />}
      {loading && <p className="text-[13px] text-subtle">Loading…</p>}

      {!loading && !error && conflicts.length === 0 && (
        <p className="mb-4 text-[13px] text-subtle">
          No unresolved contradictions. Conflicting claims appear here when ingest links them with CONTRADICTS.
        </p>
      )}

      <section className="grid gap-4">
        {conflicts.map((c) => (
          <article key={c.conflict_id} className="curve-xl material-elevated p-4">
            <div className="flex flex-wrap items-start justify-between gap-2">
              <div>
                <p className="caption uppercase tracking-wider text-warn/90">Unresolved</p>
                <h2 className="mt-1 font-display text-[17px] font-semibold text-fg">
                  {String(c.subject ?? "—")} · {String(c.predicate ?? "—")}
                </h2>
              </div>
              <span className="font-mono text-[11px] text-subtle">{c.conflict_id}</span>
            </div>
            <div className="mt-4 grid gap-3 sm:grid-cols-2">
              {(c.values || []).map((v, i) => (
                <div key={i} className="curve-lg material px-3 py-2">
                  <p className="caption uppercase tracking-wider">Value {i + 1}</p>
                  <p className="mt-1 text-[14px] text-fg">{String(v)}</p>
                  <button
                    type="button"
                    disabled={!!busy}
                    onClick={() => void onResolve(c.conflict_id, i === 0 ? "prefer_a" : "prefer_b")}
                    className="pressable curve-sm mt-2 bg-blue px-2.5 py-1 text-[11px] font-semibold text-on-accent disabled:opacity-40"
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
                onClick={() => void onResolve(c.conflict_id, "scope_both")}
                className="pressable curve-sm material px-3 py-1.5 text-[12px] font-semibold disabled:opacity-40"
              >
                Keep both (reviewed)
              </button>
              <button
                type="button"
                disabled={!!busy}
                onClick={() => void onResolve(c.conflict_id, "escalate")}
                className="pressable curve-sm material px-3 py-1.5 text-[12px] font-semibold disabled:opacity-40"
              >
                Escalate
              </button>
              <Link
                to="/app/knowledge/graph"
                className="pressable curve-sm material px-3 py-1.5 text-[12px] font-semibold"
              >
                Inspect in Graph
              </Link>
            </div>
          </article>
        ))}
      </section>
    </div>
  );
}
