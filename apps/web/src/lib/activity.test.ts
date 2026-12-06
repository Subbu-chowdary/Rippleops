import { describe, expect, it } from "vitest";
import { describeStatus, narrowing, NO_FILTERS } from "./activity";
import type { ProposalRow } from "./api";

const row = (o: Partial<ProposalRow>): ProposalRow => ({ id: "p1", machine_code: "LINE3-COMP", assignee: "Ravi", confirmed: false, ...o });

describe("activity", () => {
  it("names statuses in plain words and groups them", () => {
    expect(describeStatus(row({ status: "SUCCEEDED", confirmed: true }))).toMatchObject({ label: "Created", group: "done" });
    expect(describeStatus(row({ status: "PROPOSED" }))).toMatchObject({ label: "Awaiting confirmation", group: "awaiting" });
    expect(describeStatus(row({ status: "FAILED" })).group).toBe("attention");
    expect(describeStatus(row({ status: "UNKNOWN_OUTCOME" })).label).toBe("Check outcome");
  });
  it("counts what narrows the list, not the status tab", () => {
    expect(narrowing(NO_FILTERS)).toBe(0);
    expect(narrowing({ ...NO_FILTERS, group: "done" })).toBe(0);
    expect(narrowing({ ...NO_FILTERS, q: "  ", machine: "PUMP-7", from: "2026-12-01" })).toBe(2);
  });
});
