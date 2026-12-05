import { Search } from "lucide-react";
import { useEffect, useMemo, useState, type FormEvent } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { getLineage, getNeighborhood, getOverview, getSchema, getStoreStats, searchKnowledge, type GraphBundle, type OverviewResponse, type Schema, type StoreStats } from "../../lib/api";
import { SAMPLE_PROMPTS } from "../../lib/askModel";
import { connectionsOf, filterKinds, fromBundle, KIND_COLOR, type GraphEdge, type GraphNode } from "../../lib/graphModel";
import { useSizeClass } from "../../lib/useSizeClass";
import { Button, EmptyState, Sheet, StatusChip, cx } from "../ui";
import { ErrorNotice } from "../ErrorNotice";
import { GraphCanvas } from "./GraphCanvas";

type Mode = "graph" | "lineage";
type Dir = "up" | "down" | "both";

const SEED_KEY = "rippleops.seed";
const entityId = (pathEntry: string) => (pathEntry.includes(":") ? pathEntry.split(":").slice(1).join(":") : pathEntry);

function storedSeed(): string {
  try {
    return sessionStorage.getItem(SEED_KEY) ?? "";
  } catch {
    return "";
  }
}

/** One explorer for Graph and Lineage: a search box, a canvas that fills the screen, an inspector for the selected node. */
export function Explorer({ mode }: { mode: Mode }) {
  const [params, setParams] = useSearchParams();
  const size = useSizeClass();
  const docked = size === "expanded" || size === "large" || size === "xl";
  // Graph opens on the whole organisation unless a link names an entity; Lineage remembers the last one.
  const initialSeed = params.get("seed") ?? (mode === "lineage" ? storedSeed() : "");
  const [input, setInput] = useState(initialSeed);
  const [seed, setSeed] = useState(initialSeed);
  const [dir, setDir] = useState<Dir>("both");
  const [hops, setHops] = useState(2);
  const [bundle, setBundle] = useState<GraphBundle | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notFound, setNotFound] = useState(false);
  const [hidden, setHidden] = useState<Set<string>>(new Set());
  const [selected, setSelected] = useState<string | null>(null);
  const [schema, setSchema] = useState<Schema | null>(null);
  const [stats, setStats] = useState<StoreStats | null>(null);
  const [overview, setOverview] = useState<OverviewResponse | null>(null);

  useEffect(() => {
    getSchema().then(setSchema).catch(() => setSchema(null));
    getStoreStats().then(setStats).catch(() => setStats(null));
  }, []);

  // The Graph page opens on the whole organisation. Lineage always starts from a chosen entity.
  const showOverview = mode === "graph" && !seed.trim();
  useEffect(() => {
    if (!showOverview) return;
    let cancelled = false;
    setLoading(true);
    setError(null);
    getOverview(120)
      .then((o) => !cancelled && setOverview(o))
      .catch((e) => !cancelled && setError(String(e)))
      .finally(() => !cancelled && setLoading(false));
    return () => {
      cancelled = true;
    };
  }, [showOverview]);

  useEffect(() => {
    if (!seed.trim()) {
      setBundle(null);
      return;
    }
    let cancelled = false;
    setLoading(true);
    setError(null);
    setNotFound(false);
    (async () => {
      try {
        let b = mode === "graph" ? await getNeighborhood(seed, hops) : await getLineage(seed, dir, hops);
        if ((b.nodes ?? []).length === 0 && mode === "graph") {
          // Not an entity id: treat the text as a question and start from the first entity it finds.
          const hit = (await searchKnowledge(seed)) as { graph_path?: string[] };
          const first = hit.graph_path?.[0];
          if (first && entityId(first) !== seed) {
            const id = entityId(first);
            if (!cancelled) {
              setSeed(id);
              setInput(id);
            }
            return;
          }
        }
        if (cancelled) return;
        setBundle(b);
        setNotFound((b.nodes ?? []).length === 0);
        try {
          sessionStorage.setItem(SEED_KEY, seed);
        } catch {
          /* ignore */
        }
      } catch (e) {
        if (!cancelled) {
          setBundle(null);
          setError(String(e));
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [seed, dir, hops, mode]);

  const source = showOverview ? overview : bundle;
  const all = useMemo(() => (source ? fromBundle(source) : { nodes: [] as GraphNode[], edges: [] as GraphEdge[] }), [source]);
  const view = useMemo(() => filterKinds(all.nodes, all.edges, hidden), [all, hidden]);
  const kinds = useMemo(() => [...new Set(all.nodes.map((n) => n.kind))].sort(), [all.nodes]);
  const node = view.nodes.find((n) => n.id === selected) ?? null;
  const emptyOrg = showOverview && overview !== null && overview.nodes.length === 0;
  const empty = (!seed.trim() && !showOverview) || emptyOrg;

  function go(next: string) {
    const v = next.trim();
    setSelected(null);
    setSeed(v);
    setInput(v);
    setParams(v ? { seed: v } : {}, { replace: true });
  }
  function submit(e: FormEvent) {
    e.preventDefault();
    go(input);
  }
  function toggle(kind: string) {
    setHidden((h) => {
      const n = new Set(h);
      if (n.has(kind)) n.delete(kind);
      else n.add(kind);
      return n;
    });
  }

  const title = mode === "graph" ? "Graph" : "Lineage";
  const details = node && (
    <NodeDetails node={node} nodes={view.nodes} edges={view.edges} mode={mode} onSelect={setSelected} onRecenter={() => go(node.id)} />
  );

  return (
    <div className="flex h-[calc(100dvh-7.5rem)] min-h-0 flex-col sm:h-[calc(100dvh-3.5rem)]" data-testid="explorer" data-size={size}>
      <div className="flex flex-wrap items-center gap-3 border-b border-line px-4 py-3 md:px-6">
        <h1 className="mr-2 text-lg font-semibold text-fg">{title}</h1>
        <form onSubmit={submit} className="flex min-w-0 flex-1 basis-64 items-center gap-2">
          <label className="relative block min-w-0 flex-1">
            <span className="sr-only">Entity or question</span>
            <Search aria-hidden size={16} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-subtle" />
            <input
              value={input}
              onChange={(e) => setInput(e.target.value)}
              placeholder="Machine, part, ticket, or a question"
              className="touch w-full rounded-full border border-line bg-surface pl-9 pr-4 text-sm text-fg placeholder:text-subtle focus:border-blue focus:shadow-[0_0_0_3px_rgba(52,60,237,0.18)] focus:outline-none"
            />
          </label>
          <Button type="submit" variant="primary" disabled={!input.trim() || loading}>
            {loading ? "Loading…" : "Explore"}
          </Button>
        </form>
        <label className="flex items-center gap-2 text-sm text-muted">
          Hops
          <select value={hops} onChange={(e) => setHops(Number(e.target.value))} className="touch rounded-md border border-line bg-surface px-2 text-fg">
            {[1, 2, 3].map((h) => (
              <option key={h}>{h}</option>
            ))}
          </select>
        </label>
        {mode === "lineage" && (
          <label className="flex items-center gap-2 text-sm text-muted">
            Direction
            <select value={dir} onChange={(e) => setDir(e.target.value as Dir)} className="touch rounded-md border border-line bg-surface px-2 text-fg">
              <option value="both">Both</option>
              <option value="up">Upstream</option>
              <option value="down">Downstream</option>
            </select>
          </label>
        )}
      </div>

      <div className="flex flex-wrap items-center gap-2 border-b border-line px-4 py-2 md:px-6" aria-label="Legend and store">
        {kinds.length > 0 && (
          <ul aria-label="Show node types" className="flex flex-wrap gap-1.5">
            {kinds.map((k) => (
              <li key={k}>
                <button
                  type="button"
                  aria-pressed={!hidden.has(k)}
                  onClick={() => toggle(k)}
                  className={cx("pressable inline-flex min-h-8 items-center gap-1.5 rounded-full border px-3 text-sm", hidden.has(k) ? "border-line text-subtle line-through" : "border-line text-fg")}
                >
                  <span aria-hidden className="h-2.5 w-2.5 rounded-full" style={{ background: KIND_COLOR[k] }} />
                  {k}
                  <span className="tabular-nums text-subtle">{all.nodes.filter((n) => n.kind === k).length}</span>
                </button>
              </li>
            ))}
          </ul>
        )}
        <span className="flex-1" />
        {showOverview && overview && (
          <span role="status" className="text-xs text-muted">
            Whole organisation: {overview.shown === overview.total_nodes ? `all ${overview.total_nodes} entities` : `the ${overview.shown} most connected of ${overview.total_nodes} entities`}, {overview.edges.length} relationships. Click one to explore around it.
          </span>
        )}
        {!showOverview && mode === "graph" && (
          <Button variant="ghost" onClick={() => go("")}>
            Back to organisation
          </Button>
        )}
        {stats && (
          <span className="flex flex-wrap items-center gap-1.5 text-xs text-muted" title="Counts from the organisation's graph store. `make inspect` queries the same store.">
            <StatusChip tone="info">{stats.mode}</StatusChip>
            <span className="font-mono">{stats.store}</span>
            <span>
              {stats.nodes} nodes · {stats.edges} edges · {stats.chunks} chunks
            </span>
          </span>
        )}
      </div>

      {error && <ErrorNotice error={error} className="m-4" />}

      <div className="flex min-h-0 flex-1">
        <div className="relative min-w-0 flex-1">
          {empty ? (
            <div className="flex h-full items-center justify-center overflow-y-auto">
              {(schema?.chunk_count ?? 0) === 0 && stats?.nodes === 0 ? (
                <EmptyState
                  title="The graph is empty"
                  description="Connect a source and RippleOps will build the graph from it."
                  action={
                    <Link to="/app/knowledge/connectors" className="pressable touch inline-flex items-center rounded-md bg-primary px-5 text-sm font-semibold text-on-primary">
                      Connect a source
                    </Link>
                  }
                />
              ) : (
                <div className="mx-auto max-w-md space-y-3 px-4 py-8 text-center">
                  <h2 className="text-lg font-semibold text-fg">Start from something you know</h2>
                  <p className="text-sm text-muted">Type a machine, part or ticket id above, or start from a question.</p>
                  <ul className="flex flex-wrap justify-center gap-2">
                    {SAMPLE_PROMPTS.slice(0, 2).map((p) => (
                      <li key={p.text}>
                        <button type="button" onClick={() => go(p.text)} className="pressable touch max-w-[320px] truncate rounded-full border border-line px-3 text-sm text-muted hover:text-fg">
                          {p.text}
                        </button>
                      </li>
                    ))}
                  </ul>
                </div>
              )}
            </div>
          ) : notFound && !loading ? (
            <EmptyState title="Nothing found" description={`No entity or answer matches "${seed}". Try a machine, part or ticket id.`} />
          ) : (
            <GraphCanvas nodes={view.nodes} edges={view.edges} selected={selected} onSelect={setSelected} seed={seed} overview={showOverview} />
          )}
          {bundle?.truncated && (
            <p role="status" className="absolute left-3 top-3 rounded-md border border-line bg-surface px-3 py-1 text-xs text-muted">
              Showing the nearest {all.nodes.length} nodes. Reduce hops to see less.
            </p>
          )}
        </div>
        {docked && (
          <aside aria-label="Details" className="w-[360px] shrink-0 overflow-y-auto border-l border-line bg-surface">
            {details || (
              <div className="flex h-full flex-col items-center justify-center gap-2 p-6 text-center">
                <span aria-hidden className="flex h-10 w-10 items-center justify-center rounded-full bg-sunken text-subtle">
                  <Search size={18} />
                </span>
                <p className="text-sm font-medium text-fg">Nothing selected</p>
                <p className="max-w-[26ch] text-sm text-muted">Select a node to see what it is, where it came from and what it connects to.</p>
              </div>
            )}
          </aside>
        )}
      </div>
      {!docked && (
        <Sheet open={!!node} onClose={() => setSelected(null)} title="Details" side={size === "compact" ? "bottom" : "right"}>
          {details}
        </Sheet>
      )}
    </div>
  );
}

function NodeDetails({ node, nodes, edges, mode, onSelect, onRecenter }: { node: GraphNode; nodes: GraphNode[]; edges: GraphEdge[]; mode: Mode; onSelect: (id: string) => void; onRecenter: () => void }) {
  const links = connectionsOf(node.id, nodes, edges);
  const props = Object.entries(node.meta ?? {});
  return (
    <div className="space-y-5 p-4">
      {/* Inspector header like a workflow node: a tile in the node's colour, its name, its type. */}
      <div className="flex items-start gap-3">
        <span aria-hidden className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg" style={{ background: `color-mix(in srgb, ${KIND_COLOR[node.kind]} 14%, transparent)` }}>
          <span className="h-3.5 w-3.5 rounded-full" style={{ background: KIND_COLOR[node.kind] }} />
        </span>
        <div className="min-w-0 flex-1">
          <h2 className="break-words text-lg font-semibold text-fg">{node.label}</h2>
          <div className="mt-1 flex flex-wrap items-center gap-2">
            <StatusChip>{node.kind}</StatusChip>
            <span className="break-all font-mono text-xs text-subtle">{node.id}</span>
          </div>
        </div>
      </div>

      {props.length > 0 && (
        <section aria-label="Properties">
          <h3 className="mb-1 text-sm font-semibold text-fg">Properties</h3>
          <dl className="divide-y divide-line rounded-md border border-line text-sm">
            {props.map(([k, v]) => (
              <div key={k} className="grid grid-cols-[110px_minmax(0,1fr)] gap-2 px-3 py-2">
                <dt className="truncate text-muted">{k}</dt>
                <dd className="break-words text-fg">{String(v)}</dd>
              </div>
            ))}
          </dl>
        </section>
      )}

      <section aria-label="Connections">
        <h3 className="mb-1 text-sm font-semibold text-fg">Connections ({links.length})</h3>
        {links.length === 0 ? (
          <p className="text-sm text-muted">No connections in view.</p>
        ) : (
          <ul className="space-y-1">
            {links.map(({ edge, other, outgoing }) => (
              <li key={edge.id}>
                <button type="button" onClick={() => onSelect(other.id)} className="pressable touch flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm hover:bg-fg/[0.06]">
                  <span aria-hidden className="h-2.5 w-2.5 shrink-0 rounded-full" style={{ background: KIND_COLOR[other.kind] }} />
                  <span className="min-w-0 flex-1 truncate text-fg">{other.label}</span>
                  <span className="shrink-0 font-mono text-xs text-subtle">
                    {outgoing ? "" : "← "}
                    {edge.type}
                    {outgoing ? " →" : ""}
                  </span>
                </button>
              </li>
            ))}
          </ul>
        )}
      </section>

      <div className="flex flex-wrap gap-2">
        <Button variant="primary" onClick={onRecenter}>
          Re-center here
        </Button>
        {mode === "graph" && (
          <Link to={`/app/knowledge/lineage?seed=${encodeURIComponent(node.id)}`} className="pressable touch inline-flex items-center rounded-md border border-line px-4 text-sm font-semibold text-fg hover:bg-fg/[0.06]">
            Open lineage
          </Link>
        )}
        <Link to={`/app/ask?q=${encodeURIComponent(node.label)}`} className="pressable touch inline-flex items-center rounded-md border border-line px-4 text-sm font-semibold text-fg hover:bg-fg/[0.06]">
          Ask about this
        </Link>
      </div>
    </div>
  );
}
