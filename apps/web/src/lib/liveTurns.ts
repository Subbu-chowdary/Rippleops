import type { Citation, ConflictRef, Proposal, TraceStep, Turn } from "./api";

/** Events the voice service's Live bridge sends to the browser as JSON (audio arrives as binary frames). */
export type LiveEvent =
  | { type: "ready"; model: string; confirm_mode: string; input_rate: number }
  | { type: "audio_format"; rate: number }
  | { type: "transcript_in"; text: string }
  | { type: "transcript_out"; text: string }
  | { type: "interrupted" }
  | { type: "turn_complete" }
  | { type: "tool_call"; id: string; name: string; args: Record<string, unknown> }
  | { type: "tool_result"; id: string; name: string; ms: number; result: Record<string, unknown> }
  | { type: "confirm_required"; proposal_id: string }
  | { type: "tool_cancelled"; ids: string[] }
  | { type: "go_away"; time_left: string }
  | { type: "error"; message: string; fatal?: boolean }
  | { type: "closed"; reason: string }
  | { type: "pong" };

/** `heard` is false when the question was never transcribed (yet): the session waits briefly for a late transcript. */
export type LiveTurn = { query: string; turn: Turn; heard: boolean };

type ToolRecord = { id: string; name: string; ms: number; result?: Record<string, unknown> };

const INTENT_BY_TOOL: [string, string][] = [
  ["confirm_and_execute", "confirm_action"],
  ["propose_action", "propose_work_order"],
  ["check_inventory", "check_inventory"],
  ["search_knowledge", "search_knowledge"],
];

function asCitations(v: unknown): Citation[] {
  if (!Array.isArray(v)) return [];
  return v.map((c, i) => {
    const o = (c ?? {}) as Record<string, unknown>;
    return {
      id: String(o.id ?? o.n ?? i + 1),
      text: String(o.text ?? ""),
      doc_id: typeof o.doc_id === "string" ? o.doc_id : undefined,
      page: typeof o.page === "number" ? o.page : undefined,
      language: typeof o.language === "string" ? o.language : undefined,
    };
  });
}

function summarize(t: ToolRecord): string {
  const r = t.result ?? {};
  if (typeof r.error === "string") return `error: ${r.error}`;
  switch (t.name) {
    case "search_knowledge": {
      const n = asCitations(r.citations).length;
      return `${n} source${n === 1 ? "" : "s"}${typeof r.ranker === "string" ? `, ranker=${r.ranker}` : ""}${r.cache_hit ? ", cache hit" : ""}`;
    }
    case "check_inventory":
      return "stock lookup";
    case "propose_action": {
      const c = Array.isArray(r.conflicts) ? r.conflicts.length : 0;
      return c > 0 ? `preview only; ${c} unresolved conflict(s)` : "preview only, no side effect";
    }
    case "confirm_and_execute":
      return typeof r.status === "string" ? r.status.replace(/_/g, " ") : "confirm";
  }
  return "";
}

/**
 * Assembles one conversational turn from Live events: what was heard, what tools ran, what was said back.
 * Pure (no timers or I/O) so it can be tested; the session feeds it events and timings.
 */
export class LiveTurnBuilder {
  private heard = "";
  private said = "";
  private tools: ToolRecord[] = [];
  private firstAudioMs: number | undefined;
  private wasInterrupted = false;

  constructor(private readonly language = "") {}

  private hasContent(): boolean {
    return this.said.trim() !== "" || this.tools.length > 0;
  }

  private reset() {
    this.heard = "";
    this.said = "";
    this.tools = [];
    this.firstAudioMs = undefined;
    this.wasInterrupted = false;
  }

  /**
   * User speech. It only ever extends the current turn: the service may deliver the transcription before,
   * during or after the reply, so it is never treated as a turn boundary. Turns end on turn_complete or
   * interrupted.
   */
  transcriptIn(text: string) {
    this.heard += text;
  }

  transcriptOut(text: string) {
    this.said += text;
  }

  toolCall(id: string, name: string) {
    this.tools.push({ id, name, ms: 0 });
  }

  toolResult(id: string, name: string, ms: number, result: Record<string, unknown>) {
    const t = this.tools.find((x) => x.id === id) ?? this.tools[this.tools.push({ id, name, ms }) - 1];
    t.ms = ms;
    t.result = result;
  }

