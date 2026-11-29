import { useState } from "react";
import { Link } from "react-router-dom";
import { createWorkOrder, getInventory, proposeWorkOrder } from "../lib/api";
import { PageHeader } from "../components/PageHeader";
import { ErrorNotice } from "../components/ErrorNotice";

export function Actions() {
  const [part, setPart] = useState("");
  const [machine, setMachine] = useState("");
  const [assignee, setAssignee] = useState("");
  const [due, setDue] = useState("today");
  const [description, setDescription] = useState("");
  const [stock, setStock] = useState<Record<string, unknown> | null>(null);
  const [proposal, setProposal] = useState<{ id?: string; read_back?: string } | null>(null);
  const [wo, setWo] = useState<Record<string, unknown> | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function checkStock() {
    if (!part.trim()) {
      setError("Enter a part code first");
      return;
    }
    setBusy(true);
    setError(null);
    try {
      setStock(await getInventory(part.trim()));
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }

  async function propose() {
    if (!machine.trim()) {
      setError("Enter a machine code first");
      return;
    }
    setBusy(true);
    setError(null);
    setWo(null);
    try {
      const result = await proposeWorkOrder({
        machine_code: machine.trim(),
        assignee: assignee.trim() || "unassigned",
        due: due.trim() || "today",
        description: description.trim() || undefined,
      });
      const p = (result as { proposal?: { id?: string }; read_back?: string }).proposal;
      setProposal({
        id: p?.id,
        read_back: (result as { read_back?: string }).read_back,
      });
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }

  async function raiseWO() {
    if (!proposal?.id) {
      setError("Propose a work order first — confirm requires proposal_id");
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const result = await createWorkOrder({
        confirm: true,
        proposal_id: proposal.id,
        idempotency_key: `ui-${Date.now()}`,
      });
      setWo(result);
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-5">
      <PageHeader
        crumbs={[{ label: "Console", to: "/app" }, { label: "Actions" }]}
        title="Actions"
        description="Inventory reads are free. Work orders require propose → explicit confirm with proposal_id."
        actions={
          <Link to="/app/ask" className="pressable rounded-xl border border-line bg-surface px-4 py-2.5 text-sm font-semibold">
            ← Ask
          </Link>
        }
      />

      <p className="rounded-xl border border-warn/25 bg-warn/10 px-4 py-3 text-sm text-warn">
        Confirm-first: propose creates a preview only; confirm sends <code>proposal_id</code> +{" "}
        <code>confirm: true</code> through the actions adapter (same gate as voice).
      </p>

      <section className="grid gap-4 md:grid-cols-2">
        <div className="rounded-xl border border-line bg-surface p-4">
          <h2 className="font-display text-lg text-fg">Inventory</h2>
          <div className="mt-3 flex gap-2">
            <input
              value={part}
              onChange={(e) => setPart(e.target.value)}
              placeholder="Part code"
              className="rounded-xl flex-1 border border-fg/10 bg-sunken px-3 py-2 text-fg outline-none focus:border-blue"
            />
            <button
              disabled={busy}
              onClick={checkStock}
              className="pressable rounded-xl bg-blue px-3 py-2 text-sm font-semibold text-on-accent hover:bg-blue-soft disabled:opacity-40"
            >
              Check
            </button>
          </div>
          {stock && (
            <pre className="mt-3 overflow-auto rounded-md bg-sunken p-3 font-mono text-xs text-fg">
              {JSON.stringify(stock, null, 2)}
            </pre>
          )}
        </div>

        <div className="rounded-xl border border-line bg-surface space-y-3 p-4">
          <h2 className="font-display text-lg text-fg">Work order</h2>
          <label className="block text-xs text-subtle">
            Machine
            <input
              value={machine}
              onChange={(e) => setMachine(e.target.value)}
              placeholder="Machine code"
              className="rounded-xl mt-1 w-full border border-fg/10 bg-sunken px-3 py-2 text-fg"
            />
          </label>
          <label className="block text-xs text-subtle">
            Assignee
            <input
              value={assignee}
              onChange={(e) => setAssignee(e.target.value)}
              placeholder="Assignee"
              className="rounded-xl mt-1 w-full border border-fg/10 bg-sunken px-3 py-2 text-fg"
            />
          </label>
          <label className="block text-xs text-subtle">
            Due
            <input
              value={due}
              onChange={(e) => setDue(e.target.value)}
              className="rounded-xl mt-1 w-full border border-fg/10 bg-sunken px-3 py-2 text-fg"
            />
          </label>
          <label className="block text-xs text-subtle">
            Description
            <input
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="Optional"
              className="rounded-xl mt-1 w-full border border-fg/10 bg-sunken px-3 py-2 text-fg"
            />
          </label>
          <div className="flex flex-wrap gap-2">
            <button
              disabled={busy}
              onClick={propose}
              className="pressable rounded-xl border border-fg/15 bg-fg/5 px-3 py-2 text-sm font-semibold text-fg hover:bg-fg/10 disabled:opacity-40"
            >
              1. Propose
            </button>
            <button
              disabled={busy || !proposal?.id}
              onClick={raiseWO}
              className="pressable rounded-xl border border-warn/40 bg-warn/15 px-3 py-2 text-sm font-semibold text-warn hover:bg-warn/25 disabled:opacity-40"
            >
              2. Confirm &amp; create
            </button>
          </div>
          {proposal?.read_back && <p className="text-sm text-fg">{proposal.read_back}</p>}
          {proposal?.id && <p className="font-mono text-xs text-subtle">proposal_id: {proposal.id}</p>}
          {wo && (
            <pre className="overflow-auto rounded-md bg-sunken p-3 font-mono text-xs text-fg">
              {JSON.stringify(wo, null, 2)}
            </pre>
          )}
        </div>
      </section>

      {error && <ErrorNotice error={error} />}
    </div>
  );
}
