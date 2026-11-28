import { useState } from "react";
import { Link } from "react-router-dom";
import { createWorkOrder, getInventory, proposeWorkOrder } from "../lib/api";
import { PageHeader } from "../components/PageHeader";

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
          <Link to="/home" className="pressable curve-md material px-4 py-2.5 text-[13px] font-semibold">
            ← Assistant
          </Link>
        }
      />

      <p className="curve-lg border border-amber-400/25 bg-amber-500/10 px-4 py-3 text-[13px] text-amber-100">
        Confirm-first: propose creates a preview only; confirm sends <code>proposal_id</code> +{" "}
        <code>confirm: true</code> through the actions adapter (same gate as voice).
      </p>

      <section className="grid gap-4 md:grid-cols-2">
        <div className="curve-lg material-elevated p-4">
          <h2 className="font-display text-lg text-white">Inventory</h2>
          <div className="mt-3 flex gap-2">
            <input
              value={part}
              onChange={(e) => setPart(e.target.value)}
              placeholder="Part code"
              className="curve-md flex-1 border border-white/10 bg-black/30 px-3 py-2 text-white outline-none focus:border-blue"
            />
            <button
              disabled={busy}
              onClick={checkStock}
              className="pressable curve-md bg-blue px-3 py-2 text-sm font-semibold text-white hover:bg-blue-soft disabled:opacity-40"
            >
              Check
            </button>
          </div>
          {stock && (
            <pre className="mt-3 overflow-auto rounded-lg bg-black/30 p-3 font-mono text-xs text-steel-100">
              {JSON.stringify(stock, null, 2)}
            </pre>
          )}
        </div>

        <div className="curve-lg material-elevated space-y-3 p-4">
          <h2 className="font-display text-lg text-white">Work order</h2>
          <label className="block text-[12px] text-white/50">
            Machine
            <input
              value={machine}
              onChange={(e) => setMachine(e.target.value)}
              placeholder="Machine code"
              className="curve-md mt-1 w-full border border-white/10 bg-black/30 px-3 py-2 text-white"
            />
          </label>
          <label className="block text-[12px] text-white/50">
            Assignee
            <input
              value={assignee}
              onChange={(e) => setAssignee(e.target.value)}
              placeholder="Assignee"
              className="curve-md mt-1 w-full border border-white/10 bg-black/30 px-3 py-2 text-white"
            />
          </label>
          <label className="block text-[12px] text-white/50">
            Due
            <input
              value={due}
              onChange={(e) => setDue(e.target.value)}
              className="curve-md mt-1 w-full border border-white/10 bg-black/30 px-3 py-2 text-white"
            />
          </label>
          <label className="block text-[12px] text-white/50">
            Description
            <input
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="Optional"
              className="curve-md mt-1 w-full border border-white/10 bg-black/30 px-3 py-2 text-white"
            />
          </label>
          <div className="flex flex-wrap gap-2">
            <button
              disabled={busy}
              onClick={propose}
              className="pressable curve-md border border-white/15 bg-white/5 px-3 py-2 text-sm font-semibold text-white hover:bg-white/10 disabled:opacity-40"
            >
              1. Propose
            </button>
            <button
              disabled={busy || !proposal?.id}
              onClick={raiseWO}
              className="pressable curve-md border border-amber-400/40 bg-amber-500/15 px-3 py-2 text-sm font-semibold text-amber-100 hover:bg-amber-500/25 disabled:opacity-40"
            >
              2. Confirm &amp; create
            </button>
          </div>
          {proposal?.read_back && <p className="text-sm text-steel-200">{proposal.read_back}</p>}
          {proposal?.id && <p className="font-mono text-xs text-steel-400">proposal_id: {proposal.id}</p>}
          {wo && (
            <pre className="overflow-auto rounded-lg bg-black/30 p-3 font-mono text-xs text-steel-100">
              {JSON.stringify(wo, null, 2)}
            </pre>
          )}
        </div>
      </section>

      {error && <pre className="text-sm text-red-400">{error}</pre>}
    </div>
  );
}
