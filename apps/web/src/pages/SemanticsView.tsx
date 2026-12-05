import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { getSchema, getStoreStats, type Schema, type StoreStats } from "../lib/api";
import { PageHeader } from "../components/PageHeader";
import { KIND_COLOR, ONTOLOGY, type NodeKind } from "../lib/graphModel";
import { ErrorNotice } from "../components/ErrorNotice";
import { Card, EmptyState, StatusChip } from "../components/ui";

export function SemanticsView() {
  const [schema, setSchema] = useState<Schema | null>(null);
  const [stats, setStats] = useState<StoreStats | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    getSchema().then(setSchema).catch((e) => setError(String(e)));
    getStoreStats().then(setStats).catch(() => setStats(null));
  }, []);

  const counts = schema?.node_counts || {};
  const empty = (schema?.chunk_count ?? 0) === 0 && Object.keys(counts).length === 0;

  return (
    <div>
      <PageHeader title="Semantics" description="The types of things in your graph and how many of each. Counts stay at zero until you ingest knowledge." />
      {error && <ErrorNotice error={error} />}
      {empty && <EmptyState title="No entities yet" description="Upload documents or add a connector, then types will appear here." />}

      <section aria-label="Store" className="mb-6 grid grid-cols-2 gap-3 md:grid-cols-4">
        {[
          ["Backend", schema?.backend ?? "…"],
          ["Nodes", stats?.nodes ?? "…"],
          ["Edges", stats?.edges ?? "…"],
          ["Chunks", schema?.chunk_count ?? "…"],
        ].map(([label, value]) => (
          <Card key={label} className="min-h-24">
            <p className="text-xs font-semibold uppercase tracking-wider text-subtle">{label}</p>
            <p className="mt-1 text-2xl font-semibold tabular-nums text-fg">{value}</p>
          </Card>
        ))}
      </section>

      <section aria-label="Entity types" className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
        {ONTOLOGY.map((row) => (
          <Card key={row.kind} className="flex flex-col gap-3">
            <div className="flex items-center justify-between gap-3">
              <div className="flex items-center gap-2">
                <span aria-hidden className="h-3 w-3 rounded-full" style={{ background: KIND_COLOR[row.kind as NodeKind] }} />
                <h2 className="text-base font-semibold text-fg">{row.kind}</h2>
              </div>
              <StatusChip>{counts[row.kind] ?? 0}</StatusChip>
            </div>
            <p className="flex-1 text-sm text-muted">{row.blurb}</p>
            <div className="flex gap-2">
              <Link to="/app/knowledge/graph" className="pressable touch inline-flex items-center rounded-md bg-primary px-3 text-sm font-semibold text-on-primary">
                Open in Graph
              </Link>
              <Link to="/app/ask" className="pressable touch inline-flex items-center rounded-md border border-line px-3 text-sm font-semibold text-fg hover:bg-fg/[0.06]">
                Ask about this
              </Link>
            </div>
          </Card>
        ))}
      </section>
    </div>
  );
}
