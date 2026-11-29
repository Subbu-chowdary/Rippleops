import { describe, expect, it } from "vitest";
import { clampZoom, forceLayout, MAX_ZOOM, MIN_ZOOM, zoomAt } from "./graphLayout";
import { connectionsOf, filterKinds, fromBundle, type GraphEdge, type GraphNode } from "./graphModel";

const nodes: GraphNode[] = [
  { id: "m", label: "LINE3-COMP", kind: "Machine" },
  { id: "t", label: "MT-1042", kind: "Ticket" },
  { id: "p", label: "SEAL", kind: "Part" },
  { id: "b", label: "B-14", kind: "Bin" },
];
const edges: GraphEdge[] = [
  { id: "1", source: "t", target: "m", type: "REPORTED_ON" },
  { id: "2", source: "t", target: "p", type: "USES_PART" },
  { id: "3", source: "p", target: "b", type: "STORED_IN" },
];

describe("forceLayout", () => {
  it("is deterministic", () => {
    expect(forceLayout(nodes, edges)).toEqual(forceLayout(nodes, edges));
  });
  it("keeps every node inside the unit square and apart", () => {
    const pos = forceLayout(nodes, edges);
    const pts = Object.values(pos);
    expect(pts).toHaveLength(4);
    for (const p of pts) {
      expect(p.x).toBeGreaterThanOrEqual(0);
      expect(p.x).toBeLessThanOrEqual(1);
      expect(p.y).toBeGreaterThanOrEqual(0);
      expect(p.y).toBeLessThanOrEqual(1);
    }
    for (let i = 0; i < pts.length; i++)
      for (let j = i + 1; j < pts.length; j++) expect(Math.hypot(pts[i].x - pts[j].x, pts[i].y - pts[j].y)).toBeGreaterThan(0.05);
  });
  it("handles empty and single-node graphs", () => {
    expect(forceLayout([], [])).toEqual({});
    expect(forceLayout([nodes[0]], [])).toEqual({ m: { x: 0.5, y: 0.5 } });
  });
  it("places connected nodes closer than unconnected ones on average", () => {
    const pos = forceLayout(nodes, edges);
    const d = (a: string, b: string) => Math.hypot(pos[a].x - pos[b].x, pos[a].y - pos[b].y);
    expect(d("t", "m") + d("t", "p") + d("p", "b")).toBeLessThan(d("m", "b") * 3);
  });
});

describe("zoom", () => {
  it("clamps", () => {
    expect(clampZoom(100)).toBe(MAX_ZOOM);
    expect(clampZoom(0.01)).toBe(MIN_ZOOM);
  });
  it("keeps the point under the cursor fixed", () => {
    const v = zoomAt({ k: 1, tx: 10, ty: 20 }, 2, 100, 100);
    const before = { x: (100 - 10) / 1, y: (100 - 20) / 1 };
    const after = { x: (100 - v.tx) / v.k, y: (100 - v.ty) / v.k };
    expect(after.x).toBeCloseTo(before.x);
    expect(after.y).toBeCloseTo(before.y);
  });
});

describe("bundle mapping", () => {
  it("maps labels and drops edges to unknown nodes", () => {
    const g = fromBundle({
      nodes: [
        { id: "a", labels: ["Machine"], properties: { code: "LINE3-COMP", rack: 3 } },
        { id: "b", labels: ["Weird"], properties: {} },
      ],
      edges: [
        { type: "X", from: "a", to: "b" },
        { type: "Y", from: "a", to: "zzz" },
      ],
    });
    expect(g.nodes[0]).toMatchObject({ label: "LINE3-COMP", kind: "Machine", meta: { code: "LINE3-COMP", rack: 3 } });
    expect(g.nodes[1].kind).toBe("Document");
    expect(g.edges).toHaveLength(1);
  });
  it("lists connections with direction", () => {
    const c = connectionsOf("t", nodes, edges);
    expect(c.map((x) => [x.edge.type, x.other.id, x.outgoing])).toEqual([
      ["REPORTED_ON", "m", true],
      ["USES_PART", "p", true],
    ]);
  });
  it("filters kinds and their edges", () => {
    const f = filterKinds(nodes, edges, new Set(["Part"]));
    expect(f.nodes.map((n) => n.id)).toEqual(["m", "t", "b"]);
    expect(f.edges.map((e) => e.id)).toEqual(["1"]);
  });
});

describe("clustered layout", () => {
  const many: GraphNode[] = [
    ...["a1", "a2", "a3", "a4"].map((id) => ({ id, label: id, kind: "Machine" as const })),
    ...["b1", "b2", "b3", "b4"].map((id) => ({ id, label: id, kind: "Part" as const })),
    ...["c1", "c2", "c3", "c4"].map((id) => ({ id, label: id, kind: "Person" as const })),
  ];
  const links: GraphEdge[] = [
    { id: "1", source: "a1", target: "b1", type: "X" },
    { id: "2", source: "b2", target: "c1", type: "X" },
    { id: "3", source: "c2", target: "a2", type: "X" },
  ];
  const mean = (pairs: [string, string][], pos: Record<string, { x: number; y: number }>) =>
    pairs.reduce((s, [p, q]) => s + Math.hypot(pos[p].x - pos[q].x, pos[p].y - pos[q].y), 0) / pairs.length;
  const same: [string, string][] = [["a1", "a2"], ["a3", "a4"], ["b1", "b2"], ["b3", "b4"], ["c1", "c2"], ["c3", "c4"]];

  it("keeps nodes of one type closer together than without clustering", () => {
    const plain = forceLayout(many, links);
    const grouped = forceLayout(many, links, 220, { cluster: true });
    expect(mean(same, grouped)).toBeLessThan(mean(same, plain));
  });
  it("stays deterministic and inside the square", () => {
    const a = forceLayout(many, links, 220, { cluster: true });
    expect(a).toEqual(forceLayout(many, links, 220, { cluster: true }));
    for (const p of Object.values(a)) {
      expect(p.x).toBeGreaterThanOrEqual(0);
      expect(p.x).toBeLessThanOrEqual(1);
    }
  });
});

describe("degree", () => {
  it("counts relationships per node", () => {
    const g = fromBundle({ nodes: [{ id: "a", labels: ["Machine"] }, { id: "b", labels: ["Part"] }, { id: "c", labels: ["Bin"] }], edges: [{ type: "X", from: "a", to: "b" }, { type: "Y", from: "a", to: "c" }] });
    expect(Object.fromEntries(g.nodes.map((n) => [n.id, n.degree]))).toEqual({ a: 2, b: 1, c: 1 });
  });
});
