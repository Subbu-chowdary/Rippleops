import { useState } from "react";
import { Link } from "react-router-dom";
import type { Turn } from "../../lib/api";
import { KIND_COLOR, type NodeKind } from "../../lib/graphModel";
import { describeConflict, intentLabel, localeLabel, parsePathNode, sourceLanguages, stripInlineCite } from "../../lib/askModel";
import { AgentTrace } from "./AgentTrace";
import { LatencyStrip } from "./LatencyStrip";

function Chip({ children, tone = "neutral" }: { children: React.ReactNode; tone?: "neutral" | "warn" | "ok" }) {
  const tones = { neutral: "bg-fg/[0.06] text-muted", warn: "bg-warn/15 text-warn", ok: "bg-ok/15 text-ok" };
  return <span className={`rounded-full px-2 py-0.5 text-[11px] font-semibold ${tones[tone]}`}>{children}</span>;
}

export function AnswerCard({ turn, lang }: { turn: Turn; lang: string }) {
  const [open, setOpen] = useState<number | null>(null);
  const citations = turn.citations ?? turn.evidence?.chunks ?? [];
  const sources = sourceLanguages(turn);
  const conflicts = turn.conflicts ?? [];
  const path = turn.graph_path ?? [];
  const isSearch = turn.intent === "search_knowledge";

  return (
    <article className="space-y-3 rounded-2xl border border-line bg-surface p-4 shadow-sm md:p-5">
      <div className="flex flex-wrap items-center gap-2">
        <Chip>{intentLabel(turn.intent)}</Chip>
        {turn.mode === "live_audio" && <Chip tone="ok">Gemini Live</Chip>}
        <Chip>Asked in {localeLabel(lang)}</Chip>
        {sources.length > 0 && <Chip>Sources in {sources.join(", ")}</Chip>}
        {turn.interrupted && <Chip tone="warn">Interrupted</Chip>}
        {isSearch && citations.length === 0 && <Chip tone="warn">No supporting record</Chip>}
      </div>

      <p className="text-[15px] leading-relaxed text-fg">
        {stripInlineCite(turn.spoken_text)}
        {citations.slice(0, 5).map((c, i) => (
          <button
            key={c.id}
            type="button"
            aria-expanded={open === i}
            aria-label={`Source ${i + 1}: ${c.doc_id ?? c.id}`}
            onClick={() => setOpen(open === i ? null : i)}
            className="ml-1 inline-flex min-h-6 min-w-6 items-center justify-center rounded-md bg-blue/15 px-1.5 align-baseline text-[12px] font-bold text-blue-soft hover:bg-blue/25"
          >
            {i + 1}
          </button>
        ))}
      </p>

      {open !== null && citations[open] && (
        <blockquote className="rounded-xl border-l-4 border-blue bg-fg/[0.04] p-3 text-[13px]">
          <p className="text-fg">{citations[open].text}</p>
          <footer className="mt-2 text-[12px] text-muted">
            {citations[open].doc_id ?? "document"}
            {citations[open].page ? ` · page ${citations[open].page}` : ""}
            {citations[open].language ? ` · ${citations[open].language}` : ""}
          </footer>
        </blockquote>
      )}

      {conflicts.length > 0 && (
        <div role="alert" className="space-y-2 rounded-xl border border-warn/40 bg-warn/10 p-3 text-[13px]">
          {conflicts.map((c) => {
            const v = describeConflict(c);
            return (
              <div key={v.id}>
                <p className="font-semibold text-warn">{v.headline}</p>
                {v.sides.some((s) => s.source) && (
                  <p className="mt-0.5 text-muted">{v.sides.map((s) => `${s.source ?? "unknown source"}: ${s.value}`).join(" · ")}</p>
                )}
                <p className="mt-0.5 font-mono text-[11px] text-subtle">{v.id}</p>
              </div>
            );
          })}
          <p className="text-muted">
            Work orders for this machine stay blocked until an operator resolves it.{" "}
            <Link to="/app/knowledge/conflicts" className="font-semibold text-blue-soft underline underline-offset-2">
              Resolve in Conflicts
            </Link>
          </p>
        </div>
      )}

      {path.length > 0 && (
        <div className="text-[12px]">
          <p className="mb-1 font-semibold text-subtle">Evidence path</p>
          <ol className="flex flex-wrap items-center gap-x-1 gap-y-1.5 text-muted">
            {path.map((entry, i) => {
              const { kind, id } = parsePathNode(entry);
              const color = KIND_COLOR[kind as NodeKind] ?? "var(--subtle)";
              return (
                <li key={`${entry}-${i}`} className="flex items-center gap-1">
                  {i > 0 && <span aria-hidden className="text-subtle">→</span>}
                  <span className="inline-flex items-center gap-1.5 rounded-full bg-fg/[0.06] px-2 py-0.5">
                    <span aria-hidden className="h-2 w-2 rounded-full" style={{ background: color }} />
                    {kind && <span className="text-subtle">{kind}</span>}
                    <span className="font-mono text-fg">{id}</span>
                  </span>
                </li>
              );
            })}
          </ol>
        </div>
      )}

      <LatencyStrip turn={turn} />
      <AgentTrace steps={turn.trace} />
    </article>
  );
}
