import { ArrowDown, ArrowUp, Plus, Trash2 } from "lucide-react";
import { useId, useState, type FormEvent } from "react";
import { brokenRefs, moveStep, newStep, OPS, proposes, refsBefore, STEP_LIMIT, STEP_TYPES, type Definition, type Step, type StepType } from "../../lib/workflows";
import { ErrorNotice } from "../ErrorNotice";
import { Button, cx } from "../ui";
import { FlowDiagram } from "./FlowDiagram";

const INPUT = "touch mt-1 w-full rounded-md border border-line bg-surface px-3 text-sm text-fg placeholder:text-subtle";
const ORDER: StepType[] = ["search", "stock", "stop_unless", "propose", "result"];

type Props = {
  initial: { name: string; description: string; definition: Definition };
  submitLabel: string;
  onSubmit: (v: { name: string; description: string; definition: Definition }) => Promise<void>;
  onCancel: () => void;
};

/** A text box that can also take a value from an earlier step or an input, so nobody has to type {{ }} by hand. */
function ValueField({ label, value, onChange, refs, placeholder, required, id }: { label: string; value: string; onChange: (v: string) => void; refs: { ref: string; label: string }[]; placeholder?: string; required?: boolean; id: string }) {
  return (
    <div>
      <label htmlFor={id} className="block text-sm text-muted">
        {label}
        {required ? <span aria-hidden> *</span> : null}
      </label>
      <div className="mt-1 flex gap-2">
        <input id={id} required={required} value={value} onChange={(e) => onChange(e.target.value)} placeholder={placeholder} className="touch min-w-0 flex-1 rounded-md border border-line bg-surface px-3 font-mono text-sm text-fg placeholder:text-subtle" />
        {refs.length > 0 && (
          <select aria-label={`Insert a value into ${label}`} value="" onChange={(e) => e.target.value && onChange(`${value}{{${e.target.value}}}`)} className="touch w-36 shrink-0 rounded-md border border-line bg-surface px-2 text-sm text-fg">
            <option value="">Insert…</option>
            {refs.map((r) => (
              <option key={r.ref} value={r.ref}>
                {r.label}
              </option>
            ))}
          </select>
        )}
      </div>
    </div>
  );
}

function StepFields({ step, index, def, onChange }: { step: Step; index: number; def: Definition; onChange: (s: Step) => void }) {
  const uid = useId();
  const refs = refsBefore(def, index);
  const spec = STEP_TYPES[step.type];
  const setParam = (k: string, v: string) => onChange({ ...step, params: { ...step.params, [k]: v } });
  return (
    <div className="space-y-3">
      <label className="block text-sm text-muted">
        Name this step (optional)
        <input value={step.title ?? ""} onChange={(e) => onChange({ ...step, title: e.target.value })} className={INPUT} maxLength={60} />
      </label>
      {spec.params.map((p) => (
        <ValueField key={p.key} id={`${uid}-${p.key}`} label={p.label} value={step.params?.[p.key] ?? ""} onChange={(v) => setParam(p.key, v)} refs={refs} placeholder={p.placeholder} required={p.required} />
      ))}
      {step.type === "stop_unless" && step.unless && (
        <fieldset className="space-y-2 rounded-lg border border-line p-3">
          <legend className="px-1 text-sm text-muted">Continue only if</legend>
          <div className="grid gap-2 sm:grid-cols-[1.5fr_1fr_1fr]">
            <label className="text-sm text-muted">
              Value
              <select required value={step.unless.ref} onChange={(e) => onChange({ ...step, unless: { ...step.unless!, ref: e.target.value } })} className={INPUT}>
                <option value="">Choose…</option>
                {refs.map((r) => (
                  <option key={r.ref} value={r.ref}>
                    {r.label}
                  </option>
                ))}
              </select>
            </label>
            <label className="text-sm text-muted">
              Is
              <select value={step.unless.op} onChange={(e) => onChange({ ...step, unless: { ...step.unless!, op: e.target.value as never } })} className={INPUT}>
                {OPS.map((o) => (
                  <option key={o.id} value={o.id}>
                    {o.label}
                  </option>
                ))}
              </select>
            </label>
            <label className="text-sm text-muted">
              Compared with
              <input required value={step.unless.value} onChange={(e) => onChange({ ...step, unless: { ...step.unless!, value: e.target.value } })} className={INPUT} />
            </label>
          </div>
          <p className="text-xs text-subtle">If it is not true, the run ends here with the message below. A missing value never counts as true.</p>
        </fieldset>
      )}
      {(step.type === "stop_unless" || step.type === "result") && <ValueField id={`${uid}-message`} label={step.type === "result" ? "Message" : "Message when it stops"} value={step.message ?? ""} onChange={(v) => onChange({ ...step, message: v })} refs={refs} />}
    </div>
  );
}

