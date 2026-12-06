import { describe, expect, it } from "vitest";
import { filterRelations, groupRelations, nodeCode, nodeKind, nodeName, relationName } from "./graphModel";

describe("focused exploration helpers", () => {
  it("names a thing the way people know it", () => {
    const part = { id: "part-seal-dv", labels: ["Part"], properties: { code: "SEAL-DV-22", name: "Discharge valve seal" } };
    expect(nodeName(part)).toBe("Discharge valve seal");
    expect(nodeCode(part)).toBe("SEAL-DV-22");
    expect(nodeCode({ id: "x", properties: { code: "B-14" } })).toBeNull();
    expect(nodeName({ id: "MT-1042" })).toBe("MT-1042");
    expect(nodeKind(part)).toBe("Part");
  });

  it("reads relationship types as words", () => {
    expect(relationName("USES_PART")).toBe("Uses part");
    expect(relationName("ON_LINE")).toBe("On line");
  });

  it("groups relationships, outgoing first", () => {
    const g = groupRelations([
      { type: "REPORTED_ON", direction: "in" as const },
      { type: "ON_LINE", direction: "out" as const },
      { type: "REPORTED_ON", direction: "in" as const },
    ]);
    expect(g.map((x) => [x.title, x.items.length])).toEqual([
      ["On line", 1],
      ["Reported on (from)", 2],
    ]);
  });

  it("filters by relationship type and keeps the seed", () => {
    const nodes = ["a", "b", "c", "seed"].map((id) => ({ id, label: id, kind: "Machine" as const }));
    const edges = [
      { id: "1", source: "a", target: "b", type: "USES_PART" },
      { id: "2", source: "b", target: "c", type: "ON_LINE" },
    ];
    const v = filterRelations(nodes, edges, new Set(["USES_PART"]), "seed");
    expect(v.edges.map((e) => e.id)).toEqual(["1"]);
    expect(v.nodes.map((n) => n.id).sort()).toEqual(["a", "b", "seed"]);
    expect(filterRelations(nodes, edges, new Set()).edges).toHaveLength(2);
  });
});
