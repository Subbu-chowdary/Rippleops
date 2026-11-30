import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Mic, MicHandlers, PcmPlayer } from "./liveAudio";
import { LIVE_SUBPROTOCOL, LiveSession, liveSocketUrl, type LiveHandlers, type LiveUiState } from "./liveSession";
import type { LiveTurn } from "./liveTurns";

class FakeSocket {
  binaryType = "blob";
  readyState = 1;
  sent: (string | ArrayBufferLike | ArrayBufferView)[] = [];
  closed: { code?: number } | null = null;
  onopen: ((e: unknown) => void) | null = null;
  onmessage: ((e: { data: unknown }) => void) | null = null;
  onclose: ((e: { code?: number }) => void) | null = null;
  onerror: ((e: unknown) => void) | null = null;
  constructor(public url: string, public protocols: string[]) {}
  send(d: string | ArrayBufferLike | ArrayBufferView) {
    this.sent.push(d);
  }
  close(code?: number) {
    this.closed = { code };
  }
  emit(ev: Record<string, unknown>) {
    this.onmessage?.({ data: JSON.stringify(ev) });
  }
  emitAudio(n = 960) {
    this.onmessage?.({ data: new ArrayBuffer(n) });
  }
  json() {
    return this.sent.filter((s): s is string => typeof s === "string").map((s) => JSON.parse(s) as Record<string, unknown>);
  }
}

class FakeMic implements Mic {
  handlers: MicHandlers | null = null;
  stopped = false;
  fail: Error | null = null;
  async start(h: MicHandlers) {
    if (this.fail) throw this.fail;
    this.handlers = h;
  }
  stop() {
    this.stopped = true;
  }
}

function fakePlayer() {
  const p = { playing: false, rate: 0, enqueued: 0, flushed: 0, flushMs: 3 };
  const api = {
    ensure: vi.fn(async () => undefined),
    setRate: (r: number) => {
      p.rate = r;
    },
    enqueue: (b: Uint8Array) => {
      p.enqueued += b.length;
      p.playing = true;
    },
    flush: () => {
      p.flushed++;
      p.playing = false;
      return p.flushMs;
    },
    get playing() {
      return p.playing;
    },
  };
  return { api: api as unknown as PcmPlayer, state: p };
}

type Rig = { session: LiveSession; ws: FakeSocket; mic: FakeMic; turns: LiveTurn[]; states: LiveUiState[]; errors: [string, boolean][]; player: ReturnType<typeof fakePlayer>; clock: { t: number }; handlers: LiveHandlers; confirms: string[]; interrupts: number[] };

async function rig(): Promise<Rig> {
  const turns: LiveTurn[] = [];
  const states: LiveUiState[] = [];
  const errors: [string, boolean][] = [];
  const confirms: string[] = [];
  const interrupts: number[] = [];
  const mic = new FakeMic();
  const player = fakePlayer();
  const clock = { t: 1000 };
  let ws!: FakeSocket;
  const handlers: LiveHandlers = {
    onState: (s) => states.push(s),
    onTurn: (t) => turns.push(t),
    onError: (m, f) => errors.push([m, f]),
    onConfirmRequired: (id) => confirms.push(id),
    onInterrupt: (ms) => interrupts.push(ms),
  };
  const session = new LiveSession({
    url: "ws://x/api/live/ws?lang=te-IN",
    token: "JWT.TOKEN",
    apiKey: "dev-key",
    language: "te-IN",
    handlers,
    deps: {
      openSocket: (url, protocols) => (ws = new FakeSocket(url, protocols)),
      player: player.api,
      mic,
      now: () => clock.t,
    },
  });
  await session.start();
  return { session, ws, mic, turns, states, errors, player, clock, handlers, confirms, interrupts };
}

