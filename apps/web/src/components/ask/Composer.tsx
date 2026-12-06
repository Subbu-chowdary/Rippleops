import { ShinyText } from "../../bits/ShinyText";
import { ChevronDown, Languages, Mic, SendHorizontal, Settings, Square } from "lucide-react";
import { useEffect, useId, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { LOCALES } from "../../lib/askModel";
import type { FreeVoiceLang } from "../../freeVoice";
import { Button, cx } from "../ui";

export type ComposerProps = {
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

/** Docked input: grows with the text; the mic is the one primary action. */
export function Composer(p: ComposerProps) {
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
      {/* One field, one primary action (the mic). Language, engine and spoken replies sit behind one settings button,
          and Send appears only once there is something to send. */}
      <div className="flex items-center gap-2 px-1 pb-1">
        <VoiceSettings {...p} />
        <span role="status" className="min-w-0 flex-1 truncate text-xs text-subtle max-sm:sr-only">
          {/working|thinking|connecting|listening|speaking|…/i.test(p.statusText) && !/^tap/i.test(p.statusText) ? <ShinyText text={p.statusText} /> : p.statusText}
        </span>
        <span className="flex-1 sm:hidden" />
        {!p.liveMode && (p.speaking || p.busy) && (
          <Button variant="secondary" onClick={p.onStop}>
            Stop
          </Button>
        )}
        {p.query.trim() && (
          <button
            type="submit"
            aria-label="Send"
            disabled={p.busy}
            className="pressable touch inline-flex w-11 items-center justify-center rounded-full border border-line bg-surface text-fg hover:bg-sunken disabled:opacity-40"
          >
            <SendHorizontal aria-hidden size={18} />
          </button>
        )}
        <button
          type="button"
          onClick={p.onMic}
          disabled={micDisabled}
          aria-pressed={p.liveMode ? p.liveActive : p.listening}
          aria-label={micLabel}
          style={p.liveMode && p.liveActive ? { boxShadow: `0 0 0 ${Math.min(14, Math.round(p.micLevel * 90))}px color-mix(in srgb, var(--blue) 30%, transparent)` } : undefined}
          className={cx(
            "pressable flex h-14 w-14 shrink-0 items-center justify-center rounded-full text-on-primary disabled:opacity-50 sm:h-12 sm:w-12",
            // Ink while idle; the brand blue is reserved for "the assistant is live", so colour carries state.
            p.liveMode ? (p.liveActive ? "bg-blue" : "bg-primary") : p.listening ? "bg-blue" : "bg-primary",
            (p.listening || p.liveConnecting) && "animate-pulse ring-4 ring-blue/30",
            p.liveMode && p.liveSpeaking && "ring-4 ring-ok/40",
          )}
        >
          {p.liveMode && p.liveActive ? <Square aria-hidden size={18} fill="currentColor" /> : <Mic aria-hidden size={22} />}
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

/** Language, voice engine and spoken replies: set once, so they live behind one button instead of in the row. */
export function VoiceSettings(p: ComposerProps & { compact?: boolean }) {
  const [open, setOpen] = useState(false);
  const wrap = useRef<HTMLDivElement>(null);
  const btn = useRef<HTMLButtonElement>(null);
  const panelId = useId();
  useEffect(() => {
    if (!open) return;
    const onDown = (e: PointerEvent) => {
      if (!wrap.current?.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: globalThis.KeyboardEvent) => {
      if (e.key === "Escape") {
        setOpen(false);
        btn.current?.focus();
      }
    };
    document.addEventListener("pointerdown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("pointerdown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);
  const current = LOCALES.find((l) => l.code === p.lang)?.label ?? p.lang;

  return (
    <div ref={wrap} className={cx("relative", p.compact && "h-full")}>
      <button
        ref={btn}
        type="button"
        aria-expanded={open}
        aria-controls={open ? panelId : undefined}
        aria-label={`Voice settings: ${current}`}
        onClick={() => setOpen((o) => !o)}
        className={cx("pressable touch inline-flex items-center justify-center gap-1.5 rounded-full text-sm text-muted hover:bg-sunken hover:text-fg", p.compact ? "!h-full !rounded-[0.8cqw] text-fg hover:!bg-fg/[0.08]" : "px-3")}
        style={p.compact ? { width: "7cqw", minWidth: 62 } : undefined}
      >
        {p.compact ? (
          <Settings aria-hidden size={22} strokeWidth={1.5} />
        ) : (
          <>
            <Languages aria-hidden size={16} />
            <span className="max-w-[9rem] truncate">{current}</span>
            <ChevronDown aria-hidden size={14} />
          </>
        )}
      </button>
      {open && (
        <div id={panelId} role="group" aria-label="Voice settings" className={cx("absolute bottom-full z-20 mb-2 w-64 space-y-3 rounded-xl border border-line bg-surface p-3 shadow-lg", p.compact ? "right-0" : "left-0")}>
          <div>
            <label htmlFor="ask-lang" className="mb-1 block text-xs font-semibold text-muted">
              Language
            </label>
            <select id="ask-lang" value={p.lang} onChange={(e) => p.onLang(e.target.value as FreeVoiceLang)} className="touch w-full rounded-md border border-line bg-surface px-2 text-sm text-fg">
              {LOCALES.map((l) => (
                <option key={l.code} value={l.code}>
                  {l.label}
                </option>
              ))}
            </select>
          </div>
          {p.liveAvailable && (
            <div>
              <p id={`${panelId}-engine`} className="mb-1 text-xs font-semibold text-muted">
                Voice engine
              </p>
              <div role="radiogroup" aria-labelledby={`${panelId}-engine`} className="grid grid-cols-2 gap-0.5 rounded-md bg-fg/[0.06] p-0.5 text-sm">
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
            </div>
          )}
          {!p.liveMode && (
            <label className="flex cursor-pointer items-center gap-2 text-sm text-fg">
              <input type="checkbox" checked={p.ttsOn} onChange={(e) => p.onTts(e.target.checked)} />
              Speak replies
            </label>
          )}
        </div>
      )}
    </div>
  );
}
