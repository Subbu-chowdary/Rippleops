import { FormEvent, useEffect, useRef, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { postTurn, type Turn } from "../lib/api";
import { listenOnce, speak } from "../freeVoice";
import { useAuth } from "../lib/auth";

const SUGGESTIONS = [
  "Line 3 compressor pressure drop — last fix?",
  "Seal stock unda?",
  "Create work order for Ravi today",
];

type VoiceState = "idle" | "listening" | "processing" | "speaking";

export function Assistant() {
  const { user, org, logout, isAdmin } = useAuth();
  const [params] = useSearchParams();
  const [query, setQuery] = useState("");
  const [turns, setTurns] = useState<Turn[]>([]);
  const [proposalId, setProposalId] = useState("");
  const [voice, setVoice] = useState<VoiceState>("idle");
  const [error, setError] = useState<string | null>(null);
  const [lang, setLang] = useState("te-IN");
  const [panel, setPanel] = useState<"none" | "history" | "menu">("none");
  const deepLinkDone = useRef(false);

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
      const action = turn.action as { proposal?: { id?: string } } | undefined;
      if (action?.proposal?.id) setProposalId(action.proposal.id);
      setVoice("speaking");
      await speak(turn.spoken_text, lang).catch(() => undefined);
      setVoice("idle");
    } catch (e) {
      setError(String(e));
      setVoice("idle");
    }
  }

  async function onMic() {
    setError(null);
    setVoice("listening");
    try {
      const heard = await listenOnce(lang);
      setQuery(heard);
      const confirm = /^(haan|haa|yes|confirm)/i.test(heard.trim());
      await ask(heard, { confirm });
    } catch (e) {
      setError(String(e));
      setVoice("idle");
    }
  }

  function onSubmit(e: FormEvent) {
    e.preventDefault();
    void ask(query);
  }

  const latest = turns[turns.length - 1];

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
          <span className="muted">{user?.name}</span>
          <button type="button" className="ghost" onClick={logout}>
            Sign out
          </button>
        </div>
      </header>

      <main className="assistant-main">
        {!latest && (
          <>
            <h1>What would you like to know?</h1>
            <p className="lead">
              {org?.name || "Your enterprise knowledge"}, connected and ready.
            </p>
          </>
        )}

        <div className={`orb orb-${voice}`} aria-hidden />
        <p className="voice-state">
          {voice === "idle" && "Tap to speak or start typing"}
          {voice === "listening" && "Listening…"}
          {voice === "processing" && "Thinking with the plant graph…"}
          {voice === "speaking" && "Speaking…"}
        </p>

        {latest && (
          <article className="answer">
            <p>{latest.spoken_text}</p>
            <div className="answer-meta">
              <span>{latest.intent}</span>
              <span>{latest.latency_ms} ms</span>
              {latest.needs_confirm && <span>needs confirm</span>}
            </div>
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
          </article>
        )}

        <form className="ask-bar" onSubmit={onSubmit}>
          <button type="button" className="mic" onClick={onMic} disabled={voice === "listening" || voice === "processing"}>
            Mic
          </button>
          <input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Ask anything about your organization…"
            aria-label="Ask"
          />
          <select value={lang} onChange={(e) => setLang(e.target.value)} aria-label="Language">
            <option value="te-IN">te-IN</option>
            <option value="hi-IN">hi-IN</option>
            <option value="en-IN">en-IN</option>
          </select>
          <button type="submit" disabled={voice === "processing"}>
            Ask
          </button>
        </form>

        <div className="suggestions">
          {SUGGESTIONS.map((s) => (
            <button key={s} type="button" onClick={() => void ask(s)}>
              {s}
            </button>
          ))}
        </div>

        {error && <p className="auth-error">{error}</p>}
      </main>

      {panel !== "none" && (
        <div className="drawer-backdrop" onClick={() => setPanel("none")} role="presentation" />
      )}

      <aside className={`drawer ${panel === "menu" ? "open" : ""}`} aria-hidden={panel !== "menu"}>
        <h2>Workspaces</h2>
        <nav>
          <Link to="/" onClick={() => setPanel("none")}>
            Marketing landing
          </Link>
          <Link to="/app/knowledge/graph" onClick={() => setPanel("none")}>
            Explore relationships
          </Link>
          <Link to="/app/knowledge/docs" onClick={() => setPanel("none")}>
            Documents
          </Link>
          <Link to="/app/knowledge/semantics" onClick={() => setPanel("none")}>
            Semantics
          </Link>
          <Link to="/app/knowledge/workflows" onClick={() => setPanel("none")}>
            Ingest pipeline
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
              <strong>{t.intent}</strong>
              <p>{t.spoken_text}</p>
            </li>
          ))}
        </ul>
      </aside>
    </div>
  );
}
