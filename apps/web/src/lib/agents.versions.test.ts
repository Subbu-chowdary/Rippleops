import { describe, expect, it } from "vitest";
import { changedFields, differsFrom, inputFromVersion, type AgentVersion } from "./agents";

const base = { name: "Stores", description: "d", instructions: "one", tools: ["search_knowledge", "check_inventory"], text_model: "m", live_model: "l", graph_id: "default", status: "draft" as const };
const version = (o: Partial<AgentVersion> = {}): AgentVersion => ({ ...base, agent_id: "a1", version: 2, note: "Edited", created_at: "2026-12-05T10:00:00Z", ...o });

describe("agent versions", () => {
  it("names what changed in the builder's words", () => {
    expect(changedFields(base, base)).toEqual([]);
    expect(changedFields({ ...base, instructions: "two", name: "Stores 2" }, base)).toEqual(["name", "instructions"]);
    expect(changedFields({ ...base, tools: ["check_inventory", "search_knowledge"] }, base)).toEqual([]);
    expect(changedFields({ ...base, tools: ["search_knowledge"] }, base)).toEqual(["tools"]);
    expect(changedFields({ ...base, live_model: "other", status: "published" }, base)).toEqual(["models", "status"]);
    expect(changedFields(base, undefined)).toEqual([]);
  });

  it("offers a restore only when it would change something, and never restores the status", () => {
    expect(differsFrom(version(), base)).toBe(false);
    expect(differsFrom(version({ status: "published" }), base)).toBe(false);
    expect(differsFrom(version({ instructions: "older" }), base)).toBe(true);
  });

  it("turns a version back into what the builder saves", () => {
    const input = inputFromVersion(version({ tools: ["search_knowledge"] }));
    expect(input).toEqual({ name: "Stores", description: "d", instructions: "one", tools: ["search_knowledge"], text_model: "m", live_model: "l", graph_id: "default" });
  });
});
