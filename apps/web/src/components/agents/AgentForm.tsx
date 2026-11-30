import { useState, type FormEvent } from "react";
import { INSTRUCTIONS_LIMIT, validateInput, writesData, type AgentInput, type AgentOptions } from "../../lib/agents";
import type { GraphInfo } from "../../lib/graphs";
import { Button, cx } from "../ui";
import { ErrorNotice } from "../ErrorNotice";

const FIELD = "touch mt-1 w-full rounded-md border border-line bg-surface px-3 text-sm text-fg placeholder:text-subtle";

type Props = {
  initial: AgentInput;
  options: AgentOptions;
  graphs: GraphInfo[];
  submitLabel: string;
  onSubmit: (input: AgentInput, publish: boolean) => Promise<void>;
  onCancel: () => void;
};

/** The agent builder: what it is called, how it should behave, what it may do, which model it uses. */
export function AgentForm({ initial, options, graphs, submitLabel, onSubmit, onCancel }: Props) {
  const [v, setV] = useState<AgentInput>(initial);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const set = <K extends keyof AgentInput>(k: K, val: AgentInput[K]) => setV((p) => ({ ...p, [k]: val }));
  const toggle = (id: string) => set("tools", v.tools.includes(id) ? v.tools.filter((t) => t !== id) : [...v.tools, id]);

  async function submit(e: FormEvent, publish: boolean) {
    e.preventDefault();
    const problem = validateInput(v);
    if (problem) return setError(problem);
    setBusy(true);
    setError(null);
    try {
      await onSubmit({ ...v, name: v.name.trim() }, publish);
    } catch (err) {
      setError(String(err instanceof Error ? err.message : err));
      setBusy(false);
    }
  }

  return (
    <form onSubmit={(e) => void submit(e, false)} className="space-y-4 p-4">
      <label className="block text-sm text-muted">
        Name
        <input required minLength={2} maxLength={60} value={v.name} onChange={(e) => set("name", e.target.value)} placeholder="Maintenance advisor" className={FIELD} />
      </label>
      <label className="block text-sm text-muted">
        What it is for
        <input maxLength={200} value={v.description} onChange={(e) => set("description", e.target.value)} placeholder="Helps technicians fix machine faults" className={FIELD} />
      </label>
      <label className="block text-sm text-muted">
        Instructions
        <textarea rows={7} maxLength={INSTRUCTIONS_LIMIT} value={v.instructions} onChange={(e) => set("instructions", e.target.value)} className={cx(FIELD, "py-2")} />
        <span className="mt-1 flex justify-between text-xs text-subtle">
          <span>Shapes how it answers (spoken replies and Gemini). It cannot loosen the safety rules: answers still come from the graph and actions still need confirmation.</span>
          <span className="tabular-nums">{v.instructions.length}/{INSTRUCTIONS_LIMIT}</span>
        </span>
      </label>

      <fieldset>
        <legend className="text-sm font-semibold text-fg">What it can do</legend>
        <ul className="mt-2 space-y-2">
          {options.tools.map((t) => (
            <li key={t.id}>
              <label className="flex cursor-pointer items-start gap-3 rounded-md border border-line p-3 hover:bg-fg/[0.03]">
                <input type="checkbox" className="mt-1" checked={v.tools.includes(t.id)} onChange={() => toggle(t.id)} />
                <span className="min-w-0 flex-1">
                  <span className="block text-sm font-medium text-fg">{t.label}</span>
                  <span className="block text-xs text-muted">{t.description}</span>
                </span>
              </label>
            </li>
          ))}
        </ul>
        {writesData(v.tools, options.tools) && <p className="mt-2 text-xs text-muted">This agent can change data. Every change still needs a person to confirm it.</p>}
      </fieldset>

      <div className="grid gap-3 sm:grid-cols-2">
        <label className="block text-sm text-muted">
          Graph it works on
          <select value={v.graph_id} onChange={(e) => set("graph_id", e.target.value)} className={FIELD}>
            {graphs.map((g) => (
              <option key={g.id} value={g.id}>
                {g.name}
              </option>
            ))}
          </select>
        </label>
        <label className="block text-sm text-muted">
          Text model
          <select value={v.text_model} onChange={(e) => set("text_model", e.target.value)} className={FIELD}>
            <option value="">Service default</option>
            {options.text_models.map((m) => (
              <option key={m}>{m}</option>
            ))}
          </select>
        </label>
        <label className="block text-sm text-muted sm:col-span-2">
          Voice model
          <select value={v.live_model} onChange={(e) => set("live_model", e.target.value)} className={FIELD}>
            <option value="">Service default</option>
            {options.live_models.map((m) => (
              <option key={m}>{m}</option>
            ))}
          </select>
        </label>
      </div>

      {error && <ErrorNotice error={error} />}
      <div className="flex flex-wrap gap-2 pt-1">
        <Button type="submit" variant="primary" disabled={busy}>
          {busy ? "Saving…" : submitLabel}
        </Button>
        <Button disabled={busy} onClick={(e) => void submit(e, true)}>
          Save and publish
        </Button>
        <Button variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
      </div>
    </form>
  );
}
