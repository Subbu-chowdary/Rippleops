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
    <article className="space-y-3 rounded-xl border border-line bg-surface p-4 sm:p-5">
      <div className="flex flex-wrap items-center gap-1.5">
        {turn.agent_name && <StatusChip tone="info">{turn.agent_name}</StatusChip>}
        {turn.refused ? <StatusChip tone="warn">Not allowed for this agent</StatusChip> : <StatusChip>{intentLabel(turn.intent)}</StatusChip>}
        {turn.via === "live" && <StatusChip tone="ok">Gemini Live</StatusChip>}
        <StatusChip>{localeLabel(lang)}</StatusChip>
        {sources.length > 0 && <StatusChip>Sources in {sources.join(", ")}</StatusChip>}
        {turn.interrupted && <StatusChip tone="warn">Interrupted</StatusChip>}
        {isSearch && citations.length === 0 && <StatusChip tone="warn">No supporting record</StatusChip>}
      </div>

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
                  "pressable inline-flex min-h-8 max-w-[220px] items-center gap-1.5 rounded-md border px-2 text-sm hover:bg-fg/[0.06]",
                  selectedSource === i ? "border-blue bg-blue/10 text-fg" : "border-line text-muted",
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

      <div className="flex flex-wrap items-center gap-x-3 gap-y-2 border-t border-line pt-3">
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

      {suggestions.length > 0 && (
        <ul aria-label="Follow-up questions" className="flex flex-wrap gap-2">
          {suggestions.map((s) => (
            <li key={s}>
              <button type="button" onClick={() => onFollowUp(s)} className="pressable touch rounded-full border border-line px-3 text-sm text-fg hover:border-blue/60 hover:bg-fg/[0.04]">
                {s}
              </button>
            </li>
          ))}
        </ul>
      )}
    </article>
  );
}
