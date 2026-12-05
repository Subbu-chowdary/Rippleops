import { ArrowLeft, ChevronRight, Network, Route, Search, Waypoints } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import {
  findPath,
  getHierarchy,
  getLineage,
  getNeighborhood,
  getOverview,
  getStoreStats,
  NotFoundError,
  searchKnowledge,
  type GraphBundle,
  type Hierarchy,
  type OverviewResponse,
  type PathResult,
  type StoreStats,
} from "../../lib/api";
import { filterKinds, filterRelations, fromBundle, KIND_COLOR, nodeCode, nodeKind, nodeName, relationName, type GraphEdge, type GraphNode } from "../../lib/graphModel";
import { useSizeClass } from "../../lib/useSizeClass";
import { Button, EmptyState, Sheet, SkeletonText, cx } from "../ui";
import { ErrorNotice } from "../ErrorNotice";
import { EntityInspector } from "./EntityInspector";
import { EntitySearch } from "./EntitySearch";
import { GraphCanvas } from "./GraphCanvas";

type Mode = "graph" | "lineage";
type View = "map" | "path" | "tree";
type Dir = "up" | "down" | "both";

const entityId = (pathEntry: string) => (pathEntry.includes(":") ? pathEntry.split(":").slice(1).join(":") : pathEntry);
const EMPTY = { nodes: [] as GraphNode[], edges: [] as GraphEdge[] };

/**
 * Knowledge explorer. Graph has three views: Map (the whole plant, or the neighbourhood of one entity), Path (the
 * shortest chain between two things) and Tree (where a thing sits: plant, line, machine, component). Lineage shows
 * where an entity's facts came from. The address holds what is on screen, so the browser's Back steps back through
 * the exploration; the inspector on the right always reads the entity from the server.
 */
