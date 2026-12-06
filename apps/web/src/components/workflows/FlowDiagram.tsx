import { AlertTriangle, Check, CircleDashed, ClipboardCheck, Flag, Hand, Package, Search, type LucideIcon } from "lucide-react";
import { describeStep, STEP_TYPES, type Definition, type StepRun, type StepType } from "../../lib/workflows";
import { cx } from "../ui";

const ICON: Record<StepType, LucideIcon> = { search: Search, stock: Package, stop_unless: Hand, propose: ClipboardCheck, result: Flag };

type NodeState = "idle" | "completed" | "stopped" | "failed" | "not_reached";
const STATE: Record<NodeState, { label: string; ring: string; Icon: LucideIcon }> = {
  idle: { label: "", ring: "border-line", Icon: CircleDashed },
  completed: { label: "Done", ring: "border-ok", Icon: Check },
  stopped: { label: "Stopped here", ring: "border-warn", Icon: Hand },
  failed: { label: "Failed", ring: "border-danger", Icon: AlertTriangle },
  not_reached: { label: "Not reached", ring: "border-line border-dashed", Icon: CircleDashed },
};

type Props = {
  definition: Definition;
  /** A run's steps. Without it the diagram is the plan; with it each step shows what happened. */
  trace?: StepRun[];
  selected?: number | null;
  onSelect?: (index: number) => void;
};

/**
 * The plan from top to bottom: each step is a node joined to the next. It is read-only; the builder edits. With a
 * trace each node says whether it was done, stopped the run, failed, or was never reached, and how long it took.
 */
export function FlowDiagram({ definition, trace, selected, onSelect }: Props) {
  const byId = new Map((trace ?? []).map((t) => [t.id, t]));
  return (
    <ol aria-label={trace ? "Run" : "Flow"} className="m-0 list-none p-0">
      {definition.steps.map((s, i) => {
        const run = byId.get(s.id);
        const state: NodeState = !trace ? "idle" : run ? (run.status === "skipped" ? "not_reached" : (run.status as NodeState)) : "not_reached";
        const st = STATE[state];
        const Icon = ICON[s.type];
        const body = (
          <>
            <span aria-hidden className={cx("flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border-2 bg-surface text-fg", st.ring)}>
              <Icon size={16} />
            </span>
            <span className="min-w-0 flex-1 text-left">
              <span className="flex flex-wrap items-baseline gap-x-2">
                <span className="text-sm font-semibold text-fg">{s.title || STEP_TYPES[s.type].label}</span>
                <span className="text-xs text-subtle">{STEP_TYPES[s.type].label}</span>
              </span>
              <span className="block truncate text-xs text-muted">{describeStep(s)}</span>
            </span>
            {trace && (
              <span className="flex shrink-0 flex-col items-end text-xs">
                <span className="inline-flex items-center gap-1 font-medium text-fg">
                  <st.Icon aria-hidden size={13} /> {st.label}
                </span>
                {run && <span className="tabular-nums text-subtle">{run.duration_ms} ms</span>}
              </span>
            )}
          </>
        );
        return (
          <li key={s.id} className="relative">
            {i > 0 && <span aria-hidden className="ml-[17px] block h-4 w-0.5 bg-line" />}
            {onSelect ? (
              <button type="button" onClick={() => onSelect(i)} aria-pressed={selected === i} aria-label={`Step ${i + 1}: ${s.title || STEP_TYPES[s.type].label}`} className={cx("pressable flex w-full items-center gap-3 rounded-xl border bg-surface p-2.5 hover:bg-sunken", selected === i ? "border-blue ring-2 ring-blue/20" : "border-line")}>
                {body}
              </button>
            ) : (
              <div className="flex items-center gap-3 rounded-xl border border-line bg-surface p-2.5">{body}</div>
            )}
          </li>
        );
      })}
    </ol>
  );
}
