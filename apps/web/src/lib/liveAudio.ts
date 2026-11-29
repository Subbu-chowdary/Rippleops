/** Browser audio for Gemini Live: 16 kHz PCM16 microphone capture and an interruptible PCM16 player. */

export function floatToPcm16(f: Float32Array): Int16Array {
  const out = new Int16Array(f.length);
  for (let i = 0; i < f.length; i++) {
    const s = Math.max(-1, Math.min(1, f[i]));
    out[i] = s < 0 ? s * 0x8000 : s * 0x7fff;
  }
  return out;
}

/** PCM16 little-endian bytes to floats in [-1, 1]. A trailing odd byte is ignored. */
export function pcm16ToFloat32(bytes: Uint8Array): Float32Array {
  const n = bytes.length >> 1;
  const view = new DataView(bytes.buffer, bytes.byteOffset, n * 2);
  const out = new Float32Array(n);
  for (let i = 0; i < n; i++) out[i] = view.getInt16(i * 2, true) / 0x8000;
  return out;
}

export function rmsFloat(f: Float32Array): number {
  if (f.length === 0) return 0;
  let sum = 0;
  for (let i = 0; i < f.length; i++) sum += f[i] * f[i];
  return Math.sqrt(sum / f.length);
}

export type PlayerEvents = { onStart?: () => void; onIdle?: () => void };

type AudioContextLike = Pick<AudioContext, "currentTime" | "destination" | "createBuffer" | "createBufferSource" | "resume" | "close" | "state">;

/** Plays model audio chunks back to back and can stop everything at once (barge-in). */
export class PcmPlayer {
  private ctx: AudioContextLike | null = null;
  private nextTime = 0;
  private sources = new Set<AudioBufferSourceNode>();
  private rate = 24000;
  playing = false;

  constructor(
    private readonly events: PlayerEvents = {},
    private readonly makeContext: () => AudioContextLike = () => new AudioContext(),
  ) {}

  /** Create and resume the context. Call from a user gesture (a click) so the browser allows playback. */
  async ensure(): Promise<void> {
    if (!this.ctx) this.ctx = this.makeContext();
    if (this.ctx.state === "suspended") await this.ctx.resume();
  }

  setRate(rate: number) {
    this.rate = rate;
  }

  enqueue(bytes: Uint8Array) {
    const ctx = this.ctx;
    if (!ctx || bytes.length < 2) return;
    const samples = pcm16ToFloat32(bytes);
    const buffer = ctx.createBuffer(1, samples.length, this.rate);
    buffer.copyToChannel(samples as Float32Array<ArrayBuffer>, 0);
    const src = ctx.createBufferSource();
    src.buffer = buffer;
    src.connect(ctx.destination);
    const startAt = Math.max(ctx.currentTime + 0.03, this.nextTime);
    src.start(startAt);
    this.nextTime = startAt + buffer.duration;
    this.sources.add(src);
    src.onended = () => {
      this.sources.delete(src);
      if (this.sources.size === 0 && this.playing) {
        this.playing = false;
        this.events.onIdle?.();
      }
    };
    if (!this.playing) {
      this.playing = true;
      this.events.onStart?.();
    }
  }

  /** Stop all queued and playing audio immediately. Returns how long that took in milliseconds. */
  flush(): number {
    const t0 = performance.now();
    for (const s of this.sources) {
      s.onended = null;
      try {
        s.stop();
      } catch {
        /* already stopped */
      }
    }
    this.sources.clear();
    this.nextTime = 0;
    if (this.playing) {
      this.playing = false;
      this.events.onIdle?.();
    }
    return performance.now() - t0;
  }

  async close() {
    this.flush();
    await this.ctx?.close();
    this.ctx = null;
  }
}

export type MicHandlers = { onFrame: (pcm: ArrayBuffer) => void; onLevel: (rms: number) => void };

export interface Mic {
  start(h: MicHandlers): Promise<void>;
  stop(): void;
}

/** Why Live audio cannot run here, or null if it can. */
export function liveUnsupportedReason(): string | null {
  if (typeof window === "undefined") return "Not in a browser.";
  if (!window.isSecureContext) return "Microphone access needs HTTPS or localhost. Open the console that way, or use browser speech.";
  if (!navigator.mediaDevices?.getUserMedia) return "This browser cannot capture the microphone.";
  if (typeof AudioWorkletNode === "undefined" || typeof WebSocket === "undefined") return "This browser does not support the audio features Gemini Live needs.";
  return null;
}

export class MicCapture implements Mic {
  private stream: MediaStream | null = null;
  private ctx: AudioContext | null = null;
  private node: AudioWorkletNode | null = null;

  async start(h: MicHandlers): Promise<void> {
    // Echo cancellation and noise suppression matter on a plant floor and for not hearing our own playback.
    this.stream = await navigator.mediaDevices.getUserMedia({
      audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true, autoGainControl: true },
    });
    try {
      this.ctx = new AudioContext({ sampleRate: 16000 });
    } catch {
      this.ctx = new AudioContext(); // the worklet resamples to 16 kHz either way
    }
    await this.ctx.audioWorklet.addModule("/pcm-capture-worklet.js");
    const src = this.ctx.createMediaStreamSource(this.stream);
    this.node = new AudioWorkletNode(this.ctx, "pcm-capture", { numberOfInputs: 1, numberOfOutputs: 1, channelCount: 1 });
    this.node.port.onmessage = (e: MessageEvent<{ pcm: ArrayBuffer; rms: number }>) => {
      h.onLevel(e.data.rms);
      h.onFrame(e.data.pcm);
    };
    // Some browsers only run a worklet that is part of a graph reaching the output; keep it silent.
    const mute = this.ctx.createGain();
    mute.gain.value = 0;
    src.connect(this.node).connect(mute).connect(this.ctx.destination);
    if (this.ctx.state === "suspended") await this.ctx.resume();
  }

  stop() {
    this.node?.port.close();
    this.node?.disconnect();
    this.node = null;
    this.stream?.getTracks().forEach((t) => t.stop());
    this.stream = null;
    void this.ctx?.close();
    this.ctx = null;
  }
}
