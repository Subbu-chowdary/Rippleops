import { describe, expect, it } from "vitest";
import { accessKind, effective, sourceOf, toggle, type Override } from "./access";
import type { Capability } from "./capabilities";

const worker: Capability[] = ["ask", "work_orders", "own_history"];
const G = "g0123456789ab";

describe("effective", () => {
  it("applies everywhere overrides, then the graph's", () => {
    const o: Override[] = [
      { capability: "sources_manage", granted: true, graph_id: G },
      { capability: "work_orders", granted: false },
    ];
    expect(effective(worker, o)).toEqual(["ask", "own_history"]);
    expect(effective(worker, o, G)).toEqual(["ask", "own_history", "sources_manage"]);
    expect(effective(worker, o, "g999999999999")).toEqual(["ask", "own_history"]);
  });
  it("lets a graph override win over an everywhere one", () => {
    const o: Override[] = [
      { capability: "work_orders", granted: false },
      { capability: "work_orders", granted: true, graph_id: G },
    ];
    expect(effective(worker, o, G)).toContain("work_orders");
  });
});

describe("toggle", () => {
  it("stores only real differences from the role", () => {
    const off = toggle(worker, [], "work_orders", false);
    expect(off).toEqual([{ capability: "work_orders", granted: false }]);
    expect(toggle(worker, off, "work_orders", true)).toEqual([]); // back to the role's default: nothing stored
    expect(toggle(worker, [], "ask", true)).toEqual([]);
  });
  it("compares a graph switch with the person's everywhere setting", () => {
    const g = toggle(worker, [], "sources_manage", true, G);
    expect(g).toEqual([{ capability: "sources_manage", granted: true, graph_id: G }]);
    const everywhere = toggle(worker, [], "sources_manage", true);
    expect(toggle(worker, everywhere, "sources_manage", true, G)).toEqual(everywhere); // already on everywhere
    expect(toggle(worker, g, "sources_manage", false, G)).toEqual([]);
  });
});

describe("sourceOf and accessKind", () => {
  it("says where a value comes from", () => {
    const o: Override[] = [{ capability: "ask", granted: false }, { capability: "sources_manage", granted: true, graph_id: G }];
    expect(sourceOf(worker, o, "ask")).toBe("person");
    expect(sourceOf(worker, o, "sources_manage", G)).toBe("graph");
    expect(sourceOf(worker, o, "work_orders")).toBe("role");
  });
  it("names the product a person gets", () => {
    expect(accessKind(worker)).toBe("Voice only");
    expect(accessKind([...worker, "knowledge_explore"])).toBe("Console");
  });
});
