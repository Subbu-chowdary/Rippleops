import { CheckCircle2, ChevronRight } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { getClaimConflicts, getStoreStats, listConnectors, listDeadLetters, listProposals, type Connector, type ProposalRow, type StoreStats } from "../lib/api";
import { describeStatus } from "../lib/activity";
import { useAuth } from "../lib/auth";
import { connectorState } from "../lib/connectorStatus";
import { attentionItems, canSeeSignals, type Signals } from "../lib/overview";
import { PageHeader } from "../components/PageHeader";
import { Card, Skeleton, StatusChip, cx } from "../components/ui";

function when(iso?: string | null): string {
  const d = iso ? new Date(iso) : null;
  return d && !Number.isNaN(d.getTime()) ? d.toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }) : "never";
}

type Loaded = { signals: Signals; connectors: Connector[] | null; recent: ProposalRow[] | null; stats: StoreStats | null; failed: string[] };

/** Where things stand, built from the same real numbers as each page: what needs a person first, then the rest. */
export function Overview() {
  const { can } = useAuth();
  const [data, setData] = useState<Loaded | null>(null);

  const load = useCallback(async () => {
    const failed: string[] = [];
    // Each reads only what this person may see; one that fails is named, never counted as zero.
    const read = async <T,>(name: string, allowed: boolean, fn: () => Promise<T>): Promise<T | null> => {
      if (!allowed) return null;
      try {
        return await fn();
      } catch {
        failed.push(name);
        return null;
      }
    };
    const [conflicts, orders, sources, dead, stats] = await Promise.all([
      read("conflicts", can("conflicts_review"), () => getClaimConflicts()),
      read("work orders", can("activity_view"), () => listProposals({ limit: 5 })),
      read("sources", can("sources_manage"), () => listConnectors()),
      read("ingest work", can("sources_manage"), () => listDeadLetters()),
      read("the graph", can("knowledge_explore"), () => getStoreStats()),
    ]);
    const connectors = sources?.connectors ?? null;
    setData({
      signals: {
        conflicts: conflicts ? (conflicts.conflicts ?? []).filter((c) => (c.status ?? "unresolved") === "unresolved").length : undefined,
        awaiting: orders?.counts.awaiting,
        failedOrders: orders?.counts.attention,
        brokenSources: connectors ? connectors.filter((c) => connectorState(c).state === "needs_attention").length : undefined,
        failedIngest: dead ? dead.filter((d) => !d.resolved_at).length : undefined,
      },
      connectors,
      recent: orders?.proposals ?? null,
      stats,
      failed,
    });
  }, [can]);
  useEffect(() => {
    void load();
  }, [load]);

  const showAttention = canSeeSignals(can);
  const items = data ? attentionItems(data.signals, can) : [];
  const nothingElse = !showAttention && !can("knowledge_explore");

  return (
    <div className="space-y-6">
      <PageHeader title="Overview" description="What needs someone, and where things stand. Every number here is read from the page it links to." />

      {data === null ? (
        <Card className="space-y-3" aria-busy="true">
          <Skeleton className="h-6 w-1/3" />
          <Skeleton className="h-12 w-full" />
          <Skeleton className="h-12 w-full" />
        </Card>
      ) : (
        <>
          {showAttention && (
            <section aria-labelledby="attn" className="space-y-2">
              <h2 id="attn" className="text-base font-semibold text-fg">Needs attention</h2>
              {items.length > 0 ? (
                <ul aria-label="Needs attention" className="divide-y divide-hairline overflow-hidden rounded-xl border border-line bg-surface">
                  {items.map((i) => (
                    <li key={i.id}>
                      <Link to={i.to} className="pressable flex min-h-14 items-center gap-3 px-4 py-2 hover:bg-fg/[0.03]">
                        <span aria-hidden className={cx("h-2.5 w-2.5 shrink-0 rounded-full", i.tone === "danger" ? "bg-danger" : "bg-warn")} />
                        <span className="flex-1 text-sm font-medium text-fg">{i.label}</span>
                        <ChevronRight aria-hidden size={16} className="text-subtle" />
                      </Link>
                    </li>
                  ))}
                </ul>
              ) : data.failed.length === 0 ? (
                <p role="status" className="flex items-center gap-2 rounded-xl border border-ok/40 bg-ok/10 px-4 py-3 text-sm text-ok">
                  <CheckCircle2 aria-hidden size={18} /> Nothing needs attention right now.
                </p>
              ) : null}
              {data.failed.length > 0 && (
                <p role="alert" className="rounded-xl border border-warn/40 bg-warn/10 px-4 py-3 text-sm text-fg">
                  Could not check {data.failed.join(", ")}, so this list may be incomplete.{" "}
                  <button type="button" onClick={() => void load()} className="font-semibold text-blue-soft underline underline-offset-2">
                    Try again
                  </button>
                </p>
              )}
            </section>
          )}

          <div className="grid gap-6 lg:grid-cols-2">
            {data.connectors && (
              <section aria-labelledby="src" className="min-w-0 space-y-2">
                <div className="flex items-baseline justify-between">
                  <h2 id="src" className="text-base font-semibold text-fg">Sources</h2>
                  <Link to="/app/knowledge/connectors" className="text-sm font-semibold text-blue-soft">All sources</Link>
                </div>
                {data.connectors.length === 0 ? (
                  <p className="rounded-xl border border-dashed border-line p-4 text-sm text-muted">
                    Nothing is connected yet. <Link to="/app/knowledge/connectors" className="font-semibold text-blue-soft underline underline-offset-2">Connect a source</Link> and RippleOps builds the graph from it.
                  </p>
                ) : (
                  <ul aria-label="Sources" className="divide-y divide-hairline overflow-hidden rounded-xl border border-line bg-surface">
                    {data.connectors.slice(0, 6).map((c) => {
                      const st = connectorState(c);
                      return (
                        <li key={c.id} className="flex items-center gap-3 px-4 py-3">
                          <span className="min-w-0 flex-1">
                            <span className="block truncate text-sm font-medium text-fg">{c.name}</span>
                            <span className="block truncate text-xs text-muted">Synced {when(c.last_sync_at)}</span>
                          </span>
                          <StatusChip tone={st.tone} dot>{st.label}</StatusChip>
                        </li>
                      );
                    })}
                  </ul>
                )}
              </section>
            )}

            {data.recent && (
              <section aria-labelledby="rec" className="min-w-0 space-y-2">
                <div className="flex items-baseline justify-between">
                  <h2 id="rec" className="text-base font-semibold text-fg">Recent work orders</h2>
                  <Link to="/app/actions" className="text-sm font-semibold text-blue-soft">All activity</Link>
                </div>
                {data.recent.length === 0 ? (
                  <p className="rounded-xl border border-dashed border-line p-4 text-sm text-muted">
                    No work orders yet. <Link to="/app/ask" className="font-semibold text-blue-soft underline underline-offset-2">Ask the agent</Link> to create one.
                  </p>
                ) : (
                  <ul aria-label="Recent work orders" className="divide-y divide-hairline overflow-hidden rounded-xl border border-line bg-surface">
                    {data.recent.map((r) => {
                      const st = describeStatus(r);
                      return (
                        <li key={r.id} className="flex items-center gap-3 px-4 py-3">
                          <span className="min-w-0 flex-1">
                            <span className="block truncate text-sm font-medium text-fg">{r.machine_code}</span>
                            <span className="block truncate text-xs text-muted">{[r.description, when(r.created_at)].filter(Boolean).join(" · ")}</span>
                          </span>
                          <StatusChip tone={st.tone} dot>{st.label}</StatusChip>
                        </li>
                      );
                    })}
                  </ul>
                )}
              </section>
            )}
          </div>

          {data.stats && (
            <section aria-labelledby="kn" className="space-y-2">
              <div className="flex items-baseline justify-between">
                <h2 id="kn" className="text-base font-semibold text-fg">Knowledge</h2>
                <Link to="/app/knowledge/graph" className="text-sm font-semibold text-blue-soft">Explore the graph</Link>
              </div>
              <dl className="grid grid-cols-3 gap-3">
                {[
                  ["Things", data.stats.nodes],
                  ["Links", data.stats.edges],
                  ["Passages", data.stats.chunks],
                ].map(([label, n]) => (
                  <div key={label} className="rounded-xl border border-line bg-surface p-4">
                    <dt className="text-xs text-muted">{label}</dt>
                    <dd className="mt-1 text-2xl font-semibold tabular-nums text-fg">{n}</dd>
                  </div>
                ))}
              </dl>
            </section>
          )}

          {nothingElse && (
            <p className="rounded-xl border border-dashed border-line p-4 text-sm text-muted">
              Your access covers other parts of the console. Open them from the navigation.
            </p>
          )}
        </>
      )}
    </div>
  );
}
