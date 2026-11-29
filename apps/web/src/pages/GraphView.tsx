import { useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { getSchema, searchKnowledge, type Schema } from "../lib/api";
import { PageHeader } from "../components/PageHeader";
import { Inspector } from "../components/Inspector";
import { KIND_COLOR, displayLabel, layoutNodes, subgraphFromSearch, type GraphNode } from "../lib/graphModel";
import { ErrorNotice } from "../components/ErrorNotice";

type SearchHit = {
  chunks?: { id: string; text: string; page?: number; doc_id?: string }[];
  graph_path?: string[];
  owners?: string[];
  latency_ms?: number;
};

export function GraphView() {
  const [schema, setSchema] = useState<Schema | null>(null);
  const [query, setQuery] = useState("");
  const [hit, setHit] = useState<SearchHit | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [selected, setSelected] = useState<string | null>(null);
  const [hover, setHover] = useState<string | null>(null);
  const [tab, setTab] = useState("summary");

  useEffect(() => {
    getSchema().then(setSchema).catch((e) => setError(String(e)));
  }, []);

  async function runSearch(q = query) {
    setBusy(true);
    setError(null);
    try {
      const data = await searchKnowledge(q);
      setHit(data);
      const path = (data.graph_path as string[]) || [];
      if (path[0]) {
        const id = path[0].includes(":") ? path[0].split(":")[1] : path[0];
        setSelected(id);
        sessionStorage.setItem("rippleops.seed", id);
      }
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }

  const { nodes, edges } = useMemo(
    () => subgraphFromSearch(hit?.graph_path || [], hit?.chunks),
    [hit],
  );
  const pos = useMemo(() => layoutNodes(nodes), [nodes]);
  const selectedNode = nodes.find((n) => n.id === selected) || null;
  const neighborIds = useMemo(() => {
    if (!selected) return new Set<string>();
    const s = new Set<string>([selected]);
    edges.forEach((e) => {
      if (e.source === selected) s.add(e.target);
      if (e.target === selected) s.add(e.source);
    });
    return s;
  }, [selected, edges]);

  function selectNode(n: GraphNode) {
    setSelected(n.id);
    setTab("summary");
    sessionStorage.setItem("rippleops.seed", n.id);
  }

  return (
    <div>
      <PageHeader
        crumbs={[
          { label: "Console", to: "/app" },
          { label: "Knowledge", to: "/app/knowledge/graph" },
          { label: "Graph" },
        ]}
        title="Graph explore"
        description="Search-driven subgraph. Select a node for the inspector — context dims, not disappears."
      />

      {(schema?.chunk_count ?? 0) === 0 && !Object.keys(schema?.node_counts || {}).length && (
        <p className="mb-3 text-sm text-subtle">
          Your org graph is empty. Ingest docs or connectors, then search here.
        </p>
      )}

      <div className="mb-4 flex flex-col gap-2 md:flex-row">
        <input
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={(e) => e.key === "Enter" && runSearch()}
          className="rounded-xl flex-1 border border-fg/10 bg-sunken px-3 py-2 text-fg outline-none focus:border-blue"
          placeholder="Search your org knowledge…"
        />
        <button
          disabled={busy}
          onClick={() => runSearch()}
          className="pressable rounded-xl bg-blue px-4 py-2 text-sm font-semibold text-on-accent disabled:opacity-40"
        >
          {busy ? "Searching…" : "Search"}
        </button>
      </div>

      {error && <ErrorNotice error={error} />}

      <div className="flex flex-col gap-4 lg:flex-row">
        <section className="rounded-xl border border-line bg-surface min-w-0 flex-1 overflow-hidden p-2 md:p-3">
          <div className="mb-2 flex flex-wrap items-center justify-between gap-2 px-1">
            <p className="font-mono text-xs text-blue-soft">
              {(hit?.graph_path || []).map(displayLabel).join(" → ") || "No path yet"}
              {hit?.latency_ms != null ? ` · ${hit.latency_ms} ms` : ""}
            </p>
            <div className="flex flex-wrap gap-2">
              {Object.entries(KIND_COLOR).slice(0, 6).map(([k, c]) => (
                <span key={k} className="flex items-center gap-1 text-xs text-subtle">
                  <span className="inline-block h-2 w-2 rounded-full" style={{ background: c }} />
                  {k}
                </span>
              ))}
            </div>
          </div>
          <svg viewBox="0 0 640 420" className="h-auto w-full">
            <rect width="640" height="420" className="fill-sunken" rx="16" />
            {edges.map((e) => {
              const a = pos[e.source];
              const b = pos[e.target];
              if (!a || !b) return null;
              const active = !selected || (neighborIds.has(e.source) && neighborIds.has(e.target));
              return (
                <g key={e.id} opacity={active ? 1 : 0.15}>
                  <line x1={a.x} y1={a.y} x2={b.x} y2={b.y} stroke="var(--blue)" strokeWidth="1.5" strokeOpacity="0.65" />
                  <text
                    x={(a.x + b.x) / 2}
                    y={(a.y + b.y) / 2 - 6}
                    textAnchor="middle"
                    fill="var(--subtle)"
                    fontSize="8"
                    fontFamily="IBM Plex Mono, monospace"
                  >
                    {e.type}
                  </text>
                </g>
              );
            })}
            {nodes.map((n) => {
              const p = pos[n.id];
              if (!p) return null;
              const dim = selected && !neighborIds.has(n.id);
              const isSel = selected === n.id;
              const isHover = hover === n.id;
              return (
                <g
                  key={n.id}
                  opacity={dim ? 0.2 : 1}
                  style={{ cursor: "pointer" }}
                  onMouseEnter={() => setHover(n.id)}
                  onMouseLeave={() => setHover(null)}
                  onClick={() => selectNode(n)}
                >
                  {(isSel || isHover) && <circle cx={p.x} cy={p.y} r="28" fill={KIND_COLOR[n.kind]} opacity="0.25" />}
                  <circle
                    cx={p.x}
                    cy={p.y}
                    r={isSel ? 16 : 13}
                    fill={KIND_COLOR[n.kind]}
                    stroke={isSel ? "var(--fg)" : "var(--canvas)"}
                    strokeWidth="2"
                  />
                  <text x={p.x} y={p.y + 30} textAnchor="middle" fill="var(--fg)" fontSize="10" fontFamily="IBM Plex Sans, sans-serif">
                    {n.label.length > 16 ? `${n.label.slice(0, 14)}…` : n.label}
                  </text>
                </g>
              );
            })}
          </svg>
          <p className="mt-1 px-1 text-xs text-subtle">
            {nodes.length} nodes · {edges.length} edges · backend {schema?.backend ?? "…"} · {schema?.chunk_count ?? "—"} chunks
          </p>
        </section>

        <Inspector
          open={!!selectedNode}
          title={selectedNode?.label || ""}
          subtitle={selectedNode ? `${selectedNode.kind} · ${selectedNode.id}` : undefined}
          chips={selectedNode ? [selectedNode.kind] : []}
          activeTab={tab}
          onTabChange={setTab}
          onClose={() => setSelected(null)}
          tabs={[
            {
              id: "summary",
              label: "Summary",
              content: selectedNode && (
                <div className="space-y-2">
                  <p>Type-colored node in the plant ontology. Neighbors stay lit; the rest dim.</p>
                  <ul className="space-y-1 font-mono text-xs text-subtle">
                    {edges
                      .filter((e) => e.source === selectedNode.id || e.target === selectedNode.id)
                      .map((e) => (
                        <li key={e.id}>
                          {e.type}: {e.source === selectedNode.id ? e.target : e.source}
                        </li>
                      ))}
                  </ul>
                </div>
              ),
            },
            {
              id: "evidence",
              label: "Evidence",
              content: (
                <ul className="space-y-2">
                  {(hit?.chunks || []).slice(0, 4).map((c) => (
                    <li key={c.id} className="rounded-md bg-black/25 p-2 text-xs">
                      <strong className="text-fg">
                        {c.doc_id} p.{c.page ?? "?"}
                      </strong>
                      <p className="mt-1 text-subtle">{c.text.slice(0, 160)}…</p>
                    </li>
                  ))}
                  {!hit?.chunks?.length && <p className="text-subtle">No chunks for this search.</p>}
                </ul>
              ),
            },
          ]}
          footer={
            selectedNode && (
              <div className="flex flex-wrap gap-2">
                <Link
                  to={`/app/knowledge/lineage?seed=${encodeURIComponent(selectedNode.id)}`}
                  className="pressable rounded-md bg-blue px-3 py-1.5 text-xs font-semibold text-on-accent"
                >
                  Open lineage
                </Link>
                <Link
                  to={`/app/ask?q=${encodeURIComponent(selectedNode.label)}`}
                  className="pressable rounded-md border border-line bg-surface px-3 py-1.5 text-xs font-semibold"
                >
                  Use in Ask
                </Link>
              </div>
            )
          }
        />
      </div>
    </div>
  );
}
