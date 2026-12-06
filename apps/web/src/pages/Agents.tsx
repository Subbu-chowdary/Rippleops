import { Plus, Bot } from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";
import { useNavigate } from "react-router-dom";
import {
  createAgent, deleteAgent, emptyInput, getAgentOptions, inputFromAgent, inputFromTemplate, inputFromVersion, listAgents, listTemplates, selectAgent,
  setAgentPublished, toolLabels, updateAgent, type Agent, type AgentInput, type AgentOptions, type AgentTemplate, type AgentVersion,
} from "../lib/agents";
import { useAuth } from "../lib/auth";
import { useGraph } from "../lib/graphContext";
import { PageHeader } from "../components/PageHeader";
import { ErrorNotice } from "../components/ErrorNotice";
import { AgentForm } from "../components/agents/AgentForm";
import { VersionHistory } from "../components/agents/VersionHistory";
import { RunsTable } from "../components/agents/RunsTable";
import { Button, Card, DataTable, EmptyState, Sheet, Skeleton, StatusChip, cx } from "../components/ui";

type Tab = "agents" | "library";
type Editor = { mode: "create" | "edit"; id?: string; input: AgentInput } | null;

/** Agents: specialists with their own instructions, tools and model. A library to start from, a builder, and a record of what they did. */
export function Agents() {
  const nav = useNavigate();
  const { can } = useAuth();
  const { graphs, current } = useGraph();
  const isAdmin = can("agents_manage");
  const [tab, setTab] = useState<Tab>("agents");
  const [agents, setAgents] = useState<Agent[] | null>(null);
  const [templates, setTemplates] = useState<AgentTemplate[]>([]);
  const [options, setOptions] = useState<AgentOptions | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [openId, setOpenId] = useState<string | null>(null);
  const [editor, setEditor] = useState<Editor>(null);

  const load = useCallback(async () => {
    try {
      const [a, t, o] = await Promise.all([listAgents(), listTemplates(), getAgentOptions()]);
      setAgents(a);
      setTemplates(t);
      setOptions(o);
      setError(null);
    } catch (e) {
      setError(String(e instanceof Error ? e.message : e));
      setAgents((x) => x ?? []);
    }
  }, []);
  useEffect(() => {
    void load();
  }, [load]);

  const graphName = (id: string) => graphs.find((g) => g.id === id)?.name ?? id;
  const open = agents?.find((a) => a.id === openId) ?? null;
  const tools = options?.tools ?? [];
  const visible = useMemo(() => (agents ?? []).filter((a) => a.graph_id === current.id), [agents, current.id]);

  async function save(input: AgentInput, publish: boolean) {
    const saved = editor?.mode === "edit" && editor.id ? await updateAgent(editor.id, input) : await createAgent(input);
    if (publish && saved.status !== "published") await setAgentPublished(saved.id, true);
    setEditor(null);
    await load();
    setOpenId(saved.id);
  }

  return (
    <div className="space-y-5">
      <PageHeader
        title="Agents"
        description={`Specialists for "${current.name}": each has its own instructions, the tools it may use, and the model it runs on. Everything they do is recorded.`}
        actions={
          isAdmin && options ? (
            <Button variant="primary" onClick={() => setEditor({ mode: "create", input: emptyInput(current.id) })}>
              <Plus aria-hidden size={16} /> New agent
            </Button>
          ) : undefined
        }
      />
      <div role="tablist" aria-label="Agents" className="flex gap-1 border-b border-line">
        {(["agents", "library"] as const).map((t) => (
          <button key={t} type="button" role="tab" aria-selected={tab === t} onClick={() => setTab(t)} className={cx("touch -mb-px border-b-2 px-4 text-sm font-semibold", tab === t ? "border-blue text-fg" : "border-transparent text-muted hover:text-fg")}>
            {t === "agents" ? "Your agents" : "Library"}
          </button>
        ))}
      </div>
      {error && <ErrorNotice error={error} onRetry={() => void load()} />}

      {tab === "agents" && (
        <Card padded={false} className="overflow-hidden">
          {agents === null ? (
            <div className="space-y-2 p-4">
              <Skeleton className="h-8 w-full" />
              <Skeleton className="h-8 w-full" />
            </div>
          ) : (
            <DataTable
              caption="Agents"
              rows={visible}
              rowKey={(a) => a.id}
              onRowClick={(a) => setOpenId(a.id)}
              empty={
                <EmptyState
                  title="No agents here yet"
                  description={isAdmin ? "Start from a ready-made agent in the Library, or build one from scratch." : "An organisation admin can publish agents for this graph."}
                  action={isAdmin ? <Button variant="primary" onClick={() => setTab("library")}>Open the library</Button> : undefined}
                />
              }
              columns={[
                {
                  key: "name",
                  label: "Agent",
                  render: (a) => (
                    <button type="button" onClick={(e) => { e.stopPropagation(); setOpenId(a.id); }} className="flex items-center gap-3 text-left">
                      <span aria-hidden className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-blue/10 text-blue-soft">
                        <Bot size={18} />
                      </span>
                      <span className="min-w-0">
                        <span className="block font-medium text-fg hover:underline">{a.name}</span>
                        <span className="block text-xs text-subtle">{a.description || "No description"}</span>
                      </span>
                    </button>
                  ),
                },
                { key: "status", label: "Status", render: (a) => <StatusChip tone={a.status === "published" ? "ok" : "neutral"} dot>{a.status === "published" ? "Published" : "Draft"}</StatusChip> },
                {
                  key: "tools",
                  label: "Can do",
                  render: (a) => (
                    <span className="flex flex-wrap gap-1.5">
                      {toolLabels(a.tools, tools).map((t) => (
                        <span key={t} className="rounded-full bg-sunken px-2.5 py-0.5 text-xs font-medium text-muted">
                          {t}
                        </span>
                      ))}
                    </span>
                  ),
                },
              ]}
            />
          )}
        </Card>
      )}

      {tab === "library" && (
        <ul className="grid gap-3 md:grid-cols-2 xl:grid-cols-3" aria-label="Ready-made agents">
          {templates.map((t) => (
            <li key={t.id}>
              <Card className="flex h-full flex-col gap-3">
                <div className="flex items-start justify-between gap-2">
                  <h2 className="text-base font-semibold text-fg">{t.name}</h2>
                  <StatusChip>{t.audience}</StatusChip>
                </div>
                <p className="flex-1 text-sm text-muted">{t.description}</p>
                <p className="text-xs text-subtle">Can: {toolLabels(t.tools, tools).join(", ")}</p>
                {isAdmin ? (
                  <Button onClick={() => setEditor({ mode: "create", input: inputFromTemplate(t, current.id) })}>Use this template</Button>
                ) : (
                  <p className="text-xs text-subtle">Ask an organisation admin to add this agent.</p>
                )}
              </Card>
            </li>
          ))}
        </ul>
      )}

      <Sheet open={!!open && !editor} onClose={() => setOpenId(null)} title={open?.name ?? "Agent"} side="right">
        {open && (
          <AgentDetails
            agent={open}
            tools={tools}
            graphName={graphName(open.graph_id)}
            isAdmin={isAdmin}
            onUse={() => {
              selectAgent(open.graph_id, open.id);
              nav("/app/ask");
            }}
            onEdit={() => setEditor({ mode: "edit", id: open.id, input: inputFromAgent(open) })}
            onPublish={async (p) => {
              await setAgentPublished(open.id, p);
              await load();
            }}
            onDelete={async () => {
              await deleteAgent(open.id);
              setOpenId(null);
              await load();
            }}
            onRestore={async (v: AgentVersion) => {
              await updateAgent(open.id, inputFromVersion(v), `Restored from v${v.version}`);
              await load();
            }}
          />
        )}
      </Sheet>
      <Sheet open={!!editor} onClose={() => setEditor(null)} title={editor?.mode === "edit" ? "Edit agent" : "New agent"} side="right">
        {editor && options && <AgentForm initial={editor.input} options={options} graphs={graphs} submitLabel={editor.mode === "edit" ? "Save changes" : "Save as draft"} onSubmit={save} onCancel={() => setEditor(null)} />}
      </Sheet>
    </div>
  );
}

