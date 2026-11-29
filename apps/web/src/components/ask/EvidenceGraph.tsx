import { Link } from "react-router-dom";
import { KIND_COLOR, type NodeKind } from "../../lib/graphModel";
import { parsePathNode } from "../../lib/askModel";
import { layoutPath } from "../../lib/evidenceLayout";

/**
 * The path the answer was traced through. A fluid 16:10 canvas: lines are drawn in percent space and nodes
 * are real text, so labels stay readable (12px minimum) at any panel width.
 */
export function EvidenceGraph({ path }: { path: string[] }) {
  const nodes = path.map(parsePathNode);
  const pts = layoutPath(nodes.length);
  const kinds = [...new Set(nodes.map((n) => n.kind).filter(Boolean))];
  return (
    <div className="space-y-3">
      <div className="relative aspect-[16/10] min-h-60 w-full overflow-hidden rounded-xl border border-line bg-sunken" role="img" aria-label={`Evidence path: ${nodes.map((n) => `${n.kind} ${n.id}`).join(", then ")}`}>
        <svg className="absolute inset-0 h-full w-full" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden>
          {pts.slice(1).map((p, i) => (
            <line key={i} x1={pts[i].x} y1={pts[i].y} x2={p.x} y2={p.y} stroke="var(--line-strong)" strokeWidth="1.5" vectorEffect="non-scaling-stroke" />
          ))}
        </svg>
        {nodes.map((n, i) => (
          <span
            key={`${n.kind}:${n.id}:${i}`}
            style={{ left: `${pts[i].x}%`, top: `${pts[i].y}%` }}
            className="absolute flex max-w-[30%] -translate-x-1/2 -translate-y-1/2 items-center gap-1.5 rounded-full border border-line bg-surface px-2 py-1 text-xs text-fg shadow-sm"
          >
            <span aria-hidden className="h-2 w-2 shrink-0 rounded-full" style={{ background: KIND_COLOR[n.kind as NodeKind] ?? "var(--subtle)" }} />
            <span className="truncate font-mono">{n.id}</span>
          </span>
        ))}
      </div>
      <ul className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted">
        {kinds.map((k) => (
          <li key={k} className="flex items-center gap-1.5">
            <span aria-hidden className="h-2 w-2 rounded-full" style={{ background: KIND_COLOR[k as NodeKind] ?? "var(--subtle)" }} />
            {k}
          </li>
        ))}
      </ul>
      <Link to={`/app/knowledge/graph?seed=${encodeURIComponent((nodes.find((n) => n.kind === "Machine") ?? nodes[0])?.id ?? "")}`} className="inline-block text-sm font-semibold text-blue-soft underline underline-offset-2">
        Open the graph explorer
      </Link>
    </div>
  );
}
