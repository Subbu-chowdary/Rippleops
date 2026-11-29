import type { RelationshipGroup } from "./api";

/** Pure layout for the two relationship views. No DOM, so it can be tested exactly. */

export function kindOrder(groups: RelationshipGroup[]): string[] {
  const total = new Map<string, number>();
  for (const g of groups) {
    total.set(g.source_kind, (total.get(g.source_kind) ?? 0) + g.count);
    total.set(g.target_kind, (total.get(g.target_kind) ?? 0) + g.count);
  }
  return [...total.keys()].sort((a, b) => (total.get(b)! - total.get(a)!) || a.localeCompare(b));
}

export function filterTypes(groups: RelationshipGroup[], hidden: Set<string>): RelationshipGroup[] {
  return groups.filter((g) => !hidden.has(g.type));
}

export type FlowNode = { kind: string; side: "source" | "target"; y: number; h: number; total: number };
export type FlowLink = { group: RelationshipGroup; y0: number; y1: number; w: number };
export type Flow = { nodes: FlowNode[]; links: FlowLink[]; scale: number };

/**
 * Sankey-style flow: source kinds on the left, target kinds on the right, one band per (source, type, target).
 * Band width is proportional to its count, and the same scale is used on both sides, so what leaves a node equals
 * the height of that node.
 */
export function flowLayout(groups: RelationshipGroup[], height: number, pad = 16, gap = 10): Flow {
  const order = kindOrder(groups);
  const rank = new Map(order.map((k, i) => [k, i]));
  const out = new Map<string, number>();
  const into = new Map<string, number>();
  for (const g of groups) {
    out.set(g.source_kind, (out.get(g.source_kind) ?? 0) + g.count);
    into.set(g.target_kind, (into.get(g.target_kind) ?? 0) + g.count);
  }
  const lefts = order.filter((k) => out.has(k));
  const rights = order.filter((k) => into.has(k));
  const total = groups.reduce((s, g) => s + g.count, 0);
  if (total === 0) return { nodes: [], links: [], scale: 0 };
  const room = (n: number) => Math.max(height - 2 * pad - gap * Math.max(n - 1, 0), 1);
  const scale = Math.min(room(lefts.length), room(rights.length)) / total;

  const place = (kinds: string[], totals: Map<string, number>, side: FlowNode["side"]): FlowNode[] => {
    let y = pad;
    return kinds.map((kind) => {
      const h = totals.get(kind)! * scale;
      const node = { kind, side, y, h, total: totals.get(kind)! };
      y += h + gap;
      return node;
    });
  };
  const nodes = [...place(lefts, out, "source"), ...place(rights, into, "target")];
  const src = new Map(nodes.filter((n) => n.side === "source").map((n) => [n.kind, n]));
  const dst = new Map(nodes.filter((n) => n.side === "target").map((n) => [n.kind, n]));
  const cursorS = new Map([...src.keys()].map((k) => [k, src.get(k)!.y]));
  const cursorT = new Map([...dst.keys()].map((k) => [k, dst.get(k)!.y]));

  // Stack bands inside each node ordered by where the other end sits, so bands do not cross needlessly.
  const bySource = [...groups].sort((a, b) => (rank.get(a.target_kind)! - rank.get(b.target_kind)!) || a.type.localeCompare(b.type));
  const links: FlowLink[] = [];
  const target0 = new Map<RelationshipGroup, number>();
  const bySourceOrder = (rank0: (k: string) => number) => [...groups].sort((a, b) => (rank0(a.source_kind) - rank0(b.source_kind)) || a.type.localeCompare(b.type));
  for (const g of bySourceOrder((k) => rank.get(k)!)) {
    const w = g.count * scale;
    target0.set(g, cursorT.get(g.target_kind)!);
    cursorT.set(g.target_kind, cursorT.get(g.target_kind)! + w);
  }
  for (const g of bySource) {
    const w = g.count * scale;
    const y0 = cursorS.get(g.source_kind)!;
    cursorS.set(g.source_kind, y0 + w);
    links.push({ group: g, y0: y0 + w / 2, y1: target0.get(g)! + w / 2, w });
  }
  return { nodes, links, scale };
}

export type Arc = { kind: string; start: number; end: number; total: number };
export type Chord = { group: RelationshipGroup; a0: number; a1: number; w: number };

/**
 * Chord layout: every kind owns an arc of the circle sized by how many relationships touch it, and each relationship is
 * a chord between a slot on its source arc and a slot on its target arc. Angles are in radians from 12 o'clock, clockwise.
 */
export function chordLayout(groups: RelationshipGroup[], gapAngle = 0.06): { arcs: Arc[]; chords: Chord[]; perUnit: number } {
  const order = kindOrder(groups);
  const touch = new Map<string, number>();
  for (const g of groups) {
    touch.set(g.source_kind, (touch.get(g.source_kind) ?? 0) + g.count);
    touch.set(g.target_kind, (touch.get(g.target_kind) ?? 0) + g.count);
  }
  const sum = [...touch.values()].reduce((a, b) => a + b, 0);
  if (sum === 0) return { arcs: [], chords: [], perUnit: 0 };
  const perUnit = (2 * Math.PI - gapAngle * order.length) / sum;
  const arcs: Arc[] = [];
  let a = gapAngle / 2;
  for (const kind of order) {
    const span = touch.get(kind)! * perUnit;
    arcs.push({ kind, start: a, end: a + span, total: touch.get(kind)! });
    a += span + gapAngle;
  }
  const cursor = new Map(arcs.map((x) => [x.kind, x.start]));
  const chords: Chord[] = [];
  for (const g of [...groups].sort((x, y) => y.count - x.count || x.type.localeCompare(y.type))) {
    const span = g.count * perUnit;
    const s = cursor.get(g.source_kind)!;
    cursor.set(g.source_kind, s + span);
    const t = cursor.get(g.target_kind)!;
    cursor.set(g.target_kind, t + span);
    chords.push({ group: g, a0: s + span / 2, a1: t + span / 2, w: span });
  }
  return { arcs, chords, perUnit };
}
