import { PcmPlayer, MicCapture, rmsFloat, type Mic } from "./liveAudio";
import { LiveTurnBuilder, type LiveEvent, type LiveTurn } from "./liveTurns";

export const LIVE_SUBPROTOCOL = "rippleops.live.v1";

/** What the user sees: connecting, listening for speech, waiting on the model, or hearing the reply. */
export type LiveUiState = "idle" | "connecting" | "listening" | "thinking" | "speaking";

export type LiveHandlers = {
  onState?: (s: LiveUiState) => void;
  onPartial?: (p: { query: string; answer: string }) => void;
  onTurn?: (t: LiveTurn) => void;
  onConfirmRequired?: (proposalId: string) => void;
  onInterrupt?: (flushMs: number) => void;
  onError?: (message: string, fatal: boolean) => void;
  onLevel?: (rms: number) => void;
  onReady?: (info: { model: string; confirmMode: string }) => void;
};

type WebSocketLike = {
  binaryType: string;
  readyState: number;
  send(data: string | ArrayBufferLike | ArrayBufferView): void;
  close(code?: number, reason?: string): void;
  onopen: ((e: unknown) => void) | null;
  onmessage: ((e: { data: unknown }) => void) | null;
  onclose: ((e: { code?: number; reason?: string }) => void) | null;
  onerror: ((e: unknown) => void) | null;
};

export type LiveDeps = {
  openSocket: (url: string, protocols: string[]) => WebSocketLike;
  player: PcmPlayer;
  mic: Mic;
  now: () => number;
};

export type LiveOptions = {
  url: string;
  token?: string;
  apiKey?: string;
  language: string;
  handlers: LiveHandlers;
  deps?: Partial<LiveDeps>;
};

const VOICED_RMS = 0.015; // float RMS above which a 20 ms frame counts as speech (after echo cancellation)
const OPEN = 1;

/** wss/ws URL for the Live bridge on the same origin (or the configured API base). */
export function liveSocketUrl(apiBase: string, language: string, loc: Pick<Location, "protocol" | "host"> = window.location, graph = "", agent = ""): string {
  const base = apiBase
    ? apiBase.replace(/^http/, "ws").replace(/\/$/, "")
    : `${loc.protocol === "https:" ? "wss" : "ws"}://${loc.host}`;
  // Browsers cannot set headers on a WebSocket, so the selected graph travels in the query string.
  return `${base}/api/live/ws?lang=${encodeURIComponent(language)}${graph && graph !== "default" ? `&graph=${encodeURIComponent(graph)}` : ""}${agent ? `&agent=${encodeURIComponent(agent)}` : ""}`;
}

/**
 * One Gemini Live conversation: microphone to the bridge, model audio to the speakers, transcripts and tool
 * results into turns. Credentials travel as WebSocket subprotocols (browsers cannot set headers); the gateway
 * moves them into headers and strips them before proxying.
 */
export class LiveSession {
  private ws: WebSocketLike | null = null;
  private readonly deps: LiveDeps;
  private readonly builder: LiveTurnBuilder;
  private state: LiveUiState = "idle";
  private lastVoicedAt = 0;
  private audioThisTurn = false;
  private ping: ReturnType<typeof setInterval> | null = null;
  private stopped = false;
  private held: { turn: LiveTurn; timer: ReturnType<typeof setTimeout> } | null = null;
  private issuedProposals = new Set<string>();

  constructor(private readonly o: LiveOptions) {
    this.builder = new LiveTurnBuilder(o.language);
    this.deps = {
      openSocket: (url, protocols) => new WebSocket(url, protocols) as unknown as WebSocketLike,
      player: new PcmPlayer({
        onStart: () => this.setState("speaking"),
        onIdle: () => {
          if (this.state === "speaking") this.setState("listening");
        },
      }),
      mic: new MicCapture(),
      now: () => performance.now(),
      ...o.deps,
    };
  }

  private setState(s: LiveUiState) {
    if (this.state === s) return;
    this.state = s;
    this.o.handlers.onState?.(s);
  }

  /** Call from a click handler: the audio context can only start after a user gesture. */
  async start(): Promise<void> {
    this.stopped = false;
    this.setState("connecting");
    try {
      await this.deps.player.ensure();
    } catch (e) {
      this.fail(`Audio playback could not start: ${e instanceof Error ? e.message : String(e)}`, true);
      return;
    }
    const protocols = [LIVE_SUBPROTOCOL];
    if (this.o.token) protocols.push(`auth.${this.o.token}`);
    if (this.o.apiKey) protocols.push(`key.${this.o.apiKey}`);
    const ws = this.deps.openSocket(this.o.url, protocols);
    ws.binaryType = "arraybuffer";
    this.ws = ws;
    ws.onmessage = (e) => this.onMessage(e.data);
    ws.onerror = () => this.fail("Could not connect to the voice service.", true);
    ws.onclose = () => {
      if (!this.stopped) this.fail("The Gemini Live connection closed.", true);
    };
  }

  private fail(message: string, fatal: boolean) {
    this.o.handlers.onError?.(message, fatal);
    if (fatal) this.stop();
  }

  private onMessage(data: unknown) {
    if (data instanceof ArrayBuffer) {
      this.onAudio(new Uint8Array(data));
      return;
    }
    if (typeof data !== "string") return;
    let ev: LiveEvent;
    try {
      ev = JSON.parse(data) as LiveEvent;
    } catch {
      return;
    }
    this.onEvent(ev);
  }