export function Explorer({ mode }: { mode: Mode }) {
  const [params, setParams] = useSearchParams();
  const navigate = useNavigate();
  const size = useSizeClass();
  const docked = size === "expanded" || size === "large" || size === "xl";

  const view: View = mode === "lineage" ? "map" : ((params.get("view") as View) || "map");
  const seed = params.get("seed") ?? "";
  const hops = Number(params.get("hops") ?? 2) || 2;
  const dir = (params.get("dir") as Dir) || "both";
  const from = params.get("from") ?? "";
  const to = params.get("to") ?? "";
  const treeId = params.get("id") ?? "";

  const [selected, setSelected] = useState<string | null>(null);
  const [hidden, setHidden] = useState<Set<string>>(new Set());
  const [relTypes, setRelTypes] = useState<Set<string>>(new Set());
  const [stats, setStats] = useState<StoreStats | null>(null);
  const [overview, setOverview] = useState<OverviewResponse | null>(null);
  const [bundle, setBundle] = useState<GraphBundle | null>(null);
  const [path, setPath] = useState<PathResult | null>(null);
  const [tree, setTree] = useState<Hierarchy | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [missing, setMissing] = useState(false);

  // Every change of what is explored is a step the browser's Back can undo.
  function go(next: Record<string, string>) {
    setSelected(null);
    const p: Record<string, string> = {};
    for (const [k, v] of Object.entries(next)) if (v) p[k] = v;
    setParams(p);
  }
  const canGoBack = typeof window !== "undefined" && ((window.history.state as { idx?: number } | null)?.idx ?? 0) > 0;

  useEffect(() => {
    getStoreStats().then(setStats).catch(() => setStats(null));
  }, []);

  const showOverview = mode === "graph" && view === "map" && !seed.trim();

  useEffect(() => {
    let cancelled = false;
    const done = () => !cancelled && setLoading(false);
    setError(null);
    setMissing(false);
    if (view === "map" && showOverview) {
      setLoading(true);
      getOverview(120)
        .then((o) => !cancelled && setOverview(o))
        .catch((e) => !cancelled && setError(String(e)))
        .finally(done);
    } else if (view === "map" && seed.trim()) {
      setLoading(true);
      (mode === "graph" ? getNeighborhood(seed, hops) : getLineage(seed, dir, hops))
        .then((b) => {
          if (cancelled) return;
          setBundle(b);
          setMissing((b.nodes ?? []).length === 0);
        })
        .catch((e) => !cancelled && setError(String(e)))
        .finally(done);
    } else if (view === "path" && from && to) {
      setLoading(true);
      setPath(null);
      findPath(from, to)
        .then((p) => !cancelled && setPath(p))
        .catch((e) => !cancelled && (e instanceof NotFoundError ? setMissing(true) : setError(String(e))))
        .finally(done);
    } else if (view === "tree") {
      setLoading(true);
      getHierarchy(treeId)
        .then((h) => !cancelled && setTree(h))
        .catch((e) => !cancelled && (e instanceof NotFoundError ? setMissing(true) : setError(String(e))))
        .finally(done);
    } else {
      setLoading(false);
    }
    return () => {
      cancelled = true;
    };
  }, [mode, view, seed, hops, dir, from, to, treeId, showOverview]);

  // A question instead of a name: start from the first entity the documents point to.
  async function exploreText(text: string) {
    try {
      const hit = (await searchKnowledge(text)) as { graph_path?: string[] };
      const first = hit.graph_path?.[0];
      if (first) go({ seed: entityId(first), hops: String(hops), dir: mode === "lineage" ? dir : "" });
      else {
        setMissing(true);
        setBundle({ nodes: [], edges: [] });
      }
    } catch (e) {
      setError(String(e));
    }
  }

  const source = view === "path" ? (path?.found ? { nodes: path.nodes, edges: path.edges } : null) : showOverview ? overview : view === "map" ? bundle : null;
  const all = useMemo(() => (source ? fromBundle(source) : EMPTY), [source]);
  const relOptions = useMemo(() => [...new Set(all.edges.map((e) => e.type))].sort(), [all.edges]);
  const shown = useMemo(() => {
    const k = filterKinds(all.nodes, all.edges, hidden);
    return filterRelations(k.nodes, k.edges, relTypes, seed || null);
  }, [all, hidden, relTypes, seed]);
  const kinds = useMemo(() => [...new Set(all.nodes.map((n) => n.kind))].sort(), [all.nodes]);

  const inspectId = view === "tree" ? selected ?? tree?.node?.id ?? null : selected;
  const inspector = inspectId ? (
    <EntityInspector
      key={inspectId}
      id={inspectId}
      onSelect={(id) => (view === "tree" ? go({ view: "tree", id }) : setSelected(id))}
      onExplore={mode === "graph" ? (id) => go({ seed: id, hops: String(hops) }) : (id) => go({ seed: id, hops: String(hops), dir })}
      onPathFrom={mode === "graph" ? (id) => go({ view: "path", from: id, to: view === "path" ? to : "" }) : undefined}
    />
  ) : null;

  const title = mode === "graph" ? "Graph" : "Lineage";
  const tabs: { id: View; label: string; icon: typeof Network }[] = [
    { id: "map", label: "Map", icon: Network },
    { id: "path", label: "Path", icon: Route },
    { id: "tree", label: "Tree", icon: Waypoints },
  ];

  return (
    <div className="flex h-[calc(100dvh-7.5rem)] min-h-0 flex-col sm:h-[calc(100dvh-3.5rem)]" data-testid="explorer" data-size={size}>
      {/* Toolbar: what you are looking at, and how to look at something else. */}
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2 border-b border-line px-4 py-3 md:px-6">
        <Button variant="ghost" aria-label="Back" disabled={!canGoBack} onClick={() => navigate(-1)} className="min-h-9 px-2">
          <ArrowLeft aria-hidden size={16} />
        </Button>
        <h1 className="text-lg font-semibold text-fg">{title}</h1>
        {mode === "graph" && (
          <div role="tablist" aria-label="Graph view" className="flex rounded-full bg-sunken p-0.5">
            {tabs.map((t) => (
              <button
                key={t.id}
                role="tab"
                type="button"
                aria-selected={view === t.id}
                onClick={() => go(t.id === "map" ? {} : t.id === "path" ? { view: "path", from: seed || from } : { view: "tree", id: seed || treeId })}
                className={cx("inline-flex min-h-9 items-center gap-1.5 rounded-full px-3 text-sm font-medium", view === t.id ? "bg-surface text-fg shadow-sm" : "text-muted hover:text-fg")}
              >
                <t.icon aria-hidden size={14} />
                {t.label}
              </button>
            ))}
          </div>
        )}

        {view === "map" && (
          <div className="flex min-w-0 flex-1 basis-72 items-center gap-2">
            <EntitySearch
              label="Find an entity"
              placeholder="Machine, part, ticket, person — or a question"
              value={seed}
              onPick={(id) => go(mode === "graph" ? { seed: id, hops: String(hops) } : { seed: id, hops: String(hops), dir })}
              onSubmitText={exploreText}
              className="flex-1"
            />
            <label className="flex items-center gap-1.5 text-sm text-muted">
              Hops
              <select value={hops} onChange={(e) => go({ ...Object.fromEntries(params), hops: e.target.value })} className="touch rounded-md border border-line bg-surface px-2 text-fg">
                {[1, 2, 3].map((h) => (
                  <option key={h}>{h}</option>
                ))}
              </select>
            </label>
            {mode === "lineage" && (
              <label className="flex items-center gap-1.5 text-sm text-muted">
                Direction
                <select value={dir} onChange={(e) => go({ ...Object.fromEntries(params), dir: e.target.value })} className="touch rounded-md border border-line bg-surface px-2 text-fg">
                  <option value="both">Both</option>
                  <option value="up">Upstream</option>
                  <option value="down">Downstream</option>
                </select>
              </label>
            )}
          </div>
        )}

        {view === "path" && (
          <form
            className="flex min-w-0 flex-1 basis-96 flex-wrap items-center gap-2"
            onSubmit={(e) => e.preventDefault()}
            aria-label="Find a path"
          >
            <EntitySearch label="From" placeholder="From…" value={from} onPick={(id) => go({ view: "path", from: id, to })} className="min-w-[180px] flex-1" />
            <ChevronRight aria-hidden size={16} className="text-subtle" />
            <EntitySearch label="To" placeholder="To…" value={to} onPick={(id) => go({ view: "path", from, to: id })} className="min-w-[180px] flex-1" />
          </form>
        )}
      </div>

      {(view === "map" || view === "path") && all.nodes.length > 0 && (
        <div className="flex flex-wrap items-center gap-2 border-b border-line px-4 py-2 md:px-6">
          <ul aria-label="Show node types" className="flex flex-wrap gap-1.5">
            {kinds.map((k) => (
              <li key={k}>
                <button
                  type="button"
                  aria-pressed={!hidden.has(k)}
                  onClick={() =>
                    setHidden((h) => {
                      const n = new Set(h);
                      if (n.has(k)) n.delete(k);
                      else n.add(k);
                      return n;
                    })
                  }
                  className={cx("pressable inline-flex min-h-8 items-center gap-1.5 rounded-full border border-line px-3 text-sm", hidden.has(k) ? "text-subtle line-through" : "text-fg")}
                >
                  <span aria-hidden className="h-2.5 w-2.5 rounded-full" style={{ background: KIND_COLOR[k] }} />
                  {k}
                  <span className="tabular-nums text-subtle">{all.nodes.filter((n) => n.kind === k).length}</span>
                </button>
              </li>
            ))}
          </ul>
          {relOptions.length > 1 && (
            <label className="flex items-center gap-1.5 text-sm text-muted">
              <span className="sr-only">Relationship type</span>
              <select
                value={relTypes.size === 1 ? [...relTypes][0] : ""}
                onChange={(e) => setRelTypes(e.target.value ? new Set([e.target.value]) : new Set())}
                className="touch rounded-full border border-line bg-surface px-3 text-sm text-fg"
              >
                <option value="">All relationships</option>
                {relOptions.map((t) => (
                  <option key={t} value={t}>
                    {relationName(t)}
                  </option>
                ))}
              </select>
            </label>
          )}
          <span className="flex-1" />
          {showOverview && overview && (
            <span role="status" className="text-xs text-muted">
              {overview.shown === overview.total_nodes ? `All ${overview.total_nodes} entities` : `The ${overview.shown} most connected of ${overview.total_nodes}`}, {overview.edges.length} relationships
            </span>
          )}
          {!showOverview && mode === "graph" && view === "map" && (
            <Button variant="ghost" onClick={() => go({})}>
              Whole plant
            </Button>
          )}
          {stats && (
            <span className="text-xs text-muted" title="Counts from this graph's store">
              {stats.nodes} nodes · {stats.edges} edges · {stats.chunks} passages
            </span>
          )}
        </div>
      )}

      {view === "path" && path?.found && path.nodes.length > 1 && (
        <ol aria-label="Path" className="flex items-center gap-1.5 overflow-x-auto border-b border-line px-4 py-2 text-sm md:px-6">
          {path.nodes.map((n, i) => (
            <li key={n.id} className="flex shrink-0 items-center gap-1.5">
              {i > 0 && <span className="font-mono text-xs text-subtle">{relationName(path.edges[i - 1].type).toLowerCase()} →</span>}
              <button type="button" onClick={() => setSelected(n.id)} className="pressable inline-flex min-h-8 items-center gap-1.5 rounded-full border border-line px-3 text-fg hover:bg-sunken">
                <span aria-hidden className="h-2 w-2 rounded-full" style={{ background: KIND_COLOR[nodeKind(n)] }} />
                {nodeName(n)}
              </button>
            </li>
          ))}
        </ol>
      )}

      {error && <ErrorNotice error={error} className="m-4" />}

      <div className="flex min-h-0 flex-1">
        <div className="relative min-w-0 flex-1 overflow-y-auto">
          {view === "tree" ? (
            <TreeView tree={tree} loading={loading} missing={missing} onOpen={(id) => go({ view: "tree", id })} onSelect={setSelected} selected={inspectId} />
          ) : view === "path" && !(from && to) ? (
            <EmptyState title="Find how two things connect" description="Choose where to start and where to end, for example a machine and a storage bin. The shortest chain of relationships between them appears here." />
          ) : view === "path" && path && !path.found ? (
            <EmptyState title="No connection" description="These two are not connected within six steps." />
          ) : missing && !loading ? (
            <EmptyState title="Nothing found" description={mode === "lineage" ? "No entity by that name. Try a machine, part or ticket id." : "No entity or answer matches that. Try a machine, part or ticket id."} />
          ) : mode === "lineage" && !seed ? (
            <div className="flex h-full items-center justify-center">
              <EmptyState title="Where did this come from?" description="Find an entity above to trace the documents, tickets and sources behind it." />
            </div>
          ) : showOverview && overview && overview.nodes.length === 0 ? (
            <div className="flex h-full items-center justify-center">
              <EmptyState
                title="The graph is empty"
                description="Connect a source and RippleOps will build the graph from it."
                action={
                  <Link to="/app/knowledge/connectors" className="pressable touch inline-flex items-center rounded-full bg-primary px-5 text-sm font-semibold text-on-primary">
                    Connect a source
                  </Link>
                }
              />
            </div>
          ) : (
            <GraphCanvas nodes={shown.nodes} edges={shown.edges} selected={selected} onSelect={setSelected} seed={view === "path" ? from : seed} overview={showOverview} />
          )}
          {view === "map" && bundle?.truncated && !showOverview && (
            <p role="status" className="absolute left-3 top-3 rounded-md border border-line bg-surface px-3 py-1 text-xs text-muted">
              Showing the nearest {all.nodes.length}. Fewer hops shows less.
            </p>
          )}
        </div>
        {docked && (
          <aside aria-label="Details" className="w-[360px] shrink-0 overflow-y-auto border-l border-line bg-surface">
            {inspector ?? (
              <div className="flex h-full flex-col items-center justify-center gap-2 p-6 text-center">
                <span aria-hidden className="flex h-10 w-10 items-center justify-center rounded-full bg-sunken text-subtle">
                  <Search size={18} />
                </span>
                <p className="text-sm font-medium text-fg">Nothing selected</p>
                <p className="max-w-[26ch] text-sm text-muted">Select something to see what it is, how it relates and where it came from.</p>
              </div>
            )}
          </aside>
        )}
      </div>
      {!docked && (
        <Sheet open={!!selected} onClose={() => setSelected(null)} title="Details" side={size === "compact" ? "bottom" : "right"}>
          {inspector}
        </Sheet>
      )}
    </div>
  );
}

