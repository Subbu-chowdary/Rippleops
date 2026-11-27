import { useMemo, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { PageHeader } from "../components/PageHeader";
import { Inspector } from "../components/Inspector";
import { KIND_COLOR, PLANT_NODES, layoutNodes, lineageHops } from "../lib/graphModel";

type Dir = "up" | "down" | "both";

export function LineageView() {
  const [params] = useSearchParams();
  const initial =
    params.get("seed") ||
    (typeof sessionStorage !== "undefined" ? sessionStorage.getItem("rippleops.seed") : null) ||
    "LINE3-COMP";
  const [seed, setSeed] = useState(initial);
  const [dir, setDir] = useState<Dir>("both");
  const [hops, setHops] = useState(2);
  const [selected, setSelected] = useState<string | null>(seed);
  const [tab, setTab] = useState("summary");

  const { nodes, edges } = useMemo(() => lineageHops(seed, dir, hops), [seed, dir, hops]);
  const pos = useMemo(() => layoutNodes(nodes), [nodes]);
  const selectedNode = nodes.find((n) => n.id === selected) || null;

  return (
    <div>
      <PageHeader
        crumbs={[
          { label: "Console", to: "/app" },
          { label: "Knowledge", to: "/app/knowledge/graph" },
          { label: "Lineage" },
        ]}
        title="Lineage"
        description="Start from a seed entity. Expand a few hops upstream / downstream — not the whole plant at once."
      />

      <div className="mb-4 flex flex-wrap items-end gap-3">
        <label className="text-[12px] text-white/50">
          Seed
          <select
            value={seed}
            onChange={(e) => {
              setSeed(e.target.value);
              setSelected(e.target.value);
              sessionStorage.setItem("rippleops.seed", e.target.value);
            }}
            className="curve-sm ml-2 border border-white/15 bg-steel-900 px-2 py-1.5 text-[13px] text-white"
          >
            {PLANT_NODES.map((n) => (
              <option key={n.id} value={n.id}>
                {n.label} ({n.kind})
              </option>
            ))}
          </select>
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
          <svg viewBox="0 0 640 420" className="h-auto w-full">
            <rect width="640" height="420" fill="#0a0f16" rx="16" />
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
            <defs>
              <marker id="arrow" markerWidth="6" markerHeight="6" refX="5" refY="3" orient="auto">
                <path d="M0,0 L6,3 L0,6 Z" fill="#4d6ef0" />
              </marker>
            </defs>
            {nodes.map((n) => {
              const p = pos[n.id];
              if (!p) return null;
              const isSeed = n.id === seed;
              const isSel = n.id === selected;
              return (
                <g key={n.id} style={{ cursor: "pointer" }} onClick={() => setSelected(n.id)}>
                  {isSeed && <circle cx={p.x} cy={p.y} r="26" fill="#1736EF" opacity="0.3" />}
                  <circle
                    cx={p.x}
                    cy={p.y}
                    r={isSel ? 15 : 12}
                    fill={KIND_COLOR[n.kind]}
                    stroke={isSeed ? "#fff" : "#1a222c"}
                    strokeWidth={isSeed ? 2.5 : 2}
                  />
                  <text x={p.x} y={p.y + 28} textAnchor="middle" fill="#d5dde7" fontSize="10">
                    {n.label}
                  </text>
                </g>
              );
            })}
          </svg>
          <p className="mt-2 text-[11px] text-white/35">
            {nodes.length} nodes · {edges.length} edges · {dir} · {hops} hop(s)
          </p>
        </section>

        <Inspector
          open={!!selectedNode}
          title={selectedNode?.label || ""}
          subtitle={selectedNode ? `${selectedNode.kind}` : undefined}
          chips={selectedNode ? [selectedNode.kind, dir] : []}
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
                    Seed-relative lineage for <strong className="text-white">{seed}</strong>. Edges show how tickets, fixes,
                    parts, and people connect.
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
                to={`/app/knowledge/graph`}
                className="pressable curve-sm bg-blue px-3 py-1.5 text-[12px] font-semibold text-white"
                onClick={() => sessionStorage.setItem("rippleops.seed", selectedNode.id)}
              >
                Open in Graph
              </Link>
            )
          }
        />
      </div>
    </div>
  );
}
