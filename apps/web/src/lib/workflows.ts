import { API, authHeaders } from "./api";

// A workflow is a fixed plan of steps. It can only propose: a person confirms any work order in Activity.

export type StepType = "search" | "stock" | "stop_unless" | "propose" | "result";
export type Condition = { ref: string; op: "lt" | "lte" | "gt" | "gte" | "eq" | "neq"; value: string };
export type Step = { id: string; type: StepType; title?: string; params?: Record<string, string>; unless?: Condition; message?: string };
export type WorkflowInput = { name: string; label: string; required: boolean };
export type Definition = { inputs: WorkflowInput[]; steps: Step[] };

export type Workflow = { id: string; graph_id: string; name: string; description: string; definition: Definition; created_by?: string; created_at: string; updated_at: string };

export type StepRun = { id: string; type: StepType; title?: string; status: "completed" | "stopped" | "failed" | "skipped"; started_at: string; duration_ms: number; input?: Record<string, string>; output?: Record<string, string>; error?: string };
export type RunResult = { status: "completed" | "stopped" | "failed"; message?: string; steps: StepRun[]; proposals?: string[] };
export type WorkflowRun = { id: number; workflow_id: string; user_id?: string; status: RunResult["status"]; message: string; inputs: Record<string, string>; trace: StepRun[]; proposals: string[]; duration_ms: number; created_at: string };

export const STEP_LIMIT = 12;

/** What each kind of step is, in the words the builder uses. The server runs exactly these and nothing else. */
export const STEP_TYPES: Record<StepType, { label: string; blurb: string; params: { key: string; label: string; required?: boolean; placeholder?: string }[]; provides: string[] }> = {
  search: { label: "Search knowledge", blurb: "Look the question up in the graph and cite what it finds.", params: [{ key: "query", label: "What to look for", required: true, placeholder: "Seal replacement on {{input.machine}}" }], provides: ["found", "summary", "sources"] },
  stock: { label: "Check stock", blurb: "Read a part's quantity and bin.", params: [{ key: "part_code", label: "Part code", required: true, placeholder: "{{input.part}}" }], provides: ["part_code", "qty", "bin"] },
  stop_unless: { label: "Stop unless", blurb: "End the run here, without error, unless something is true.", params: [], provides: [] },
  propose: {
    label: "Propose a work order",
    blurb: "Draft one for a person to confirm in Activity. Nothing is created until they do.",
    params: [
      { key: "machine_code", label: "Machine", required: true, placeholder: "{{input.machine}}" },
      { key: "assignee", label: "Assigned to", required: true, placeholder: "Ravi" },
      { key: "due", label: "Due", required: true, placeholder: "today" },
      { key: "description", label: "Task", placeholder: "Reorder {{input.part}}" },
    ],
    provides: ["proposal_id", "read_back", "blocked"],
  },
  result: { label: "Say the result", blurb: "Finish the run with a message.", params: [], provides: [] },
};

export const OPS: { id: Condition["op"]; label: string }[] = [
  { id: "lt", label: "is less than" },
  { id: "lte", label: "is at most" },
  { id: "gt", label: "is more than" },
  { id: "gte", label: "is at least" },
  { id: "eq", label: "is" },
  { id: "neq", label: "is not" },
];

export const STEP_FIELD_LABEL: Record<string, string> = {
  found: "whether anything was found",
  summary: "the summary",
  sources: "the number of sources",
  part_code: "the part code",
  qty: "the quantity",
  bin: "the bin",
  proposal_id: "the proposal",
  read_back: "the read-back",
  blocked: "whether sources conflict",
};

export function emptyDefinition(): Definition {
  return { inputs: [], steps: [] };
}

/** A worked example to start from: check stock, and propose a reorder only when it is low. */
export function reorderExample(): { name: string; description: string; definition: Definition } {
  return {
    name: "Reorder low stock",
    description: "Check a part's stock and propose a work order when it is low.",
    definition: {
      inputs: [
        { name: "part", label: "Part code", required: true },
        { name: "machine", label: "Machine", required: true },
      ],
      steps: [
        { id: "stock", type: "stock", title: "Check stock", params: { part_code: "{{input.part}}" } },
        { id: "low", type: "stop_unless", title: "Only if low", unless: { ref: "steps.stock.qty", op: "lt", value: "2" }, message: "{{steps.stock.qty}} of {{input.part}} in bin {{steps.stock.bin}}: enough, nothing to do." },
        { id: "order", type: "propose", title: "Propose a reorder", params: { machine_code: "{{input.machine}}", assignee: "Ravi", due: "today", description: "Reorder {{input.part}}" } },
        { id: "done", type: "result", title: "Result", message: "Proposed {{steps.order.proposal_id}}. Confirm it in Activity." },
      ],
    },
  };
}

