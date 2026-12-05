import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { listWorkflowRuns, runWorkflow, STEP_TYPES, type RunResult, type StepRun, type Workflow, type WorkflowRun } from "../../lib/workflows";
import { useAuth } from "../../lib/auth";
import { ErrorNotice } from "../ErrorNotice";
import { Button, SkeletonText, StatusChip } from "../ui";
import { FlowDiagram } from "./FlowDiagram";

const INPUT = "touch mt-1 w-full rounded-md border border-line bg-surface px-3 text-sm text-fg placeholder:text-subtle";
const WORDS = { completed: "Finished", stopped: "Stopped on purpose", failed: "Failed" } as const;
const TONE = { completed: "ok", stopped: "warn", failed: "danger" } as const;

function when(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? "" : d.toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
}

type Shown = { status: RunResult["status"]; message?: string; steps: StepRun[]; proposals?: string[]; at?: string; ms?: number };

/** Run a workflow and read what each step did. Proposals wait in Activity for a person to confirm them. */
export function RunPanel({ workflow }: { workflow: Workflow }) {
  const { user } = useAuth();
  const [values, setValues] = useState<Record<string, string>>({});
  const [shown, setShown] = useState<Shown | null>(null);
  const [runs, setRuns] = useState<WorkflowRun[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const loadRuns = useCallback(async () => {
    try {
      setRuns(await listWorkflowRuns(workflow.id));
    } catch {
      setRuns([]);
    }
  }, [workflow.id]);
  useEffect(() => {
    void loadRuns();
  }, [loadRuns]);

  async function run(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const out = await runWorkflow(workflow.id, values);
      setShown({ ...out.result, ms: out.duration_ms });
      await loadRuns();
    } catch (err) {
      setError(String((err as Error).message ?? err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-6 p-4">
      <form onSubmit={run} className="space-y-3">
        {workflow.definition.inputs.length === 0 && <p className="text-sm text-muted">This workflow needs nothing from you.</p>}
        {workflow.definition.inputs.map((inp) => (
          <label key={inp.name} className="block text-sm text-muted">
            {inp.label || inp.name}
            {inp.required ? <span aria-hidden> *</span> : null}
            <input required={inp.required} value={values[inp.name] ?? ""} onChange={(e) => setValues((v) => ({ ...v, [inp.name]: e.target.value }))} maxLength={200} className={INPUT} />
          </label>
        ))}
        <Button type="submit" variant="primary" disabled={busy}>
          {busy ? "Running…" : "Run"}
        </Button>
        <p className="text-xs text-muted">Running looks things up and may propose work orders. It never creates one.</p>
      </form>
      {error && <ErrorNotice error={error} />}

      {shown && <Trace workflow={workflow} run={shown} heading="Result" />}

      <section aria-labelledby="past-h" className="space-y-2 border-t border-line pt-4">
        <h3 id="past-h" className="text-sm font-semibold text-fg">Earlier runs</h3>
        {runs === null ? (
          <SkeletonText lines={2} label="Loading runs" />
        ) : runs.length === 0 ? (
          <p className="text-sm text-muted">Nothing has been run yet.</p>
        ) : (
          <ul aria-label="Earlier runs" className="divide-y divide-line rounded-md border border-line text-sm">
            {runs.map((r) => (
              <li key={r.id}>
                <button type="button" onClick={() => setShown({ status: r.status, message: r.message, steps: r.trace ?? [], proposals: r.proposals, at: r.created_at, ms: r.duration_ms })} className="pressable flex min-h-11 w-full flex-wrap items-center gap-x-3 gap-y-1 px-3 py-2 text-left hover:bg-sunken">
                  <StatusChip tone={TONE[r.status]} dot>{WORDS[r.status]}</StatusChip>
                  <span className="text-fg">{when(r.created_at)}</span>
                  <span className="text-xs text-muted">{r.user_id && r.user_id === user?.id ? "You" : r.user_id ? "A teammate" : ""}</span>
                  {r.proposals?.length > 0 && <span className="ml-auto text-xs text-muted">{r.proposals.length} proposed</span>}
                </button>
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}

function Trace({ workflow, run, heading }: { workflow: Workflow; run: Shown; heading: string }) {
  return (
    <section aria-label={heading} className="space-y-3">
      <div role="status" className="space-y-1 rounded-xl border border-line bg-surface p-3">
        <div className="flex flex-wrap items-center gap-2">
          <StatusChip tone={TONE[run.status]} dot>{WORDS[run.status]}</StatusChip>
          {run.ms !== undefined && <span className="text-xs tabular-nums text-subtle">{run.ms} ms</span>}
          {run.at && <span className="text-xs text-subtle">{when(run.at)}</span>}
        </div>
        {run.message && <p className="break-words text-sm text-fg">{run.message}</p>}
        {run.proposals && run.proposals.length > 0 && (
          <p className="text-sm text-muted">
            {run.proposals.length === 1 ? "A work order is waiting" : `${run.proposals.length} work orders are waiting`} for someone to confirm it.{" "}
            <Link to="/app/actions" className="font-semibold text-blue-soft underline underline-offset-2">Confirm in Activity</Link>
          </p>
        )}
      </div>
      <FlowDiagram definition={workflow.definition} trace={run.steps} />
      <ol aria-label="What each step did" className="divide-y divide-line rounded-md border border-line text-sm">
        {run.steps.map((s) => (
          <li key={s.id} className="space-y-1 px-3 py-2">
            <p className="font-medium text-fg">
              {s.title || STEP_TYPES[s.type].label} <span className="font-normal text-muted">· {s.status === "completed" ? "done" : s.status === "stopped" ? "stopped the run" : s.status} · {s.duration_ms} ms</span>
            </p>
            {s.error && <p className="break-words text-danger">{s.error}</p>}
            {s.input && Object.keys(s.input).length > 0 && <Pairs label="Used" data={s.input} />}
            {s.output && Object.keys(s.output).length > 0 && <Pairs label="Got" data={s.output} />}
          </li>
        ))}
      </ol>
    </section>
  );
}

function Pairs({ label, data }: { label: string; data: Record<string, string> }) {
  return (
    <p className="break-words text-xs text-muted">
      <span className="font-semibold">{label}:</span> {Object.entries(data).map(([k, v]) => `${k.replace(/_/g, " ")} ${v}`).join(" · ")}
    </p>
  );
}
