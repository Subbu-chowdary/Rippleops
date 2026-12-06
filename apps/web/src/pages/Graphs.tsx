import { Plus } from "lucide-react";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { adminListUsers } from "../lib/api";
import { useAuth } from "../lib/auth";
import { useGraph } from "../lib/graphContext";
import { createGraph, deleteGraph, listMembers, removeMember, setMember, type GraphInfo, type GraphMember, type GraphRole } from "../lib/graphs";
import { PageHeader } from "../components/PageHeader";
import { ErrorNotice } from "../components/ErrorNotice";
import { Button, Card, DataTable, EmptyState, Sheet, StatusChip } from "../components/ui";

const ROLE_LABEL: Record<GraphRole, string> = { viewer: "Can read", editor: "Can edit", admin: "Admin" };
const INPUT = "touch mt-1 w-full rounded-md border border-line bg-surface px-3 text-sm text-fg placeholder:text-subtle";

function when(iso?: string): string {
  if (!iso) return "—";
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? "—" : d.toLocaleDateString(undefined, { year: "numeric", month: "short", day: "numeric" });
}

/** The organisation's graphs: who can open each, and a way to make and remove them. */
export function Graphs() {
  const { can } = useAuth();
  const isAdmin = can("graphs_manage");
  const { graphs, current, select, reload, loading } = useGraph();
  const [openId, setOpenId] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const open = graphs.find((g) => g.id === openId) ?? null;

  return (
    <div className="space-y-5">
      <PageHeader
        title="Graphs"
        description="Each graph is a separate body of knowledge. Everything you see, ask and sync applies to the graph you have selected."
        actions={
          isAdmin ? (
            <Button variant="primary" onClick={() => setCreating(true)}>
              <Plus aria-hidden size={16} /> New graph
            </Button>
          ) : undefined
        }
      />
      <Card padded={false} className="overflow-hidden">
        <DataTable
          caption="Graphs"
          rows={graphs}
          rowKey={(g) => g.id}
          onRowClick={(g) => setOpenId(g.id)}
          empty={<EmptyState title={loading ? "Loading graphs" : "No graphs"} />}
          columns={[
            {
              key: "name",
              label: "Graph",
              render: (g) => (
                <button type="button" onClick={(e) => { e.stopPropagation(); setOpenId(g.id); }} className="text-left">
                  <span className="block font-medium text-fg hover:underline">{g.name}</span>
                  <span className="block text-xs text-subtle">{g.is_default ? "Whole organisation" : g.description || "No description"}</span>
                </button>
              ),
            },
            { key: "role", label: "Your access", render: (g) => <StatusChip tone={g.role === "viewer" ? "neutral" : "info"}>{ROLE_LABEL[g.role]}</StatusChip> },
            { key: "selected", label: "Selected", render: (g) => (g.id === current.id ? <StatusChip tone="ok" dot>In use</StatusChip> : <span className="text-subtle">—</span>) },
            { key: "created_at", label: "Created", render: (g) => <span className="text-muted">{g.is_default ? "—" : when(g.created_at)}</span> },
          ]}
        />
      </Card>
      <p className="text-sm text-muted">
        Graphs keep their own sources, answers and history. Deleting a graph hides it; its data is kept on the server so a mistake can be undone by an operator.
      </p>

      <Sheet open={creating} onClose={() => setCreating(false)} title="New graph" side="right">
        <CreateGraph
          onCreated={async (g) => {
            setCreating(false);
            await reload();
            select(g.id);
          }}
        />
      </Sheet>
      <Sheet open={!!open} onClose={() => setOpenId(null)} title={open?.name ?? "Graph"} side="right">
        {open && (
          <GraphDetails
            graph={open}
            inUse={open.id === current.id}
            isOrgAdmin={isAdmin}
            onUse={() => {
              select(open.id);
              setOpenId(null);
            }}
            onDeleted={async () => {
              setOpenId(null);
              await reload();
            }}
          />
        )}
      </Sheet>
    </div>
  );
}

function CreateGraph({ onCreated }: { onCreated: (g: GraphInfo) => Promise<void> }) {
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await onCreated(await createGraph(name.trim(), description.trim()));
    } catch (err) {
      setError(String(err instanceof Error ? err.message : err));
      setBusy(false);
    }
  }
  return (
    <form onSubmit={submit} className="space-y-3 p-4">
      <label className="block text-sm text-muted">
        Name
        <input required minLength={2} maxLength={60} value={name} onChange={(e) => setName(e.target.value)} placeholder="Engineering knowledge" className={INPUT} />
      </label>
      <label className="block text-sm text-muted">
        Description (optional)
        <textarea maxLength={300} rows={3} value={description} onChange={(e) => setDescription(e.target.value)} className={`${INPUT} py-2`} />
      </label>
      <p className="text-sm text-muted">The new graph starts empty. Select it, then connect a source and sync to fill it. Only people you add can open it.</p>
      {error && <ErrorNotice error={error} />}
      <Button type="submit" variant="primary" disabled={busy || name.trim().length < 2}>
        {busy ? "Creating…" : "Create graph"}
      </Button>
    </form>
  );
}