  private onAudio(bytes: Uint8Array) {
    if (!this.audioThisTurn) {
      this.audioThisTurn = true;
      const since = this.lastVoicedAt > 0 ? this.deps.now() - this.lastVoicedAt : -1;
      this.builder.audioStarted(since);
    }
    this.deps.player.enqueue(bytes);
  }

  private emitTurn(t: LiveTurn | null) {
    if (t) {
      if (t.heard) this.o.handlers.onTurn?.(t);
      else this.hold(t);
    }
    this.o.handlers.onPartial?.(this.builder.partial());
  }

  /** A turn finished before its question was transcribed: wait briefly for the late transcript, then show it. */
  private hold(t: LiveTurn) {
    this.flushHeld();
    this.held = { turn: t, timer: setTimeout(() => this.flushHeld(), 1500) };
  }

  private flushHeld() {
    if (!this.held) return;
    clearTimeout(this.held.timer);
    const t = this.held.turn;
    this.held = null;
    this.o.handlers.onTurn?.(t);
  }

  private onTranscriptIn(text: string) {
    if (this.held) {
      // The transcript of the turn that just ended arrived late: attach it.
      clearTimeout(this.held.timer);
      const t = this.held.turn;
      t.query = t.heard ? t.query + text : text;
      t.heard = true;
      this.held.timer = setTimeout(() => this.flushHeld(), 600);
      return;
    }
    this.builder.transcriptIn(text);
    this.o.handlers.onPartial?.(this.builder.partial());
  }

  /** True when this Live session itself issued the proposal (so the bridge can confirm it). */
  issued(proposalId: string): boolean {
    return this.issuedProposals.has(proposalId);
  }

  private onEvent(ev: LiveEvent) {
    switch (ev.type) {
      case "ready":
        this.o.handlers.onReady?.({ model: ev.model, confirmMode: ev.confirm_mode });
        void this.startMic();
        this.ping = setInterval(() => this.sendJson({ type: "ping" }), 20000);
        break;
      case "audio_format":
        this.deps.player.setRate(ev.rate);
        break;
      case "transcript_in":
        this.onTranscriptIn(ev.text);
        if (this.state !== "speaking" && this.state !== "thinking") this.setState("thinking");
        break;
      case "transcript_out":
        this.builder.transcriptOut(ev.text);
        this.o.handlers.onPartial?.(this.builder.partial());
        break;
      case "tool_call":
        this.builder.toolCall(ev.id, ev.name);
        this.setState("thinking");
        break;
      case "tool_result":
        this.builder.toolResult(ev.id, ev.name, ev.ms, ev.result);
        if (ev.name === "propose_action" && typeof ev.result.proposal_id === "string") this.issuedProposals.add(ev.result.proposal_id);
        break;
      case "tool_cancelled":
        this.builder.toolCancelled(ev.ids);
        break;
      case "confirm_required":
        this.o.handlers.onConfirmRequired?.(ev.proposal_id);
        break;
      case "interrupted": {
        // The server heard the user talk over the reply: silence the speakers at once.
        const ms = this.deps.player.flush();
        this.audioThisTurn = false;
        this.o.handlers.onInterrupt?.(ms);
        this.emitTurn(this.builder.interrupted());
        this.setState("listening");
        break;
      }
      case "turn_complete":
        this.audioThisTurn = false;
        this.emitTurn(this.builder.complete());
        if (!this.deps.player.playing) this.setState("listening");
        break;
      case "error":
        this.fail(ev.message, ev.fatal === true);
        break;
      case "closed":
        this.fail(ev.reason, true);
        break;
      case "go_away":
        this.o.handlers.onError?.("Gemini Live will end this session soon. Start a new one to continue.", false);
        break;
    }
  }

  private async startMic() {
    try {
      await this.deps.mic.start({
        onFrame: (pcm) => {
          if (this.ws?.readyState === OPEN) this.ws.send(pcm);
        },
        onLevel: (rms) => {
          if (rms > VOICED_RMS) this.lastVoicedAt = this.deps.now();
          this.o.handlers.onLevel?.(rms);
        },
      });
      this.setState("listening");
    } catch (e) {
      const denied = e instanceof DOMException && (e.name === "NotAllowedError" || e.name === "SecurityError");
      this.fail(denied ? "Microphone access was blocked. Allow it in the browser, or use browser speech." : `Microphone could not start: ${e instanceof Error ? e.message : String(e)}`, true);
    }
  }

  private sendJson(v: Record<string, unknown>) {
    if (this.ws?.readyState === OPEN) this.ws.send(JSON.stringify(v));
  }

  sendText(text: string) {
    const t = text.trim();
    if (!t) return;
    this.audioThisTurn = false;
    this.lastVoicedAt = this.deps.now(); // a typed turn is measured from the moment it is sent
    this.emitTurn(this.builder.complete()); // finish whatever was in progress before this typed question
    this.builder.transcriptIn(t); // typed text is not transcribed by the server, so record it here
    this.o.handlers.onPartial?.(this.builder.partial());
    this.setState("thinking");
    this.sendJson({ type: "text", text: t });
  }

  uiConfirm(proposalId: string) {
    this.sendJson({ type: "ui_confirm", proposal_id: proposalId });
  }

  uiDiscard(proposalId: string) {
    this.sendJson({ type: "ui_discard", proposal_id: proposalId });
  }

  stop() {
    if (this.stopped && !this.ws) return;
    this.stopped = true;
    if (this.ping) clearInterval(this.ping);
    this.ping = null;
    this.flushHeld();
    this.deps.mic.stop();
    this.deps.player.flush();
    const ws = this.ws;
    this.ws = null;
    ws?.close(1000, "client stop");
    this.setState("idle");
  }
}

export { rmsFloat };
