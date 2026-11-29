import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { getSchema, type Schema } from "../lib/api";
import { PageHeader } from "../components/PageHeader";
import { KIND_COLOR, ONTOLOGY, type NodeKind } from "../lib/graphModel";
import { ErrorNotice } from "../components/ErrorNotice";

export function SemanticsView() {
  const [schema, setSchema] = useState<Schema | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    getSchema().then(setSchema).catch((e) => setError(String(e)));
  }, []);

  const counts = schema?.node_counts || {};
  const empty = (schema?.chunk_count ?? 0) === 0 && Object.keys(counts).length === 0;

  return (
    <div>
      <PageHeader
        crumbs={[
          { label: "Console", to: "/app" },
          { label: "Knowledge", to: "/app/knowledge/graph" },
          { label: "Semantics" },
        ]}
        title="Semantics"
        description="Live schema for your org. Counts stay at zero until you ingest knowledge."
      />

      {error && <ErrorNotice error={error} />}

      {empty && (
        <p className="mb-4 text-sm text-subtle">
          No entities yet — upload docs or add a connector, then types will appear here.
        </p>
      )}

      <section className="mb-6 grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        <div className="rounded-xl border border-line bg-surface px-4 py-3">
          <p className="text-xs text-subtle uppercase tracking-wider">Backend</p>
          <p className="mt-1 font-display text-lg font-semibold text-fg">{schema?.backend ?? "…"}</p>
        </div>
        <div className="rounded-xl border border-line bg-surface px-4 py-3">
          <p className="text-xs text-subtle uppercase tracking-wider">Chunks</p>
          <p className="mt-1 font-display text-lg font-semibold text-fg">{schema?.chunk_count ?? "—"}</p>
        </div>
        <div className="rounded-xl border border-line bg-surface px-4 py-3">
          <p className="text-xs text-subtle uppercase tracking-wider">Label kinds</p>
          <p className="mt-1 font-display text-lg font-semibold text-fg">{Object.keys(counts).length}</p>
        </div>
      </section>

      <section className="grid gap-3 md:grid-cols-2">
        {ONTOLOGY.map((row) => {
          const count = counts[row.kind] ?? 0;
          return (
            <article key={row.kind} className="rounded-xl border border-line bg-surface p-4">
              <div className="flex items-start justify-between gap-3">
                <div className="flex items-center gap-2">
                  <span className="h-3 w-3 rounded-full" style={{ background: KIND_COLOR[row.kind as NodeKind] }} />
                  <h2 className="font-display text-base font-semibold text-fg">{row.kind}</h2>
                </div>
                <span className="font-mono text-xs text-subtle">{count}</span>
              </div>
              <p className="mt-2 text-sm text-subtle">{row.blurb}</p>
              <div className="mt-3 flex gap-2">
                <Link
                  to={`/app/knowledge/graph`}
                  className="pressable rounded-md bg-blue px-3 py-1.5 text-xs font-semibold text-on-accent"
                >
                  Open in Graph
                </Link>
                <Link
                  to={`/app/ask`}
                  className="pressable rounded-md border border-line bg-surface px-3 py-1.5 text-xs font-semibold"
                >
                  Ask about this
                </Link>
              </div>
            </article>
          );
        })}
      </section>
    </div>
  );
}
