import { Play, Plus, Workflow as WorkflowIcon } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { useGraph } from "../lib/graphContext";
import { deleteWorkflow, emptyDefinition, listWorkflows, proposes, reorderExample, saveWorkflow, type Workflow } from "../lib/workflows";
import { PageHeader } from "../components/PageHeader";
import { ErrorNotice } from "../components/ErrorNotice";
import { FlowDiagram } from "../components/workflows/FlowDiagram";
import { RunPanel } from "../components/workflows/RunPanel";
import { WorkflowEditor } from "../components/workflows/WorkflowEditor";
import { Button, Card, EmptyState, Sheet, Skeleton, StatusChip } from "../components/ui";

type Editor = { id: string | null; value: { name: string; description: string; definition: ReturnType<typeof emptyDefinition> } } | null;

/** Workflows: a fixed plan that looks things up and proposes work. A person confirms anything it proposes. */
export function Workflows() {
  const { current } = useGraph();
  const [items, setItems] = useState<Workflow[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [editor, setEditor] = useState<Editor>(null);
  const [runId, setRunId] = useState<string | null>(null);
  const [openId, setOpenId] = useState<string | null>(null);
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      setItems(await listWorkflows());
      setError(null);
    } catch (e) {
      setError(String((e as Error).message ?? e));
      setItems((x) => x ?? []);
    }
  }, []);
  useEffect(() => {
    void load();
  }, [load]);

  const here = (items ?? []).filter((w) => w.graph_id === current.id);
  const open = here.find((w) => w.id === openId) ?? null;
  const running = here.find((w) => w.id === runId) ?? null;

  async function save(v: { name: string; description: string; definition: ReturnType<typeof emptyDefinition> }) {
    const saved = await saveWorkflow(editor?.id ?? null, { ...v, graph_id: current.id });
    setEditor(null);
    await load();
    setOpenId(saved.id);
  }

  async function remove(w: Workflow) {
    setBusy(true);
    try {
      await deleteWorkflow(w.id);
      setOpenId(null);
      setConfirming(false);
      await load();
    } catch (e) {
      setError(String((e as Error).message ?? e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-5">
      <PageHeader
        title="Workflows"
        description="A fixed plan that looks things up and proposes work. It never creates a work order: a person confirms every proposal in Activity."
        actions={
          <Button variant="primary" onClick={() => setEditor({ id: null, value: { name: "", description: "", definition: emptyDefinition() } })}>
            <Plus aria-hidden size={16} /> New workflow
          </Button>
        }
      />
      {error && <ErrorNotice error={error} onRetry={() => void load()} />}

      {items === null ? (
        <Card className="space-y-2">
          <Skeleton className="h-12 w-full" />
          <Skeleton className="h-12 w-full" />
        </Card>
      ) : here.length === 0 ? (
        <EmptyState
          icon={WorkflowIcon}
          title="No workflows yet"
          description="Ask for a part and a machine, check the stock, and propose a reorder only when it is low. Start from that example, or build your own."
          action={
            <Button variant="primary" onClick={() => setEditor({ id: null, value: reorderExample() })}>
              Start from the example
            </Button>
          }
        />
      ) : (
        <Card padded={false} className="overflow-hidden">
          <ul aria-label="Workflows" className="divide-y divide-hairline">
            {here.map((w) => (
              <li key={w.id} className="flex items-center gap-2 pr-3 sm:pr-4">
                <button type="button" onClick={() => setOpenId(w.id)} className="pressable flex min-h-16 min-w-0 flex-1 items-center gap-3 px-4 py-3 text-left hover:bg-fg/[0.03]">
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-sm font-semibold text-fg">{w.name}</span>
                    <span className="block truncate text-xs text-muted">{w.description || `${w.definition.steps.length} steps`}</span>
                  </span>
                  <span className="hidden text-xs text-subtle sm:inline">{w.definition.steps.length} steps</span>
                  {proposes(w.definition) && <StatusChip tone="info">Proposes</StatusChip>}
                </button>
                <Button aria-label={`Run ${w.name}`} onClick={() => setRunId(w.id)}>
                  <Play aria-hidden size={14} /> Run
                </Button>
              </li>
            ))}
          </ul>
        </Card>
      )}

      <Sheet open={!!open && !editor} onClose={() => { setOpenId(null); setConfirming(false); }} title={open?.name ?? "Workflow"} side="right">
        {open && (
          <div className="space-y-5 p-4">
            {open.description && <p className="text-sm text-muted">{open.description}</p>}
            {open.definition.inputs.length > 0 && (
              <p className="text-sm text-muted">
                Asks for: {open.definition.inputs.map((i) => i.label || i.name).join(", ")}
              </p>
            )}
            <FlowDiagram definition={open.definition} />
            <div className="flex flex-wrap gap-2">
              <Button variant="primary" onClick={() => { setRunId(open.id); setOpenId(null); }}>
                Run
              </Button>
              <Button onClick={() => setEditor({ id: open.id, value: { name: open.name, description: open.description, definition: structuredClone(open.definition) } })}>Edit</Button>
            </div>
            <section aria-label="Delete" className="border-t border-line pt-4">
              {confirming ? (
                <div className="flex flex-wrap items-center gap-3">
                  <p className="text-sm text-fg">Delete this workflow? Its run history is kept.</p>
                  <Button variant="danger" disabled={busy} onClick={() => void remove(open)}>Yes, delete workflow</Button>
                  <Button variant="ghost" onClick={() => setConfirming(false)}>Cancel</Button>
                </div>
              ) : (
                <Button variant="danger" onClick={() => setConfirming(true)}>Delete workflow</Button>
              )}
            </section>
          </div>
        )}
      </Sheet>

      <Sheet open={!!editor} onClose={() => setEditor(null)} title={editor?.id ? "Edit workflow" : "New workflow"} side="right">
        {editor && <WorkflowEditor initial={editor.value} submitLabel={editor.id ? "Save changes" : "Save workflow"} onSubmit={save} onCancel={() => setEditor(null)} />}
      </Sheet>

      <Sheet open={!!running} onClose={() => setRunId(null)} title={running ? `Run: ${running.name}` : "Run"} side="right">
        {running && <RunPanel workflow={running} />}
      </Sheet>
    </div>
  );
}
