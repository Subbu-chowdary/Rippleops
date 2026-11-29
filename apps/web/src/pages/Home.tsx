import { AlertTriangle, ArrowRight, FileCheck2, Mic, Plug, Search } from "lucide-react";
import { useEffect, useMemo, useState, type FormEvent } from "react";
import { Link, useNavigate } from "react-router-dom";
import { getClaimConflicts, getLiveStatus, getSchema, listConnectors, type Connector, type LiveStatus, type Schema } from "../lib/api";
import { SAMPLE_PROMPTS } from "../lib/askModel";
import { useAuth } from "../lib/auth";
import { connectorState, needsAttention } from "../lib/connectorStatus";
import { loadAll } from "../lib/conversations";
import { Button, Card, EmptyState, Skeleton, StatusChip } from "../components/ui";

function greeting(now = new Date()): string {
  const h = now.getHours();
  return h < 12 ? "Good morning" : h < 18 ? "Good afternoon" : "Good evening";
}

type Attention = { id: string; icon: typeof AlertTriangle; text: string; to: string; cta: string };

/** Search-first home: ask, then what needs you, then where answers come from. */
export function Home() {
  const nav = useNavigate();
  const { user } = useAuth();
  const [q, setQ] = useState("");
  const [schema, setSchema] = useState<Schema | null>(null);
  const [live, setLive] = useState<LiveStatus | null>(null);
  const [connectors, setConnectors] = useState<Connector[] | null>(null);
  const [conflicts, setConflicts] = useState(0);
  const recent = useMemo(() => loadAll().slice(0, 5), []);

  useEffect(() => {
    getSchema().then(setSchema).catch(() => setSchema(null));
    getLiveStatus().then(setLive).catch(() => setLive(null));
    listConnectors().then((r) => setConnectors(r.connectors ?? [])).catch(() => setConnectors([]));
    getClaimConflicts().then((r) => setConflicts((r.conflicts ?? []).filter((c) => (c.status ?? "unresolved") === "unresolved").length)).catch(() => setConflicts(0));
  }, []);

  const ask = (text: string) => nav(`/app/ask?q=${encodeURIComponent(text)}`);
  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    if (q.trim()) ask(q.trim());
  };

  const pendingProposals = recent.filter((c) => c.proposalId).length;
  const broken = (connectors ?? []).filter(needsAttention);
  const attention: Attention[] = [
    ...(pendingProposals > 0 ? [{ id: "wo", icon: FileCheck2, text: `${pendingProposals} work order${pendingProposals > 1 ? "s" : ""} waiting for your confirmation`, to: "/app/ask", cta: "Review" }] : []),
    ...(conflicts > 0 ? [{ id: "cf", icon: AlertTriangle, text: `${conflicts} source conflict${conflicts > 1 ? "s" : ""} blocking work orders`, to: "/app/knowledge/conflicts", cta: "Resolve" }] : []),
    ...(broken.length > 0 ? [{ id: "src", icon: Plug, text: `${broken.length} source${broken.length > 1 ? "s" : ""} need attention: ${broken.map((b) => b.name).join(", ")}`, to: "/app/knowledge/connectors", cta: "Fix" }] : []),
  ];
  const noSources = connectors !== null && connectors.length === 0 && (schema?.chunk_count ?? 0) === 0;
  const first = (user?.name ?? "").split(" ")[0];

  return (
    <div className="space-y-10">
      <section aria-label="Ask" className="mx-auto w-full max-w-[720px] pt-4 text-center sm:pt-8">
        <h1 className="text-3xl font-semibold tracking-tight text-fg">
          {greeting()}
          {first ? `, ${first}` : ""}
        </h1>
        <p className="mt-1 text-base text-muted">Ask in English, Hindi or Telugu. Answers cite their source.</p>
        <form onSubmit={onSubmit} className="mt-5 flex items-center gap-2 rounded-xl border border-line bg-surface p-2 text-left">
          <label htmlFor="home-q" className="sr-only">
            Ask a question
          </label>
          <Search aria-hidden size={18} className="ml-2 shrink-0 text-subtle" />
          <input
            id="home-q"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="Line 3 compressor pressure drop. What did we do last time?"
            className="touch min-w-0 flex-1 bg-transparent px-1 text-base text-fg outline-none placeholder:text-subtle"
          />
          <Link to="/app/ask" aria-label="Ask by voice" className="pressable flex h-12 w-12 shrink-0 items-center justify-center rounded-full bg-blue text-on-accent">
            <Mic aria-hidden size={20} />
          </Link>
          <Button type="submit" variant="primary" disabled={!q.trim()}>
            Ask
          </Button>
        </form>
        <ul aria-label="Suggested questions" className="mt-4 flex flex-wrap justify-center gap-2">
          {SAMPLE_PROMPTS.slice(0, 6).map((p) => (
            <li key={p.text}>
              <button type="button" onClick={() => ask(p.text)} className="pressable touch max-w-[320px] truncate rounded-full border border-line px-3 text-sm text-muted hover:border-blue/60 hover:text-fg">
                {p.text}
              </button>
            </li>
          ))}
        </ul>
      </section>

      {noSources && (
        <EmptyState
          icon={Plug}
          title="Connect your first source"
          description="Answers come from your own documents and tickets. Connect a source and RippleOps indexes it into the graph."
          action={
            <Link to="/app/knowledge/connectors" className="pressable touch inline-flex items-center rounded-md bg-blue px-5 text-sm font-semibold text-on-accent">
              Connect a source
            </Link>
          }
        />
      )}

      {attention.length > 0 && (
        <section aria-labelledby="attn" className="space-y-3">
          <h2 id="attn" className="text-lg font-semibold text-fg">
            Needs your attention
          </h2>
          <ul className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
            {attention.map((a) => (
              <li key={a.id}>
                <Link to={a.to} className="pressable flex min-h-16 items-center gap-3 rounded-xl border border-warn/40 bg-warn/10 p-4 text-sm text-fg hover:bg-warn/15">
                  <a.icon aria-hidden size={20} className="shrink-0 text-warn" />
                  <span className="min-w-0 flex-1">{a.text}</span>
                  <span className="inline-flex shrink-0 items-center gap-1 font-semibold text-warn">
                    {a.cta} <ArrowRight aria-hidden size={14} />
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        </section>
      )}

      <div className="grid gap-10 lg:grid-cols-2">
        <section aria-labelledby="recent" className="space-y-3">
          <h2 id="recent" className="text-lg font-semibold text-fg">
            Recent conversations
          </h2>
          {recent.length === 0 ? (
            <p className="text-sm text-muted">Nothing yet. Ask your first question above.</p>
          ) : (
            <ul className="divide-y divide-line rounded-xl border border-line bg-surface">
              {recent.map((c) => (
                <li key={c.id}>
                  <Link to="/app/ask" onClick={() => { try { localStorage.setItem("rippleops.ask.current", c.id); } catch { /* ignore */ } }} className="pressable touch flex items-center justify-between gap-3 px-4 py-3 text-sm hover:bg-fg/[0.04]">
                    <span className="min-w-0 flex-1 truncate text-fg">{c.title}</span>
                    <span className="shrink-0 text-xs text-subtle">{new Date(c.updatedAt).toLocaleDateString()}</span>
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </section>

        <section aria-labelledby="health" className="space-y-3">
          <div className="flex items-center justify-between">
            <h2 id="health" className="text-lg font-semibold text-fg">
              Sources
            </h2>
            <Link to="/app/knowledge/connectors" className="text-sm font-semibold text-blue-soft hover:underline">
              Manage
            </Link>
          </div>
          {connectors === null ? (
            <Skeleton className="h-24 w-full" />
          ) : connectors.length === 0 ? (
            <p className="text-sm text-muted">No sources connected.</p>
          ) : (
            <ul className="grid grid-cols-[repeat(auto-fill,minmax(200px,1fr))] gap-3">
              {connectors.map((c) => {
                const st = connectorState(c);
                return (
                  <li key={c.id} className="max-w-[420px]">
                    <Card className="flex aspect-[2/1] min-h-24 flex-col justify-between">
                      <div className="flex items-start justify-between gap-2">
                        <p className="min-w-0 truncate text-sm font-semibold text-fg">{c.name}</p>
                        <StatusChip tone={st.tone} dot>
                          {st.label}
                        </StatusChip>
                      </div>
                      <p className="text-xs text-muted">
                        <span className="text-lg font-semibold tabular-nums text-fg">{c.docs_ingested ?? 0}</span> documents
                      </p>
                    </Card>
                  </li>
                );
              })}
            </ul>
          )}
        </section>
      </div>

      <section aria-label="System" className="flex flex-wrap gap-x-6 gap-y-1 border-t border-line pt-4 text-xs text-subtle">
        <span>Graph: {schema ? `${schema.backend}, ${schema.chunk_count} chunks` : "…"}</span>
        <span>Voice: {live ? (live.live_ready ? "Gemini Live ready" : "browser speech") : "…"}</span>
        <span>Writes always need your confirmation</span>
      </section>
    </div>
  );
}