/** The plant as a tree: where this sits (a breadcrumb up to the plant) and what it holds. */
function TreeView({ tree, loading, missing, onOpen, onSelect, selected }: { tree: Hierarchy | null; loading: boolean; missing: boolean; onOpen: (id: string) => void; onSelect: (id: string) => void; selected: string | null }) {
  if (missing) return <EmptyState title="Nothing found" description="That isn't in the graph." />;
  if (!tree || loading) {
    return (
      <div className="p-6" aria-busy="true">
        <SkeletonText lines={6} label="Loading the plant tree" />
      </div>
    );
  }
  const crumbs = tree.node ? [...tree.ancestors, tree.node] : [];
  return (
    <div className="mx-auto w-full max-w-3xl space-y-4 p-4 md:p-6">
      <nav aria-label="Where this sits">
        <ol className="flex flex-wrap items-center gap-1 text-sm">
          <li>
            <button type="button" onClick={() => onOpen("")} className="pressable rounded-md px-1.5 py-1 text-muted hover:text-fg">
              All
            </button>
          </li>
          {crumbs.map((n, i) => (
            <li key={n.id} className="flex items-center gap-1">
              <ChevronRight aria-hidden size={14} className="text-subtle" />
              {i === crumbs.length - 1 ? (
                <span aria-current="page" className="px-1.5 py-1 font-semibold text-fg">
                  {nodeName(n)}
                </span>
              ) : (
                <button type="button" onClick={() => onOpen(n.id)} className="pressable rounded-md px-1.5 py-1 text-muted hover:text-fg">
                  {nodeName(n)}
                </button>
              )}
            </li>
          ))}
        </ol>
      </nav>
      <section aria-label={tree.node ? `Inside ${nodeName(tree.node)}` : "Top level"}>
        <h2 className="mb-2 text-sm font-semibold text-fg">{tree.node ? `Inside ${nodeName(tree.node)}` : "Top level"}</h2>
        {tree.children.length === 0 ? (
          <p className="rounded-lg border border-dashed border-line p-4 text-sm text-muted">
            {tree.node ? "Nothing is recorded inside this." : "No plant structure yet. Lines, machines and components appear here once a source describes them."}
          </p>
        ) : (
          <ul className="divide-y divide-line overflow-hidden rounded-xl border border-line bg-surface">
            {tree.children.map((c) => {
              const kind = nodeKind(c);
              const code = nodeCode(c);
              return (
                <li key={c.id} className={cx("flex items-center gap-2", selected === c.id && "bg-sunken")}>
                  <button type="button" onClick={() => onOpen(c.id)} className="pressable touch flex min-w-0 flex-1 items-center gap-3 px-4 text-left text-sm hover:bg-sunken">
                    <span aria-hidden className="h-2.5 w-2.5 shrink-0 rounded-full" style={{ background: KIND_COLOR[kind] }} />
                    <span className="min-w-0 flex-1 truncate font-medium text-fg">{nodeName(c)}</span>
                    {code && <span className="shrink-0 font-mono text-xs text-subtle">{code}</span>}
                    <span className="shrink-0 text-xs text-muted">{kind}</span>
                    <ChevronRight aria-hidden size={16} className="shrink-0 text-subtle" />
                  </button>
                  <button type="button" onClick={() => onSelect(c.id)} aria-label={`Details of ${nodeName(c)}`} className="pressable touch mr-2 rounded-md px-2 text-xs text-muted hover:text-fg">
                    Details
                  </button>
                </li>
              );
            })}
          </ul>
        )}
      </section>
    </div>
  );
}
