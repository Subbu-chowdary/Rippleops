import type { GraphEdge, GraphNode } from "./graphModel";

export type Point = { x: number; y: number };

/**
 * Deterministic force-directed layout in the unit square. The same graph always lands in the same place
 * (no randomness), so the picture does not jump between renders or between users.
 */
export function forceLayout(nodes: GraphNode[], edges: GraphEdge[], iterations = 220, opts: { cluster?: boolean } = {}): Record<string, Point> {
  const n = nodes.length;
  const pos: Record<string, Point> = {};
  if (n === 0) return pos;
  if (n === 1) return { [nodes[0].id]: { x: 0.5, y: 0.5 } };

  // Start on a circle, grouped by kind so same-kind nodes begin near each other.
  const ordered = [...nodes].sort((a, b) => a.kind.localeCompare(b.kind) || a.id.localeCompare(b.id));
  ordered.forEach((node, i) => {
    const a = (2 * Math.PI * i) / n;
    pos[node.id] = { x: 0.5 + 0.35 * Math.cos(a), y: 0.5 + 0.35 * Math.sin(a) };
  });

  // Optional grouping: each node type gets a home on a ring and nodes drift toward it, so a large graph
  // reads as neighbourhoods (machines here, parts there) instead of a hairball.
  const kinds = [...new Set(ordered.map((x) => x.kind))];
  const home: Record<string, Point> = {};
  kinds.forEach((k, i) => {
    const a = (2 * Math.PI * i) / Math.max(kinds.length, 1);
    home[k] = { x: 0.5 + 0.3 * Math.cos(a), y: 0.5 + 0.3 * Math.sin(a) };
  });
  const kindOf: Record<string, string> = Object.fromEntries(ordered.map((x) => [x.id, x.kind]));
  const index = new Set(nodes.map((x) => x.id));
  const links = edges.filter((e) => index.has(e.source) && index.has(e.target) && e.source !== e.target);
  const k = Math.sqrt(1 / n) * 0.9; // ideal edge length
  let temp = 0.12;
  const ids = ordered.map((x) => x.id);

  for (let it = 0; it < iterations; it++) {
    const disp: Record<string, Point> = {};
    for (const id of ids) disp[id] = { x: 0, y: 0 };
    for (let i = 0; i < n; i++) {
      for (let j = i + 1; j < n; j++) {
        const a = pos[ids[i]];
        const b = pos[ids[j]];
        let dx = a.x - b.x;
        let dy = a.y - b.y;
        let d = Math.hypot(dx, dy);
        if (d < 1e-4) {
          dx = ((i * 7 + j) % 5) * 1e-3 + 1e-3;
          dy = ((i + j * 3) % 5) * 1e-3 + 1e-3;
          d = Math.hypot(dx, dy);
        }
        const f = (k * k) / d;
        disp[ids[i]].x += (dx / d) * f;
        disp[ids[i]].y += (dy / d) * f;
        disp[ids[j]].x -= (dx / d) * f;
        disp[ids[j]].y -= (dy / d) * f;
      }
    }
    for (const e of links) {
      const a = pos[e.source];
      const b = pos[e.target];
      const dx = a.x - b.x;
      const dy = a.y - b.y;
      const d = Math.max(Math.hypot(dx, dy), 1e-4);
      const f = (d * d) / k;
      disp[e.source].x -= (dx / d) * f;
      disp[e.source].y -= (dy / d) * f;
      disp[e.target].x += (dx / d) * f;
      disp[e.target].y += (dy / d) * f;
    }
    if (opts.cluster && kinds.length > 1) {
      for (const id of ids) {
        const h = home[kindOf[id]];
        disp[id].x += (h.x - pos[id].x) * 0.9 * k;
        disp[id].y += (h.y - pos[id].y) * 0.9 * k;
        // A little gravity to the middle, so a node with no links cannot drift to the edge and shrink everything else.
        disp[id].x += (0.5 - pos[id].x) * 0.35 * k;
        disp[id].y += (0.5 - pos[id].y) * 0.35 * k;
      }
    }
    for (const id of ids) {
      const d = Math.max(Math.hypot(disp[id].x, disp[id].y), 1e-6);
      const step = Math.min(d, temp);
      pos[id].x += (disp[id].x / d) * step;
      pos[id].y += (disp[id].y / d) * step;
    }
    temp *= 0.985;
  }
  return normalize(pos);
}

/** Scale positions to fill the unit square, keeping every node at least `margin` from the edge. */
export function normalize(pos: Record<string, Point>, margin = 0.06): Record<string, Point> {
  const pts = Object.values(pos);
  if (pts.length === 0) return pos;
  const minX = Math.min(...pts.map((p) => p.x));
  const maxX = Math.max(...pts.map((p) => p.x));
  const minY = Math.min(...pts.map((p) => p.y));
  const maxY = Math.max(...pts.map((p) => p.y));
  const w = maxX - minX || 1;
  const h = maxY - minY || 1;
  const out: Record<string, Point> = {};
  for (const [id, p] of Object.entries(pos)) {
    out[id] = { x: margin + ((p.x - minX) / w) * (1 - 2 * margin), y: margin + ((p.y - minY) / h) * (1 - 2 * margin) };
  }
  return out;
}

export type View = { k: number; tx: number; ty: number };
export const MIN_ZOOM = 0.4;
export const MAX_ZOOM = 4;

export function clampZoom(k: number): number {
  return Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, k));
}

/** Zoom about a screen point so the point under the cursor stays put. */
export function zoomAt(view: View, factor: number, cx: number, cy: number): View {
  const k = clampZoom(view.k * factor);
  const f = k / view.k;
  return { k, tx: cx - (cx - view.tx) * f, ty: cy - (cy - view.ty) * f };
}

export const IDENTITY: View = { k: 1, tx: 0, ty: 0 };
