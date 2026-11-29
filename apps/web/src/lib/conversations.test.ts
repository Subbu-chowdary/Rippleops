import { describe, expect, it } from "vitest";
import type { ThreadItem } from "./askModel";
import { filterConversations, groupByDay, newConversation, remove, titleFrom, upsert, type Conversation } from "./conversations";

const item = (query: string, spoken = ""): ThreadItem => ({ id: query, query, lang: "en-IN", at: 0, turn: spoken ? { spoken_text: spoken, latency_ms: 1, intent: "search_knowledge" } : undefined });
const conv = (id: string, updatedAt: number, items: ThreadItem[] = [item("q " + id)]): Conversation => ({ id, title: titleFrom(items), createdAt: updatedAt, updatedAt, items, proposalId: "" });

describe("titleFrom", () => {
  it("uses the first question and shortens long ones", () => {
    expect(titleFrom([item("Seal stock unda?")])).toBe("Seal stock unda?");
    expect(titleFrom([item("x".repeat(100))]).length).toBeLessThanOrEqual(60);
    expect(titleFrom([item("x".repeat(100))]).endsWith("…")).toBe(true);
    expect(titleFrom([])).toBe("New conversation");
  });
});

describe("upsert and remove", () => {
  it("never stores an empty conversation and replaces by id", () => {
    expect(upsert([], newConversation())).toEqual([]);
    const a = conv("a", 1);
    const a2 = { ...a, title: "changed" };
    expect(upsert([a], a2)).toEqual([a2]);
    expect(upsert([conv("b", 2)], a).map((c) => c.id)).toEqual(["a", "b"]);
  });
  it("removes by id", () => {
    expect(remove([conv("a", 1), conv("b", 2)], "a").map((c) => c.id)).toEqual(["b"]);
  });
});

describe("groupByDay", () => {
  const now = new Date("2026-11-29T15:00:00").getTime();
  const day = 24 * 60 * 60 * 1000;
  it("buckets into Today, Yesterday, Previous 7 days and Older, newest first", () => {
    const groups = groupByDay([conv("old", now - 30 * day), conv("today", now - 1000), conv("yday", now - day), conv("week", now - 4 * day), conv("today2", now - 5000)], now);
    expect(groups.map((g) => g.label)).toEqual(["Today", "Yesterday", "Previous 7 days", "Older"]);
    expect(groups[0].items.map((c) => c.id)).toEqual(["today", "today2"]);
  });
  it("omits empty groups", () => {
    expect(groupByDay([conv("a", now - 100)], now).map((g) => g.label)).toEqual(["Today"]);
  });
});

describe("filterConversations", () => {
  it("matches titles, questions and answers, case-insensitively", () => {
    const list = [conv("a", 1, [item("Seal stock unda?", "Three in bin B-14")]), conv("b", 2, [item("Compressor torque")])];
    expect(filterConversations(list, "SEAL").map((c) => c.id)).toEqual(["a"]);
    expect(filterConversations(list, "bin b-14").map((c) => c.id)).toEqual(["a"]);
    expect(filterConversations(list, "  ").length).toBe(2);
  });
});
