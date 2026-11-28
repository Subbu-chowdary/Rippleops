import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { getClaimConflicts, type ClaimConflict } from "../lib/api";
import { PageHeader } from "../components/PageHeader";

export function Conflicts() {
  const [conflicts, setConflicts] = useState<ClaimConflict[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    getClaimConflicts()
      .then((r) => setConflicts(r.conflicts || []))
      .catch((e) => setError(String(e)))
      .finally(() => setLoading(false));
  }, []);

  return (
    <div>
      <PageHeader
        crumbs={[
          { label: "Console", to: "/app" },
          { label: "Knowledge", to: "/app/knowledge/graph" },
          { label: "Conflicts" },
        ]}
        title="Claim conflicts"
        description="Dual-live contradictions stay visible until an operator resolves them — never silent merge."
      />

      {error && <pre className="mb-3 text-sm text-red-400">{error}</pre>}
      {loading && <p className="text-[13px] text-white/50">Loading…</p>}

      {!loading && !error && conflicts.length === 0 && (
        <p className="mb-4 text-[13px] text-white/50">
          No unresolved contradictions. Conflicting claims appear here when ingest links them with CONTRADICTS.
        </p>
      )}

      <section className="grid gap-4">
        {conflicts.map((c) => (
          <article key={c.conflict_id} className="curve-xl material-elevated p-4">
            <div className="flex flex-wrap items-start justify-between gap-2">
              <div>
                <p className="caption uppercase tracking-wider text-amber-400/90">Unresolved</p>
                <h2 className="mt-1 font-display text-[17px] font-semibold text-white">
                  {String(c.subject ?? "—")} · {String(c.predicate ?? "—")}
                </h2>
              </div>
              <span className="font-mono text-[11px] text-white/40">{c.conflict_id}</span>
            </div>
            <div className="mt-4 grid gap-3 sm:grid-cols-2">
              {(c.values || []).map((v, i) => (
                <div key={i} className="curve-lg material px-3 py-2">
                  <p className="caption uppercase tracking-wider">Value {i + 1}</p>
                  <p className="mt-1 text-[14px] text-white/85">{String(v)}</p>
                </div>
              ))}
            </div>
            <div className="mt-3 flex gap-2">
              <Link
                to="/app/knowledge/graph"
                className="pressable curve-sm bg-blue px-3 py-1.5 text-[12px] font-semibold text-white"
              >
                Inspect in Graph
              </Link>
              <Link
                to="/app/ask"
                className="pressable curve-sm material px-3 py-1.5 text-[12px] font-semibold"
              >
                Ask about conflict
              </Link>
            </div>
          </article>
        ))}
      </section>
    </div>
  );
}
