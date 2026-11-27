/** Free browser voice: Web Speech API (STT + TTS). No Gemini / paid key. */

export type FreeVoiceLang = "te-IN" | "hi-IN" | "en-IN" | "en-US";

type SpeechRecognitionLike = {
  lang: string;
  continuous: boolean;
  interimResults: boolean;
  maxAlternatives: number;
  onresult: ((ev: { results: ArrayLike<{ 0: { transcript: string }; isFinal: boolean }> }) => void) | null;
  onerror: ((ev: { error: string }) => void) | null;
  onend: (() => void) | null;
  start: () => void;
  stop: () => void;
  abort: () => void;
};

type SpeechRecognitionCtor = new () => SpeechRecognitionLike;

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

export function listenOnce(lang: FreeVoiceLang = "te-IN"): Promise<string> {
  const Ctor = recognitionCtor();
  if (!Ctor) {
    return Promise.reject(new Error("Web Speech recognition not available (use Chrome/Edge)"));
  }
  return new Promise((resolve, reject) => {
    const rec = new Ctor();
    rec.lang = lang;
    rec.continuous = false;
    rec.interimResults = false;
    rec.maxAlternatives = 1;
    let settled = false;
    rec.onresult = (ev) => {
      const text = (ev.results[0]?.[0]?.transcript || "").trim();
      settled = true;
      if (text) resolve(text);
      else reject(new Error("Empty transcript"));
    };
    rec.onerror = (ev) => {
      if (settled) return;
      settled = true;
      reject(new Error(ev.error || "speech_error"));
    };
    rec.onend = () => {
      if (!settled) {
        settled = true;
        reject(new Error("No speech heard"));
      }
    };
    try {
      rec.start();
    } catch (e) {
      reject(e instanceof Error ? e : new Error(String(e)));
    }
  });
}

export function speak(text: string, lang: FreeVoiceLang = "te-IN"): Promise<void> {
  if (!("speechSynthesis" in window)) return Promise.resolve();
  return new Promise((resolve) => {
    window.speechSynthesis.cancel();
    const u = new SpeechSynthesisUtterance(text);
    u.lang = lang;
    // Prefer an Indic / Indian English voice when the OS has one.
    const voices = window.speechSynthesis.getVoices();
    const prefer =
      voices.find((v) => v.lang === lang) ||
      voices.find((v) => v.lang.startsWith(lang.split("-")[0])) ||
      voices.find((v) => /en-IN|hi-IN|te/i.test(v.lang));
    if (prefer) u.voice = prefer;
    let done = false;
    const finish = () => {
      if (done) return;
      done = true;
      clearTimeout(timer);
      resolve();
    };
    // Headless / missing voice packs sometimes never fire onend.
    const timer = window.setTimeout(finish, Math.min(12000, 800 + text.length * 60));
    u.onend = finish;
    u.onerror = finish;
    window.speechSynthesis.speak(u);
  });
}

export function stopSpeaking() {
  if ("speechSynthesis" in window) window.speechSynthesis.cancel();
}