function AgentDetails({ agent, tools, graphName, isAdmin, onUse, onEdit, onPublish, onDelete, onRestore }: { agent: Agent; tools: { id: string; label: string }[]; graphName: string; isAdmin: boolean; onUse: () => void; onEdit: () => void; onPublish: (p: boolean) => Promise<void>; onDelete: () => Promise<void>; onRestore: (v: AgentVersion) => Promise<void> }) {
  const [error, setError] = useState<string | null>(null);
  const [confirm, setConfirm] = useState(false);
  const [busy, setBusy] = useState(false);
  async function act(fn: () => Promise<void>) {
    setBusy(true);
    setError(null);
    try {
      await fn();
    } catch (e) {
      setError(String(e instanceof Error ? e.message : e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="space-y-5 p-4">
      <div className="flex flex-wrap items-center gap-2">
        <StatusChip tone={agent.status === "published" ? "ok" : "neutral"} dot>{agent.status === "published" ? "Published" : "Draft"}</StatusChip>
        <StatusChip>{graphName}</StatusChip>
      </div>
      <p className="text-sm text-muted">{agent.description || "No description."}</p>
      <section aria-label="Can do">
        <h3 className="mb-1 text-sm font-semibold text-fg">Can do</h3>
        <ul className="flex flex-wrap gap-1.5">
          {toolLabels(agent.tools, tools as never).map((t) => (
            <li key={t}><StatusChip tone="info">{t}</StatusChip></li>
          ))}
        </ul>
      </section>
      {agent.instructions && (
        <section aria-label="Instructions">
          <h3 className="mb-1 text-sm font-semibold text-fg">Instructions</h3>
          <p className="whitespace-pre-wrap rounded-md bg-sunken p-3 text-sm text-fg">{agent.instructions}</p>
        </section>
      )}
      <div className="flex flex-wrap gap-2">
        <Button variant="primary" onClick={onUse}>Ask this agent</Button>
        {isAdmin && <Button onClick={onEdit}>Edit</Button>}
        {isAdmin && (
          <Button disabled={busy} onClick={() => void act(() => onPublish(agent.status !== "published"))}>
            {agent.status === "published" ? "Unpublish" : "Publish"}
          </Button>
        )}
      </div>
      {error && <ErrorNotice error={error} />}
      {isAdmin && (
        <section aria-label="History" className="space-y-2 border-t border-line pt-4">
          <h3 className="text-sm font-semibold text-fg">History</h3>
          <VersionHistory agent={agent} onRestore={onRestore} />
        </section>
      )}
      {isAdmin && (
        <section aria-label="Runs" className="space-y-2 border-t border-line pt-4">
          <h3 className="text-sm font-semibold text-fg">Recent runs</h3>
          <RunsTable agentId={agent.id} />
        </section>
      )}
      {isAdmin && (
        <section aria-label="Delete" className="border-t border-line pt-4">
          {confirm ? (
            <div className="flex flex-wrap items-center gap-3">
              <p className="text-sm text-fg">Delete this agent? Its run history is kept.</p>
              <Button variant="danger" disabled={busy} onClick={() => void act(onDelete)}>Yes, delete agent</Button>
              <Button variant="ghost" onClick={() => setConfirm(false)}>Cancel</Button>
            </div>
          ) : (
            <Button variant="danger" onClick={() => setConfirm(true)}>Delete agent</Button>
          )}
        </section>
      )}
    </div>
  );
}
