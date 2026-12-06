import { Copy, KeyRound, Plus } from "lucide-react";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { ErrorNotice } from "../components/ErrorNotice";
import { PageHeader } from "../components/PageHeader";
import { Button, Card, DataTable, EmptyState, Sheet, Skeleton, StatusChip } from "../components/ui";
import { createApiClient, listApiClients, revokeApiClient, SCOPES, snippets, validateClient, type ApiClient, type CreatedKey, type Scope } from "../lib/apiKeys";
import { listAgents, type Agent } from "../lib/agents";
import { useAuth } from "../lib/auth";
import { useGraph } from "../lib/graphContext";

const INPUT = "touch mt-1 w-full rounded-md border border-line bg-surface px-3 text-sm text-fg placeholder:text-subtle";
const when = (iso?: string | null) => (iso ? new Date(iso).toLocaleDateString(undefined, { year: "numeric", month: "short", day: "numeric" }) : "Never");

/** Keys for other systems and AI tools to read from RippleOps. Admins only. */
export function ApiKeys() {
  const { can } = useAuth();
  const isAdmin = can("api_keys");
  const { graphs } = useGraph();
  const [clients, setClients] = useState<ApiClient[] | null>(null);
  const [agents, setAgents] = useState<Agent[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [created, setCreated] = useState<CreatedKey | null>(null);
  const [revoking, setRevoking] = useState<ApiClient | null>(null);

  const load = useCallback(async () => {
    try {
      setClients(await listApiClients());
      setError(null);
    } catch (e) {
      setError(String(e instanceof Error ? e.message : e));
      setClients([]);
    }
  }, []);
  useEffect(() => {
    if (isAdmin) {
      void load();
      listAgents().then(setAgents).catch(() => setAgents([]));
    }
  }, [isAdmin, load]);

  if (!isAdmin) return <EmptyState title="Admins only" description="Ask an organisation admin to create an API key for you." />;
  const graphName = (id: string) => graphs.find((g) => g.id === id)?.name ?? (id === "default" ? "Default" : id);
  const agentName = (id?: string) => agents.find((a) => a.id === id)?.name ?? id;

  return (
    <div className="space-y-5">
      <PageHeader
        title="API keys"
        description="Let other systems and AI tools search RippleOps and ask it questions. Keys can only read. They cannot create work orders or change anything."
        actions={
          <Button variant="primary" onClick={() => setCreating(true)}>
            <Plus aria-hidden size={16} /> New key
          </Button>
        }
      />
      {error && <ErrorNotice error={error} />}
      {clients === null ? (
        <Skeleton className="h-32 w-full" />
      ) : (
        <Card padded={false} className="overflow-hidden">
          <DataTable
            caption="API keys"
            rows={clients}
            rowKey={(c) => c.id}
            empty={<EmptyState title="No keys yet" description="Create one to let a dashboard, script or AI tool use your knowledge." />}
            columns={[
              {
                key: "name",
                label: "Key",
                render: (c) => (
                  <span className="block">
                    <span className="block font-medium text-fg">{c.name}</span>
                    <span className="block font-mono text-xs text-subtle">{c.key_prefix}…</span>
                  </span>
                ),
              },
              { key: "graph", label: "Graph", render: (c) => <span>{graphName(c.graph_id)}{c.agent_id ? <span className="block text-xs text-subtle">Agent: {agentName(c.agent_id)}</span> : null}</span> },
              { key: "scopes", label: "Can", render: (c) => <span className="text-muted">{c.scopes.join(", ")}</span> },
              { key: "last", label: "Last used", render: (c) => <span className="text-muted">{when(c.last_used_at)}</span> },
              {
                key: "status",
                label: "Status",
                render: (c) =>
                  c.revoked_at ? (
                    <StatusChip tone="neutral">Revoked</StatusChip>
                  ) : (
                    <span className="flex items-center gap-2">
                      <StatusChip tone="ok" dot>Active</StatusChip>
                      <Button variant="ghost" onClick={() => setRevoking(c)} aria-label={`Revoke ${c.name}`}>
                        Revoke
                      </Button>
                    </span>
                  ),
              },
            ]}
          />
        </Card>
      )}

      <Sheet open={creating} onClose={() => setCreating(false)} title="New API key" side="right">
        <CreateForm
          graphs={graphs.map((g) => ({ id: g.id, name: g.name }))}
          agents={agents.filter((a) => a.status === "published" && a.graph_id === "default")}
          onCreated={(k) => {
            setCreating(false);
            setCreated(k);
            void load();
          }}
        />
      </Sheet>

      <Sheet open={!!created} onClose={() => setCreated(null)} title="Your new key" side="right">
        {created && <KeyReveal created={created} />}
      </Sheet>

      <Sheet open={!!revoking} onClose={() => setRevoking(null)} title="Revoke key" side="right">
        {revoking && (
          <div className="space-y-3 p-1">
            <p className="text-sm text-fg">
              Revoke <strong>{revoking.name}</strong>? Anything using it stops working within seconds. This cannot be undone; you can make a new key.
            </p>
            <div className="flex gap-2">
              <Button
                variant="danger"
                onClick={() =>
                  void revokeApiClient(revoking.id)
                    .then(() => {
                      setRevoking(null);
                      return load();
                    })
                    .catch((e) => setError(String(e instanceof Error ? e.message : e)))
                }
              >
                Revoke key
              </Button>
              <Button variant="secondary" onClick={() => setRevoking(null)}>
                Keep it
              </Button>
            </div>
          </div>
        )}
      </Sheet>
    </div>
  );
}

function CreateForm({ graphs, agents, onCreated }: { graphs: { id: string; name: string }[]; agents: Agent[]; onCreated: (k: CreatedKey) => void }) {
  const [name, setName] = useState("");
  const [graph, setGraph] = useState("default");
  const [agent, setAgent] = useState("");
  const [scopes, setScopes] = useState<Scope[]>(["search"]);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const toggle = (s: Scope) => setScopes((cur) => (cur.includes(s) ? cur.filter((x) => x !== s) : [...cur, s]));

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const bad = validateClient(name, scopes);
    if (bad) return setError(bad);
    setBusy(true);
    setError(null);
    try {
      onCreated(await createApiClient({ name: name.trim(), graph_id: graph, agent_id: graph === "default" && agent ? agent : undefined, scopes }));
    } catch (err) {
      setError(String(err instanceof Error ? err.message : err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <form onSubmit={submit} className="space-y-4 p-1">
      {error && <ErrorNotice error={error} />}
      <label className="block text-sm font-medium text-fg">
        Name
        <input className={INPUT} value={name} onChange={(e) => setName(e.target.value)} placeholder="For example: Plant dashboard" maxLength={80} />
      </label>
      <label className="block text-sm font-medium text-fg">
        Graph
        <select className={INPUT} value={graph} onChange={(e) => setGraph(e.target.value)}>
          {graphs.map((g) => (
            <option key={g.id} value={g.id}>
              {g.name}
            </option>
          ))}
        </select>
      </label>
      <label className="block text-sm font-medium text-fg">
        Agent (optional)
        <select className={INPUT} value={agent} onChange={(e) => setAgent(e.target.value)} disabled={graph !== "default"}>
          <option value="">The default assistant</option>
          {agents.map((a) => (
            <option key={a.id} value={a.id}>
              {a.name}
            </option>
          ))}
        </select>
        <span className="mt-1 block text-xs font-normal text-subtle">{graph !== "default" ? "Agents can only be used with keys on the default graph for now." : "Answers follow this agent's instructions and tools. Only read tools are ever used."}</span>
      </label>
      <fieldset className="space-y-2">
        <legend className="text-sm font-medium text-fg">This key can</legend>
        {SCOPES.map((s) => (
          <label key={s.id} className="touch flex cursor-pointer items-start gap-3 text-sm">
            <input type="checkbox" className="mt-1 h-5 w-5" checked={scopes.includes(s.id)} onChange={() => toggle(s.id)} />
            <span>
              <span className="block font-medium text-fg">{s.label}</span>
              <span className="block text-xs text-muted">{s.help}</span>
            </span>
          </label>
        ))}
      </fieldset>
      <Button type="submit" variant="primary" disabled={busy}>
        <KeyRound aria-hidden size={16} /> Create key
      </Button>
    </form>
  );
}

function KeyReveal({ created }: { created: CreatedKey }) {
  const [copied, setCopied] = useState(false);
  const examples = snippets(window.location.origin, created.key, created.client.scopes);
  const copy = async (text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
    } catch {
      setCopied(false);
    }
  };
  return (
    <div className="space-y-4 p-1">
      <p role="status" className="text-sm text-fg">
        Copy this key now. It is shown once and cannot be recovered; if you lose it, revoke it and make a new one.
      </p>
      <div className="flex items-center gap-2">
        <code aria-label="API key" className="min-w-0 flex-1 break-all rounded-md border border-line bg-sunken p-3 font-mono text-xs text-fg">
          {created.key}
        </code>
        <Button variant="secondary" onClick={() => void copy(created.key)}>
          <Copy aria-hidden size={16} /> {copied ? "Copied" : "Copy"}
        </Button>
      </div>
      {examples.map((ex) => (
        <section key={ex.label} aria-label={ex.label} className="space-y-1">
          <h3 className="text-sm font-semibold text-fg">{ex.label}</h3>
          <pre tabIndex={0} className="overflow-x-auto rounded-md border border-line bg-sunken p-3 font-mono text-xs text-fg">
            {ex.code}
          </pre>
        </section>
      ))}
    </div>
  );
}
