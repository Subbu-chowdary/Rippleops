import { describe, expect, it } from "vitest";
import { pendingAction, turnCompletedAction } from "./askModel";
import { LiveTurnBuilder } from "./liveTurns";

const search = {
  found: true,
  summary: "Replace the discharge valve seal.",
  citations: [{ n: 1, id: "c1", doc_id: "doc-sop-comp", page: 4, language: "en", text: "Step 4: replace the seal" }],
  graph_path: ["Machine:LINE3-COMP", "Part:SEAL-DV-22"],
  ranker: "builtin",
  retrieve_ms: 37,
  cache_hit: true,
};

describe("LiveTurnBuilder", () => {
  it("builds a search turn with citations, evidence path, latency and a measured trace", () => {
    const b = new LiveTurnBuilder("te-IN");
    b.transcriptIn("Line 3 compressor lo pressure drop");
    b.toolCall("t1", "search_knowledge");
    b.toolResult("t1", "search_knowledge", 52, search);
    b.audioStarted(640);
    b.transcriptOut("Per the compressor SOP, ");
    b.transcriptOut("replace the discharge valve seal.");
    const done = b.complete()!;
    expect(done.query).toBe("Line 3 compressor lo pressure drop");
    const t = done.turn;
    expect(t.intent).toBe("search_knowledge");
    expect(t.via).toBe("live");
    expect(t.spoken_text).toBe("Per the compressor SOP, replace the discharge valve seal.");
    expect(t.citations?.[0]).toMatchObject({ doc_id: "doc-sop-comp", page: 4, language: "en" });
    expect(t.graph_path).toEqual(["Machine:LINE3-COMP", "Part:SEAL-DV-22"]);
    expect(t.latency_ms).toBe(640);
    expect(t.retrieve_ms).toBe(37);
    expect(t.model_ms).toBe(588); // 640 ms to first audio, 52 ms of it the tool call
    expect(t.cache_hit).toBe(true);
    expect(t.trace?.map((s) => s.name)).toEqual(["live.listen", "search_knowledge", "first_audio"]);
    expect(t.trace?.find((s) => s.name === "search_knowledge")?.detail).toContain("1 source");
  });

  it("turns a propose result into a pending action the confirm card understands", () => {
    const b = new LiveTurnBuilder();
    b.transcriptIn("create a work order for Ravi");
    b.toolCall("t1", "propose_action");
    b.toolResult("t1", "propose_action", 80, {
      proposal_id: "prop-1",
      proposal: { id: "prop-1", machine_code: "LINE3-COMP", assignee: "Ravi", due: "today" },
      read_back: "Create work order for LINE3-COMP?",
      conflicts: [],
    });
    b.transcriptOut("Shall I create it?");
    const turn = b.complete()!.turn;
    expect(turn.intent).toBe("propose_work_order");
    const pending = pendingAction(turn);
    expect(pending?.proposal).toMatchObject({ id: "prop-1", machine_code: "LINE3-COMP", assignee: "Ravi" });
    expect(pending?.readBack).toContain("LINE3-COMP");
  });

  it("carries conflicts from the propose result so Confirm is blocked", () => {
    const b = new LiveTurnBuilder();
    b.transcriptIn("create it");
    b.toolCall("t1", "propose_action");
    b.toolResult("t1", "propose_action", 60, { proposal_id: "prop-2", conflicts: [{ conflict_id: "conflict:a:b", values: ["45 Nm", "52 Nm"] }], blocked: true });
    const turn = b.complete()!.turn;
    expect(turn.conflicts).toHaveLength(1);
    expect(turn.trace?.find((s) => s.name === "propose_action")?.detail).toContain("1 unresolved conflict");
  });

  it("marks a created work order as completed and a blocked confirm as still pending", () => {
    const ok = new LiveTurnBuilder();
    ok.transcriptIn("yes");
    ok.toolCall("t1", "confirm_and_execute");
    ok.toolResult("t1", "confirm_and_execute", 300, { status: "created", work_order_id: "WO-9" });
    ok.transcriptOut("Done.");
    const done = ok.complete()!.turn;
    expect(done.intent).toBe("confirm_action");
    expect(turnCompletedAction(done)).toBe(true);
    expect(done.action?.id).toBe("WO-9");

    const blocked = new LiveTurnBuilder();
    blocked.transcriptIn("yes");
    blocked.toolCall("t2", "confirm_and_execute");
    blocked.toolResult("t2", "confirm_and_execute", 90, { status: "blocked", conflicts: [{ conflict_id: "c1" }] });
    const bt = blocked.complete()!.turn;
    expect(bt.blocked).toBe(true);
    expect(turnCompletedAction(bt)).toBe(false);
  });

  it("never treats a transcript as a turn boundary: one turn even when it arrives late", () => {
    const b = new LiveTurnBuilder();
    b.transcriptOut("Three in bin B-14.");
    b.toolCall("t1", "check_inventory");
    b.toolResult("t1", "check_inventory", 20, { part_code: "SEAL-DV-22" });
    b.transcriptIn("seal stock unda?"); // arrives after the reply and the tool result
    const done = b.complete()!;
    expect(done.query).toBe("seal stock unda?");
    expect(done.heard).toBe(true);
    expect(done.turn.spoken_text).toBe("Three in bin B-14.");
    expect(b.complete()).toBeNull();
  });

  it("flags a turn whose question was never transcribed so the session can wait for it", () => {
    const b = new LiveTurnBuilder();
    b.transcriptOut("Hello.");
    const done = b.complete()!;
    expect(done.heard).toBe(false);
    expect(done.query).toBe("(voice)");
  });

  it("marks an interrupted turn and records it in the trace", () => {
    const b = new LiveTurnBuilder();
    b.transcriptIn("tell me everything");
    b.transcriptOut("Well, first");
    const turn = b.interrupted()!.turn;
    expect(turn.interrupted).toBe(true);
    expect(turn.trace?.some((s) => s.name === "interrupt")).toBe(true);
    expect(b.complete()).toBeNull(); // the turnComplete that follows an interruption adds nothing
  });

  it("ignores empty turns and cancelled tool calls", () => {
    const b = new LiveTurnBuilder();
    expect(b.complete()).toBeNull();
    b.transcriptIn("hello");
    b.toolCall("t1", "search_knowledge");
    b.toolCancelled(["t1"]);
    expect(b.complete()).toBeNull();
  });

  it("reports a tool error instead of pretending it worked", () => {
    const b = new LiveTurnBuilder();
    b.transcriptIn("stock?");
    b.toolCall("t1", "check_inventory");
    b.toolResult("t1", "check_inventory", 20, { error: "lookup failed" });
    b.transcriptOut("I could not check the stock.");
    expect(b.complete()!.turn.trace?.find((s) => s.name === "check_inventory")?.detail).toBe("error: lookup failed");
  });
});
