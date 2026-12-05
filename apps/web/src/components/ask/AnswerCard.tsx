import { FileText, GitBranch, ListTree, ThumbsDown, ThumbsUp } from "lucide-react";
import { Link } from "react-router-dom";
import type { Turn } from "../../lib/api";
import { describeConflict, followUps, intentLabel, localeLabel, sourceLanguages, stripInlineCite } from "../../lib/askModel";
import { Button, StatusChip, cx } from "../ui";
import { LatencyStrip } from "./LatencyStrip";
import type { EvidenceTab } from "./EvidencePanel";

export type Feedback = "up" | "down" | undefined;

type Props = {
  turn: Turn;
  lang: string;
  isLast: boolean;
  feedback: Feedback;
  selectedSource?: number;
  onFeedback: (f: Feedback) => void;
  onOpenEvidence: (tab: EvidenceTab, index?: number) => void;
  onFollowUp: (text: string) => void;
};

function shortName(id: string): string {
  const base = id.split("/").pop() ?? id;
  return base.length > 26 ? `${base.slice(0, 24)}…` : base;
}

/** One answer: the text, the sources it rests on, conflicts that block action, and what to ask next. */
export function AnswerCard({ turn, lang, isLast, feedback, selectedSource, onFeedback, onOpenEvidence, onFollowUp }: Props) {
  const citations = turn.citations ?? turn.evidence?.chunks ?? [];
  const sources = sourceLanguages(turn);
  const conflicts = turn.conflicts ?? [];
  const hasPath = (turn.graph_path ?? []).length > 0;
  const isSearch = turn.intent === "search_knowledge";
  const suggestions = isLast ? followUps(turn) : [];

  return (
    <article aria-label="Answer" className="space-y-3">
      {/* One quiet line says what this is; chips only for the things that need attention. */}
      <header className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-subtle">
        <span aria-hidden className="flex h-6 w-6 items-center justify-center rounded-full bg-blue/10 text-blue">
          <svg viewBox="0 0 24 24" className="h-3.5 w-3.5" fill="none" stroke="currentColor" strokeWidth="2">
            <circle cx="12" cy="12" r="9" opacity="0.35" />
            <circle cx="12" cy="12" r="5" opacity="0.7" />
            <circle cx="12" cy="12" r="1.5" fill="currentColor" stroke="none" />
          </svg>
        </span>
        <span className="font-semibold text-fg">{turn.agent_name ?? "RippleOps"}</span>
        <span>
          {[turn.refused ? null : intentLabel(turn.intent), turn.via === "live" ? "Live voice" : null, localeLabel(lang), sources.length ? `sources in ${sources.join(", ")}` : null]
            .filter(Boolean)
            .join(" · ")}
        </span>
        {turn.refused && <StatusChip tone="warn">Not allowed for this agent</StatusChip>}
        {turn.interrupted && <StatusChip tone="warn">Interrupted</StatusChip>}
        {isSearch && citations.length === 0 && <StatusChip tone="warn">No supporting record</StatusChip>}
      </header>

      <div className="space-y-3 sm:pl-8">
      <p className="max-w-[60ch] text-base leading-relaxed text-fg">{stripInlineCite(turn.spoken_text)}</p>

      {citations.length > 0 && (
        <ul aria-label="Sources" className="flex flex-wrap gap-1.5">
          {citations.slice(0, 6).map((c, i) => (
            <li key={c.id}>
              <button
                type="button"
                title={c.doc_id ?? c.id}
                aria-pressed={selectedSource === i}
                onClick={() => onOpenEvidence("sources", i)}
                className={cx(
                  "pressable inline-flex min-h-8 max-w-[220px] items-center gap-1.5 rounded-full border px-2.5 text-xs hover:bg-fg/[0.05]",
                  selectedSource === i ? "border-fg/40 bg-fg/[0.06] text-fg" : "border-line text-muted",
                )}
              >
                <FileText aria-hidden size={14} className="shrink-0" />
                <span className="sr-only">Source</span>
                <span className="font-semibold text-fg">{i + 1}</span>
                <span className="truncate">{shortName(c.doc_id ?? c.id)}</span>
              </button>
            </li>
          ))}
        </ul>
      )}

      {conflicts.length > 0 && (
        <div role="alert" className="space-y-2 rounded-md border border-warn/40 bg-warn/10 p-3 text-sm">
          {conflicts.map((c) => {
            const v = describeConflict(c);
            return (
              <div key={v.id}>
                <p className="font-semibold text-warn">{v.headline}</p>
                {v.sides.some((s) => s.source) && (
                  <p className="mt-0.5 text-muted">{v.sides.map((s) => `${s.source ?? "unknown source"}: ${s.value}`).join(" · ")}</p>
                )}
                <p className="mt-0.5 font-mono text-xs text-subtle">{v.id}</p>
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

      <div className="flex flex-wrap items-center gap-x-1 gap-y-2 text-xs text-subtle">
        <LatencyStrip turn={turn} />
        <span className="flex-1" />
        {hasPath && (
          <Button variant="ghost" className="min-h-8 px-2" onClick={() => onOpenEvidence("graph")}>
            <GitBranch aria-hidden size={14} /> Graph
          </Button>
        )}
        {turn.trace && turn.trace.length > 0 && (
          <Button variant="ghost" className="min-h-8 px-2" onClick={() => onOpenEvidence("trace")}>
            <ListTree aria-hidden size={14} /> Trace
          </Button>
        )}
        <span role="group" aria-label="Was this helpful?" className="flex">
          <button
            type="button"
            aria-label="Helpful"
            aria-pressed={feedback === "up"}
            onClick={() => onFeedback(feedback === "up" ? undefined : "up")}
            className={cx("pressable inline-flex h-8 w-8 items-center justify-center rounded-md hover:bg-fg/[0.06]", feedback === "up" ? "text-ok" : "text-muted")}
          >
            <ThumbsUp aria-hidden size={14} />
          </button>
          <button
            type="button"
            aria-label="Not helpful"
            aria-pressed={feedback === "down"}
            onClick={() => onFeedback(feedback === "down" ? undefined : "down")}
            className={cx("pressable inline-flex h-8 w-8 items-center justify-center rounded-md hover:bg-fg/[0.06]", feedback === "down" ? "text-danger" : "text-muted")}
          >
            <ThumbsDown aria-hidden size={14} />
          </button>
        </span>
      </div>

      </div>

      {suggestions.length > 0 && (
        <ul aria-label="Follow-up questions" className="flex flex-wrap gap-2 sm:pl-8">
          {suggestions.map((s) => (
            <li key={s}>
              <button type="button" onClick={() => onFollowUp(s)} className="pressable touch rounded-md border border-line px-3 text-sm text-fg hover:border-fg/30 hover:bg-sunken">
                {s}
              </button>
            </li>
          ))}
        </ul>
      )}
    </article>
  );
}
