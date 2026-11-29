import { useEffect, useRef, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { freeVoiceSupported, listenOnce, speak, stopSpeaking, type FreeVoiceLang } from "../freeVoice";
import { getLiveStatus, getSchema, postTurn, type Schema, type Turn } from "../lib/api";
import { PageHeader } from "../components/PageHeader";

const STEPS = ["Ask", "Interrupt", "Propose", "Confirm"];

function speechErrorMessage(err: unknown): string {
  const raw = err instanceof Error ? err.message : String(err);
  if (/network|not-allowed|service-not-allowed|speech_error/i.test(raw) || !freeVoiceSupported()) {
    return "Speech recognition unavailable in this browser — type your question instead.";
  }
  return raw;
}

export function VoiceConsole() {
  const [searchParams] = useSearchParams();
  const [schema, setSchema] = useState<Schema | null>(null);
  const [liveStatus, setLiveStatus] = useState<Record<string, unknown> | null>(null);
  const [query, setQuery] = useState("");
  const [turns, setTurns] = useState<Turn[]>([]);
  const [proposalId, setProposalId] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [listening, setListening] = useState(false);
  const [step, setStep] = useState(0);
  const [lang, setLang] = useState<FreeVoiceLang>("en-IN");
  const [ttsOn, setTtsOn] = useState(false);
  const [advanced, setAdvanced] = useState(false);
  const autoSubmitDone = useRef(false);
  const freeVoiceOk = freeVoiceSupported();

  useEffect(() => {
    getSchema().then(setSchema).catch((e) => setError(String(e)));
    getLiveStatus().then(setLiveStatus).catch(() => null);
    if ("speechSynthesis" in window) {
      window.speechSynthesis.getVoices();
      window.speechSynthesis.onvoiceschanged = () => window.speechSynthesis.getVoices();
    }
  }, []);

  // Honor ?q= deep-links from Graph "Use in Ask"
  useEffect(() => {
    const q = searchParams.get("q");
    if (!q || autoSubmitDone.current) return;
    setQuery(q);
    autoSubmitDone.current = true;
    // Auto-submit once schema has loaded (or after a brief delay if already loaded)
    const submit = () => runTurn(q);
    if (schema !== null) {
      submit();
    } else {
      const tid = setTimeout(submit, 800);
      return () => clearTimeout(tid);
    }
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [searchParams, schema]);

  async function runTurn(text: string, opts?: { interrupted?: boolean; confirm?: boolean; speakReply?: boolean }) {
    setBusy(true);
    setError(null);
    try {
      const turn = await postTurn({
        text,
        language: lang,
        interrupted: !!opts?.interrupted,
        confirm: !!opts?.confirm,
        proposal_id: proposalId || undefined,
      });
      setTurns((t) => [...t, turn]);
      const action = turn.action as { proposal?: { id?: string } } | undefined;
      if (action?.proposal?.id) setProposalId(action.proposal.id);
      if (turn.needs_confirm) setStep(2);
      else if (opts?.confirm) setStep(4);
      else if (opts?.interrupted) setStep(1);
      else setStep(Math.max(step, 1));
      if (opts?.speakReply !== false && ttsOn && turn.spoken_text) await speak(turn.spoken_text, lang);
      return turn;
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }

  async function micTurn(opts?: { interrupted?: boolean }) {
    if (!freeVoiceOk) {
      setError("Speech recognition unavailable in this browser — type your question instead.");
      return;
    }
    stopSpeaking();
    setListening(true);
    setError(null);
    try {
      const heard = await listenOnce(lang);
      setQuery(heard);
      setListening(false);
      await runTurn(heard, {
        interrupted: opts?.interrupted,
        confirm: /^(haan|haa|yes|confirm)\b/i.test(heard.trim()),
      });
    } catch (e) {
      setError(speechErrorMessage(e));
      setListening(false);
    }
  }

  return (
    <div className="space-y-5 pb-4">
      <PageHeader
        crumbs={[{ label: "Console", to: "/app" }, { label: "Ask" }]}
        title="Ask the agent"
        description="Ask → interrupt → propose → confirm. Prefer typed Ask when mic fails."
      />

      <ol className="grid grid-cols-4 gap-2">
        {STEPS.map((label, i) => {
          const done = step > i;
          const current = step === i || (step === 4 && i === 3);
          return (
            <li
              key={label}
              className={`curve-md px-2 py-2 text-center text-[11px] font-semibold md:text-[12px] ${
                done || current ? "bg-blue/25 text-white" : "bg-white/[0.04] text-white/35"
              }`}
            >
              <span className="font-mono text-[10px] opacity-70">{i + 1}</span>
              <div>{label}</div>
            </li>
          );
        })}
      </ol>

      <div className="flex flex-wrap gap-2 text-[12px] text-steel-200">
        <Pill>
          Graph <strong className="text-white">{schema?.backend ?? "…"}</strong>
        </Pill>
        <Pill>
          {String(liveStatus?.mode ?? "…")}
          {liveStatus?.live_ready ? " · Live" : " · free mic"}
        </Pill>
        <Pill>{listening ? "Listening…" : freeVoiceOk ? "Mic ready" : "Mic n/a — type instead"}</Pill>
      </div>

      <section className="curve-xl material-elevated p-4 md:p-5">
        <div className="mb-3 flex flex-wrap items-center gap-4 text-[13px] text-steel-200">
          <label className="flex items-center gap-2">
            Lang
            <select
              value={lang}
              onChange={(e) => setLang(e.target.value as FreeVoiceLang)}
              className="curve-sm border border-white/15 bg-steel-900 px-2 py-1 text-white"
            >
              <option value="te-IN">te-IN</option>
              <option value="hi-IN">hi-IN</option>
              <option value="en-IN">en-IN</option>
              <option value="en-US">en-US</option>
            </select>
          </label>
          <label className="flex items-center gap-2">
            <input type="checkbox" checked={ttsOn} onChange={(e) => setTtsOn(e.target.checked)} />
            Speak replies
          </label>
        </div>
        <textarea
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          rows={3}
          placeholder="Ask anything about your workspace knowledge…"
          className="curve-md w-full resize-y border border-white/10 bg-black/30 p-3 text-[15px] text-white outline-none focus:border-blue"
        />
        <div className="mt-3 flex flex-wrap gap-2">
          <Btn disabled={busy || listening || !freeVoiceOk} onClick={() => micTurn()}>
            {listening ? "Listening…" : "Mic turn"}
          </Btn>
          <Btn disabled={busy || listening || !query.trim()} onClick={() => runTurn(query)}>
            Send text
          </Btn>
          <Btn disabled={busy || listening || !query.trim()} onClick={() => runTurn(query, { interrupted: true })} variant="ghost">
            Interrupt
          </Btn>
          <button
            type="button"
            className="pressable curve-sm px-3 py-2 text-[12px] text-white/45 hover:text-white/70"
            onClick={() => setAdvanced((v) => !v)}
          >
            {advanced ? "Hide extras" : "More controls"}
          </button>
        </div>

        {/* Sticky confirm tray — always visible when a proposal is pending */}
        {proposalId && (
          <div className="mt-3 rounded-lg border border-blue/40 bg-blue/10 p-3">
            <p className="mb-2 text-[13px] font-semibold text-white">Pending action — confirm to execute</p>
            <div className="flex flex-wrap gap-2">
              <Btn disabled={busy} onClick={() => runTurn("yes", { confirm: true })}>
                Confirm
              </Btn>
              <Btn disabled={busy} variant="ghost" onClick={() => { setProposalId(""); setStep(0); }}>
                Cancel
              </Btn>
            </div>
          </div>
        )}

        {advanced && (
          <div className="mt-3 flex flex-wrap gap-2 border-t border-white/10 pt-3">
            <Btn disabled={busy || listening || !freeVoiceOk} onClick={() => micTurn({ interrupted: true })} variant="ghost">
              Mic interrupt
            </Btn>
            <Btn disabled={busy} onClick={() => stopSpeaking()} variant="ghost">
              Stop TTS
            </Btn>
          </div>
        )}
      </section>

      {error && <pre className="text-sm text-red-400">{error}</pre>}

      {/* Empty state — shown when no sources are indexed */}
      {schema !== null && schema.chunk_count === 0 && turns.length === 0 && (
        <div className="curve-xl material-elevated flex flex-col items-center gap-3 p-8 text-center">
          <p className="text-[16px] font-semibold text-white">No knowledge indexed yet</p>
          <p className="max-w-sm text-[13px] text-steel-300">
            Answers need connected sources. Connect your first data source to start asking questions.
          </p>
          <Link
            to="/app/knowledge/connectors"
            className="pressable curve-md bg-blue px-5 py-2.5 text-[13px] font-semibold text-white shadow-[0_8px_24px_rgba(23,54,239,0.35)] hover:bg-blue-soft"
          >
            Connect a source
          </Link>
        </div>
      )}

      <section className="grid gap-3">
        {turns.map((t, i) => (
          <article
            key={i}
            className={`curve-lg material p-4 ${t.interrupted ? "border-l-4 border-l-amber-500" : "border-l-4 border-l-blue"}`}
          >
            <div className="flex justify-between gap-3 text-[12px] text-steel-300">
              <span>
                #{i + 1} · {t.intent}
                {t.interrupted ? " · interrupted" : ""}
                {t.needs_confirm ? " · needs confirm" : ""}
              </span>
              <strong className="font-mono text-white">{t.latency_ms} ms</strong>
            </div>
            <p className="mt-2 text-[15px] text-steel-100">{t.spoken_text}</p>
            {!!t.graph_path && (
              <p className="mt-2 font-mono text-[11px] text-blue-soft">{(t.graph_path as string[]).join(" → ")}</p>
            )}
            {(t.citations || t.evidence?.chunks) && (
              <ul className="mt-2 list-disc space-y-1 pl-5 text-[12px] text-steel-300">
                {(t.citations || t.evidence?.chunks || []).slice(0, 3).map((c) => (
                  <li key={c.id}>
                    <strong className="text-steel-100">
                      {c.doc_id} p.{c.page ?? "?"}
                    </strong>{" "}
                    — {c.text.slice(0, 140)}
                    {c.text.length > 140 ? "…" : ""}
                  </li>
                ))}
              </ul>
            )}
          </article>
        ))}
        {!turns.length && (schema?.chunk_count ?? 0) > 0 && (
          <p className="text-[13px] text-white/40">No turns yet. Type a question or use the mic.</p>
        )}
      </section>
    </div>
  );
}

function Pill({ children }: { children: React.ReactNode }) {
  return <span className="curve-sm hairline bg-white/[0.04] px-2.5 py-1">{children}</span>;
}

function Btn({
  children,
  variant = "solid",
  ...props
}: React.ButtonHTMLAttributes<HTMLButtonElement> & { variant?: "solid" | "ghost" }) {
  const base =
    variant === "ghost"
      ? "material text-steel-100"
      : "bg-blue text-white shadow-[0_8px_24px_rgba(23,54,239,0.35)] hover:bg-blue-soft";
  return (
    <button
      {...props}
      className={`pressable curve-sm px-3.5 py-2 text-[13px] font-semibold disabled:cursor-not-allowed disabled:opacity-40 ${base}`}
    >
      {children}
    </button>
  );
}
