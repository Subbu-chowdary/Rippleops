import { describe, expect, it } from "vitest";
import type { RelationshipGroup } from "./api";
import { chordLayout, filterTypes, flowLayout, kindOrder } from "./relationshipFlow";

const g = (s: string, type: string, t: string, count: number): RelationshipGroup => ({ source_kind: s, type, target_kind: t, count });
const groups = [g("Ticket", "REPORTED_ON", "Machine", 6), g("Ticket", "HANDLED_BY", "Person", 4), g("Machine", "OWNED_BY", "Person", 3), g("Document", "MENTIONS", "Machine", 5)];

describe("kindOrder", () => {
  it("orders by how many relationships touch a kind, then by name", () => {
    expect(kindOrder(groups)).toEqual(["Machine", "Ticket", "Person", "Document"]); // 14, 10, 7, 5
  });
  it("is empty for no data", () => expect(kindOrder([])).toEqual([]));
});

describe("filterTypes", () => {
  it("drops hidden relationship types", () => {
    expect(filterTypes(groups, new Set(["MENTIONS"])).map((x) => x.type)).not.toContain("MENTIONS");
  });
});

describe("flowLayout", () => {
  const f = flowLayout(groups, 400);
  it("has one band per group, with width proportional to count", () => {
    expect(f.links).toHaveLength(groups.length);
    for (const l of f.links) expect(l.w).toBeCloseTo(l.group.count * f.scale);
  });
  it("makes each node exactly as tall as the bands leaving or entering it", () => {
    for (const n of f.nodes) {
      const bands = f.links.filter((l) => (n.side === "source" ? l.group.source_kind : l.group.target_kind) === n.kind);
      expect(bands.reduce((s, l) => s + l.w, 0)).toBeCloseTo(n.h);
    }
  });
  it("keeps everything inside the canvas", () => {
    for (const n of f.nodes) {
      expect(n.y).toBeGreaterThanOrEqual(0);
      expect(n.y + n.h).toBeLessThanOrEqual(400);
    }
    for (const l of f.links) {
      expect(l.y0).toBeGreaterThanOrEqual(0);
      expect(l.y1).toBeLessThanOrEqual(400);
    }
  });
  it("is deterministic and handles no data", () => {
    expect(flowLayout(groups, 400)).toEqual(f);
    expect(flowLayout([], 400).nodes).toEqual([]);
  });
});

describe("chordLayout", () => {
  const c = chordLayout(groups);
  it("gives every kind a non-overlapping arc inside the circle", () => {
    expect(c.arcs.map((a) => a.kind).sort()).toEqual(["Document", "Machine", "Person", "Ticket"]);
    for (let i = 0; i < c.arcs.length; i++) {
      expect(c.arcs[i].end).toBeGreaterThan(c.arcs[i].start);
      if (i > 0) expect(c.arcs[i].start).toBeGreaterThanOrEqual(c.arcs[i - 1].end);
    }
    expect(c.arcs.at(-1)!.end).toBeLessThanOrEqual(2 * Math.PI);
  });
  it("attaches each chord to the arcs of its own two kinds", () => {
    const arc = (k: string) => c.arcs.find((a) => a.kind === k)!;
    for (const ch of c.chords) {
      const s = arc(ch.group.source_kind);
      const t = arc(ch.group.target_kind);
      expect(ch.a0).toBeGreaterThanOrEqual(s.start);
      expect(ch.a0).toBeLessThanOrEqual(s.end);
      expect(ch.a1).toBeGreaterThanOrEqual(t.start);
      expect(ch.a1).toBeLessThanOrEqual(t.end);
    }
  });
  it("sizes an arc by the relationships touching it", () => {
    const machine = c.arcs.find((a) => a.kind === "Machine")!;
    expect(machine.end - machine.start).toBeCloseTo(14 * c.perUnit);
  });
});