function GraphDetails({ graph, inUse, isOrgAdmin, onUse, onDeleted }: { graph: GraphInfo; inUse: boolean; isOrgAdmin: boolean; onUse: () => void; onDeleted: () => Promise<void> }) {
  const manage = graph.role === "admin" && !graph.is_default;
  const [members, setMembers] = useState<GraphMember[] | null>(null);
  const [people, setPeople] = useState<{ id: string; email: string; name: string }[]>([]);
  const [pick, setPick] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [confirm, setConfirm] = useState(false);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    if (!manage) return;
    try {
      setMembers(await listMembers(graph.id));
      if (isOrgAdmin) setPeople(((await adminListUsers()) as { users?: { id: string; email: string; name: string }[] }).users ?? []);
    } catch (e) {
      setError(String(e instanceof Error ? e.message : e));
    }
  }, [graph.id, manage, isOrgAdmin]);
  useEffect(() => {
    void load();
  }, [load]);

  async function act(fn: () => Promise<void>) {
    setBusy(true);
    setError(null);
    try {
      await fn();
      await load();
    } catch (e) {
      setError(String(e instanceof Error ? e.message : e));
    } finally {
      setBusy(false);
    }
  }
  const candidates = people.filter((p) => !members?.some((m) => m.user_id === p.id));

  return (
    <div className="space-y-5 p-4">
      <div className="flex flex-wrap items-center gap-2">
        <StatusChip tone="info">{ROLE_LABEL[graph.role]}</StatusChip>
        {inUse && <StatusChip tone="ok" dot>In use</StatusChip>}
      </div>
      <p className="text-sm text-muted">{graph.is_default ? "The organisation's original graph. Everyone in the organisation can read it." : graph.description || "No description."}</p>
      <Button variant="primary" disabled={inUse} onClick={onUse}>
        {inUse ? "Already selected" : "Use this graph"}
      </Button>

      {manage && (
        <section aria-label="Members" className="space-y-3">
          <h3 className="text-sm font-semibold text-fg">People with access</h3>
          {members === null ? (
            <p className="text-sm text-muted">Loading…</p>
          ) : (
            <ul className="divide-y divide-line rounded-md border border-line">
              {members.map((m) => (
                <li key={m.user_id} className="flex flex-wrap items-center gap-2 px-3 py-2 text-sm">
                  <span className="min-w-0 flex-1">
                    <span className="block truncate font-medium text-fg">{m.name || m.email}</span>
                    <span className="block truncate text-xs text-subtle">{m.email}</span>
                  </span>
                  <label className="sr-only" htmlFor={`role-${m.user_id}`}>
                    Role for {m.email}
                  </label>
                  <select id={`role-${m.user_id}`} value={m.role} disabled={busy} onChange={(e) => void act(() => setMember(graph.id, m.user_id, e.target.value as GraphRole))} className="touch rounded-md border border-line bg-surface px-2 text-sm text-fg">
                    {(Object.keys(ROLE_LABEL) as GraphRole[]).map((r) => (
                      <option key={r} value={r}>
                        {ROLE_LABEL[r]}
                      </option>
                    ))}
                  </select>
                  <Button variant="ghost" disabled={busy} onClick={() => void act(() => removeMember(graph.id, m.user_id))} aria-label={`Remove ${m.email}`}>
                    Remove
                  </Button>
                </li>
              ))}
            </ul>
          )}
          {isOrgAdmin ? (
            <div className="flex flex-wrap items-end gap-2">
              <label className="min-w-0 flex-1 text-sm text-muted">
                Add someone
                <select value={pick} onChange={(e) => setPick(e.target.value)} className={INPUT}>
                  <option value="">Choose a person…</option>
                  {candidates.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.name || p.email} ({p.email})
                    </option>
                  ))}
                </select>
              </label>
              <Button
                disabled={!pick || busy}
                onClick={() =>
                  void act(async () => {
                    await setMember(graph.id, pick, "viewer");
                    setPick("");
                  })
                }
              >
                Add as reader
              </Button>
            </div>
          ) : (
            <p className="text-sm text-muted">Ask an organisation admin to add people.</p>
          )}
        </section>
      )}

      {error && <ErrorNotice error={error} />}

      {manage && (
        <section aria-label="Delete" className="space-y-2 border-t border-line pt-4">
          {confirm ? (
            <div className="flex flex-wrap items-center gap-3">
              <p className="text-sm text-fg">Hide this graph from everyone?</p>
              <Button variant="danger" disabled={busy} onClick={() => void act(async () => { await deleteGraph(graph.id); await onDeleted(); })}>
                Yes, delete graph
              </Button>
              <Button variant="ghost" onClick={() => setConfirm(false)}>
                Cancel
              </Button>
            </div>
          ) : (
            <Button variant="danger" onClick={() => setConfirm(true)}>
              Delete graph
            </Button>
          )}
        </section>
      )}
    </div>
  );
}
