import { beforeEach, describe, expect, it } from "vitest";
import {
  canManageAgents, emptyInput, inputFromAgent, inputFromTemplate, pickableAgents, selectAgent, selectedAgentId, toolLabels, validateInput, writesData,
  type Agent, type AgentTool, type AgentTemplate,
} from "./agents";

const tools: AgentTool[] = [
  { id: "search_knowledge", label: "Search knowledge", description: "", writes: false },
  { id: "propose_action", label: "Create work orders", description: "", writes: true },
];
const agent = (o: Partial<Agent>): Agent => ({ id: "a1", graph_id: "default", name: "A", description: "", instructions: "", tools: ["search_knowledge"], text_model: "", live_model: "", status: "published", ...o });

const memory = new Map<string, string>();
beforeEach(() => {
  memory.clear();
  (globalThis as unknown as { localStorage: Storage }).localStorage = {
    getItem: (k: string) => memory.get(k) ?? null,
    setItem: (k: string, v: string) => void memory.set(k, v),
    removeItem: (k: string) => void memory.delete(k),
    clear: () => memory.clear(), key: () => null, length: 0,
  } as Storage;
});

describe("who may build agents", () => {
  it("is organisation admins only", () => {
    expect([canManageAgents("admin"), canManageAgents("operator"), canManageAgents("viewer"), canManageAgents(undefined)]).toEqual([true, false, false, false]);
  });
});

describe("pickableAgents", () => {
  const list = [agent({ id: "p", status: "published" }), agent({ id: "d", status: "draft" }), agent({ id: "o", graph_id: "g0123456789ab" })];
  it("shows members only published agents of this graph", () => {
    expect(pickableAgents(list, "default", false).map((a) => a.id)).toEqual(["p"]);
  });
  it("lets admins try drafts, still only in this graph", () => {
    expect(pickableAgents(list, "default", true).map((a) => a.id)).toEqual(["p", "d"]);
    expect(pickableAgents(list, "g0123456789ab", true).map((a) => a.id)).toEqual(["o"]);
  });
});

describe("tool helpers", () => {
  it("labels tools and falls back to the id for unknown ones", () => {
    expect(toolLabels(["search_knowledge", "future_tool"], tools)).toEqual(["Search knowledge", "future_tool"]);
  });
  it("knows when an agent can change data", () => {
    expect(writesData(["search_knowledge"], tools)).toBe(false);
    expect(writesData(["search_knowledge", "propose_action"], tools)).toBe(true);
  });
});

describe("builder inputs", () => {
  it("starts empty with search on, in the chosen graph, and refuses a malformed graph id", () => {
    expect(emptyInput("g0123456789ab")).toMatchObject({ tools: ["search_knowledge"], graph_id: "g0123456789ab", name: "" });
    expect(emptyInput("../etc").graph_id).toBe("default");
  });
  it("copies a template without sharing its tools array", () => {
    const t: AgentTemplate = { id: "t", name: "N", description: "D", instructions: "I", tools: ["search_knowledge"], audience: "" };
    const i = inputFromTemplate(t, "default");
    i.tools.push("propose_action");
    expect(t.tools).toEqual(["search_knowledge"]);
    expect(i.template_id).toBe("t");
    expect(inputFromAgent(agent({ tools: ["a"] })).tools).toEqual(["a"]);
  });
  it("validates what the server will", () => {
    const ok = { ...emptyInput("default"), name: "Stores" };
    expect(validateInput(ok)).toBeNull();
    expect(validateInput({ ...ok, name: "x" })).toMatch(/name/);
    expect(validateInput({ ...ok, tools: [] })).toMatch(/tool/);
    expect(validateInput({ ...ok, instructions: "x".repeat(4001) })).toMatch(/4000/);
    expect(validateInput({ ...ok, description: "x".repeat(201) })).toMatch(/200/);
  });
});

describe("selected agent is remembered per graph", () => {
  it("keeps one choice for each graph and can be cleared", () => {
    selectAgent("default", "a1");
    selectAgent("g0123456789ab", "a2");
    expect(selectedAgentId("default")).toBe("a1");
    expect(selectedAgentId("g0123456789ab")).toBe("a2");
    selectAgent("default", "");
    expect(selectedAgentId("default")).toBe("");
    expect(selectedAgentId("g0123456789ab")).toBe("a2");
  });
});
