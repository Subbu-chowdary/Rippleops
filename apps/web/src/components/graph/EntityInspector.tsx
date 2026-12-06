import { ArrowLeft, ArrowRight, FileText, GitBranch, MessageSquare, Route, Waypoints } from "lucide-react";
import { useEffect, useId, useState } from "react";
import { Link } from "react-router-dom";
import { getEntity, NotFoundError, type EntityDetail } from "../../lib/api";
import { groupRelations, KIND_COLOR, nodeCode, nodeKind, nodeName } from "../../lib/graphModel";
import { Button, SkeletonText, StatusChip, cx } from "../ui";

type Tab = "relations" | "properties" | "sources";

// Internal bookkeeping fields: true, but not what a person needs to read about a pump.
const HIDDEN_PROPS = new Set(["id", "name", "title", "code", "ontology_primitive", "ontology_domain", "schema_version", "extracted_by", "confidence_band"]);

type Props = {
  id: string;
  onSelect: (id: string) => void;
  onExplore?: (id: string) => void;
  onPathFrom?: (id: string) => void;
};

/** Everything about one entity, from the server: what it is, how it relates (both ways) and where it came from. */
export function EntityInspector({ id, onSelect, onExplore, onPathFrom }: Props) {
  const [detail, setDetail] = useState<EntityDetail | null>(null);
  const [missing, setMissing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [tab, setTab] = useState<Tab>("relations");
  const tabsId = useId();

  useEffect(() => {
    let cancelled = false;
    setDetail(null);
    setMissing(false);
    setError(null);
    getEntity(id)
      .then((d) => !cancelled && setDetail(d))
      .catch((e) => {
        if (cancelled) return;
        if (e instanceof NotFoundError) setMissing(true);
        else setError(String(e.message ?? e));
      });
    return () => {
      cancelled = true;
    };
  }, [id]);

  if (missing) return <p className="p-4 text-sm text-muted">This isn't in the graph (or you can't see it).</p>;
  if (error) return <p role="alert" className="p-4 text-sm text-danger">Could not load this entity. {error}</p>;
  if (!detail) {
    return (
      <div className="space-y-4 p-4" aria-busy="true">
        <SkeletonText lines={2} />
        <SkeletonText lines={5} />
      </div>
    );
  }

  const n = detail.node;
  const kind = nodeKind(n);
  const code = nodeCode(n);
  const props = Object.entries(n.properties ?? {}).filter(([k, v]) => !HIDDEN_PROPS.has(k) && (typeof v === "string" || typeof v === "number" || typeof v === "boolean"));
  const groups = groupRelations(detail.relations);
  const counts: Record<Tab, number> = { relations: detail.relations.length, properties: props.length, sources: detail.documents.length };
  const labels: Record<Tab, string> = { relations: "Relationships", properties: "Properties", sources: "Sources" };

  return (
    <div className="flex min-h-full flex-col">
      <div className="space-y-3 p-4 pb-3">
        <div className="flex items-start gap-3">
          <span aria-hidden className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg" style={{ background: `color-mix(in srgb, ${KIND_COLOR[kind]} 14%, transparent)` }}>
            <span className="h-3.5 w-3.5 rounded-full" style={{ background: KIND_COLOR[kind] }} />
          </span>
          <div className="min-w-0 flex-1">
            <h2 className="break-words text-lg font-semibold leading-snug text-fg">{nodeName(n)}</h2>
            <p className="mt-0.5 flex flex-wrap items-center gap-x-2 text-sm text-muted">
              <span>{kind}</span>
              {code && <span className="font-mono text-xs text-subtle">{code}</span>}
            </p>
          </div>
        </div>
        <div className="flex flex-wrap gap-2">
          {onExplore && (
            <Button variant="primary" onClick={() => onExplore(n.id)}>
              <Waypoints aria-hidden size={16} /> Explore around
            </Button>
          )}
          {onPathFrom && (
            <Button variant="secondary" onClick={() => onPathFrom(n.id)}>
              <Route aria-hidden size={16} /> Path from here
            </Button>
          )}
          <Link to={`/app/knowledge/lineage?seed=${encodeURIComponent(n.id)}`} className="pressable touch inline-flex items-center gap-1.5 rounded-full border border-line px-4 text-sm font-semibold text-fg hover:bg-sunken">
            <GitBranch aria-hidden size={16} /> Lineage
          </Link>
          <Link to={`/app/ask?q=${encodeURIComponent(`Tell me about ${code ?? nodeName(n)}`)}`} className="pressable touch inline-flex items-center gap-1.5 rounded-full border border-line px-4 text-sm font-semibold text-fg hover:bg-sunken">
            <MessageSquare aria-hidden size={16} /> Ask
          </Link>
        </div>
      </div>

      <div role="tablist" aria-label="Entity details" className="flex gap-4 border-b border-line px-4">
        {(Object.keys(labels) as Tab[]).map((t) => (
          <button
            key={t}
            id={`${tabsId}-${t}`}
            role="tab"
            type="button"
            aria-selected={tab === t}
            aria-controls={`${tabsId}-${t}-panel`}
            onClick={() => setTab(t)}
            className={cx("-mb-px inline-flex min-h-11 items-center gap-1.5 border-b-2 text-sm font-medium", tab === t ? "border-blue text-fg" : "border-transparent text-muted hover:text-fg")}
          >
            {labels[t]}
            <span className="tabular-nums text-xs text-subtle">{counts[t]}</span>
          </button>
        ))}
      </div>

      <div id={`${tabsId}-${tab}-panel`} role="tabpanel" aria-labelledby={`${tabsId}-${tab}`} className="flex-1 p-4">
        {tab === "relations" &&
          (groups.length === 0 ? (
            <p className="text-sm text-muted">No relationships yet.</p>
          ) : (
            <div className="space-y-4">
              {groups.map((g) => (
                <section key={g.key} aria-label={g.title}>
                  <h3 className="mb-1 flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wide text-subtle">
                    {g.direction === "out" ? <ArrowRight aria-hidden size={12} /> : <ArrowLeft aria-hidden size={12} />}
                    {g.title}
                    <span className="tabular-nums">{g.items.length}</span>
                  </h3>
                  <ul>
                    {g.items.map((r, i) => {
                      const ok = nodeKind(r.node);
                      const qty = r.properties?.qty;
                      return (
                        <li key={`${r.node.id}-${i}`}>
                          <button type="button" onClick={() => onSelect(r.node.id)} className="pressable touch flex w-full items-center gap-2.5 rounded-lg px-2 text-left text-sm hover:bg-sunken">
                            <span aria-hidden className="h-2.5 w-2.5 shrink-0 rounded-full" style={{ background: KIND_COLOR[ok] }} />
                            <span className="min-w-0 flex-1 truncate text-fg">{nodeName(r.node)}</span>
                            {qty !== undefined && qty !== null && <StatusChip tone={Number(qty) > 0 ? "ok" : "warn"}>qty {String(qty)}</StatusChip>}
                            <span className="shrink-0 text-xs text-subtle">{ok}</span>
                          </button>
                        </li>
                      );
                    })}
                  </ul>
                </section>
              ))}
            </div>
          ))}

        {tab === "properties" &&
          (props.length === 0 ? (
            <p className="text-sm text-muted">No other properties.</p>
          ) : (
            <dl className="divide-y divide-line text-sm">
              {props.map(([k, v]) => (
                <div key={k} className="grid grid-cols-[minmax(96px,40%)_minmax(0,1fr)] gap-3 py-2">
                  <dt className="truncate text-muted">{k.replace(/_/g, " ")}</dt>
                  <dd className="break-words text-fg">{String(v)}</dd>
                </div>
              ))}
            </dl>
          ))}

        {tab === "sources" &&
          (detail.documents.length === 0 ? (
            <p className="text-sm text-muted">No document mentions this yet. It came from structured data or was added by hand.</p>
          ) : (
            <ul className="space-y-2">
              {detail.documents.map((d) => (
                <li key={d.id} className="flex gap-3 rounded-lg border border-line p-3">
                  <FileText aria-hidden size={16} className="mt-0.5 shrink-0 text-subtle" />
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-sm font-medium text-fg">{d.title || d.id}</span>
                    <span className="block truncate text-xs text-muted">
                      {[d.connector_id, d.source_path].filter(Boolean).join(" · ") || d.id}
                    </span>
                  </span>
                  <span className="shrink-0 text-xs tabular-nums text-subtle">{d.chunks} {d.chunks === 1 ? "passage" : "passages"}</span>
                </li>
              ))}
            </ul>
          ))}
      </div>
    </div>
  );
}
