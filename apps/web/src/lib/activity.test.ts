import { describe, expect, it } from "vitest";
import { countByFilter, describeStatus, filterActivity } from "./activity";
import type { ProposalRow } from "./api";

const row = (o: Partial<ProposalRow>): ProposalRow => ({ id: "p1", machine_code: "LINE3-COMP", assignee: "Ravi", confirmed: false, ...o });

describe("activity", () => {
  it("names statuses in plain words and groups them", () => {
    expect(describeStatus(row({ status: "SUCCEEDED", confirmed: true }))).toMatchObject({ label: "Created", group: "done" });
    expect(describeStatus(row({ status: "PROPOSED" }))).toMatchObject({ label: "Awaiting confirmation", group: "awaiting" });
    expect(describeStatus(row({ status: "FAILED" })).group).toBe("attention");
    expect(describeStatus(row({ status: "UNKNOWN_OUTCOME" })).label).toBe("Check outcome");
  });
  it("filters by group and by search text", () => {
    const rows = [row({ id: "a", status: "SUCCEEDED", confirmed: true, external_id: "WO-9" }), row({ id: "b", status: "PROPOSED", assignee: "Suresh" })];
    expect(filterActivity(rows, "done", "").map((r) => r.id)).toEqual(["a"]);
    expect(filterActivity(rows, "all", "suresh").map((r) => r.id)).toEqual(["b"]);
    expect(filterActivity(rows, "all", "wo-9").map((r) => r.id)).toEqual(["a"]);
    expect(filterActivity(rows, "awaiting", "wo-9")).toEqual([]);
  });
  it("counts each group", () => {
    const c = countByFilter([row({ status: "SUCCEEDED" }), row({ status: "FAILED" }), row({ status: "PROPOSED" }), row({ status: "PROPOSED" })]);
    expect(c).toEqual({ all: 4, awaiting: 2, done: 1, attention: 1 });
  });
});
