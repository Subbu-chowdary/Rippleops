import { motion, useReducedMotion } from "motion/react";
import { AlertTriangle, Check, ClipboardCheck, Clock, Plus, Search, type LucideIcon } from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { createWorkOrder, getInventory, listProposals, proposeWorkOrder, type ProposalPage, type ProposalRow } from "../lib/api";
import { describeStatus, narrowing, NO_FILTERS, type ActivityFilter, type ActivityFilters } from "../lib/activity";
import { PageHeader } from "../components/PageHeader";
import { ErrorNotice } from "../components/ErrorNotice";
import { Button, Card, EmptyState, Sheet, Skeleton, StatusChip, cx } from "../components/ui";

const FILTERS: { id: ActivityFilter; label: string }[] = [
  { id: "all", label: "All" },
  { id: "awaiting", label: "Awaiting" },
  { id: "done", label: "Created" },
  { id: "attention", label: "Needs attention" },
];

function when(iso?: string): string {
  if (!iso) return "";
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? "" : d.toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
}

const PAGE = 25;
const SELECT = "touch rounded-md border border-line bg-surface px-2 text-sm text-fg";

/** Work orders the agent proposed or created, searchable and filterable on the server, with a way to raise one by hand. */
export function Actions() {
  const [filters, setFilters] = useState<ActivityFilters>(NO_FILTERS);
  const [term, setTerm] = useState("");
  const [rows, setRows] = useState<ProposalRow[] | null>(null);
  const [page, setPage] = useState<Pick<ProposalPage, "total" | "counts" | "machines" | "assignees" | "next_before"> | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loadingMore, setLoadingMore] = useState(false);
  const [open, setOpen] = useState<ProposalRow | null>(null);
  const [creating, setCreating] = useState(false);

  // The search box waits for a pause in typing before asking the server.
  useEffect(() => {
    const t = setTimeout(() => setFilters((f) => (f.q === term ? f : { ...f, q: term })), 250);
    return () => clearTimeout(t);
  }, [term]);

  const query = useMemo(() => ({ q: filters.q.trim(), group: filters.group, machine: filters.machine, assignee: filters.assignee, from: filters.from, to: filters.to, limit: PAGE }), [filters]);

  const load = useCallback(async () => {
    try {
      const r = await listProposals(query);
      setRows(r.proposals);
      setPage(r);
      setError(null);
    } catch (e) {
      setError(String((e as Error).message ?? e));
      setRows((x) => x ?? []);
    }
  }, [query]);
  useEffect(() => {
    void load();
  }, [load]);

  async function more() {
    if (!page?.next_before) return;
    setLoadingMore(true);
    try {
      const r = await listProposals({ ...query, before: page.next_before });
      setRows((x) => [...(x ?? []), ...r.proposals]);
      setPage(r);
    } catch (e) {
      setError(String((e as Error).message ?? e));
    } finally {
      setLoadingMore(false);
    }
  }

  const set = (patch: Partial<ActivityFilters>) => setFilters((f) => ({ ...f, ...patch }));
  const counts = page?.counts ?? { all: 0, awaiting: 0, done: 0, attention: 0 };
  const narrowed = narrowing(filters);
  const nothingYet = rows !== null && rows.length === 0 && narrowed === 0 && filters.group === "all";

  return (
    <div className="space-y-5">
      <PageHeader
        title="Activity"
        description="Every work order the agent proposed, with its outcome. Nothing is written until someone confirms it."
        actions={
          <Button variant="primary" onClick={() => setCreating(true)}>
            <Plus aria-hidden size={16} /> New work order
          </Button>
        }
      />

      {!nothingYet && (
        <div className="space-y-3">
          <div className="flex flex-wrap items-center gap-3">
            <div role="group" aria-label="Filter by status" className="flex flex-wrap gap-1.5">
              {FILTERS.map((f) => (
                <button
                  key={f.id}
                  type="button"
                  aria-pressed={filters.group === f.id}
                  onClick={() => set({ group: f.id })}
                  className={cx("pressable touch rounded-md px-3 text-sm", filters.group === f.id ? "bg-fg/[0.07] font-semibold text-fg" : "text-muted hover:bg-fg/[0.04] hover:text-fg")}
                >
                  {f.label} <span className="ml-1 tabular-nums text-subtle">{counts[f.id]}</span>
                </button>
              ))}
            </div>
            <label className="relative ml-auto block w-full sm:w-72">
              <span className="sr-only">Search activity</span>
              <Search aria-hidden size={16} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-subtle" />
              <input value={term} onChange={(e) => setTerm(e.target.value)} placeholder="Search machine, person, id" className="touch w-full rounded-md border border-line bg-surface pl-9 pr-3 text-sm text-fg placeholder:text-subtle" />
            </label>
          </div>
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2 text-sm text-muted">
            <label className="flex items-center gap-2">
              Machine
              <select value={filters.machine} onChange={(e) => set({ machine: e.target.value })} className={SELECT}>
                <option value="">Any</option>
                {(page?.machines ?? []).map((m) => (
                  <option key={m}>{m}</option>
                ))}
              </select>
            </label>
            <label className="flex items-center gap-2">
              Assigned to
              <select value={filters.assignee} onChange={(e) => set({ assignee: e.target.value })} className={SELECT}>
                <option value="">Anyone</option>
                {(page?.assignees ?? []).map((a) => (
                  <option key={a}>{a}</option>
                ))}
              </select>
            </label>
            <label className="flex items-center gap-2">
              From
              <input type="date" value={filters.from} max={filters.to || undefined} onChange={(e) => set({ from: e.target.value })} className={SELECT} />
            </label>
            <label className="flex items-center gap-2">
              To
              <input type="date" value={filters.to} min={filters.from || undefined} onChange={(e) => set({ to: e.target.value })} className={SELECT} />
            </label>
            {narrowed > 0 && (
              <Button variant="ghost" onClick={() => { setTerm(""); setFilters({ ...NO_FILTERS, group: filters.group }); }}>
                Clear filters
              </Button>
            )}
          </div>
        </div>
      )}

      {error && <ErrorNotice error={error} onRetry={() => void load()} />}

      {rows === null ? (
        <Card className="space-y-2">
          <Skeleton className="h-8 w-full" />
          <Skeleton className="h-8 w-full" />
        </Card>
      ) : rows.length === 0 ? (
        nothingYet ? (
          <EmptyState title="No work orders yet" description="Ask the agent to create one, or raise one here. They show up with their outcome." action={<Link to="/app/ask" className="pressable touch inline-flex items-center rounded-full bg-primary px-4 text-sm font-semibold text-on-primary">Ask the agent</Link>} />
        ) : (
          <EmptyState title="Nothing matches" description="No work order fits these filters. Widen the dates, or clear the filters." />
        )
      ) : (
        <>
          <p role="status" className="text-sm text-muted">
            Showing {rows.length} of {page?.total ?? rows.length}
          </p>
          <Timeline rows={rows} onOpen={setOpen} />
          {page?.next_before && (
            <div className="flex justify-center">
              <Button disabled={loadingMore} onClick={() => void more()}>
                {loadingMore ? "Loading…" : "Show older"}
              </Button>
            </div>
          )}
        </>
      )}

      <Sheet open={!!open} onClose={() => setOpen(null)} title="Work order" side="right">
        {open && <ProposalDetails row={open} />}
      </Sheet>
      <Sheet open={creating} onClose={() => setCreating(false)} title="New work order" side="right">
        <NewWorkOrder onDone={() => { setCreating(false); void load(); }} />
      </Sheet>
    </div>
  );
}

