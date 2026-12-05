import { describe, expect, it } from "vitest";
import type { Turn } from "./api";
import {
  canConfirm,
  conflictIds,
  describeConflict,
  followUps,
  intentLabel,
  isConfirmUtterance,
  latencySegments,
  localeLabel,
  parsePathNode,
  pendingAction,
  sourceLanguages,
  stripInlineCite,
  turnCompletedAction,
  turnTotalMs,
} from "./askModel";

const base: Turn = { spoken_text: "", latency_ms: 100, intent: "search_knowledge" };

describe("latencySegments", () => {
  it("always sums to the reported total (within the other bucket)", () => {
    const t = { latency_ms: 108, intent_ms: 4, retrieve_ms: 37, speak_ms: 2 };
    expect(turnTotalMs(t)).toBe(108);
    expect(latencySegments(t).find((s) => s.key === "other")?.ms).toBe(65);
  });

  it("shows Gemini's own time for a Live turn instead of leaving it in Other", () => {
    // 13.8 s from end of speech to first audio, 52 ms of it a tool call: the rest is the model, not "Other".
    const t = { latency_ms: 13849, retrieve_ms: 5, model_ms: 13797 };
    const segs = latencySegments(t);
    expect(segs.find((s) => s.key === "model")?.ms).toBe(13797);
    expect(segs.find((s) => s.key === "other")?.ms).toBe(47);
    expect(turnTotalMs(t)).toBe(13849);
  });

  it("never shows a negative bucket when measured parts exceed the total", () => {
    const t = { latency_ms: 10, intent_ms: 8, retrieve_ms: 9, speak_ms: 3 };
    expect(latencySegments(t).every((s) => s.ms > 0)).toBe(true);
    expect(turnTotalMs(t)).toBe(20);
  });

  it("omits stages that were not measured", () => {
    expect(latencySegments({ latency_ms: 5 }).map((s) => s.key)).toEqual(["other"]);
  });
});

describe("stripInlineCite", () => {
  it("removes the bracketed doc cite but keeps the sentence", () => {
    expect(stripInlineCite("Resolved by replacing the seal [doc-sop-comp p.4]. Owner Suresh.")).toBe(
      "Resolved by replacing the seal. Owner Suresh.",
    );
  });
  it("leaves other brackets alone", () => {
    expect(stripInlineCite("Torque is [45 Nm] per SOP.")).toBe("Torque is [45 Nm] per SOP.");
  });
});

describe("pending action and conflict gating", () => {
  const proposal = { id: "prop-1", machine_code: "LINE3-COMP", assignee: "Ravi", due: "today" };

  it("exposes a proposal that still needs confirmation", () => {
    const a = pendingAction({ ...base, intent: "propose_work_order", needs_confirm: true, action: { proposal, read_back: "Create it?" } });
    expect(a?.proposal.id).toBe("prop-1");
    expect(canConfirm(a)).toBe(true);
  });

  it("blocks confirm while any conflict is unresolved and names them", () => {
    const conflicts = [{ conflict_id: "cf-1" }, { conflict_id: "cf-2" }];
    const a = pendingAction({ ...base, intent: "confirm_action", needs_confirm: true, blocked: true, conflicts, action: { proposal } });
    expect(canConfirm(a)).toBe(false);
    expect(conflictIds(a!.conflicts)).toEqual(["cf-1", "cf-2"]);
  });

  it("returns null when nothing is pending", () => {
    expect(pendingAction({ ...base, needs_confirm: false, action: { proposal } })).toBeNull();
    expect(pendingAction({ ...base, needs_confirm: true })).toBeNull();
    expect(canConfirm(null)).toBe(false);
  });

  it("only counts an unblocked confirm as completed", () => {
    expect(turnCompletedAction({ ...base, intent: "confirm_action", needs_confirm: false })).toBe(true);
    expect(turnCompletedAction({ ...base, intent: "confirm_action", needs_confirm: true, blocked: true })).toBe(false);
    expect(turnCompletedAction({ ...base, intent: "propose_work_order" })).toBe(false);
  });
});

describe("labels and parsing", () => {
  it("names locales and falls back to the raw code", () => {
    expect(localeLabel("te-IN")).toBe("Telugu");
    expect(localeLabel("xx-YY")).toBe("xx-YY");
  });
  it("humanizes intents", () => {
    expect(intentLabel("propose_work_order")).toBe("Work order proposal");
    expect(intentLabel("some_new_intent")).toBe("some new intent");
  });
  it("splits Kind:id graph path entries", () => {
    expect(parsePathNode("Machine:LINE3-COMP")).toEqual({ kind: "Machine", id: "LINE3-COMP" });
    expect(parsePathNode("bare")).toEqual({ kind: "", id: "bare" });
  });
  it("collects distinct source languages", () => {
    const t: Turn = { ...base, citations: [{ id: "a", text: "", language: "en" }, { id: "b", text: "", language: "en" }, { id: "c", text: "" }] };
    expect(sourceLanguages(t)).toEqual(["en"]);
  });
});

