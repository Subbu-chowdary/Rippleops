/** Free browser voice agent: Web Speech API (STT + TTS). No Gemini / paid key.

Latency tactics:
- Cache voices after `voiceschanged` (Chrome loads them async).
- Prefer localService voices for the selected BCP-47 tag.
- Language fallbacks (e.g. te-IN → hi-IN → en-IN) when a pack is missing.
- Faster rate profiles per language; speak first sentence immediately (chunked).
- STT uses interim results so UI can show text before finalization.
*/

export type FreeVoiceLang = "te-IN" | "hi-IN" | "en-IN" | "en-US";

export const FREE_VOICE_LANGS: { id: FreeVoiceLang; label: string }[] = [
  { id: "te-IN", label: "Telugu (te-IN)" },
  { id: "hi-IN", label: "Hindi (hi-IN)" },
  { id: "en-IN", label: "English India (en-IN)" },
  { id: "en-US", label: "English US (en-US)" },
];

/** Fallback chain when OS lacks an exact voice pack. */
const LANG_FALLBACKS: Record<FreeVoiceLang, string[]> = {
  "te-IN": ["te-IN", "te", "hi-IN", "hi", "en-IN", "en-US", "en"],
  "hi-IN": ["hi-IN", "hi", "en-IN", "en-US", "en"],
  "en-IN": ["en-IN", "en-GB", "en-US", "en"],
  "en-US": ["en-US", "en-GB", "en-IN", "en"],
};

/** Slightly faster than 1.0 — shortens time-to-end without sounding broken. */
const RATE: Record<FreeVoiceLang, number> = {
  "te-IN": 1.12,
  "hi-IN": 1.15,
  "en-IN": 1.18,
  "en-US": 1.2,
};

type SpeechRecognitionLike = {
  lang: string;
  continuous: boolean;
  interimResults: boolean;
  maxAlternatives: number;
  onresult: ((ev: {
    results: ArrayLike<{ 0: { transcript: string }; isFinal: boolean }>;
    resultIndex: number;
  }) => void) | null;
  onerror: ((ev: { error: string }) => void) | null;
  onend: (() => void) | null;
  start: () => void;
  stop: () => void;
  abort: () => void;
};

type SpeechRecognitionCtor = new () => SpeechRecognitionLike;

let cachedVoices: SpeechSynthesisVoice[] = [];
let voicesReady: Promise<SpeechSynthesisVoice[]> | null = null;

function recognitionCtor(): SpeechRecognitionCtor | null {
  const w = window as unknown as {
    SpeechRecognition?: SpeechRecognitionCtor;
    webkitSpeechRecognition?: SpeechRecognitionCtor;
  };
  return w.SpeechRecognition || w.webkitSpeechRecognition || null;
}

export function freeVoiceSupported(): boolean {
  return typeof window !== "undefined" && !!recognitionCtor() && "speechSynthesis" in window;
}

/** Warm the voice list early (call from app shell / assistant mount). */
export function prefetchVoices(): Promise<SpeechSynthesisVoice[]> {
  if (typeof window === "undefined" || !("speechSynthesis" in window)) {
    return Promise.resolve([]);
  }
  if (voicesReady) return voicesReady;
  voicesReady = new Promise((resolve) => {
    const read = () => {
      cachedVoices = window.speechSynthesis.getVoices();
      if (cachedVoices.length) resolve(cachedVoices);
    };
    read();
    if (cachedVoices.length) return;
    const onChange = () => {
      read();
      if (cachedVoices.length) {
        window.speechSynthesis.removeEventListener("voiceschanged", onChange);
        resolve(cachedVoices);
      }
    };
    window.speechSynthesis.addEventListener("voiceschanged", onChange);
    // Chrome sometimes never fires; don't hang callers.
    window.setTimeout(() => {
      read();
      resolve(cachedVoices);
    }, 1500);
  });
  return voicesReady;
}

function normalizeLang(tag: string) {
  return tag.replace("_", "-").toLowerCase();
}

export function pickVoice(lang: FreeVoiceLang, voices?: SpeechSynthesisVoice[]): SpeechSynthesisVoice | null {
  const list = voices?.length ? voices : cachedVoices.length ? cachedVoices : window.speechSynthesis?.getVoices() || [];
  if (!list.length) return null;
  const chain = LANG_FALLBACKS[lang] || [lang];

  for (const want of chain) {
    const w = normalizeLang(want);
    const exact = list.find((v) => normalizeLang(v.lang) === w);
    if (exact) return exact;
  }
  for (const want of chain) {
    const prefix = normalizeLang(want).split("-")[0];
    const local = list.find((v) => normalizeLang(v.lang).startsWith(prefix) && v.localService);
    if (local) return local;
    const any = list.find((v) => normalizeLang(v.lang).startsWith(prefix));
    if (any) return any;
  }
  return list.find((v) => v.default) || list[0] || null;
}

let cancelCurrent: (() => void) | null = null;

/** Stop a recognition that is still listening, as when the person closes voice mode. The pending listenOnce rejects with "cancelled". */
export function cancelListening(): void {
  cancelCurrent?.();
}