function ProposalDetails({ row }: { row: ProposalRow }) {
  const s = describeStatus(row);
  const fields: [string, string | undefined][] = [
    ["Machine", row.machine_code],
    ["Assigned to", row.assignee],
    ["Due", row.due],
    ["Task", row.description],
    ["Created", when(row.created_at)],
    ["Work order", row.external_id],
  ];
  return (
    <div className="space-y-4 p-4">
      <StatusChip tone={s.tone} dot>
        {s.label}
      </StatusChip>
      <dl className="divide-y divide-line rounded-md border border-line text-sm">
        {fields.filter(([, v]) => v).map(([k, v]) => (
          <div key={k} className="grid grid-cols-[110px_minmax(0,1fr)] gap-2 px-3 py-2">
            <dt className="text-muted">{k}</dt>
            <dd className="break-words text-fg">{v}</dd>
          </div>
        ))}
      </dl>
      {row.last_error && <p role="alert" className="rounded-md border border-danger/40 bg-danger/10 p-3 text-sm text-danger break-words">{row.last_error}</p>}
      <p className="font-mono text-xs text-subtle">{row.id}</p>
    </div>
  );
}

/** Raise a work order by hand. It goes through the same propose, then confirm, gate as the agent. */
function NewWorkOrder({ onDone }: { onDone: () => void }) {
  const [machine, setMachine] = useState("");
  const [assignee, setAssignee] = useState("");
  const [due, setDue] = useState("today");
  const [description, setDescription] = useState("");
  const [part, setPart] = useState("");
  const [stock, setStock] = useState<Record<string, unknown> | null>(null);
  const [proposal, setProposal] = useState<{ id?: string; read_back?: string } | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function run<T>(fn: () => Promise<T>): Promise<T | undefined> {
    setBusy(true);
    setError(null);
    try {
      return await fn();
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }
  const input = "touch mt-1 w-full rounded-md border border-line bg-surface px-3 text-sm text-fg placeholder:text-subtle";

  return (
    <div className="space-y-5 p-4">
      <p className="rounded-md border border-warn/40 bg-warn/10 p-3 text-sm text-fg">Proposing only shows a preview. The work order is written when you confirm it.</p>
      <section aria-label="Check stock" className="space-y-2">
        <h3 className="text-sm font-semibold text-fg">Check stock first (optional)</h3>
        <div className="flex gap-2">
          <label className="min-w-0 flex-1 text-sm text-muted">
            <span className="sr-only">Part code</span>
            <input value={part} onChange={(e) => setPart(e.target.value)} placeholder="Part code" className={input} />
          </label>
          <Button disabled={busy || !part.trim()} onClick={() => void run(async () => setStock(await getInventory(part.trim())))} className="mt-1">
            Check
          </Button>
        </div>
        {stock && <pre className="overflow-auto rounded-md bg-sunken p-3 font-mono text-xs text-fg">{JSON.stringify(stock, null, 2)}</pre>}
      </section>
      <form
        className="space-y-3"
        onSubmit={(e) => {
          e.preventDefault();
          void run(async () => {
            const result = (await proposeWorkOrder({ machine_code: machine.trim(), assignee: assignee.trim() || "unassigned", due: due.trim() || "today", description: description.trim() || undefined })) as { proposal?: { id?: string }; read_back?: string };
            setProposal({ id: result.proposal?.id, read_back: result.read_back });
          });
        }}
      >
        <label className="block text-sm text-muted">
          Machine
          <input required value={machine} onChange={(e) => setMachine(e.target.value)} placeholder="LINE3-COMP" className={input} />
        </label>
        <label className="block text-sm text-muted">
          Assigned to
          <input value={assignee} onChange={(e) => setAssignee(e.target.value)} placeholder="Ravi" className={input} />
        </label>
        <label className="block text-sm text-muted">
          Due
          <input value={due} onChange={(e) => setDue(e.target.value)} className={input} />
        </label>
        <label className="block text-sm text-muted">
          Task
          <input value={description} onChange={(e) => setDescription(e.target.value)} placeholder="Replace the discharge valve seal" className={input} />
        </label>
        <Button type="submit" variant="secondary" disabled={busy || !machine.trim()}>
          1. Preview
        </Button>
      </form>
      {proposal?.id && (
        <section aria-label="Confirm" className="space-y-3 rounded-md border border-line p-3">
          <p className="text-sm text-fg">{proposal.read_back}</p>
          <Button
            variant="primary"
            size="lg"
            disabled={busy}
            onClick={() => void run(async () => { await createWorkOrder({ confirm: true, proposal_id: proposal.id, idempotency_key: `ui-${Date.now()}` }); onDone(); })}
          >
            2. Confirm and create
          </Button>
        </section>
      )}
      {error && <ErrorNotice error={error} />}
    </div>
  );
}

const NODE: Record<string, { icon: LucideIcon; ring: string; bar: string }> = {
  ok: { icon: Check, ring: "bg-ok/15 text-ok", bar: "border-ok" },
  info: { icon: Clock, ring: "bg-blue/10 text-blue-soft", bar: "border-blue" },
  neutral: { icon: ClipboardCheck, ring: "bg-blue/10 text-blue-soft", bar: "border-blue" },
  warn: { icon: AlertTriangle, ring: "bg-warn/15 text-warn", bar: "border-warn" },
  danger: { icon: AlertTriangle, ring: "bg-danger/10 text-danger", bar: "border-danger" },
};

function dayOf(iso?: string): string {
  const d = iso ? new Date(iso) : null;
  return d && !Number.isNaN(d.getTime()) ? d.toLocaleDateString(undefined, { weekday: "short", day: "numeric", month: "short", year: "numeric" }) : "Earlier";
}

function timeOf(iso?: string): string {
  const d = iso ? new Date(iso) : null;
  return d && !Number.isNaN(d.getTime()) ? d.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" }) : "";
}

/**
 * What happened, as a timeline grouped by day: each work order is a node, and its outcome hangs under it with a
 * coloured bar (green created, blue waiting, red needs attention). A row opens the details.
 */
function Timeline({ rows, onOpen }: { rows: ProposalRow[]; onOpen: (r: ProposalRow) => void }) {
  // Entries arrive in order (after React Bits' Animated List); reduced motion shows them at once.
  const reduce = useReducedMotion();
  const groups: { day: string; items: ProposalRow[] }[] = [];
  for (const r of rows) {
    const d = dayOf(r.created_at);
    if (groups.at(-1)?.day !== d) groups.push({ day: d, items: [] });
    groups.at(-1)!.items.push(r);
  }
  return (
    <div aria-label="Work orders" role="list" className="space-y-6">
      {groups.map((g) => (
        <section key={g.day} aria-label={g.day} role="listitem" className="space-y-3">
          <h2 className="text-sm font-semibold text-muted">{g.day}</h2>
          <ol className="relative space-y-4 border-l border-line pl-7">
            {g.items.map((r, i) => {
              const st = describeStatus(r);
              const n = NODE[st.tone] ?? NODE.neutral;
              const Icon = n.icon;
              return (
                <motion.li
                  key={r.id}
                  className="relative"
                  initial={reduce ? false : { opacity: 0, x: -6 }}
                  animate={{ opacity: 1, x: 0 }}
                  transition={{ duration: 0.22, delay: reduce ? 0 : Math.min(i, 8) * 0.04, ease: [0.2, 0, 0, 1] }}
                >
                  <span aria-hidden className={cx("absolute -left-[45px] top-0 flex h-8 w-8 items-center justify-center rounded-full ring-4 ring-canvas", n.ring)}>
                    <Icon size={15} />
                  </span>
                  <button type="button" onClick={() => onOpen(r)} className="pressable w-full space-y-2 rounded-lg text-left hover:bg-fg/[0.03]">
                    <span className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5">
                      <span className="font-mono text-xs tabular-nums text-subtle">{timeOf(r.created_at)}</span>
                      <span className="text-sm font-semibold text-fg">{r.machine_code}</span>
                      <span className="text-sm text-muted">{r.description}</span>
                      {r.assignee && <span className="text-xs text-subtle">for {r.assignee}</span>}
                    </span>
                    <span className={cx("flex items-center gap-2 border-l-2 bg-sunken px-3 py-2 text-sm", n.bar)}>
                      <span className="font-medium text-fg">{st.label}</span>
                      {r.external_id && <span className="font-mono text-xs text-subtle">{r.external_id}</span>}
                      {r.last_error && <span className="truncate text-xs text-danger">{r.last_error}</span>}
                    </span>
                  </button>
                </motion.li>
              );
            })}
          </ol>
        </section>
      ))}
    </div>
  );
}