/** The values a step may use: the inputs, and the fields of the steps before it. */
export function refsBefore(def: Definition, index: number): { ref: string; label: string }[] {
  const out: { ref: string; label: string }[] = def.inputs.filter((i) => i.name).map((i) => ({ ref: `input.${i.name}`, label: `Input: ${i.label || i.name}` }));
  def.steps.slice(0, index).forEach((s, n) => {
    for (const f of STEP_TYPES[s.type].provides) out.push({ ref: `steps.${s.id}.${f}`, label: `Step ${n + 1} (${STEP_TYPES[s.type].label}): ${STEP_FIELD_LABEL[f] ?? f}` });
  });
  return out;
}

/** A unique id for a new step of this kind: stock, stock_2, stock_3 ... */
export function newStepId(def: Definition, type: StepType): string {
  const base = type === "stop_unless" ? "check" : type;
  const taken = new Set(def.steps.map((s) => s.id));
  if (!taken.has(base)) return base;
  for (let i = 2; ; i++) if (!taken.has(`${base}_${i}`)) return `${base}_${i}`;
}

export function newStep(def: Definition, type: StepType): Step {
  const id = newStepId(def, type);
  const step: Step = { id, type, params: {} };
  for (const p of STEP_TYPES[type].params) step.params![p.key] = "";
  if (type === "stop_unless") {
    step.unless = { ref: "", op: "lt", value: "" };
    step.message = "";
    delete step.params;
  }
  if (type === "result") {
    step.message = "";
    delete step.params;
  }
  return step;
}

/** Move a step, keeping the order the server will check: a step can only use what comes before it. */
export function moveStep(def: Definition, from: number, to: number): Definition {
  if (to < 0 || to >= def.steps.length || from === to) return def;
  const steps = [...def.steps];
  const [s] = steps.splice(from, 1);
  steps.splice(to, 0, s);
  return { ...def, steps };
}

/** References that no longer point at something earlier (after a move or a delete), so the builder can warn before the server refuses. */
export function brokenRefs(def: Definition): { step: number; ref: string }[] {
  const out: { step: number; ref: string }[] = [];
  const known = (i: number) => new Set(refsBefore(def, i).map((r) => r.ref));
  def.steps.forEach((s, i) => {
    const ok = known(i);
    const texts = [...Object.values(s.params ?? {}), s.message ?? "", s.unless?.ref ? `{{${s.unless.ref}}}` : ""];
    for (const t of texts) for (const m of t.matchAll(/\{\{\s*([a-z0-9_.]+)\s*\}\}/g)) if (!ok.has(m[1])) out.push({ step: i, ref: m[1] });
  });
  return out;
}

/** One line about a step, for the flow. */
export function describeStep(s: Step): string {
  switch (s.type) {
    case "search":
      return s.params?.query || "Search the graph";
    case "stock":
      return s.params?.part_code ? `Stock of ${s.params.part_code}` : "Check a part's stock";
    case "stop_unless": {
      const op = OPS.find((o) => o.id === s.unless?.op)?.label ?? "";
      return s.unless?.ref ? `Continue only if ${s.unless.ref} ${op} ${s.unless.value}` : "Continue only if…";
    }
    case "propose":
      return s.params?.machine_code ? `Propose work on ${s.params.machine_code}` : "Propose a work order";
    case "result":
      return s.message || "Finish";
  }
}

/** Whether a step proposes (so the person knows this workflow needs the work-order permission). */
export const proposes = (def: Definition) => def.steps.some((s) => s.type === "propose");

// --- API ------------------------------------------------------------------------------------------------------------

async function ok<T>(r: Response): Promise<T> {
  if (!r.ok) throw new Error((await r.text()).trim() || `HTTP ${r.status}`);
  return r.json() as Promise<T>;
}
const jsonHeaders = () => authHeaders({ "Content-Type": "application/json" });

export async function listWorkflows(): Promise<Workflow[]> {
  return (await ok<{ workflows: Workflow[] }>(await fetch(`${API}/api/workflows`, { headers: authHeaders() }))).workflows ?? [];
}
export async function saveWorkflow(id: string | null, body: { name: string; description: string; graph_id: string; definition: Definition }): Promise<Workflow> {
  return ok<Workflow>(await fetch(`${API}/api/workflows${id ? `/${id}` : ""}`, { method: id ? "PUT" : "POST", headers: jsonHeaders(), body: JSON.stringify(body) }));
}
export async function deleteWorkflow(id: string): Promise<void> {
  const r = await fetch(`${API}/api/workflows/${id}`, { method: "DELETE", headers: authHeaders() });
  if (!r.ok) throw new Error((await r.text()).trim() || `HTTP ${r.status}`);
}
export async function runWorkflow(id: string, inputs: Record<string, string>): Promise<{ duration_ms: number; result: RunResult }> {
  return ok(await fetch(`${API}/api/workflows/${id}/run`, { method: "POST", headers: jsonHeaders(), body: JSON.stringify({ inputs }) }));
}
export async function listWorkflowRuns(id: string): Promise<WorkflowRun[]> {
  return (await ok<{ runs: WorkflowRun[] }>(await fetch(`${API}/api/workflows/${id}/runs`, { headers: authHeaders() }))).runs ?? [];
}
