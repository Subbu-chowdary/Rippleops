import { describe, expect, it } from "vitest";
import { brokenRefs, describeStep, moveStep, newStep, newStepId, proposes, refsBefore, reorderExample, STEP_LIMIT, STEP_TYPES } from "./workflows";

describe("workflows", () => {
  const ex = reorderExample().definition;

  it("only offers values a step may use: inputs and earlier steps' fields", () => {
    expect(refsBefore(ex, 0).map((r) => r.ref)).toEqual(["input.part", "input.machine"]);
    const second = refsBefore(ex, 1).map((r) => r.ref);
    expect(second).toContain("steps.stock.qty");
    expect(second).not.toContain("steps.order.proposal_id");
    expect(refsBefore(ex, 3).map((r) => r.ref)).toContain("steps.order.proposal_id");
  });

  it("gives new steps unique ids and the right empty shape", () => {
    expect(newStepId(ex, "stock")).toBe("stock_2");
    expect(newStepId({ inputs: [], steps: [] }, "stop_unless")).toBe("check");
    const stop = newStep(ex, "stop_unless");
    expect(stop.unless).toEqual({ ref: "", op: "lt", value: "" });
    expect(stop.params).toBeUndefined();
    expect(Object.keys(newStep(ex, "propose").params!)).toEqual(["machine_code", "assignee", "due", "description"]);
  });

  it("notices a reference that no longer points at something earlier after a move", () => {
    expect(brokenRefs(ex)).toEqual([]);
    const moved = moveStep(ex, 0, 2); // the stock check now comes after the step that reads it
    const broken = brokenRefs(moved);
    expect(broken.length).toBeGreaterThan(0);
    expect(broken.every((b) => b.ref.startsWith("steps.stock"))).toBe(true);
  });

  it("moves only within the list", () => {
    expect(moveStep(ex, 0, -1)).toBe(ex);
    expect(moveStep(ex, 0, 99)).toBe(ex);
    expect(moveStep(ex, 1, 1)).toBe(ex);
    expect(moveStep(ex, 3, 0).steps[0].id).toBe("done");
  });

  it("describes steps in a line and knows when a workflow proposes", () => {
    expect(describeStep(ex.steps[0])).toBe("Stock of {{input.part}}");
    expect(describeStep(ex.steps[1])).toContain("steps.stock.qty is less than 2");
    expect(proposes(ex)).toBe(true);
    expect(proposes({ inputs: [], steps: [ex.steps[0]] })).toBe(false);
  });

  it("offers exactly the steps the server runs", () => {
    expect(Object.keys(STEP_TYPES).sort()).toEqual(["propose", "result", "search", "stock", "stop_unless"]);
    expect(STEP_LIMIT).toBe(12);
  });
});
