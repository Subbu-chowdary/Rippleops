import { CheckCircle2, FileText } from "lucide-react";
import { useEffect, useId, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { getClaimConflicts, resolveClaimConflict, type ClaimConflict } from "../lib/api";
import { useAuth } from "../lib/auth";
import { describeConflict } from "../lib/askModel";
import { decisionOf, isOpen, sideDetail, whoDecided, type Decision } from "../lib/conflicts";
import { PageHeader } from "../components/PageHeader";
import { ErrorNotice } from "../components/ErrorNotice";
import { Button, Card, EmptyState, Skeleton, StatusChip, cx } from "../components/ui";

type Resolution = "prefer_a" | "prefer_b" | "scope_both" | "escalate";
type Tab = "open" | "resolved";

function when(iso?: string): string {
  const d = iso ? new Date(iso) : null;
  return d && !Number.isNaN(d.getTime()) ? d.toLocaleString(undefined, { month: "short", day: "numeric", year: "numeric", hour: "2-digit", minute: "2-digit" }) : "";
}

/** Sources that disagree: decide what stands, say why, and keep the record of who decided what. */
export function Conflicts() {
  const { user } = useAuth();
  const [all, setAll] = useState<ClaimConflict[]>([]);
  const [tab, setTab] = useState<Tab>("open");
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState<string | null>(null);
  const [notes, setNotes] = useState<Record<string, string>>({});
  const tabsId = useId();

  async function refresh() {
    setLoading(true);
    try {
      setAll((await getClaimConflicts(undefined, "all")).conflicts || []);
      setError(null);
    } catch (e) {
      setError(String((e as Error).message ?? e));
    } finally {
      setLoading(false);
    }
  }
  useEffect(() => {
    void refresh();
  }, []);

  const open = useMemo(() => all.filter(isOpen), [all]);
  const resolved = useMemo(() => all.filter((c) => !isOpen(c)).sort((a, b) => (b.resolved_at ?? "").localeCompare(a.resolved_at ?? "")), [all]);

  async function onResolve(c: ClaimConflict, resolution: Resolution, chosen?: string) {
    const view = describeConflict(c);
    setBusy(c.conflict_id + resolution);
    setError(null);
    setNotice(null);
    try {
      await resolveClaimConflict({ conflict_id: c.conflict_id, resolution, note: notes[c.conflict_id]?.trim() || undefined });
      setNotice(
        resolution === "escalate"
          ? `Escalated ${view.subject} to its owner. It is still unresolved, so work orders for it stay blocked.`
          : resolution === "scope_both"
            ? `Kept both values for ${view.subject}. Work orders for it are no longer blocked by this conflict.`
            : `Preferred "${chosen}" for ${view.subject}. Work orders for it are no longer blocked by this conflict.`,
      );
      await refresh();
    } catch (e) {
      setError(String((e as Error).message ?? e));
    } finally {
      setBusy(null);
    }
  }

  const tabs: { id: Tab; label: string; n: number }[] = [
    { id: "open", label: "Open", n: open.length },
    { id: "resolved", label: "Resolved", n: resolved.length },
  ];

  return (
    <div>
      <PageHeader
        title="Conflicts"
        description="Sources that disagree stay visible until someone decides. Nothing is merged silently, every decision is recorded, and open conflicts block work-order confirmation."
      />

      <div role="tablist" aria-label="Conflicts" className="mb-5 flex gap-5 border-b border-line">
        {tabs.map((t) => (
          <button
            key={t.id}
            role="tab"
            type="button"
            id={`${tabsId}-${t.id}`}
            aria-selected={tab === t.id}
            aria-controls={`${tabsId}-panel`}
            onClick={() => setTab(t.id)}
            className={cx("-mb-px inline-flex min-h-11 items-center gap-1.5 border-b-2 text-sm font-medium", tab === t.id ? "border-blue text-fg" : "border-transparent text-muted hover:text-fg")}
          >
            {t.label}
            <span className="tabular-nums text-xs text-subtle">{t.n}</span>
          </button>
        ))}
      </div>

      {error && <ErrorNotice error={error} onRetry={() => void refresh()} className="mb-4" />}
      {notice && (
        <p role="status" className="mb-4 rounded-md border border-ok/40 bg-ok/10 px-4 py-2 text-sm text-ok">
          {notice}
        </p>
      )}

      <div id={`${tabsId}-panel`} role="tabpanel" aria-labelledby={`${tabsId}-${tab}`}>
        {loading && all.length === 0 && <Skeleton className="h-40 w-full" />}

        {tab === "open" && (
          <>
            {!loading && !error && open.length === 0 && (
              <EmptyState icon={CheckCircle2} title="No unresolved conflicts" description="They appear here when two sources make contradicting claims about the same thing." />
            )}
            <section aria-label="Open conflicts" className="grid gap-4">
              {open.map((c) => {
                const v = describeConflict(c);
                const d = decisionOf(c);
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
                      <span className="break-all font-mono text-xs text-subtle">{v.id}</span>
                    </div>
                    {d && <DecisionLine d={d} me={user?.id} />}

                    <div className="grid gap-3 md:grid-cols-2">
                      {[0, 1].map((i) => (
                        <Side key={i} index={i} c={c}>
                          <Button variant="primary" disabled={!!busy} onClick={() => void onResolve(c, i === 0 ? "prefer_a" : "prefer_b", sideDetail(c, i).value)}>
                            Prefer this value
                          </Button>
                        </Side>
                      ))}
                    </div>

                    <label className="block text-sm text-muted">
                      Why (kept in the record)
                      <input
                        value={notes[c.conflict_id] ?? ""}
                        onChange={(e) => setNotes((n) => ({ ...n, [c.conflict_id]: e.target.value }))}
                        maxLength={300}
                        placeholder="For example: the OEM bulletin replaces the SOP"
                        className="touch mt-1 w-full rounded-md border border-line bg-surface px-3 text-sm text-fg placeholder:text-subtle"
                      />
                    </label>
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
          </>
        )}

        {tab === "resolved" && (
          <>
            {!loading && !error && resolved.length === 0 && <EmptyState title="Nothing decided yet" description="Decisions appear here with who made them, when, and why." />}
            <section aria-label="Resolved conflicts" className="grid gap-4">
              {resolved.map((c) => {
                const v = describeConflict(c);
                const d = decisionOf(c);
                return (
                  <Card key={c.conflict_id} aria-label={`${v.subject} ${v.predicate}`.trim()} className="space-y-3">
                    <div className="flex flex-wrap items-start justify-between gap-2">
                      <h2 className="text-base font-semibold text-fg">
                        {v.subject}
                        {v.predicate ? ` · ${v.predicate}` : ""}
                      </h2>
                      <span className="text-xs text-subtle">Last updated {when(c.resolved_at) || "earlier"}</span>
                    </div>
                    {d ? <DecisionLine d={d} me={user?.id} /> : <p className="text-sm text-muted">Resolved before decisions were recorded.</p>}
                    <div className="grid gap-3 md:grid-cols-2">
                      {[0, 1].map((i) => (
                        <Side key={i} index={i} c={c} standing={d ? d.kept.includes(i as 0 | 1) : undefined} />
                      ))}
                    </div>
                  </Card>
                );
              })}
            </section>
          </>
        )}
      </div>
    </div>
  );
}

/** One source's claim: the value, the document it came from, what it said and when it was seen. */
function Side({ index, c, standing, children }: { index: number; c: ClaimConflict; standing?: boolean; children?: React.ReactNode }) {
  const s = sideDetail(c, index);
  return (
    <div className={cx("flex flex-col gap-2 rounded-md border bg-sunken p-4", standing === false ? "border-line opacity-80" : "border-line")}>
      <div className="flex items-center justify-between gap-2">
        <p className="text-xs font-semibold uppercase tracking-wider text-subtle">Source {index + 1}</p>
        {standing !== undefined && <StatusChip tone={standing ? "ok" : "neutral"}>{standing ? "Stands" : "Set aside"}</StatusChip>}
      </div>
      <p className="flex items-start gap-1.5 text-sm text-muted">
        <FileText aria-hidden size={14} className="mt-0.5 shrink-0" />
        <span className="min-w-0 break-words">
          {s.title ?? s.docId ?? "Unknown source"}
          {s.title && s.docId && <span className="block font-mono text-xs text-subtle">{s.docId}</span>}
        </span>
      </p>
      <p className={cx("text-xl font-semibold text-fg", standing === false && "line-through decoration-subtle")}>{s.value}</p>
      {s.excerpt && <p className="max-h-28 overflow-y-auto rounded-md bg-surface p-2 text-sm text-muted">{s.excerpt}</p>}
      <p className="text-xs text-subtle">{[s.state, s.seenAt ? `seen ${when(s.seenAt)}` : ""].filter(Boolean).join(" · ")}</p>
      {children && <div className="mt-auto pt-1">{children}</div>}
    </div>
  );
}

/** What was decided, by whom, when and why: the record, in one line. */
function DecisionLine({ d, me }: { d: Decision; me?: string }) {
  return (
    <div className="rounded-md border border-line bg-surface px-3 py-2 text-sm">
      <p className="text-fg">
        <strong>{d.headline}</strong>
        <span className="text-muted">
          {" "}
          · {whoDecided(d.by, me)}
          {d.at ? `, ${when(d.at)}` : ""}
        </span>
      </p>
      {d.note && <p className="mt-0.5 break-words text-muted">“{d.note}”</p>}
    </div>
  );
}
