import { Maximize, Minus, Plus } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState, type PointerEvent as RPointerEvent } from "react";
import { forceLayout, IDENTITY, zoomAt, type View } from "../../lib/graphLayout";
import { KIND_COLOR, type GraphEdge, type GraphNode } from "../../lib/graphModel";
import { IconButton } from "../ui";

type Props = {
  nodes: GraphNode[];
  edges: GraphEdge[];
  selected: string | null;
  onSelect: (id: string | null) => void;
  seed?: string | null;
  /** Overview mode: group nodes by type and size them by how connected they are. */
  overview?: boolean;
};

const PAD = 48;
const LABEL = 12; // px, constant on screen at every zoom level

function short(s: string, n = 20): string {
  return s.length > n ? `${s.slice(0, n - 1)}…` : s;
}

/**
 * A fluid graph canvas: it fills whatever box it is given (no fixed viewBox), re-measures with ResizeObserver,
 * pans by dragging, zooms with the wheel or the buttons. Nodes and labels keep their pixel size, so text stays
 * at 12px or more at any zoom and any screen.
 */
export function GraphCanvas({ nodes, edges, selected, onSelect, seed, overview }: Props) {
  const box = useRef<HTMLDivElement>(null);
  const [size, setSize] = useState({ w: 0, h: 0 });
  const [view, setView] = useState<View>(IDENTITY);
  const [hover, setHover] = useState<string | null>(null);
  const drag = useRef<{ x: number; y: number; moved: boolean } | null>(null);

  useEffect(() => {
    const el = box.current;
    if (!el) return;
    const ro = new ResizeObserver(([e]) => setSize({ w: Math.round(e.contentRect.width), h: Math.round(e.contentRect.height) }));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const layout = useMemo(() => forceLayout(nodes, edges, 220, { cluster: !!overview }), [nodes, edges, overview]);
  const fit = useCallback(() => setView(IDENTITY), []);
  useEffect(fit, [nodes, fit]);

  const at = (id: string) => {
    const p = layout[id];
    if (!p || size.w === 0) return null;
    const x = PAD + p.x * Math.max(size.w - 2 * PAD, 1);
    const y = PAD + p.y * Math.max(size.h - 2 * PAD, 1);
    return { x: x * view.k + view.tx, y: y * view.k + view.ty };
  };

  const near = useMemo(() => {
    const s = new Set<string>();
    if (!selected) return s;
    s.add(selected);
    for (const e of edges) {
      if (e.source === selected) s.add(e.target);
      if (e.target === selected) s.add(e.source);
    }
    return s;
  }, [selected, edges]);

  function onWheel(e: React.WheelEvent) {
    const r = box.current!.getBoundingClientRect();
    setView((v) => zoomAt(v, e.deltaY < 0 ? 1.15 : 1 / 1.15, e.clientX - r.left, e.clientY - r.top));
  }
  function down(e: RPointerEvent) {
    if ((e.target as Element).closest("[data-node],button")) return;
    drag.current = { x: e.clientX, y: e.clientY, moved: false };
    (e.currentTarget as Element).setPointerCapture(e.pointerId);
  }
  function move(e: RPointerEvent) {
    const d = drag.current;
    if (!d) return;
    const dx = e.clientX - d.x;
    const dy = e.clientY - d.y;
    if (Math.abs(dx) + Math.abs(dy) > 3) d.moved = true;
    d.x = e.clientX;
    d.y = e.clientY;
    setView((v) => ({ ...v, tx: v.tx + dx, ty: v.ty + dy }));
  }
  function up() {
    const d = drag.current;
    drag.current = null;
    if (d && !d.moved) onSelect(null);
  }
  const center = () => ({ x: size.w / 2, y: size.h / 2 });

  return (
    <div
      ref={box}
      data-testid="graph-canvas"
      className="relative h-full min-h-[320px] w-full touch-none select-none overflow-hidden bg-canvas bg-[radial-gradient(circle,var(--line)_1px,transparent_1px)] [background-size:20px_20px]"
      onWheel={onWheel}
      onPointerDown={down}
      onPointerMove={move}
      onPointerUp={up}
      onPointerCancel={() => (drag.current = null)}
    >
      <svg width={size.w} height={size.h} role="group" aria-label={`Graph with ${nodes.length} nodes and ${edges.length} connections`} className="absolute inset-0">
        {edges.map((e) => {
          const a = at(e.source);
          const b = at(e.target);
          if (!a || !b) return null;
          const lit = !selected || (near.has(e.source) && near.has(e.target));
          const showType = lit && (view.k >= 1.4 || (selected && (e.source === selected || e.target === selected)));
          return (
            <g key={e.id} opacity={lit ? 1 : 0.15}>
              <line x1={a.x} y1={a.y} x2={b.x} y2={b.y} stroke="var(--blue)" strokeOpacity={0.5} strokeWidth={1.5} />
              {showType && (
                <text x={(a.x + b.x) / 2} y={(a.y + b.y) / 2 - 4} textAnchor="middle" fontSize={LABEL} fontFamily="IBM Plex Mono, monospace" fill="var(--muted)" stroke="var(--surface-sunken)" strokeWidth={3} paintOrder="stroke">
                  {e.type}
                </text>
              )}
            </g>
          );
        })}
        {nodes.map((n) => {
          const p = at(n.id);
          if (!p) return null;
          const isSel = selected === n.id;
          const dim = selected && !near.has(n.id);
          const base = overview ? 6 + Math.min(10, (n.degree ?? 0) * 1.5) : n.id === seed ? 10 : 8;
          const r = isSel ? base + 3 : base;
          return (
            <g
              key={n.id}
              data-node={n.id}
              role="button"
              tabIndex={0}
              aria-label={`${short(n.label)}, ${n.kind}`}
              aria-pressed={isSel}
              opacity={dim ? 0.25 : 1}
              className="cursor-pointer outline-none [&:focus-visible>circle:first-child]:stroke-[3px]"
              onPointerEnter={() => setHover(n.id)}
              onPointerLeave={() => setHover(null)}
              onClick={(e) => {
                e.stopPropagation();
                onSelect(n.id);
              }}
              onKeyDown={(e) => {
                if (e.key === "Enter" || e.key === " ") {
                  e.preventDefault();
                  onSelect(n.id);
                }
              }}
            >
              <circle cx={p.x} cy={p.y} r={r} fill={KIND_COLOR[n.kind]} stroke={isSel || hover === n.id ? "var(--fg)" : "var(--canvas)"} strokeWidth={2} />
              <circle cx={p.x} cy={p.y} r={Math.max(r + 8, 18)} fill="transparent" />
              <text aria-hidden x={p.x} y={p.y + r + LABEL + 2} textAnchor="middle" fontSize={LABEL} fontFamily="Inter Variable, Inter, sans-serif" fontWeight={isSel ? 600 : 500} fill="var(--fg)" stroke="var(--surface-sunken)" strokeWidth={3} paintOrder="stroke">
                {short(n.label)}
              </text>
            </g>
          );
        })}
      </svg>
      <div className="absolute bottom-3 right-3 flex flex-col overflow-hidden rounded-md border border-line bg-surface">
        <IconButton label="Zoom in" onClick={() => setView((v) => zoomAt(v, 1.3, center().x, center().y))}>
          <Plus aria-hidden size={18} />
        </IconButton>
        <IconButton label="Zoom out" onClick={() => setView((v) => zoomAt(v, 1 / 1.3, center().x, center().y))}>
          <Minus aria-hidden size={18} />
        </IconButton>
        <IconButton label="Fit to screen" onClick={fit}>
          <Maximize aria-hidden size={18} />
        </IconButton>
      </div>
    </div>
  );
}