describe("LiveSession", () => {
  let r: Rig;
  beforeEach(async () => {
    r = await rig();
  });

  it("carries credentials as subprotocols and starts the mic only after the server is ready", async () => {
    expect(r.ws.protocols).toEqual([LIVE_SUBPROTOCOL, "auth.JWT.TOKEN", "key.dev-key"]);
    expect(r.ws.binaryType).toBe("arraybuffer");
    expect(r.mic.handlers).toBeNull();
    r.ws.emit({ type: "ready", model: "m", confirm_mode: "ui", input_rate: 16000 });
    await Promise.resolve();
    expect(r.mic.handlers).not.toBeNull();
    expect(r.states.at(-1)).toBe("listening");
  });

  it("streams microphone frames as binary and plays model audio", async () => {
    r.ws.emit({ type: "ready", model: "m", confirm_mode: "ui", input_rate: 16000 });
    await Promise.resolve();
    const frame = new ArrayBuffer(640);
    r.mic.handlers!.onFrame(frame);
    expect(r.ws.sent).toContain(frame);
    r.ws.emit({ type: "audio_format", rate: 24000 });
    r.ws.emitAudio(960);
    expect(r.player.state.rate).toBe(24000);
    expect(r.player.state.enqueued).toBe(960);
  });

  it("measures end of speech to first audio and reports it in the turn", async () => {
    r.ws.emit({ type: "ready", model: "m", confirm_mode: "ui", input_rate: 16000 });
    await Promise.resolve();
    r.clock.t = 5000;
    r.mic.handlers!.onLevel(0.2); // user is speaking
    r.clock.t = 5400;
    r.ws.emit({ type: "transcript_in", text: "seal stock unda?" });
    r.clock.t = 5900; // 500 ms after the last voiced frame
    r.ws.emitAudio();
    r.ws.emit({ type: "transcript_out", text: "Three in bin B-14." });
    r.ws.emit({ type: "turn_complete" });
    expect(r.turns).toHaveLength(1);
    expect(r.turns[0].turn.latency_ms).toBe(900); // 5900 - 5000
    expect(r.turns[0].query).toBe("seal stock unda?");
    expect(r.turns[0].turn.trace?.find((s) => s.name === "first_audio")?.ms).toBe(900);
  });

  it("flushes playback the moment the server reports an interruption", async () => {
    r.ws.emit({ type: "ready", model: "m", confirm_mode: "ui", input_rate: 16000 });
    await Promise.resolve();
    r.ws.emit({ type: "transcript_in", text: "tell me about the compressor" });
    r.ws.emitAudio();
    r.ws.emit({ type: "transcript_out", text: "The compressor is" });
    expect(r.player.state.playing).toBe(true);
    r.ws.emit({ type: "interrupted" });
    expect(r.player.state.flushed).toBe(1);
    expect(r.player.state.playing).toBe(false);
    expect(r.interrupts).toEqual([3]);
    expect(r.turns[0].turn.interrupted).toBe(true);
    expect(r.states.at(-1)).toBe("listening");
  });

  it("surfaces confirm_required and sends the console decision to the bridge", () => {
    r.ws.emit({ type: "confirm_required", proposal_id: "prop-1" });
    expect(r.confirms).toEqual(["prop-1"]);
    r.session.uiConfirm("prop-1");
    r.session.uiDiscard("prop-2");
    expect(r.ws.json()).toEqual([
      { type: "ui_confirm", proposal_id: "prop-1" },
      { type: "ui_discard", proposal_id: "prop-2" },
    ]);
  });

  it("sends typed text into the live conversation", () => {
    r.session.sendText("  seal stock?  ");
    r.session.sendText("   ");
    expect(r.ws.json()).toEqual([{ type: "text", text: "seal stock?" }]);
    r.ws.emit({ type: "transcript_out", text: "Three in bin B-14." });
    r.ws.emit({ type: "turn_complete" });
    expect(r.turns[0].query).toBe("seal stock?");
  });

  it("tells the user when the microphone is blocked and stops cleanly", async () => {
    const blocked = await rig();
    blocked.mic.fail = new DOMException("denied", "NotAllowedError");
    blocked.ws.emit({ type: "ready", model: "m", confirm_mode: "ui", input_rate: 16000 });
    await new Promise((res) => setTimeout(res, 0));
    expect(blocked.errors[0][0]).toMatch(/microphone access was blocked/i);
    expect(blocked.errors[0][1]).toBe(true);
    expect(blocked.ws.closed).not.toBeNull();
    expect(blocked.states.at(-1)).toBe("idle");
  });

  it("treats a fatal server error as the end of the session", () => {
    r.ws.emit({ type: "error", message: "Could not reach Gemini Live.", fatal: true });
    expect(r.errors).toEqual([["Could not reach Gemini Live.", true]]);
    expect(r.mic.stopped).toBe(true);
    expect(r.ws.closed).not.toBeNull();
  });

  it("stop() releases everything and does not report the close as an error", () => {
    r.session.stop();
    r.ws.onclose?.({ code: 1000 });
    expect(r.errors).toEqual([]);
    expect(r.mic.stopped).toBe(true);
    expect(r.player.state.flushed).toBeGreaterThan(0);
  });
});

