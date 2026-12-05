import { FileSearch, FileText, X } from "lucide-react";
import { useEffect, useRef } from "react";
import type { Turn } from "../../lib/api";
import { localeLabel } from "../../lib/askModel";
import { IconButton, StatusChip, cx } from "../ui";
import { AgentTrace } from "./AgentTrace";
import { EvidenceGraph } from "./EvidenceGraph";
import { LatencyStrip } from "./LatencyStrip";

export type EvidenceTab = "sources" | "graph" | "trace";
const TABS: { id: EvidenceTab; label: string }[] = [
  { id: "sources", label: "Sources" },
  { id: "graph", label: "Graph" },
  { id: "trace", label: "Trace" },
];

type Props = { turn?: Turn; tab: EvidenceTab; onTab: (t: EvidenceTab) => void; selected?: number; onClose?: () => void };

/** What an answer rests on: the source excerpts, the path through the graph, and how it was produced. */
export function EvidencePanel({ turn, tab, onTab, selected, onClose }: Props) {
  const citations = turn?.citations ?? turn?.evidence?.chunks ?? [];
  const path = turn?.graph_path ?? [];
  const selectedRef = useRef<HTMLElement>(null);
  useEffect(() => {
    if (tab === "sources" && selected !== undefined) selectedRef.current?.scrollIntoView({ block: "nearest" });
  }, [tab, selected, turn]);

  return (
    <div className="flex h-full min-h-0 flex-col bg-surface">
      <div className="flex items-center gap-1 border-b border-line px-3">
        <div role="tablist" aria-label="Evidence" className="flex flex-1 gap-1">
          {TABS.map((t) => (
            <button
              key={t.id}
              type="button"
              role="tab"
              id={`ev-tab-${t.id}`}
              aria-selected={tab === t.id}
              // Only point at a panel that exists: with no answer yet there are no panels, just a hint.
              aria-controls={turn ? `ev-panel-${t.id}` : undefined}
              onClick={() => onTab(t.id)}
              className={cx("touch -mb-px border-b-2 px-3 text-sm font-semibold", tab === t.id ? "border-fg text-fg" : "border-transparent text-muted hover:text-fg")}
            >
              {t.label}
              {t.id === "sources" && citations.length > 0 && <span className="ml-1.5 text-xs text-subtle">{citations.length}</span>}
            </button>
          ))}
        </div>
        {onClose && (
          <IconButton label="Close evidence" onClick={onClose}>
            <X aria-hidden size={18} />
          </IconButton>
        )}
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto p-4">
        {!turn ? (
          <div className="flex h-full flex-col items-center justify-center gap-2 text-center text-sm text-muted">
            <FileSearch aria-hidden size={28} className="text-subtle" />
            <p className="max-w-[28ch]">Pick a source in an answer to see exactly where it came from.</p>
          </div>
        ) : (
          <>
            <div role="tabpanel" id="ev-panel-sources" aria-labelledby="ev-tab-sources" hidden={tab !== "sources"} className="space-y-3">
              {citations.length === 0 && <p className="text-sm text-muted">This answer did not use any source. No supporting record was found.</p>}
              {citations.map((c, i) => (
                <article key={c.id} ref={selected === i ? selectedRef : undefined} className={cx("space-y-2 rounded-xl border p-3", selected === i ? "border-blue bg-blue/5" : "border-line")}>
                  <header className="flex items-center gap-2">
                    <FileText aria-hidden size={16} className="shrink-0 text-muted" />
                    <h3 className="min-w-0 flex-1 truncate text-sm font-semibold text-fg">{c.doc_id ?? c.id}</h3>
                    <span className="shrink-0 text-xs text-subtle">{c.page ? `p. ${c.page}` : ""}</span>
                    {c.language && <StatusChip>{localeLabel(c.language) === c.language ? c.language : c.language}</StatusChip>}
                  </header>
                  <div tabIndex={0} aria-label={`Excerpt from ${c.doc_id ?? c.id}`} className="aspect-[4/3] overflow-y-auto rounded-md bg-fg/[0.04] p-3 text-sm leading-relaxed text-fg">
                    {c.text}
                  </div>
                </article>
              ))}
            </div>
            <div role="tabpanel" id="ev-panel-graph" aria-labelledby="ev-tab-graph" hidden={tab !== "graph"}>
              {path.length > 0 ? <EvidenceGraph path={path} /> : <p className="text-sm text-muted">This answer did not follow a path through the graph.</p>}
            </div>
            <div role="tabpanel" id="ev-panel-trace" aria-labelledby="ev-tab-trace" hidden={tab !== "trace"} className="space-y-4">
              <LatencyStrip turn={turn} />
              <AgentTrace steps={turn.trace} defaultOpen />
            </div>
          </>
        )}
      </div>
    </div>
  );
}
