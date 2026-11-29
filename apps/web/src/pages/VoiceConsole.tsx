import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { freeVoiceSupported, listenOnce, speak, stopSpeaking, type FreeVoiceLang } from "../freeVoice";
import { getClaimConflicts, getSchema, postTurn, type Schema } from "../lib/api";
import { useLiveVoice } from "../lib/useLiveVoice";
import type { LiveTurn } from "../lib/liveTurns";
import {
  LOCALES,
  SAMPLE_PROMPTS,
  clearThread,
  isConfirmUtterance,
  loadThread,
  localeLabel,
  pendingAction,
  saveThread,
  turnCompletedAction,
  type ThreadItem,
} from "../lib/askModel";
import { ActionCard } from "../components/ask/ActionCard";
import { AnswerCard } from "../components/ask/AnswerCard";
import { ErrorNotice } from "../components/ErrorNotice";

const MIC_UNAVAILABLE = "Speech recognition isn't available in this browser. Type your question instead, or use Chrome or Edge.";

function micErrorMessage(err: unknown): string {
  const raw = err instanceof Error ? err.message : String(err);
  if (/network|not-allowed|service-not-allowed|speech_error|not available/i.test(raw) || !freeVoiceSupported()) return MIC_UNAVAILABLE;
  return raw;
}

function MicIcon() {
  return (
    <svg viewBox="0 0 24 24" width="26" height="26" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden>
      <rect x="9" y="3" width="6" height="11" rx="3" />
      <path d="M5 11a7 7 0 0 0 14 0M12 18v3" />
    </svg>
  );
}