describe("isConfirmUtterance", () => {
  it("accepts plain agreement in English, Hindi and Telugu", () => {
    for (const t of ["yes", "Yes.", "haan", "Haan!", "confirm", "okay", "avunu"]) expect(isConfirmUtterance(t)).toBe(true);
  });
  it("never treats a different request as agreement", () => {
    for (const t of ["yes but check seal stock", "seal stock unda?", "haan wait", "create a work order", ""]) {
      expect(isConfirmUtterance(t)).toBe(false);
    }
  });
});

describe("describeConflict", () => {
  const base = {
    conflict_id: "conflict:claim-oem:claim-sop",
    subject: "LINE3-COMP",
    predicate: "REQUIRES",
    values: ["torque 45 Nm", "torque 52 Nm"],
    claims: [
      { id: "claim-sop", properties: { doc_id: "doc-sop-comp" } },
      { id: "claim-oem", properties: { doc_id: "oem-bulletin-7", verification_state: "escalated" } },
    ],
  };
  it("leads with the disagreement, not the id", () => {
    const v = describeConflict(base);
    expect(v.headline).toBe("Sources disagree on LINE3-COMP (REQUIRES): torque 45 Nm vs torque 52 Nm");
    expect(v.headline).not.toContain("claim-");
    expect(v.id).toBe("conflict:claim-oem:claim-sop");
  });
  it("attributes each side to its source document", () => {
    expect(describeConflict(base).sides).toEqual([
      { value: "torque 45 Nm", source: "doc-sop-comp" },
      { value: "torque 52 Nm", source: "oem-bulletin-7" },
    ]);
  });
  it("flags an escalated conflict as still blocking", () => {
    expect(describeConflict(base).escalated).toBe(true);
    expect(describeConflict({ ...base, claims: [] }).escalated).toBe(false);
  });
  it("copes with sparse payloads", () => {
    const v = describeConflict({ conflict_id: "c1" });
    expect(v.headline).toBe("Sources disagree on this machine");
    expect(describeConflict({ conflict_id: "c2", values: [{ a: 1 }, null] }).sides[1].value).toBe("(no value)");
  });
});

describe("followUps", () => {
  const base: Turn = { spoken_text: "", latency_ms: 1, intent: "search_knowledge" };
  it("suggests only what the evidence path supports", () => {
    const f = followUps({ ...base, graph_path: ["Part:SEAL-DV-22", "Machine:LINE3-COMP", "Ticket:MT-1042"] });
    expect(f).toEqual(["Is SEAL-DV-22 in stock?", "Which tickets were reported on LINE3-COMP?", "Create a work order for LINE3-COMP"]);
  });
  it("offers nothing without a path or for other intents", () => {
    expect(followUps(base)).toEqual([]);
    expect(followUps({ ...base, intent: "propose_work_order", graph_path: ["Machine:X"] })).toEqual([]);
  });
});

describe("readable sources", () => {
  it("names a source by its heading, or a cleaned id", async () => {
    const { sourceLabel, stripInlineCite } = await import("./askModel");
    expect(sourceLabel({ id: "c1", text: "# Compressor Maintenance SOP — Pressure Drop\n\nStep 4" })).toBe("Compressor Maintenance SOP");
    expect(sourceLabel({ id: "c2", doc_id: "doc-plant-documents-2f65a1b9", text: "Line 3 pressure drop" })).toBe("plant documents");
    expect(sourceLabel({ id: "c3", doc_id: "doc-sop-comp" })).toBe("sop comp");
    expect(stripInlineCite("On LINE3-COMP: ## Step 4 — Replace the seal [doc-sop p.4].")).toBe("On LINE3-COMP: Step 4 — Replace the seal.");
    expect(stripInlineCite("**Machine:** LINE3-COMP")).toBe("Machine: LINE3-COMP");
  });
});

describe("greeting", () => {
  it("uses the time of day and the first name", async () => {
    const { greetingFor } = await import("../components/ask/EmptyHero");
    expect(greetingFor("Demo Worker", 9)).toBe("Good morning, Demo");
    expect(greetingFor("Demo Worker", 14)).toBe("Good afternoon, Demo");
    expect(greetingFor("", 20)).toBe("Good evening");
  });
});
