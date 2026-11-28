import { useEffect, useMemo, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { PageHeader } from "../components/PageHeader";
import { Inspector } from "../components/Inspector";
import { getLineage, getSchema } from "../lib/api";
import {
  KIND_COLOR,
  layoutNodes,
  type GraphEdge,
  type GraphNode,
  type NodeKind,
} from "../lib/graphModel";

function asKind(raw: string | undefined): NodeKind {
  const k = (raw || "Chunk") as NodeKind;
  return k in KIND_COLOR ? k : "Chunk";
}

type Dir = "up" | "down" | "both";

export function LineageView() {
  const [params] = useSearchParams();
  const initial =
    params.get("seed") ||
    (typeof sessionStorage !== "undefined" ? sessionStorage.getItem("rippleops.seed") : null) ||
    "";
  const [seed, setSeed] = useState(initial);
  const [seedInput, setSeedInput] = useState(initial);
  const [dir, setDir] = useState<Dir>("both");
  const [hops, setHops] = useState(2);
  const [selected, setSelected] = useState<string | null>(seed || null);
  const [tab, setTab] = useState("summary");
  const [liveNodes, setLiveNodes] = useState<GraphNode[]>([]);
  const [liveEdges, setLiveEdges] = useState<GraphEdge[]>([]);
  const [entityIds, setEntityIds] = useState<string[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [emptyOrg, setEmptyOrg] = useState(false);

  useEffect(() => {
    getSchema()
      .then((s) => {
        const counts = s.node_counts || {};
        const total = Object.values(counts).reduce((a, b) => a + (typeof b === "number" ? b : 0), 0);
        setEmptyOrg(total === 0 && !(s.chunk_count > 0));
      })
      .catch(() => setEmptyOrg(false));
  }, []);

  useEffect(() => {
    if (!seed.trim()) {
      setLiveNodes([]);
      setLiveEdges([]);
      setLoading(false);
      return;
    }
    let cancelled = false;
    (async () => {
      setLoading(true);
      try {
        const bundle = await getLineage(seed, dir, hops);
        if (cancelled) return;
        const nodes: GraphNode[] = (bundle.nodes || []).map((n) => {
          const kind = asKind(n.labels && n.labels[0]);
          const label = String(n.properties?.code || n.properties?.name || n.properties?.id || n.id);
          return { id: n.id, label, kind };
        });
        const edges: GraphEdge[] = (bundle.edges || []).map((e, i) => ({
          id: e.id || `e-${i}`,
          source: e.from,
          target: e.to,
          type: e.type,
        }));
        setLiveNodes(nodes);
        setLiveEdges(edges);
        setEntityIds((prev) => {
          const next = new Set(prev);
          nodes.forEach((n) => next.add(n.id));
          return [...next].sort();
        });
        setError(null);
      } catch (e) {
        if (!cancelled) {
          setLiveNodes([]);
          setLiveEdges([]);
          setError(String(e));
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [seed, dir, hops]);

  const nodes = liveNodes;
  const edges = liveEdges;
  const pos = useMemo(() => layoutNodes(nodes), [nodes]);
  const selectedNode = nodes.find((n) => n.id === selected) || null;

  function applySeed(next: string) {
    const v = next.trim();
    setSeed(v);
    setSeedInput(v);
    setSelected(v || null);
    if (v) sessionStorage.setItem("rippleops.seed", v);
    else sessionStorage.removeItem("rippleops.seed");
  }

  return (
    <div>
      <PageHeader
        crumbs={[
          { label: "Console", to: "/app" },
          { label: "Knowledge", to: "/app/knowledge/graph" },
          { label: "Lineage" },
        ]}
        title="Lineage"
        description="Start from a seed entity in your org graph. Empty until you ingest documents or connectors."
      />

      <div className="mb-3 flex flex-wrap items-center gap-2 text-[12px] text-white/50">
        <span className="curve-sm bg-emerald-500/20 px-2 py-0.5 font-semibold text-emerald-300">
          {emptyOrg ? "empty org" : loading ? "loading…" : "live store"}
        </span>
        {error && <span className="text-amber-200/80">{error}</span>}
      </div>

      <div className="mb-4 flex flex-wrap items-end gap-3">
        <label className="text-[12px] text-white/50">
          Seed
          <input
            list="lineage-seeds"
            value={seedInput}
            onChange={(e) => setSeedInput(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") applySeed(seedInput);
            }}
            onBlur={() => applySeed(seedInput)}
            placeholder={emptyOrg ? "Ingest data first…" : "Entity id / code"}
            className="curve-sm ml-2 border border-white/15 bg-steel-900 px-2 py-1.5 text-[13px] text-white"
          />
          <datalist id="lineage-seeds">
            {entityIds.map((id) => (
              <option key={id} value={id} />
            ))}
          </datalist>
        </label>
        <div className="flex gap-1">
          {(["up", "down", "both"] as Dir[]).map((d) => (
            <button
              key={d}
              type="button"
              onClick={() => setDir(d)}
              className={`pressable curve-sm px-3 py-1.5 text-[12px] font-semibold capitalize ${
                dir === d ? "bg-blue text-white" : "bg-white/[0.06] text-white/60"
              }`}
            >
              {d === "up" ? "Upstream" : d === "down" ? "Downstream" : "Both"}
            </button>
          ))}
        </div>
        <button
          type="button"
          onClick={() => setHops((h) => Math.min(4, h + 1))}
          className="pressable curve-sm material px-3 py-1.5 text-[12px] font-semibold"
        >
          Expand hop ({hops})
        </button>
        <button
          type="button"
          onClick={() => setHops(2)}
          className="pressable curve-sm px-3 py-1.5 text-[12px] text-white/45 hover:text-white/70"
        >
          Reset hops
        </button>
      </div>

      <div className="flex flex-col gap-4 lg:flex-row">
        <section className="curve-xl material-elevated min-w-0 flex-1 p-3">
          {!seed.trim() || (!loading && nodes.length === 0) ? (
            <div className="flex min-h-[280px] flex-col items-center justify-center gap-2 px-6 text-center">
              <p className="font-display text-[18px] font-semibold text-white">
                {emptyOrg || !seed.trim() ? "No knowledge yet" : "No lineage for this seed"}
              </p>
              <p className="max-w-md text-[13px] text-white/50">
                {emptyOrg
                  ? "This account starts empty. Upload docs, connect a source, or run ingest — then explore lineage from a real entity."
                  : "Try another entity id, or ingest content that mentions this seed."}
              </p>
              <div className="mt-2 flex gap-2">
                <Link to="/app/knowledge/docs" className="pressable curve-sm bg-blue px-3 py-1.5 text-[12px] font-semibold text-white">
                  Upload docs
                </Link>
                <Link to="/app/knowledge/connectors" className="pressable curve-sm bg-white/[0.08] px-3 py-1.5 text-[12px] font-semibold text-white/80">
                  Connectors
                </Link>
              </div>
            </div>
          ) : (
            <svg viewBox="0 0 640 420" className="h-auto w-full" role="img" aria-label={`Lineage for ${seed}`}>
              <rect width="640" height="420" fill="#0a0f16" rx="16" />
              <defs>
                <marker id="arrow" markerWidth="8" markerHeight="8" refX="6" refY="3" orient="auto">
                  <path d="M0,0 L6,3 L0,6 Z" fill="#4d6ef0" />
                </marker>
              </defs>
              {edges.map((e) => {
                const a = pos[e.source];
                const b = pos[e.target];
                if (!a || !b) return null;
                return (
                  <g key={e.id}>
                    <line x1={a.x} y1={a.y} x2={b.x} y2={b.y} stroke="#4d6ef0" strokeWidth="1.5" markerEnd="url(#arrow)" />
                    <text x={(a.x + b.x) / 2} y={(a.y + b.y) / 2 - 4} textAnchor="middle" fill="#8b97a8" fontSize="8">
                      {e.type}
                    </text>
                  </g>
                );
              })}
              {nodes.map((n) => {
                const p = pos[n.id];
                if (!p) return null;
                const fill = KIND_COLOR[n.kind];
                return (
                  <g
                    key={n.id}
                    role="button"
                    tabIndex={0}
                    onClick={() => setSelected(n.id)}
                    onKeyDown={(e) => {
                      if (e.key === "Enter" || e.key === " ") setSelected(n.id);
                    }}
                    style={{ cursor: "pointer" }}
                  >
                    <circle cx={p.x} cy={p.y} r={selected === n.id ? 16 : 12} fill={fill} opacity={0.9} />
                    <text x={p.x} y={p.y + 28} textAnchor="middle" fill="#e2e8f0" fontSize="10">
                      {n.label}
                    </text>
                  </g>
                );
              })}
            </svg>
          )}
        </section>

        <Inspector
          open={!!selectedNode}
          title={selectedNode?.label || ""}
          subtitle={selectedNode ? `${selectedNode.kind}` : undefined}
          chips={selectedNode ? [selectedNode.kind, dir, "live"] : []}
          activeTab={tab}
          onTabChange={setTab}
          onClose={() => setSelected(null)}
          tabs={[
            {
              id: "summary",
              label: "Summary",
              content: selectedNode && (
                <div className="space-y-2 text-[12px]">
                  <p>
                    Seed-relative lineage for <strong className="text-white">{seed}</strong>.
                  </p>
                  <ul className="font-mono text-[11px] text-white/55">
                    {edges
                      .filter((e) => e.source === selectedNode.id || e.target === selectedNode.id)
                      .map((e) => (
                        <li key={e.id}>
                          {e.type}: {e.source === selectedNode.id ? `→ ${e.target}` : `← ${e.source}`}
                        </li>
                      ))}
                  </ul>
                </div>
              ),
            },
          ]}
          footer={
            selectedNode && (
              <Link
                to={`/app/ask?q=${encodeURIComponent(selectedNode.label)}`}
                className="pressable curve-sm bg-blue px-3 py-1.5 text-[12px] font-semibold text-white"
              >
                Ask about this →
              </Link>
            )
          }
        />
      </div>
    </div>
  );
}