export function listenOnce(
  lang: FreeVoiceLang = "te-IN",
  opts?: { onInterim?: (text: string) => void; timeoutMs?: number },
): Promise<string> {
  const Ctor = recognitionCtor();
  if (!Ctor) {
    return Promise.reject(new Error("Web Speech recognition not available (use Chrome/Edge)"));
  }
  void prefetchVoices();
  return new Promise((resolve, reject) => {
    const rec = new Ctor();
    // Recognition often accepts te-IN even when TTS pack is missing.
    rec.lang = lang;
    rec.continuous = false;
    rec.interimResults = true;
    rec.maxAlternatives = 1;
    let settled = false;
    let lastInterim = "";
    const timeoutMs = opts?.timeoutMs ?? 10000;
    cancelCurrent = () => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      try {
        rec.abort();
      } catch {
        /* ignore */
      }
      reject(new Error("cancelled"));
    };
    const timer = window.setTimeout(() => {
      try {
        rec.stop();
      } catch {
        /* ignore */
      }
      if (!settled) {
        settled = true;
        if (lastInterim.trim()) resolve(lastInterim.trim());
        else reject(new Error("Listening timed out"));
      }
    }, timeoutMs);

    const finish = (text: string, ok: boolean) => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      if (ok && text) resolve(text);
      else reject(new Error(ok ? "Empty transcript" : "speech_error"));
    };

    rec.onresult = (ev) => {
      let interim = "";
      let finalText = "";
      for (let i = ev.resultIndex; i < ev.results.length; i++) {
        const row = ev.results[i];
        const t = row?.[0]?.transcript || "";
        if (row.isFinal) finalText += t;
        else interim += t;
      }
      if (interim) {
        lastInterim = interim;
        opts?.onInterim?.(interim.trim());
      }
      if (finalText.trim()) {
        finish(finalText.trim(), true);
        try {
          rec.stop();
        } catch {
          /* ignore */
        }
      }
    };
    rec.onerror = (ev) => {
      if (settled) return;
      if (lastInterim.trim() && (ev.error === "no-speech" || ev.error === "aborted")) {
        finish(lastInterim.trim(), true);
        return;
      }
      settled = true;
      clearTimeout(timer);
      const code = ev.error || "speech_error";
      if (code === "network" || code === "service-not-allowed" || code === "not-allowed") {
        reject(new Error("Speech recognition unavailable in this browser — type your question instead."));
        return;
      }
      reject(new Error(code));
    };
    rec.onend = () => {
      if (settled) return;
      if (lastInterim.trim()) finish(lastInterim.trim(), true);
      else finish("", false);
    };
    try {
      rec.start();
    } catch (e) {
      clearTimeout(timer);
      reject(e instanceof Error ? e : new Error(String(e)));
    }
  });
}

function splitForFastFirstAudio(text: string): string[] {
  const t = text.trim();
  if (t.length < 80) return [t];
  const parts = t.split(/(?<=[।.!?…])\s+/).filter(Boolean);
  if (parts.length >= 2) return parts;
  // Soft split on commas / dashes for long single sentences.
  const soft = t.split(/(?<=[,;—–])\s+/).filter(Boolean);
  return soft.length >= 2 ? soft : [t];
}

function speakChunk(text: string, lang: FreeVoiceLang, voice: SpeechSynthesisVoice | null): Promise<void> {
  return new Promise((resolve) => {
    const u = new SpeechSynthesisUtterance(text);
    u.lang = voice?.lang || lang;
    if (voice) u.voice = voice;
    u.rate = RATE[lang] ?? 1.15;
    u.pitch = 1;
    let done = false;
    const finish = () => {
      if (done) return;
      done = true;
      clearTimeout(timer);
      resolve();
    };
    const timer = window.setTimeout(finish, Math.min(10000, 500 + text.length * 45));
    u.onend = finish;
    u.onerror = finish;
    window.speechSynthesis.speak(u);
  });
}

export type SpeakOptions = {
  /** Fire as soon as the first sentence starts (faster perceived latency). */
  onStart?: () => void;
  /** Prefer interrupting previous speech (default true). */
  interrupt?: boolean;
};

export async function speak(
  text: string,
  lang: FreeVoiceLang = "te-IN",
  opts?: SpeakOptions,
): Promise<void> {
  if (!("speechSynthesis" in window) || !text.trim()) return;
  const voices = await prefetchVoices();
  const voice = pickVoice(lang, voices);
  if (opts?.interrupt !== false) window.speechSynthesis.cancel();

  const chunks = splitForFastFirstAudio(text.trim());
  opts?.onStart?.();
  for (const chunk of chunks) {
    await speakChunk(chunk, lang, voice);
  }
}

/** Speak only the first sentence — use when UI should unlock ASAP. */
export async function speakLead(
  text: string,
  lang: FreeVoiceLang = "te-IN",
  opts?: SpeakOptions,
): Promise<{ rest: string }> {
  const chunks = splitForFastFirstAudio(text.trim());
  const [first, ...rest] = chunks;
  if (first) await speak(first, lang, opts);
  return { rest: rest.join(" ") };
}

export function stopSpeaking() {
  if ("speechSynthesis" in window) window.speechSynthesis.cancel();
}

export function describeVoiceForLang(lang: FreeVoiceLang): string {
  const v = pickVoice(lang);
  if (!v) return `${lang} (system default when available)`;
  return `${v.name} · ${v.lang}${v.localService ? " · local" : ""}`;
}
