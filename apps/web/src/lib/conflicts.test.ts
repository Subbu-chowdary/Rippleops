import { describe, expect, it } from "vitest";
import type { ConflictRef } from "./api";
import { decisionOf, isOpen, sideDetail, whoDecided } from "./conflicts";

const base: ConflictRef = {
  conflict_id: "conflict:a:b",
  status: "unresolved",
  values: ["torque 52 Nm", "torque 45 Nm"],
  claims: [
    { id: "a", properties: { doc_id: "doc-oem", doc_title: "OEM bulletin 7", text: "Tighten to 52 Nm.", verification_state: "source_asserted", observed_at: "2026-12-01T09:00:00Z" } },
    { id: "b", properties: { doc_id: "doc-sop" } },
  ],
};

describe("conflicts", () => {
  it("shows each side's document by name, its state and what it said", () => {
    expect(sideDetail(base, 0)).toMatchObject({ value: "torque 52 Nm", title: "OEM bulletin 7", docId: "doc-oem", state: "Stated by the source", excerpt: "Tighten to 52 Nm." });
    expect(sideDetail(base, 1)).toMatchObject({ value: "torque 45 Nm", docId: "doc-sop", title: undefined, excerpt: undefined });
  });

  it("describes every decision and which values stand", () => {
    const d = (resolution: ConflictRef["resolution"]) => decisionOf({ ...base, status: "resolved", resolution, resolved_by: "u1", resolved_at: "2026-12-05T10:00:00Z", resolution_note: "SOP is current" });
    expect(d("prefer_a")).toMatchObject({ headline: "Preferred torque 52 Nm", kept: [0], blocking: false, note: "SOP is current" });
    expect(d("prefer_b")).toMatchObject({ headline: "Preferred torque 45 Nm", kept: [1] });
    expect(d("scope_both")).toMatchObject({ headline: "Kept both values", kept: [0, 1], blocking: false });
    expect(d("escalate")).toMatchObject({ headline: "Escalated to the owner", blocking: true });
    expect(decisionOf(base)).toBeNull();
  });

  it("says who decided without inventing a name", () => {
    expect(whoDecided("u1", "u1")).toBe("You");
    expect(whoDecided("u2", "u1")).toBe("A teammate");
    expect(whoDecided(undefined, "u1")).toBe("Someone");
  });

  it("keeps an escalated conflict open", () => {
    expect(isOpen(base)).toBe(true);
    expect(isOpen({ ...base, status: "resolved" })).toBe(false);
  });
});
