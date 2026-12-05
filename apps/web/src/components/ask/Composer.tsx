import { ShinyText } from "../../bits/ShinyText";
import { Mic, SendHorizontal, Square } from "lucide-react";
import { useEffect, useRef, type FormEvent, type KeyboardEvent } from "react";
import { LOCALES } from "../../lib/askModel";
import type { FreeVoiceLang } from "../../freeVoice";
import { Button, cx } from "../ui";

type Props = {
  query: string;
  onQuery: (q: string) => void;
  onSend: () => void;
  lang: FreeVoiceLang;
  onLang: (l: FreeVoiceLang) => void;
  liveAvailable: boolean;
  liveMode: boolean;
  liveActive: boolean;
  liveConnecting: boolean;
  liveSpeaking: boolean;
  engine: "live" | "browser";
  onEngine: (e: "live" | "browser") => void;
  listening: boolean;
  busy: boolean;
  speaking: boolean;
  ttsOn: boolean;
  onTts: (on: boolean) => void;
  statusText: string;
  micError: string | null;
  micLevel: number;
  onMic: () => void;
  onStop: () => void;
};

/** Docked input: grows with the text, a 64px mic, language and engine in one tidy row. */
export function Composer(p: Props) {
  const ta = useRef<HTMLTextAreaElement>(null);
  useEffect(() => {
    const el = ta.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.min(el.scrollHeight, 160)}px`;
  }, [p.query]);

  function submit(e: FormEvent) {
    e.preventDefault();
    p.onSend();
  }
  function onKeyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      p.onSend();
    }
  }
  const micDisabled = p.liveMode ? p.liveConnecting : p.listening || (p.busy && !p.speaking);
  const micLabel = p.liveMode ? (p.liveActive ? "End Gemini Live" : "Start Gemini Live") : p.listening ? "Listening" : p.speaking ? "Interrupt and speak" : "Speak";

  return (
    <form onSubmit={submit} className="mx-auto w-full max-w-[760px] rounded-xl border border-line bg-surface p-2" data-testid="composer">
      <label htmlFor="ask-input" className="sr-only">
        Ask a question
      </label>
      <textarea
        ref={ta}
        id="ask-input"
        value={p.query}
        onChange={(e) => p.onQuery(e.target.value)}
        onKeyDown={onKeyDown}
        rows={1}
        placeholder="Ask about a machine, a part or a procedure…"
        className="block max-h-40 min-h-11 w-full resize-none bg-transparent px-2 py-2.5 text-base text-fg outline-none placeholder:text-subtle"
      />
      <div className="flex flex-wrap items-center gap-2 px-1 pb-1">
        <label className="sr-only" htmlFor="ask-lang">
          Language
        </label>
        <select id="ask-lang" value={p.lang} onChange={(e) => p.onLang(e.target.value as FreeVoiceLang)} className="touch rounded-md border border-line bg-surface px-2 text-sm text-fg">
          {LOCALES.map((l) => (
            <option key={l.code} value={l.code}>
              {l.label}
            </option>
          ))}
        </select>
        {p.liveAvailable && (
          <div role="radiogroup" aria-label="Voice engine" className="grid grid-cols-2 gap-0.5 rounded-md bg-fg/[0.06] p-0.5 text-sm">
            {(["live", "browser"] as const).map((e) => (
              <button
                key={e}
                type="button"
                role="radio"
                aria-checked={p.engine === e}
                disabled={p.liveActive}
                onClick={() => p.onEngine(e)}
                className={cx("touch rounded-[4px] px-2.5 font-semibold disabled:opacity-60", p.engine === e ? "bg-surface text-fg shadow-sm" : "text-muted hover:text-fg")}
              >
                {e === "live" ? "Live" : "Browser"}
              </button>
            ))}
          </div>
        )}
        {!p.liveMode && (
          <label className="flex cursor-pointer items-center gap-1.5 text-sm text-muted">
            <input type="checkbox" checked={p.ttsOn} onChange={(e) => p.onTts(e.target.checked)} />
            Speak replies
          </label>
        )}
        <span role="status" className="min-w-0 flex-1 truncate text-right text-xs text-subtle max-sm:sr-only">
          {/working|thinking|connecting|listening|speaking|…/i.test(p.statusText) && !/^tap/i.test(p.statusText) ? <ShinyText text={p.statusText} /> : p.statusText}
        </span>
        {!p.liveMode && (p.speaking || p.busy) && (
          <Button variant="secondary" onClick={p.onStop}>
            Stop
          </Button>
        )}
        <button
          type="button"
          onClick={p.onMic}
          disabled={micDisabled}
          aria-pressed={p.liveMode ? p.liveActive : p.listening}
          aria-label={micLabel}
          style={p.liveMode && p.liveActive ? { boxShadow: `0 0 0 ${Math.min(14, Math.round(p.micLevel * 90))}px color-mix(in srgb, var(--blue) 30%, transparent)` } : undefined}
          className={cx(
            "pressable flex h-16 w-16 shrink-0 items-center justify-center rounded-full text-on-primary disabled:opacity-50",
            // Ink while idle; the brand blue is reserved for "the assistant is live", so colour carries state.
            p.liveMode ? (p.liveActive ? "bg-blue" : "bg-primary") : p.listening ? "bg-blue" : "bg-primary",
            (p.listening || p.liveConnecting) && "animate-pulse ring-4 ring-blue/30",
            p.liveMode && p.liveSpeaking && "ring-4 ring-ok/40",
          )}
        >
          {p.liveMode && p.liveActive ? <Square aria-hidden size={20} fill="currentColor" /> : <Mic aria-hidden size={26} />}
        </button>
        <button
          type="submit"
          aria-label="Send"
          disabled={p.busy || !p.query.trim()}
          className="pressable touch inline-flex w-11 items-center justify-center rounded-md bg-primary text-on-primary disabled:opacity-40"
        >
          <SendHorizontal aria-hidden size={18} />
        </button>
      </div>
      {p.micError && (
        <p role="alert" className="px-2 pb-1 text-sm text-warn">
          {p.micError}
        </p>
      )}
    </form>
  );
}