describe("LiveSession with a late transcript", () => {
  afterEach(() => vi.useRealTimers());

  it("attaches a transcript that arrives after turn_complete to that turn instead of splitting it", async () => {
    vi.useFakeTimers();
    const r = await rig();
    r.ws.emit({ type: "ready", model: "m", confirm_mode: "ui", input_rate: 16000 });
    await Promise.resolve();
    r.ws.emit({ type: "transcript_out", text: "Three in bin B-14." });
    r.ws.emit({ type: "turn_complete" });
    expect(r.turns).toHaveLength(0); // held: the question has not been transcribed yet
    r.ws.emit({ type: "transcript_in", text: "seal stock " });
    r.ws.emit({ type: "transcript_in", text: "unda?" });
    vi.advanceTimersByTime(700);
    expect(r.turns).toHaveLength(1);
    expect(r.turns[0].query).toBe("seal stock unda?");
    expect(r.turns[0].turn.spoken_text).toBe("Three in bin B-14.");
  });

  it("shows a turn with a placeholder question if the transcript never arrives", async () => {
    vi.useFakeTimers();
    const r = await rig();
    r.ws.emit({ type: "transcript_out", text: "Hello." });
    r.ws.emit({ type: "turn_complete" });
    vi.advanceTimersByTime(1600);
    expect(r.turns).toHaveLength(1);
    expect(r.turns[0].query).toBe("(voice)");
  });

  it("does not lose a held turn when the session stops", async () => {
    vi.useFakeTimers();
    const r = await rig();
    r.ws.emit({ type: "transcript_out", text: "Hello." });
    r.ws.emit({ type: "turn_complete" });
    r.session.stop();
    expect(r.turns).toHaveLength(1);
  });

  it("remembers which proposals this session issued", async () => {
    const r = await rig();
    r.ws.emit({ type: "tool_call", id: "t1", name: "propose_action", args: {} });
    r.ws.emit({ type: "tool_result", id: "t1", name: "propose_action", ms: 5, result: { proposal_id: "prop-7" } });
    expect(r.session.issued("prop-7")).toBe(true);
    expect(r.session.issued("prop-typed-earlier")).toBe(false);
  });
});

describe("liveSocketUrl", () => {
  it("uses the page origin and upgrades the scheme", () => {
    expect(liveSocketUrl("", "te-IN", { protocol: "https:", host: "demo.example" })).toBe("wss://demo.example/api/live/ws?lang=te-IN");
    expect(liveSocketUrl("", "en-IN", { protocol: "http:", host: "localhost:5173" })).toBe("ws://localhost:5173/api/live/ws?lang=en-IN");
  });
  it("honours an absolute API base", () => {
    expect(liveSocketUrl("", "en-IN", { protocol: "http:", host: "h" }, "g0123456789ab")).toBe("ws://h/api/live/ws?lang=en-IN&graph=g0123456789ab");
    expect(liveSocketUrl("", "en-IN", { protocol: "http:", host: "h" }, "default")).toBe("ws://h/api/live/ws?lang=en-IN");
    expect(liveSocketUrl("", "en-IN", { protocol: "http:", host: "h" }, "default", "a0123456789a")).toBe("ws://h/api/live/ws?lang=en-IN&agent=a0123456789a");
    expect(liveSocketUrl("https://api.example.com/", "hi-IN", { protocol: "http:", host: "x" })).toBe("wss://api.example.com/api/live/ws?lang=hi-IN");
  });
});