  toolCancelled(ids: string[]) {
    this.tools = this.tools.filter((t) => !ids.includes(t.id) || t.result !== undefined);
  }

  audioStarted(msSinceSpeechEnd: number) {
    if (this.firstAudioMs === undefined && msSinceSpeechEnd >= 0) this.firstAudioMs = Math.round(msSinceSpeechEnd);
  }

  /** The user talked over the reply: finish the turn with what was said so far. */
  interrupted(): LiveTurn | null {
    this.wasInterrupted = true;
    return this.finish();
  }

  complete(): LiveTurn | null {
    return this.finish();
  }

  /** Text so far, for a live preview while the turn is in progress. */
  partial(): { query: string; answer: string } {
    return { query: this.heard.trim(), answer: this.said.trim() };
  }

  private finish(): LiveTurn | null {
    if (!this.hasContent()) {
      const keepHeard = this.heard;
      this.reset();
      this.heard = keepHeard;
      return null;
    }
    const done = this.tools.filter((t) => t.result !== undefined);
    const byName = (n: string) => [...done].reverse().find((t) => t.name === n);
    const intent = INTENT_BY_TOOL.find(([tool]) => byName(tool))?.[1] ?? "conversation";

    const search = byName("search_knowledge")?.result;
    const propose = byName("propose_action")?.result;
    const confirm = byName("confirm_and_execute")?.result;

    const citations = search ? asCitations(search.citations) : [];
    const toolMs = done.reduce((n, t) => n + t.ms, 0);
    const turn: Turn = {
      spoken_text: this.said.trim(),
      latency_ms: this.firstAudioMs ?? toolMs,
      // Everything between the end of speech and the first audio that was not a tool call is Gemini's own time.
      model_ms: this.firstAudioMs !== undefined && this.firstAudioMs > toolMs ? this.firstAudioMs - toolMs : undefined,
      intent,
      language: this.language,
      via: "live",
      interrupted: this.wasInterrupted || undefined,
    };
    if (search) {
      turn.citations = citations;
      turn.graph_path = Array.isArray(search.graph_path) ? (search.graph_path as string[]) : undefined;
      turn.cache_hit = search.cache_hit === true || undefined;
      turn.retrieve_ms = typeof search.retrieve_ms === "number" ? search.retrieve_ms : byName("search_knowledge")?.ms;
      turn.evidence = { chunks: citations, ranker: typeof search.ranker === "string" ? search.ranker : undefined, cache_hit: turn.cache_hit };
    }
    if (propose && typeof propose.proposal_id === "string") {
      const proposal = (propose.proposal as Proposal | undefined) ?? { id: propose.proposal_id };
      turn.action = { proposal: { ...proposal, id: propose.proposal_id }, read_back: typeof propose.read_back === "string" ? propose.read_back : undefined };
      turn.conflicts = (Array.isArray(propose.conflicts) ? propose.conflicts : []) as ConflictRef[];
      turn.needs_confirm = true;
    }
    if (confirm) {
      if (confirm.status === "blocked") {
        turn.blocked = true;
        turn.needs_confirm = true;
        turn.conflicts = (Array.isArray(confirm.conflicts) ? confirm.conflicts : []) as ConflictRef[];
      } else {
        turn.needs_confirm = false;
        if (confirm.status === "created") turn.action = { id: String(confirm.work_order_id ?? "") };
      }
    }

    const trace: TraceStep[] = [{ name: "live.listen", ms: 0, detail: "speech transcribed by Gemini Live" }];
    for (const t of done) trace.push({ name: t.name, ms: t.ms, detail: summarize(t) });
    if (this.firstAudioMs !== undefined) {
      trace.push({ name: "first_audio", ms: this.firstAudioMs, detail: "end of your speech to first audio, measured in the browser" });
    }
    if (this.wasInterrupted) trace.push({ name: "interrupt", ms: 0, detail: "you spoke over the reply; playback was stopped" });
    turn.trace = trace;

    const heard = this.heard.trim();
    const query = heard || (confirm ? "Confirmed in the console" : "(voice)");
    this.reset();
    return { query, turn, heard: heard !== "" || confirm !== undefined };
  }
}
