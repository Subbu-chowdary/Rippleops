import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { getClaimConflicts, resolveClaimConflict, type ClaimConflict } from "../lib/api";
import { describeConflict } from "../lib/askModel";
import { PageHeader } from "../components/PageHeader";
import { ErrorNotice } from "../components/ErrorNotice";
import { Button, Card, EmptyState, Skeleton, StatusChip } from "../components/ui";
import { CheckCircle2 } from "lucide-react";

type Resolution = "prefer_a" | "prefer_b" | "scope_both" | "escalate";

export function Conflicts() {
  const [conflicts, setConflicts] = useState<ClaimConflict[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState<string | null>(null);

  async function refresh() {
    setLoading(true);
    try {
      const r = await getClaimConflicts();
      setConflicts(r.conflicts || []);
      setError(null);
    } catch (e) {
      setError(String(e));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    void refresh();
  }, []);

  async function onResolve(c: ClaimConflict, resolution: Resolution, chosen?: string) {
    const view = describeConflict(c);
    setBusy(c.conflict_id + resolution);
    setError(null);
    setNotice(null);
    try {
      await resolveClaimConflict({ conflict_id: c.conflict_id, resolution });
      if (resolution === "escalate") {
        setNotice(`Escalated ${view.subject} to its owner. It is still unresolved, so work orders for it stay blocked.`);
      } else if (resolution === "scope_both") {
        setNotice(`Kept both values for ${view.subject}. Work orders for it are no longer blocked by this conflict.`);
      } else {
        setNotice(`Preferred "${chosen}" for ${view.subject}. Work orders for it are no longer blocked by this conflict.`);
      }
      await refresh();
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(null);
    }
  }

  const excerptOf = (c: ClaimConflict, i: number): string | undefined => {
    const p = c.claims?.[i]?.properties;
    const t = p?.text ?? p?.excerpt ?? p?.evidence;
    return typeof t === "string" && t ? t : undefined;
  };

  return (
    <div>
      <PageHeader
        title="Conflicts"
        description="Sources that disagree stay visible until an operator resolves them. Nothing is merged silently, and unresolved conflicts block work-order confirmation."
      />

      {error && <ErrorNotice error={error} onRetry={() => void refresh()} className="mb-4" />}
      {notice && (
        <p role="status" className="mb-4 rounded-md border border-ok/40 bg-ok/10 px-4 py-2 text-sm text-ok">
          {notice}
        </p>
      )}
      {loading && <Skeleton className="h-40 w-full" />}

      {!loading && !error && conflicts.length === 0 && (
        <EmptyState icon={CheckCircle2} title="No unresolved conflicts" description="They appear here when two sources make contradicting claims about the same thing." />
      )}

      <section aria-label="Conflicts" className="grid gap-4">
        {conflicts.map((c) => {
          const v = describeConflict(c);
          return (
            <Card key={c.conflict_id} aria-label={`${v.subject} ${v.predicate}`.trim()} className="space-y-4">
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div className="min-w-0">
                  <StatusChip tone={v.escalated ? "info" : "warn"} dot>
                    {v.escalated ? "Escalated, still blocking work orders" : "Unresolved, blocking work orders"}
                  </StatusChip>
                  <h2 className="mt-2 text-lg font-semibold text-fg">
                    {v.subject}
                    {v.predicate ? ` · ${v.predicate}` : ""}
                  </h2>
                </div>
                <span className="font-mono text-xs text-subtle break-all">{v.id}</span>
              </div>

              <div className="grid gap-3 md:grid-cols-2">
                {v.sides.map((side, i) => (
                  <div key={i} className="flex flex-col gap-2 rounded-md border border-line bg-sunken p-4">
                    <p className="text-xs font-semibold uppercase tracking-wider text-subtle">Source {i + 1}</p>
                    <p className="font-mono text-sm text-muted break-all">{side.source ?? "unknown source"}</p>
                    <p className="text-xl font-semibold text-fg">{side.value}</p>
                    {excerptOf(c, i) && <p className="max-h-28 overflow-y-auto rounded-md bg-surface p-2 text-sm text-muted">{excerptOf(c, i)}</p>}
                    <div className="mt-auto pt-1">
                      <Button variant="primary" disabled={!!busy} onClick={() => void onResolve(c, i === 0 ? "prefer_a" : "prefer_b", side.value)}>
                        Prefer this value
                      </Button>
                    </div>
                  </div>
                ))}
              </div>

              <div className="flex flex-wrap gap-2">
                <Button disabled={!!busy} onClick={() => void onResolve(c, "scope_both")}>
                  Keep both (reviewed)
                </Button>
                <Button disabled={!!busy || v.escalated} onClick={() => void onResolve(c, "escalate")}>
                  {v.escalated ? "Escalated" : "Escalate to owner"}
                </Button>
                <Link to={`/app/knowledge/graph?seed=${encodeURIComponent(v.subject)}`} className="pressable touch inline-flex items-center rounded-md px-4 text-sm font-semibold text-blue-soft hover:bg-fg/[0.06]">
                  Inspect in Graph
                </Link>
              </div>
            </Card>
          );
        })}
      </section>
    </div>
  );
}
