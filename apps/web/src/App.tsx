import { useEffect, useState } from "react";

type Schema = {
  backend: string;
  chunk_count: number;
  node_counts?: Record<string, number>;
};

type Turn = {
  spoken_text: string;
  latency_ms: number;
  intent: string;
  interrupted?: boolean;
  needs_confirm?: boolean;
  graph_path?: string[];
  citations?: { id: string; text: string; page?: number; doc_id?: string }[];
  action?: unknown;
  evidence?: { chunks?: { id: string; text: string; page?: number; doc_id?: string }[] };
};

const API = import.meta.env.VITE_API_BASE || "http://127.0.0.1:8080";

const DEMO_LINES = [
  "Line 3 compressor lo pressure drop vastundi, last time em chesaru?",
  "Wait — seal stock unda?",
  "Work order create cheyyi, Ravi ki assign cheyyi, today.",
  "Haan",
];

export function App() {
  const [schema, setSchema] = useState<Schema | null>(null);
  const [liveStatus, setLiveStatus] = useState<Record<string, unknown> | null>(null);
  const [query, setQuery] = useState(DEMO_LINES[0]);
  const [turns, setTurns] = useState<Turn[]>([]);
  const [proposalId, setProposalId] = useState<string>("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [step, setStep] = useState(0);

  useEffect(() => {
    fetch(`${API}/api/schema`).then((r) => r.json()).then(setSchema).catch((e) => setError(String(e)));
    fetch(`${API}/api/live/status`).then((r) => r.json()).then(setLiveStatus).catch(() => null);
  }, []);

  async function runTurn(text: string, opts?: { interrupted?: boolean; confirm?: boolean }) {
    setBusy(true);
    setError(null);
    try {
      const r = await fetch(`${API}/api/turn`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          text,
          language: "te-IN",
          interrupted: !!opts?.interrupted,
          confirm: !!opts?.confirm,
          proposal_id: proposalId || undefined,
        }),
      });
      if (!r.ok) throw new Error(await r.text());
      const turn: Turn = await r.json();
      setTurns((t) => [...t, turn]);
      const action = turn.action as { proposal?: { id?: string } } | undefined;
      if (action?.proposal?.id) setProposalId(action.proposal.id);
      return turn;
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }

  async function runDemoScript() {
    setTurns([]);
    setProposalId("");
    setStep(0);
    await runTurn(DEMO_LINES[0]);
    setStep(1);
    await runTurn(DEMO_LINES[1], { interrupted: true });
    setStep(2);
    const propose = await runTurn(DEMO_LINES[2]);
    setStep(3);
    const pid =
      (propose?.action as { proposal?: { id?: string } } | undefined)?.proposal?.id || proposalId;
    if (pid) setProposalId(pid);
    await runTurn(DEMO_LINES[3], { confirm: true });
    setStep(4);
  }

  return (
    <main
      style={{
        fontFamily: '"IBM Plex Sans", ui-sans-serif, system-ui',
        maxWidth: 980,
        margin: "0 auto",
        padding: "28px 20px 64px",
        background: "linear-gradient(180deg,#f6f3ee 0%,#eef3f7 100%)",
        minHeight: "100vh",
        color: "#14212b",
      }}
    >
      <header style={{ marginBottom: 28 }}>
        <p style={{ letterSpacing: "0.12em", textTransform: "uppercase", fontSize: 12, margin: 0, color: "#5b6b76" }}>
          RippleOps
        </p>
        <h1 style={{ margin: "6px 0 8px", fontSize: 34, lineHeight: 1.15 }}>
          Voice knowledge &amp; decision agent
        </h1>
        <p style={{ margin: 0, maxWidth: 640, color: "#3a4a55" }}>
          Ask in Telugu-English / Hinglish. Grounded answers from the plant graph. Confirm before any write.
        </p>
      </header>

      <section style={{ display: "flex", gap: 16, flexWrap: "wrap", marginBottom: 20, fontSize: 14 }}>
        <Badge>
          Graph: <strong>{schema?.backend ?? "…"}</strong> · chunks {schema?.chunk_count ?? "—"}
        </Badge>
        <Badge>
          Voice: <strong>{String(liveStatus?.mode ?? "…")}</strong>
          {liveStatus?.live_ready ? " · Live ready" : " · text_turn"}
        </Badge>
        <Badge>Demo step {Math.min(step, 4)}/4</Badge>
      </section>

      <section
        style={{
          display: "grid",
          gap: 12,
          padding: 16,
          background: "rgba(255,255,255,0.72)",
          border: "1px solid #d7dde3",
        }}
      >
        <textarea
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          rows={3}
          style={{ width: "100%", padding: 12, fontSize: 16, border: "1px solid #c5ced6", resize: "vertical" }}
        />
        <div style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
          <Btn disabled={busy} onClick={() => runTurn(query)}>
            Speak turn
          </Btn>
          <Btn disabled={busy} onClick={() => runTurn(query, { interrupted: true })}>
            Interrupt turn
          </Btn>
          <Btn disabled={busy} onClick={runDemoScript}>
            Run full plant demo
          </Btn>
        </div>
      </section>

      {error && <pre style={{ color: "#9b1c1c", marginTop: 16 }}>{error}</pre>}

      <section style={{ marginTop: 28, display: "grid", gap: 14 }}>
        {turns.map((t, i) => (
          <article
            key={i}
            style={{
              padding: 16,
              background: "#fff",
              borderLeft: t.interrupted ? "4px solid #c45c26" : "4px solid #1f6f8b",
              boxShadow: "0 1px 0 rgba(20,33,43,0.06)",
            }}
          >
            <div style={{ display: "flex", justifyContent: "space-between", gap: 12, fontSize: 13, color: "#5b6b76" }}>
              <span>
                #{i + 1} · {t.intent}
                {t.interrupted ? " · interrupted" : ""}
                {t.needs_confirm ? " · needs confirm" : ""}
              </span>
              <strong style={{ color: "#14212b" }}>{t.latency_ms} ms</strong>
            </div>
            <p style={{ margin: "10px 0 0", fontSize: 17 }}>{t.spoken_text}</p>
            {!!t.graph_path && (
              <p style={{ margin: "10px 0 0", fontSize: 13, color: "#3a4a55" }}>
                Path: {(t.graph_path as string[]).join(" → ")}
              </p>
            )}
            {(t.citations || t.evidence?.chunks) && (
              <ul style={{ margin: "10px 0 0", paddingLeft: 18, fontSize: 13 }}>
                {(t.citations || t.evidence?.chunks || []).slice(0, 3).map((c) => (
                  <li key={c.id}>
                    <strong>
                      {c.doc_id} p.{c.page ?? "?"}
                    </strong>{" "}
                    — {c.text.slice(0, 160)}
                    {c.text.length > 160 ? "…" : ""}
                  </li>
                ))}
              </ul>
            )}
          </article>
        ))}
      </section>
    </main>
  );
}

function Badge({ children }: { children: React.ReactNode }) {
  return (
    <span style={{ padding: "6px 10px", background: "rgba(255,255,255,0.8)", border: "1px solid #d7dde3" }}>
      {children}
    </span>
  );
}

function Btn({ children, ...props }: React.ButtonHTMLAttributes<HTMLButtonElement>) {
  return (
    <button
      {...props}
      style={{
        padding: "10px 14px",
        border: "1px solid #1f6f8b",
        background: props.disabled ? "#9db8c3" : "#1f6f8b",
        color: "#fff",
        cursor: props.disabled ? "not-allowed" : "pointer",
        fontWeight: 600,
      }}
    >
      {children}
    </button>
  );
}