/** Build a workflow: its inputs, then steps in order, each using only what came before. The flow below shows the result. */
export function WorkflowEditor({ initial, submitLabel, onSubmit, onCancel }: Props) {
  const [name, setName] = useState(initial.name);
  const [description, setDescription] = useState(initial.description);
  const [def, setDef] = useState<Definition>(initial.definition);
  const [open, setOpen] = useState<number | null>(initial.definition.steps.length ? 0 : null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const broken = brokenRefs(def);
  const setStep = (i: number, s: Step) => setDef((d) => ({ ...d, steps: d.steps.map((x, j) => (j === i ? s : x)) }));
  const remove = (i: number) => {
    setDef((d) => ({ ...d, steps: d.steps.filter((_, j) => j !== i) }));
    setOpen(null);
  };
  const add = (t: StepType) => {
    setDef((d) => ({ ...d, steps: [...d.steps, newStep(d, t)] }));
    setOpen(def.steps.length);
  };
  const move = (i: number, to: number) => {
    setDef((d) => moveStep(d, i, to));
    setOpen(to);
  };

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await onSubmit({ name: name.trim(), description: description.trim(), definition: def });
    } catch (err) {
      setError(String((err as Error).message ?? err));
      setBusy(false);
    }
  }

  return (
    <form onSubmit={submit} className="space-y-6 p-4">
      <p className="rounded-md border border-warn/40 bg-warn/10 p-3 text-sm text-fg">A workflow can look things up and propose a work order. It cannot create one: a person confirms every proposal in Activity.</p>

      <div className="space-y-3">
        <label className="block text-sm text-muted">
          Name
          <input required minLength={2} maxLength={60} value={name} onChange={(e) => setName(e.target.value)} className={INPUT} placeholder="Reorder low stock" />
        </label>
        <label className="block text-sm text-muted">
          What it is for (optional)
          <input maxLength={200} value={description} onChange={(e) => setDescription(e.target.value)} className={INPUT} />
        </label>
      </div>

      <fieldset className="space-y-2">
        <legend className="text-sm font-semibold text-fg">Ask for</legend>
        <p className="text-sm text-muted">What the person fills in when they run it.</p>
        {def.inputs.map((inp, i) => (
          <div key={i} className="grid gap-2 sm:grid-cols-[1fr_1.4fr_auto_auto] sm:items-end">
            <label className="text-sm text-muted">
              Name used in steps
              <input required pattern="[a-z][a-z0-9_]{0,23}" title="Lower-case letters, digits and underscores, starting with a letter" value={inp.name} onChange={(e) => setDef((d) => ({ ...d, inputs: d.inputs.map((x, j) => (j === i ? { ...x, name: e.target.value } : x)) }))} className={cx(INPUT, "font-mono")} placeholder="part" />
            </label>
            <label className="text-sm text-muted">
              Label
              <input value={inp.label} onChange={(e) => setDef((d) => ({ ...d, inputs: d.inputs.map((x, j) => (j === i ? { ...x, label: e.target.value } : x)) }))} className={INPUT} placeholder="Part code" />
            </label>
            <label className="flex min-h-11 items-center gap-2 text-sm text-fg">
              <input type="checkbox" checked={inp.required} onChange={(e) => setDef((d) => ({ ...d, inputs: d.inputs.map((x, j) => (j === i ? { ...x, required: e.target.checked } : x)) }))} />
              Required
            </label>
            <Button type="button" variant="ghost" aria-label={`Remove the ${inp.label || inp.name || "new"} input`} onClick={() => setDef((d) => ({ ...d, inputs: d.inputs.filter((_, j) => j !== i) }))} className="text-danger">
              <Trash2 aria-hidden size={16} />
            </Button>
          </div>
        ))}
        {def.inputs.length < 6 && (
          <Button type="button" onClick={() => setDef((d) => ({ ...d, inputs: [...d.inputs, { name: "", label: "", required: true }] }))}>
            <Plus aria-hidden size={16} /> Add an input
          </Button>
        )}
      </fieldset>

      <section aria-labelledby="steps-h" className="space-y-3">
        <h3 id="steps-h" className="text-sm font-semibold text-fg">
          Steps <span className="font-normal text-muted">({def.steps.length} of {STEP_LIMIT})</span>
        </h3>
        {def.steps.length === 0 && <p className="rounded-lg border border-dashed border-line p-4 text-sm text-muted">No steps yet. Add the first one below.</p>}
        <ol aria-label="Steps" className="space-y-2">
          {def.steps.map((s, i) => {
            const isOpen = open === i;
            const problems = broken.filter((b) => b.step === i);
            return (
              <li key={s.id} className={cx("rounded-xl border bg-surface", isOpen ? "border-blue" : "border-line")}>
                <div className="flex items-center gap-1 p-2">
                  <button type="button" aria-expanded={isOpen} onClick={() => setOpen(isOpen ? null : i)} className="pressable flex min-h-11 min-w-0 flex-1 items-center gap-3 rounded-lg px-2 text-left hover:bg-sunken">
                    <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-fg/[0.07] text-xs font-semibold tabular-nums text-fg">{i + 1}</span>
                    <span className="min-w-0">
                      <span className="block truncate text-sm font-semibold text-fg">{s.title || STEP_TYPES[s.type].label}</span>
                      <span className="block truncate text-xs text-muted">{STEP_TYPES[s.type].label}</span>
                    </span>
                  </button>
                  <Button type="button" variant="ghost" className="px-2" aria-label={`Move step ${i + 1} up`} disabled={i === 0} onClick={() => move(i, i - 1)}>
                    <ArrowUp aria-hidden size={16} />
                  </Button>
                  <Button type="button" variant="ghost" className="px-2" aria-label={`Move step ${i + 1} down`} disabled={i === def.steps.length - 1} onClick={() => move(i, i + 1)}>
                    <ArrowDown aria-hidden size={16} />
                  </Button>
                  <Button type="button" variant="ghost" className="px-2 text-danger" aria-label={`Remove step ${i + 1}`} onClick={() => remove(i)}>
                    <Trash2 aria-hidden size={16} />
                  </Button>
                </div>
                {problems.length > 0 && (
                  <p role="alert" className="mx-3 mb-2 rounded-md bg-danger/10 px-3 py-2 text-sm text-danger">
                    This step uses {problems.map((p) => p.ref).join(", ")}, which does not come before it. Move the step it needs above this one, or change the value.
                  </p>
                )}
                {isOpen && (
                  <div className="border-t border-line p-3">
                    <p className="mb-3 text-sm text-muted">{STEP_TYPES[s.type].blurb}</p>
                    <StepFields step={s} index={i} def={def} onChange={(n) => setStep(i, n)} />
                  </div>
                )}
              </li>
            );
          })}
        </ol>
        {def.steps.length < STEP_LIMIT && (
          <div role="group" aria-label="Add a step" className="flex flex-wrap gap-2">
            {ORDER.map((t) => (
              <Button key={t} type="button" onClick={() => add(t)}>
                <Plus aria-hidden size={16} /> {STEP_TYPES[t].label}
              </Button>
            ))}
          </div>
        )}
      </section>

      {def.steps.length > 0 && (
        <section aria-labelledby="flow-h" className="space-y-2">
          <h3 id="flow-h" className="text-sm font-semibold text-fg">How it will run</h3>
          <FlowDiagram definition={def} selected={open} onSelect={setOpen} />
          {proposes(def) && <p className="text-xs text-muted">Because it proposes work orders, only people who may raise work orders can run this.</p>}
        </section>
      )}

      {error && <ErrorNotice error={error} />}
      <div className="flex flex-wrap gap-2">
        <Button type="submit" variant="primary" disabled={busy || broken.length > 0 || def.steps.length === 0}>
          {busy ? "Saving…" : submitLabel}
        </Button>
        <Button type="button" variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
      </div>
    </form>
  );
}
