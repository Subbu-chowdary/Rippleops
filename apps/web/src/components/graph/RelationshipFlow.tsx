import { useEffect, useMemo, useRef, useState } from "react";
import type { RelationshipGroup } from "../../lib/api";
import { KIND_COLOR, type NodeKind } from "../../lib/graphModel";
import { chordLayout, flowLayout } from "../../lib/relationshipFlow";

export function kindColor(kind: string): string {
  return KIND_COLOR[kind as NodeKind] ?? "var(--subtle)";
}

type Props = { groups: RelationshipGroup[]; mode: "flow" | "chord"; active: string | null; onActive: (key: string | null) => void };
export const groupKey = (g: RelationshipGroup) => `${g.source_kind}|${g.type}|${g.target_kind}`;

const LABEL = 12;
const NODE_W = 14;

function useSize() {
  const ref = useRef<HTMLDivElement>(null);
  const [size, setSize] = useState({ w: 0, h: 0 });
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const ro = new ResizeObserver(([e]) => setSize({ w: Math.round(e.contentRect.width), h: Math.round(e.contentRect.height) }));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  return { ref, ...size };
}

/** Relationships between kinds of entity, as a flow (source kinds to target kinds) or a chord diagram (kinds around a circle). */
export function RelationshipFlow({ groups, mode, active, onActive }: Props) {
  const { ref, w, h } = useSize();
  return (
    <div ref={ref} data-testid="relationship-canvas" className="relative h-full min-h-[360px] w-full overflow-hidden bg-sunken">
      {w > 0 && (mode === "flow" ? <Flow groups={groups} w={w} h={h} active={active} onActive={onActive} /> : <Chord groups={groups} w={w} h={h} active={active} onActive={onActive} />)}
    </div>
  );
}

type Inner = { groups: RelationshipGroup[]; w: number; h: number; active: string | null; onActive: (k: string | null) => void };

function Flow({ groups, w, h, active, onActive }: Inner) {
  const flow = useMemo(() => flowLayout(groups, h, 24, 14), [groups, h]);
  const margin = Math.min(150, Math.max(96, w * 0.14)); // room for labels
  const xl = margin;
  const xr = w - margin;
  return (
    <svg width={w} height={h} role="group" aria-label={`Relationship flow, ${groups.length} relationship groups`} onPointerLeave={() => onActive(null)}>
      {flow.links.map((l) => {
        const key = groupKey(l.group);
        const dim = active && active !== key;
        const mid = (xl + NODE_W + xr - NODE_W) / 2;
        return (
          <path
            key={key}
            d={`M ${xl + NODE_W} ${l.y0} C ${mid} ${l.y0}, ${mid} ${l.y1}, ${xr - NODE_W} ${l.y1}`}
            fill="none"
            stroke={kindColor(l.group.source_kind)}
            strokeWidth={Math.max(l.w, 1.5)}
            strokeOpacity={dim ? 0.1 : active === key ? 0.85 : 0.45}
            onPointerEnter={() => onActive(key)}
            onClick={() => onActive(active === key ? null : key)}
            style={{ cursor: "pointer" }}
          >
            <title>{`${l.group.source_kind} ${l.group.type} ${l.group.target_kind}: ${l.group.count}`}</title>
          </path>
        );
      })}
      {flow.nodes.map((n) => {
        const left = n.side === "source";
        const x = left ? xl : xr - NODE_W;
        return (
          <g key={`${n.side}-${n.kind}`}>
            <rect x={x} y={n.y} width={NODE_W} height={Math.max(n.h, 4)} rx={3} fill={kindColor(n.kind)} />
            <text x={left ? x - 8 : x + NODE_W + 8} y={n.y + Math.max(n.h, 4) / 2} dy="0.35em" textAnchor={left ? "end" : "start"} fontSize={LABEL} fontWeight={600} fill="var(--fg)" fontFamily="Inter Variable, Inter, sans-serif">
              {n.kind} <tspan fill="var(--muted)" fontWeight={400}>{n.total}</tspan>
            </text>
          </g>
        );
      })}
    </svg>
  );
}

function Chord({ groups, w, h, active, onActive }: Inner) {
  const c = useMemo(() => chordLayout(groups), [groups]);
  const cx = w / 2;
  const cy = h / 2;
  const R = Math.max(Math.min(w, h) / 2 - 70, 60);
  const pt = (a: number, r = R) => ({ x: cx + r * Math.sin(a), y: cy - r * Math.cos(a) });
  const ring = 12;
  return (
    <svg width={w} height={h} role="group" aria-label={`Relationship chord diagram, ${groups.length} relationship groups`} onPointerLeave={() => onActive(null)}>
      {c.chords.map((ch) => {
        const key = groupKey(ch.group);
        const p = pt(ch.a0);
        const q = pt(ch.a1);
        const dim = active && active !== key;
        return (
          <path
            key={key}
            d={`M ${p.x} ${p.y} Q ${cx} ${cy} ${q.x} ${q.y}`}
            fill="none"
            stroke={kindColor(ch.group.source_kind)}
            strokeWidth={Math.max(ch.w * R, 1.5)}
            strokeLinecap="butt"
            strokeOpacity={dim ? 0.08 : active === key ? 0.9 : 0.45}
            onPointerEnter={() => onActive(key)}
            onClick={() => onActive(active === key ? null : key)}
            style={{ cursor: "pointer" }}
          >
            <title>{`${ch.group.source_kind} ${ch.group.type} ${ch.group.target_kind}: ${ch.group.count}`}</title>
          </path>
        );
      })}
      {c.arcs.map((a) => {
        const p0 = pt(a.start, R + ring);
        const p1 = pt(a.end, R + ring);
        const q0 = pt(a.start, R);
        const q1 = pt(a.end, R);
        const large = a.end - a.start > Math.PI ? 1 : 0;
        const mid = pt((a.start + a.end) / 2, R + ring + 16);
        const right = mid.x >= cx;
        return (
          <g key={a.kind}>
            <path d={`M ${q0.x} ${q0.y} L ${p0.x} ${p0.y} A ${R + ring} ${R + ring} 0 ${large} 1 ${p1.x} ${p1.y} L ${q1.x} ${q1.y} A ${R} ${R} 0 ${large} 0 ${q0.x} ${q0.y} Z`} fill={kindColor(a.kind)} />
            <text x={mid.x} y={mid.y} dy="0.35em" textAnchor={Math.abs(mid.x - cx) < 8 ? "middle" : right ? "start" : "end"} fontSize={LABEL} fontWeight={600} fill="var(--fg)" fontFamily="Inter Variable, Inter, sans-serif">
              {a.kind} <tspan fill="var(--muted)" fontWeight={400}>{a.total}</tspan>
            </text>
          </g>
        );
      })}
    </svg>
  );
}