export function VoiceConsole() {
  const [params, setParams] = useSearchParams();
  const initial = useRef(loadThread()).current;
  const [items, setItems] = useState<ThreadItem[]>(initial.items);
  const [proposalId, setProposalId] = useState(initial.proposalId);
  const [schema, setSchema] = useState<Schema | null>(null);
  const [engine, setEngine] = useState<"live" | "browser">("live");
  const [waitingConfirm, setWaitingConfirm] = useState("");
  const [query, setQuery] = useState("");
  const [lang, setLang] = useState<FreeVoiceLang>("en-IN");
  const [ttsOn, setTtsOn] = useState(false);
  const [busy, setBusy] = useState(false);
  const [listening, setListening] = useState(false);
  const [speaking, setSpeaking] = useState(false);
  const [micError, setMicError] = useState<string | null>(null);
  const [schemaError, setSchemaError] = useState<string | null>(null);
  const endRef = useRef<HTMLDivElement>(null);
  const qHandled = useRef(false);
  const micOk = freeVoiceSupported();

  useEffect(() => {
    getSchema().then(setSchema).catch((e) => setSchemaError(String(e)));
  }, []);

  /** A turn finished by Gemini Live joins the same thread and action flow as a typed turn. */
  function onLiveTurn(lt: LiveTurn) {
    const id = `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
    setItems((prev) => [...prev, { id, query: lt.query, lang, at: Date.now(), turn: lt.turn }]);
    const pending = pendingAction(lt.turn);
    if (pending) setProposalId(pending.proposal.id);
    else if (turnCompletedAction(lt.turn)) {
      setProposalId("");
      setWaitingConfirm("");
    }
  }

  const live = useLiveVoice({ language: lang, onTurn: onLiveTurn, onConfirmRequired: setWaitingConfirm });
  const liveMode = live.available && engine === "live";

  useEffect(() => {
    if (live.error) setMicError(live.error + (live.active ? "" : " Using browser speech."));
    if (live.error && !live.active) setEngine("browser");
  }, [live.error, live.active]);

  useEffect(() => {
    saveThread(items, proposalId);
    const reduce = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    endRef.current?.scrollIntoView({ behavior: reduce ? "auto" : "smooth", block: "end" });
  }, [items, proposalId]);

  useEffect(() => {
    const q = params.get("q");
    if (!q || qHandled.current) return;
    qHandled.current = true;
    setParams({}, { replace: true });
    void send(q);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  async function send(text: string, opts: { display?: string; interrupted?: boolean; lang?: FreeVoiceLang; forceText?: boolean } = {}) {
    const trimmed = text.trim();
    if (!trimmed) return;
    const useLang = opts.lang ?? lang;
    if (liveMode && live.active && !opts.forceText) {
      setQuery("");
      live.sendText(trimmed);
      return;
    }
    // Only an explicit "yes" may touch a pending proposal; any other request must leave it pending.
    const confirm = !!proposalId && isConfirmUtterance(trimmed);
    const id = `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
    setItems((prev) => [...prev, { id, query: opts.display ?? trimmed, lang: useLang, at: Date.now() }]);
    setQuery("");
    setBusy(true);
    try {
      const turn = await postTurn({
        text: trimmed,
        language: useLang,
        interrupted: !!opts.interrupted,
        confirm,
        proposal_id: confirm ? proposalId : undefined,
      });
      setItems((prev) => prev.map((it) => (it.id === id ? { ...it, turn } : it)));
      const pending = pendingAction(turn);
      if (pending) setProposalId(pending.proposal.id);
      else if (turnCompletedAction(turn)) setProposalId("");
      if (ttsOn && turn.spoken_text) {
        setSpeaking(true);
        try {
          await speak(turn.spoken_text, useLang);
        } finally {
          setSpeaking(false);
        }
      }
    } catch (e) {
      setItems((prev) => prev.map((it) => (it.id === id ? { ...it, error: String(e) } : it)));
    } finally {
      setBusy(false);
    }
  }

  async function micTurn() {
    if (liveMode) {
      // One tap starts a hands-free Gemini Live conversation; tapping again ends it.
      if (live.active) {
        live.stop();
        setWaitingConfirm("");
      } else {
        setMicError(null);
        live.clearError();
        await live.start();
      }
      return;
    }
    if (!micOk) {
      setMicError(MIC_UNAVAILABLE);
      return;
    }
    const interrupting = speaking;
    stopSpeaking();
    setSpeaking(false);
    setMicError(null);
    setListening(true);
    try {
      // Show the words as they are recognised so the speaker can see they were heard correctly.
      const heard = await listenOnce(lang, { onInterim: (t) => setQuery(t) });
      setListening(false);
      await send(heard, { interrupted: interrupting });
    } catch (e) {
      setMicError(micErrorMessage(e));
      setListening(false);
    }
  }

  function stop() {
    stopSpeaking();
    setSpeaking(false);
  }

  function newConversation() {
    stop();
    live.stop();
    clearThread();
    setItems([]);
    setProposalId("");
    setMicError(null);
  }

  /** Re-read conflicts after the operator resolved them elsewhere. Confirm is still re-checked by the server. */
  async function recheckConflicts() {
    const machine = pending?.proposal.machine_code;
    const target = pendingItem;
    if (!machine || !target?.turn) return;
    try {
      const r = await getClaimConflicts(machine);
      setItems((prev) =>
        prev.map((it) => (it.id === target.id && it.turn ? { ...it, turn: { ...it.turn, conflicts: r.conflicts, blocked: r.conflicts.length > 0 } } : it)),
      );
    } catch (e) {
      setMicError(null);
      setItems((prev) => prev.map((it) => (it.id === target.id ? { ...it, error: String(e) } : it)));
    }
  }

  function onSubmit(e: FormEvent) {
    e.preventDefault();
    void send(query);
  }

  function onKeyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      void send(query);
    }
  }

  // The proposal stays on screen until it is confirmed or discarded, even after other questions.
  const pendingItem = proposalId
    ? [...items].reverse().find((it) => it.turn && pendingAction(it.turn)?.proposal.id === proposalId)
    : undefined;
  const pending = pendingItem?.turn ? pendingAction(pendingItem.turn) : null;
  const empty = items.length === 0;
  const noKnowledge = schema !== null && schema.chunk_count === 0;
  const liveLabels = { idle: "Tap the mic to start Gemini Live", connecting: "Connecting…", listening: "Listening. Just talk.", thinking: "Thinking…", speaking: "Speaking. Talk to interrupt." } as const;
  const voiceState = liveMode
    ? liveLabels[live.ui]
    : listening
    ? "Listening…"
    : busy
      ? "Thinking…"
      : speaking
        ? "Speaking. Tap the mic to interrupt."
        : micOk
          ? "Tap the mic to speak"
          : "Mic unavailable, type instead";

  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-5 pb-4">
      <header className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="font-display text-[28px] font-semibold tracking-tight text-fg">Ask</h1>
          <p className="mt-1 text-[13px] text-muted">
            {schema ? `Graph: ${schema.backend} · ${schema.chunk_count} indexed chunks` : "Connecting to the graph…"} · Voice:{" "}
            {liveMode ? (
              `Gemini Live${live.status?.model ? ` (${live.status.model})` : ""}`
            ) : live.unsupported && live.configured ? (
              <span title={live.unsupported}>browser speech (Gemini Live needs HTTPS or localhost)</span>
            ) : (
              <span title={live.status?.missing?.length ? `Gemini Live needs: ${live.status.missing.join(", ")}` : undefined}>
                browser speech{live.configured ? "" : " (Gemini Live not configured)"}
              </span>
            )}
          </p>
        </div>
        {live.available && (
          <div role="radiogroup" aria-label="Voice engine" className="grid grid-cols-2 gap-1 rounded-xl bg-fg/[0.06] p-1 text-[12px]">
            {(["live", "browser"] as const).map((e) => (
              <button
                key={e}
                type="button"
                role="radio"
                aria-checked={engine === e}
                disabled={live.active}
                onClick={() => setEngine(e)}
                className={`touch rounded-lg px-3 font-semibold disabled:opacity-60 ${engine === e ? "bg-blue text-on-accent" : "text-muted hover:bg-fg/[0.06]"}`}
              >
                {e === "live" ? "Gemini Live" : "Browser"}
              </button>
            ))}
          </div>
        )}
        {!empty && (
          <button
            type="button"
            onClick={newConversation}
            className="pressable touch rounded-xl border border-line px-3 py-1.5 text-[13px] font-semibold text-muted hover:bg-fg/[0.06]"
          >
            New conversation
          </button>
        )}
      </header>

      {schemaError && <ErrorNotice error={schemaError} />}

      {empty && noKnowledge && (
        <div className="rounded-2xl border border-line bg-surface p-8 text-center">
          <p className="text-[16px] font-semibold text-fg">No knowledge indexed yet</p>
          <p className="mx-auto mt-2 max-w-sm text-[13px] text-muted">
            Answers need connected sources. Connect your first data source to start asking questions.
          </p>
          <Link
            to="/app/knowledge/connectors"
            className="pressable touch mt-4 inline-flex items-center rounded-xl bg-blue px-5 py-2 text-[14px] font-semibold text-on-accent"
          >
            Connect a source
          </Link>
        </div>
      )}

      {empty && !noKnowledge && (
        <section aria-label="Sample questions" className="space-y-3">
          <p className="text-[14px] text-muted">
            Ask in the language you speak. Answers cite the source they came from, and nothing is written until you confirm.
          </p>
          <ul className="grid gap-2 sm:grid-cols-2">
            {SAMPLE_PROMPTS.map((p) => (
              <li key={p.text}>
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => {
                    setLang(p.lang);
                    void send(p.text, { lang: p.lang });
                  }}
                  className="pressable touch h-full w-full rounded-2xl border border-line bg-surface p-3 text-left hover:border-blue/60 disabled:opacity-50"
                >
                  <span className="block text-[14px] text-fg">{p.text}</span>
                  <span className="mt-1 block text-[12px] text-subtle">
                    {p.hint} · {localeLabel(p.lang)}
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </section>
      )}

      <div role="log" aria-live="polite" aria-label="Conversation" className="space-y-5">
        {items.map((item, idx) => (
          <section key={item.id} className="space-y-3">
            <p className="ml-auto w-fit max-w-[85%] rounded-2xl rounded-br-md bg-blue px-4 py-2 text-[14px] text-on-accent">{item.query}</p>
            {item.error ? (
              <ErrorNotice
                error={item.error}
                onRetry={idx === items.length - 1 ? () => void send(item.query, { lang: item.lang as FreeVoiceLang }) : undefined}
              />
            ) : item.turn ? (
              <AnswerCard turn={item.turn} lang={item.lang} />
            ) : (
              <div aria-busy="true" className="animate-pulse space-y-2 rounded-2xl border border-line bg-surface p-5">
                <div className="h-3 w-2/3 rounded bg-fg/10" />
                <div className="h-3 w-1/2 rounded bg-fg/10" />
                <p className="sr-only">Thinking</p>
              </div>
            )}
          </section>
        ))}
        {liveMode && live.active && (live.partial.query || live.partial.answer) && (
          <section aria-label="Live conversation in progress" className="space-y-2">
            {live.partial.query && (
              <p className="ml-auto w-fit max-w-[85%] rounded-2xl rounded-br-md bg-blue/70 px-4 py-2 text-[14px] text-on-accent">{live.partial.query}</p>
            )}
            {live.partial.answer && (
              <p className="rounded-2xl border border-line bg-surface p-4 text-[15px] leading-relaxed text-fg">{live.partial.answer}</p>
            )}
          </section>
        )}
        {pending && (
          <ActionCard
            action={pending}
            busy={busy}
            waitingForYou={waitingConfirm === pending.proposal.id}
            onConfirm={() => {
              // Only the Live session that issued a proposal can confirm it; any other proposal (typed earlier,
              // restored after a reload, or made before Live started) goes through the regular confirm path.
              if (liveMode && live.active && live.issued(pending.proposal.id)) live.uiConfirm(pending.proposal.id);
              else void send("yes", { display: "Yes, create the work order", forceText: true });
            }}
            onDiscard={() => {
              if (liveMode && live.active && live.issued(pending.proposal.id)) live.uiDiscard(pending.proposal.id);
              setProposalId("");
              setWaitingConfirm("");
            }}
            onRecheck={recheckConflicts}
          />
        )}
      </div>
      <div ref={endRef} className="h-px scroll-mb-80 md:scroll-mb-56" />

      <form
        onSubmit={onSubmit}
        className="sticky bottom-[4.75rem] z-10 rounded-2xl border border-line bg-surface p-2 shadow-xl md:bottom-4"
      >
        <label htmlFor="ask-input" className="sr-only">
          Ask a question
        </label>
        <textarea
          id="ask-input"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={onKeyDown}
          rows={2}
          placeholder="Ask about a machine, a part or a procedure…"
          className="w-full resize-none rounded-xl bg-transparent p-2 text-[15px] text-fg outline-none placeholder:text-subtle"
        />
        <div className="flex flex-wrap items-center gap-2 px-1 pb-1">
          <label className="sr-only" htmlFor="ask-lang">
            Language
          </label>
          <select
            id="ask-lang"
            value={lang}
            onChange={(e) => setLang(e.target.value as FreeVoiceLang)}
            className="touch rounded-lg border border-line bg-surface px-2 text-[13px] text-fg"
          >
            {LOCALES.map((l) => (
              <option key={l.code} value={l.code}>
                {l.label}
              </option>
            ))}
          </select>
          {!liveMode && (
            <label className="flex cursor-pointer items-center gap-1.5 text-[13px] text-muted">
              <input type="checkbox" checked={ttsOn} onChange={(e) => setTtsOn(e.target.checked)} />
              Speak replies
            </label>
          )}
          <span className="flex-1" />
          <span className="sr-only sm:not-sr-only sm:text-right sm:text-[12px] sm:text-subtle" role="status">
            {voiceState}
          </span>
          {!liveMode && (speaking || busy) && (
            <button
              type="button"
              onClick={stop}
              className="pressable touch rounded-lg border border-line px-3 text-[13px] font-semibold text-muted hover:bg-fg/[0.06]"
            >
              Stop
            </button>
          )}
          <button
            type="button"
            onClick={() => void micTurn()}
            disabled={liveMode ? live.ui === "connecting" : listening || (busy && !speaking)}
            aria-pressed={liveMode ? live.active : listening}
            aria-label={liveMode ? (live.active ? "End Gemini Live" : "Start Gemini Live") : listening ? "Listening" : speaking ? "Interrupt and speak" : "Speak"}
            style={liveMode && live.ui === "listening" ? { boxShadow: `0 0 0 ${Math.min(14, Math.round(live.level * 90))}px color-mix(in srgb, var(--blue) 30%, transparent)` } : undefined}
            className={`pressable flex h-14 w-14 items-center justify-center rounded-full bg-blue text-on-accent shadow-md disabled:opacity-50 ${
              listening || live.ui === "connecting" ? "animate-pulse ring-4 ring-blue/30" : ""
            } ${liveMode && live.ui === "speaking" ? "ring-4 ring-ok/40" : ""}`}
          >
            {liveMode && live.active ? <span aria-hidden className="h-4 w-4 rounded-sm bg-current" /> : <MicIcon />}
          </button>
          <button
            type="submit"
            disabled={busy || !query.trim()}
            className="pressable touch rounded-xl bg-blue px-4 text-[14px] font-semibold text-on-accent disabled:opacity-40"
          >
            Send
          </button>
        </div>
        {micError && (
          <p role="alert" className="px-2 pb-1 text-[12px] text-warn">
            {micError}
          </p>
        )}
      </form>
    </div>
  );
}
