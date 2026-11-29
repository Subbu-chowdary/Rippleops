import { FormEvent, useEffect, useRef, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { postTurn, type Turn } from "../lib/api";
import { freeVoiceSupported, listenOnce, speak, stopSpeaking, type FreeVoiceLang } from "../freeVoice";
import { useAuth } from "../lib/auth";

type OnboardingAction = { label: string; to?: string; ask?: string };

const ONBOARDING: OnboardingAction[] = [
  { label: "Connect a data source", to: "/app/knowledge/connectors" },
  { label: "Upload a doc", to: "/app/knowledge/docs" },
  { label: "What can RippleOps answer once I connect data?", ask: "What can you answer once I connect my data sources?" },
];

type VoiceState = "idle" | "listening" | "processing" | "speaking" | "awaiting_confirm";

function speechErrorMessage(err: unknown): string {
  const raw = err instanceof Error ? err.message : String(err);
  if (/network|not-allowed|service-not-allowed|speech_error|not available/i.test(raw) || !freeVoiceSupported()) {
    return "Speech recognition unavailable in this browser — type your question instead.";
  }
  return raw;
}

function roiLine(ms: number | undefined) {
  const labor = 60;
  const cost = ms != null && ms < 500 ? 1 : ms != null && ms < 1500 ? 2 : 3;
  return `~₹${cost}/query · ~₹${labor} labor saved vs 10‑min lookup`;
}

export function Assistant() {
  const { user, org, logout, isAdmin } = useAuth();
  const [params] = useSearchParams();
  const [query, setQuery] = useState("");
  const [turns, setTurns] = useState<Turn[]>([]);
  const [proposalId, setProposalId] = useState("");
  const [voice, setVoice] = useState<VoiceState>("idle");
  const [error, setError] = useState<string | null>(null);
  const [lang, setLang] = useState<FreeVoiceLang>("en-IN");
  const [panel, setPanel] = useState<"none" | "history" | "menu">("none");
  const deepLinkDone = useRef(false);
  const speakingRef = useRef(false);
  const micOk = freeVoiceSupported();

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setPanel("none");
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  useEffect(() => {
    const q = params.get("q");
    if (!q || deepLinkDone.current) return;
    deepLinkDone.current = true;
    setQuery(q);
    void ask(q);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- one-shot deep link from Graph → Ask
  }, [params]);

  async function ask(text: string, opts?: { interrupted?: boolean; confirm?: boolean }) {
    const q = text.trim();
    if (!q) return;
    if (opts?.interrupted) {
      stopSpeaking();
      speakingRef.current = false;
    }
    setVoice("processing");
    setError(null);
    try {
      const turn = await postTurn({
        text: q,
        language: lang,
        interrupted: !!opts?.interrupted,
        confirm: !!opts?.confirm,
        proposal_id: proposalId || undefined,
      });
      setTurns((t) => [...t, turn]);
      const action = turn.action as { proposal?: { id?: string }; id?: string } | undefined;
      if (action?.proposal?.id) setProposalId(action.proposal.id);
      if (turn.intent === "confirm_action" && action?.id) setProposalId("");

      if (turn.needs_confirm) {
        setVoice("awaiting_confirm");
        speakingRef.current = true;
        await speak(turn.spoken_text, lang).catch(() => undefined);
        speakingRef.current = false;
        setVoice("awaiting_confirm");
        return;
      }

      setVoice("speaking");
      speakingRef.current = true;
      await speak(turn.spoken_text, lang).catch(() => undefined);
      speakingRef.current = false;
      setVoice("idle");
    } catch (e) {
      setError(String(e));
      setVoice("idle");
    }
  }

  async function onMic() {
    setError(null);
    if (!micOk) {
      setError("Speech recognition unavailable in this browser — type your question instead.");
      return;
    }
    if (speakingRef.current || voice === "speaking" || voice === "awaiting_confirm") {
      stopSpeaking();
      speakingRef.current = false;
    }
    setVoice("listening");
    try {
      const heard = await listenOnce(lang as "te-IN" | "hi-IN" | "en-IN" | "en-US");
      setQuery(heard);
      const confirm = /^(haan|haa|yes|confirm)/i.test(heard.trim());
      const interrupted = voice === "speaking" || voice === "awaiting_confirm";
      await ask(heard, { confirm, interrupted });
    } catch (e) {
      setError(speechErrorMessage(e));
      setVoice("idle");
    }
  }

  function onSubmit(e: FormEvent) {
    e.preventDefault();
    void ask(query);
  }

  function onInterrupt() {
    stopSpeaking();
    speakingRef.current = false;
    setVoice("listening");
    void ask(query.trim() || "Wait — interrupt", { interrupted: true });
  }

  function onConfirm() {
    void ask("yes", { confirm: true });
  }

  const latest = turns[turns.length - 1];
  const stateLabel =
    voice === "idle"
      ? micOk
        ? "Tap the orb or Mic to speak — or type below"
        : "Type your question below (mic unavailable)"
      : voice === "listening"
        ? "Listening…"
        : voice === "processing"
          ? "Retrieving grounded evidence…"
          : voice === "speaking"
            ? "Speaking — interrupt anytime"
            : "Awaiting confirmation — say yes or tap Confirm";

  return (
    <div className="assistant">
      <header className="assistant-top">
        <button type="button" className="ghost" onClick={() => setPanel(panel === "menu" ? "none" : "menu")}>
          Menu
        </button>
        <span className="assistant-logo">RippleOps</span>
        <div className="assistant-user">
          <button type="button" className="ghost" onClick={() => setPanel(panel === "history" ? "none" : "history")}>
            History
          </button>
          <span className="muted">
            {org?.name || "Workspace"} · {user?.name}
          </span>
          <button type="button" className="ghost" onClick={logout}>
            Sign out
          </button>
        </div>
      </header>

      <main className="assistant-main">
        {!latest && (
          <>
            <h1>What would you like to know?</h1>
            <p className="lead">Your org knowledge, grounded answers, confirm before writes.</p>
          </>
        )}

        <button
          type="button"
          className={`orb orb-${voice === "awaiting_confirm" ? "speaking" : voice}`}
          aria-label={micOk ? "Tap to speak" : "Mic unavailable"}
          disabled={!micOk || voice === "listening" || voice === "processing"}
          onClick={() => void onMic()}
        />
        <p className="voice-state">{stateLabel}</p>

        {latest && (
          <article className="answer">
            {latest.interrupted && <p className="turn-banner">Interrupted mid-turn — new intent handled.</p>}
            {latest.needs_confirm && <p className="turn-banner confirm">Action proposed — confirm to write.</p>}
            <p>{latest.spoken_text}</p>
            <div className="answer-meta">
              <span>{latest.intent}</span>
              <span title="total">{latest.latency_ms} ms</span>
              {latest.intent_ms != null && <span>{latest.intent_ms} ms intent</span>}
              {latest.retrieve_ms != null && latest.retrieve_ms > 0 && (
                <span>
                  {latest.retrieve_ms} ms retrieve{latest.cache_hit ? " · cache" : ""}
                </span>
              )}
              {latest.speak_ms != null && latest.speak_ms > 0 && <span>{latest.speak_ms} ms speak</span>}
            </div>
            <p className="roi-strip">{roiLine(latest.latency_ms)}</p>
            {!!latest.citations?.length && (
              <ul className="citations">
                {latest.citations.slice(0, 3).map((c) => (
                  <li key={c.id}>
                    <strong>
                      {c.doc_id} p.{c.page ?? "?"}
                    </strong>{" "}
                    — {c.text.slice(0, 140)}
                    {c.text.length > 140 ? "…" : ""}
                  </li>
                ))}
              </ul>
            )}
            {!!latest.graph_path?.length && (
              <p className="graph-path muted">Path: {latest.graph_path.join(" → ")}</p>
            )}
            <div className="answer-actions">
              {(voice === "speaking" || voice === "awaiting_confirm" || latest.needs_confirm) && (
                <button type="button" className="ghost" onClick={onInterrupt}>
                  Interrupt
                </button>
              )}
              {(latest.needs_confirm || voice === "awaiting_confirm") && proposalId && (
                <button type="button" className="confirm-btn" onClick={onConfirm}>
                  Confirm work order
                </button>
              )}
            </div>
          </article>
        )}

        <form className="ask-bar" onSubmit={onSubmit}>
          <button
            type="button"
            className="mic"
            onClick={() => void onMic()}
            disabled={!micOk || voice === "listening" || voice === "processing"}
            title={micOk ? "Speak" : "Mic unavailable"}
          >
            Mic
          </button>
          <input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Ask anything about your workspace knowledge…"
            aria-label="Ask"
          />
          <select value={lang} onChange={(e) => setLang(e.target.value as FreeVoiceLang)} aria-label="Language">
            <option value="te-IN">te-IN</option>
            <option value="hi-IN">hi-IN</option>
            <option value="en-IN">en-IN</option>
            <option value="en-US">en-US</option>
          </select>
          <button type="submit" disabled={voice === "processing"}>
            Ask
          </button>
        </form>

        {!latest && (
          <div className="suggestions">
            {ONBOARDING.map((s) =>
              s.to ? (
                <Link key={s.label} to={s.to} className="suggestion-link">
                  {s.label}
                </Link>
              ) : (
                <button key={s.label} type="button" onClick={() => void ask(s.ask || s.label)}>
                  {s.label}
                </button>
              ),
            )}
          </div>
        )}

        {error && <p className="auth-error">{error}</p>}
      </main>

      {panel !== "none" && (
        <div className="drawer-backdrop" onClick={() => setPanel("none")} role="presentation" />
      )}

      <aside className={`drawer ${panel === "menu" ? "open" : ""}`} aria-hidden={panel !== "menu"}>
        <h2>Workspace</h2>
        <nav>
          <Link to="/home" onClick={() => setPanel("none")}>
            Assistant
          </Link>
          <Link to="/app" onClick={() => setPanel("none")}>
            Overview
          </Link>
          <Link to="/app/ask" onClick={() => setPanel("none")}>
            Ask console
          </Link>
          <Link to="/app/knowledge/connectors" onClick={() => setPanel("none")}>
            Connectors
          </Link>
          <Link to="/app/knowledge/docs" onClick={() => setPanel("none")}>
            Documents
          </Link>
          <Link to="/app/knowledge/graph" onClick={() => setPanel("none")}>
            Graph
          </Link>
          <Link to="/app/knowledge/lineage" onClick={() => setPanel("none")}>
            Lineage
          </Link>
          <Link to="/app/knowledge/workflows" onClick={() => setPanel("none")}>
            Workflows
          </Link>
          <Link to="/app/actions" onClick={() => setPanel("none")}>
            Actions
          </Link>
          {isAdmin && (
            <Link to="/admin" onClick={() => setPanel("none")}>
              Administration
            </Link>
          )}
        </nav>
      </aside>

      <aside className={`drawer right ${panel === "history" ? "open" : ""}`} aria-hidden={panel !== "history"}>
        <h2>Conversation</h2>
        {turns.length === 0 && <p className="muted">No turns yet.</p>}
        <ul className="history-list">
          {turns.map((t, i) => (
            <li key={i}>
              <strong>
                {t.intent} · {t.latency_ms} ms
              </strong>
              <p>{t.spoken_text}</p>
            </li>
          ))}
        </ul>
      </aside>
    </div>
  );
}
