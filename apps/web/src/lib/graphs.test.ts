import { beforeEach, describe, expect, it } from "vitest";
import { authHeaders } from "./api";
import { loadAll, newConversation, saveAll, setCurrentId, getCurrentId, upsert } from "./conversations";
import { DEFAULT_GRAPH, canWrite, currentGraphId, graphHeader, isGraphId, pickGraph, setCurrentGraph, type GraphInfo } from "./graphs";

const memory = new Map<string, string>();
beforeEach(() => {
  memory.clear();
  (globalThis as unknown as { localStorage: Storage }).localStorage = {
    getItem: (k: string) => memory.get(k) ?? null,
    setItem: (k: string, v: string) => void memory.set(k, v),
    removeItem: (k: string) => void memory.delete(k),
    clear: () => memory.clear(),
    key: () => null,
    length: 0,
  } as Storage;
  setCurrentGraph(DEFAULT_GRAPH);
});

const g = (id: string, role: GraphInfo["role"] = "viewer"): GraphInfo => ({ id, name: id, description: "", is_default: id === DEFAULT_GRAPH, role });

describe("graph ids", () => {
  it("accepts only the default or a generated id", () => {
    expect(isGraphId("default")).toBe(true);
    expect(isGraphId("g0123456789ab")).toBe(true);
    for (const bad of ["", "G0123456789AB", "g123", "../x", "g0123456789ab--x", "default/../x"]) expect(isGraphId(bad)).toBe(false);
  });
});

describe("selection", () => {
  it("scopes requests to the selected graph and never sends a header for the default", () => {
    expect(graphHeader()).toEqual({});
    setCurrentGraph("g0123456789ab");
    expect(graphHeader()).toEqual({ "X-RippleOps-Graph": "g0123456789ab" });
    expect((authHeaders() as Record<string, string>)["X-RippleOps-Graph"]).toBe("g0123456789ab");
    setCurrentGraph(DEFAULT_GRAPH);
    expect((authHeaders() as Record<string, string>)["X-RippleOps-Graph"]).toBeUndefined();
  });
  it("refuses a malformed id instead of sending it", () => {
    setCurrentGraph("../../etc");
    expect(currentGraphId()).toBe(DEFAULT_GRAPH);
    expect(graphHeader("../../etc")).toEqual({});
  });
  it("falls back to the default when the remembered graph is gone", () => {
    const list = [g(DEFAULT_GRAPH), g("g0123456789ab")];
    expect(pickGraph("g0123456789ab", list)).toBe("g0123456789ab");
    expect(pickGraph("g999999999999", list)).toBe(DEFAULT_GRAPH);
  });
  it("lets editors and admins write, viewers not", () => {
    expect([canWrite("viewer"), canWrite("editor"), canWrite("admin"), canWrite(undefined)]).toEqual([false, true, true, false]);
  });
});

describe("history is kept per graph", () => {
  it("does not mix conversations between graphs, and keeps the default graph's original keys", () => {
    const a = { ...newConversation(), items: [{ id: "1", query: "in default", lang: "en-IN", at: 1 }], title: "in default" };
    saveAll(upsert([], a));
    setCurrentId(a.id);
    expect(memory.has("rippleops.ask.conversations")).toBe(true); // the original key, so old history survives

    setCurrentGraph("g0123456789ab");
    expect(loadAll()).toEqual([]);
    expect(getCurrentId()).toBe("");
    const b = { ...newConversation(), items: [{ id: "2", query: "in engineering", lang: "en-IN", at: 2 }], title: "in engineering" };
    saveAll(upsert([], b));
    expect(memory.has("rippleops.ask.conversations.g0123456789ab")).toBe(true);
    expect(loadAll().map((c) => c.title)).toEqual(["in engineering"]);

    setCurrentGraph(DEFAULT_GRAPH);
    expect(loadAll().map((c) => c.title)).toEqual(["in default"]);
  });
});
