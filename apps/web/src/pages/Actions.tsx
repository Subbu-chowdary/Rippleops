import { Plus, Search } from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { createWorkOrder, getInventory, listProposals, proposeWorkOrder, type ProposalRow } from "../lib/api";
import { countByFilter, describeStatus, filterActivity, type ActivityFilter } from "../lib/activity";
import { PageHeader } from "../components/PageHeader";
import { ErrorNotice } from "../components/ErrorNotice";
import { Button, Card, DataTable, EmptyState, Sheet, Skeleton, StatusChip, cx } from "../components/ui";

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

/** Work orders the agent proposed or created, with a way to raise one by hand. */
export function Actions() {
  const [rows, setRows] = useState<ProposalRow[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [filter, setFilter] = useState<ActivityFilter>("all");
  const [term, setTerm] = useState("");
  const [open, setOpen] = useState<ProposalRow | null>(null);
  const [creating, setCreating] = useState(false);

  const load = useCallback(async () => {
    try {
      setRows((await listProposals()).proposals ?? []);
      setError(null);
    } catch (e) {
      setError(String(e));
      setRows((r) => r ?? []);
    }
  }, []);
  useEffect(() => {
    void load();
  }, [load]);

  const counts = useMemo(() => countByFilter(rows ?? []), [rows]);
  const shown = useMemo(() => filterActivity(rows ?? [], filter, term), [rows, filter, term]);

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

      <div className="flex flex-wrap items-center gap-3">
        <div role="group" aria-label="Filter by status" className="flex flex-wrap gap-1.5">
          {FILTERS.map((f) => (
            <button
              key={f.id}
              type="button"
              aria-pressed={filter === f.id}
              onClick={() => setFilter(f.id)}
              className={cx("pressable touch rounded-full border px-3 text-sm", filter === f.id ? "border-blue bg-blue/10 font-semibold text-fg" : "border-line text-muted hover:text-fg")}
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

      {error && <ErrorNotice error={error} onRetry={() => void load()} />}

      <Card padded={false} className="overflow-hidden">
        {rows === null ? (
          <div className="space-y-2 p-4">
            <Skeleton className="h-8 w-full" />
            <Skeleton className="h-8 w-full" />
          </div>
        ) : (
          <DataTable
            caption="Work orders"
            rows={shown}
            rowKey={(r) => r.id}
            onRowClick={setOpen}
            empty={
              rows.length === 0 ? (
                <EmptyState title="No work orders yet" description="Ask the agent to create one, or raise one here. They show up with their outcome." action={<Link to="/app/ask" className="pressable touch inline-flex items-center rounded-md bg-primary px-5 text-sm font-semibold text-on-primary">Open Ask</Link>} />
              ) : (
                <EmptyState title="Nothing matches" description="Try another filter or search." />
              )
            }
            columns={[
              { key: "machine_code", label: "Machine", render: (r) => <span className="font-medium">{r.machine_code}</span> },
              { key: "description", label: "Task" },
              { key: "assignee", label: "Assigned to" },
              { key: "status", label: "Status", render: (r) => { const s = describeStatus(r); return <StatusChip tone={s.tone} dot>{s.label}</StatusChip>; } },
              { key: "created_at", label: "When", render: (r) => <span className="text-muted">{when(r.created_at) || "—"}</span> },
            ]}
          />
        )}
      </Card>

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
