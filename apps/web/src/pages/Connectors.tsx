import { CountUp } from "../bits/CountUp";
import { SpotlightCard } from "../bits/SpotlightCard";
import { FileText, Folder, GitBranch, HardDrive, MessageSquare, Plus, Server, Ticket, Webhook, type LucideIcon } from "lucide-react";
import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import {
  getConnectorCatalog,
  ingestConnectorDocument,
  listConnectors,
  registerConnector,
  startOAuth,
  syncConnector,
  probeServer,
  completeMcpSignIn,
  deleteConnector,
  type SyncRun,
  testConnector,
  type CatalogItem,
  type Connector,
} from "../lib/api";
import { connectorState } from "../lib/connectorStatus";
import { useGraph } from "../lib/graphContext";
import { PageHeader } from "../components/PageHeader";
import { ErrorNotice } from "../components/ErrorNotice";
import type { ServerTool } from "../lib/api";
import { ToolApproval } from "../components/ToolApproval";
import { McpSignIn, SIGN_IN_KEY } from "../components/McpSignIn";
import { Button, Card, EmptyState, Sheet, Skeleton, StatusChip, cx } from "../components/ui";

const OAUTH_BY_KIND: Record<string, string> = { gdrive: "google", "google-drive": "google", slack: "slack", jira: "atlassian", sharepoint: "microsoft", github: "github" };

/** Every setup field a connector template can ask for. A template lists which of these it needs. */
const FIELDS: Record<string, { label: string; placeholder?: string; required?: boolean; secret?: boolean }> = {
  channels: { label: "Slack channels", placeholder: "#maintenance, #line-3", required: true },
  slack_user_token: { label: "Slack user token (xoxp)", placeholder: "xoxp-…", secret: true },
  slack_bot_token: { label: "Slack bot token (xoxb), if you use one", placeholder: "xoxb-…", secret: true },
  api_token: { label: "API token", placeholder: "From your Atlassian account", required: true, secret: true },
  github_token: { label: "GitHub access token (read access)", placeholder: "ghp_…", required: true, secret: true },
  space: { label: "Confluence space key (optional)", placeholder: "OPS" },
  tool: { label: "Read tool to call", placeholder: "list_documents", required: true },
  tool_args: { label: "Tool arguments (JSON, optional)", placeholder: '{"folder": "maintenance"}' },
  poll_minutes: { label: "Poll every (minutes, 5 or more; blank = by hand only)", placeholder: "60" },
  path: { label: "Folder path", placeholder: "/path/to/docs", required: true },
  endpoint: { label: "MCP endpoint URL", placeholder: "https://…/mcp" },
  base_url: { label: "Jira base URL", placeholder: "https://your-domain.atlassian.net", required: true },
  email: { label: "Atlassian email", placeholder: "you@company.com", required: true },
  project: { label: "Project key (optional)", placeholder: "PAY" },
  secret_ref: { label: "Secret ref (token)", placeholder: "jira_tok → RIPPLEOPS_SECRET_jira_tok", required: true },
  channel_id: { label: "Slack channel ID", placeholder: "C01234567", required: true },
  owner: { label: "GitHub owner", placeholder: "acme", required: true },
  repo: { label: "GitHub repo", placeholder: "platform", required: true },
  drive_id: { label: "SharePoint drive ID", placeholder: "b!…" },
  site_id: { label: "SharePoint site ID (if no drive)", placeholder: "contoso.sharepoint.com,…" },
  folder_id: { label: "Drive folder ID (optional)", placeholder: "1abc…" },
  auth_headers: { label: "Authorization header (optional)", placeholder: "Bearer …" },
};

type Scope = "selected" | "everything" | "references";

const SCOPES: { id: Scope; title: string; detail: string }[] = [
  { id: "selected", title: "Only what I choose", detail: "The channels, projects or folders named above, and nothing else. The safest default." },
  { id: "everything", title: "Everything permitted", detail: "All the connection's permissions allow: messages, files, people, records and how they relate." },
  { id: "references", title: "Links first, content when asked", detail: "Keep a link and the basics for each item. Full content is fetched only when a question needs it." },
];

/** How much of a connected system RippleOps takes in. Chosen per connection, so a chat tool and a CMMS can differ. */
function ScopeChoice({ value, onChange }: { value: Scope; onChange: (s: Scope) => void }) {
  return (
    <fieldset className="space-y-2">
      <legend className="text-sm font-medium text-fg">What to bring in</legend>
      {SCOPES.map((s) => (
        <label key={s.id} className={cx("flex cursor-pointer gap-3 rounded-lg border p-3 text-sm", value === s.id ? "border-blue bg-blue/5" : "border-line")}>
          <input type="radio" name="ingest-scope" value={s.id} checked={value === s.id} onChange={() => onChange(s.id)} className="mt-1" />
          <span>
            <span className="block font-medium text-fg">{s.title}</span>
            <span className="block text-muted">{s.detail}</span>
          </span>
        </label>
      ))}
    </fieldset>
  );
}

const INPUT = "touch mt-1 w-full rounded-md border border-line bg-surface px-3 text-sm text-fg placeholder:text-subtle";

function ago(iso?: string | null): string {
  if (!iso) return "Never";
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? "Never" : d.toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
}

/** Sources: one table of everything connected, a drawer per source, and a short wizard to add another. */
export function Connectors() {
  const [connectors, setConnectors] = useState<Connector[] | null>(null);
  const [catalog, setCatalog] = useState<CatalogItem[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [openId, setOpenId] = useState<string | null>(null);
  const [adding, setAdding] = useState(false);
  const { current: graph, canWrite } = useGraph();

  const refresh = useCallback(async () => {
    try {
      const [listed, cat] = await Promise.all([listConnectors(), getConnectorCatalog()]);
      setConnectors(listed.connectors ?? []);
      setCatalog(cat.catalog ?? []);
      setError(null);
    } catch (e) {
      setError(String(e));
      setConnectors((c) => c ?? []);
    }
  }, []);
  useEffect(() => {
    void refresh();
  }, [refresh]);

  // Back from a server's sign-in page: hand the code to the service, which finishes signing in.
  const [signInNote, setSignInNote] = useState<{ ok: boolean; text: string } | null>(null);
  useEffect(() => {
    const q = new URLSearchParams(window.location.search);
    const state = q.get("state");
    if (!state || !(q.get("code") || q.get("error"))) return;
    let id: string | null = null;
    try {
      id = sessionStorage.getItem(SIGN_IN_KEY);
      sessionStorage.removeItem(SIGN_IN_KEY);
    } catch {
      id = null;
    }
    if (!id) return;
    window.history.replaceState(null, "", window.location.pathname);
    void completeMcpSignIn({ state, code: q.get("code") ?? undefined, error: q.get("error") ?? undefined })
      .then(async () => {
        setSignInNote({ ok: true, text: "Signed in. RippleOps can read from this server now." });
        await refresh();
        setOpenId(id);
      })
      .catch((e) => setSignInNote({ ok: false, text: String((e as Error).message || e) }));
  }, [refresh]);

  const open = connectors?.find((c) => c.id === openId) ?? null;

  return (
    <div className="space-y-5">
      <PageHeader
        title="Sources"
        description={`Where answers come from. Connect a source, test it, sync it into the graph, then ask. Syncing writes into "${graph.name}".`}
        actions={
          <Button variant="primary" disabled={!canWrite} title={canWrite ? undefined : "This graph is read-only for you"} onClick={() => setAdding(true)}>
            <Plus aria-hidden size={16} /> Add source
          </Button>
        }
      />
      {!canWrite && (
        <p role="status" className="rounded-md border border-line bg-surface px-4 py-2 text-sm text-muted">
          You can read "{graph.name}" but not change it, so syncing and adding sources are turned off.
        </p>
      )}
      {error && <ErrorNotice error={error} onRetry={() => void refresh()} />}
      {signInNote && (
        <p role={signInNote.ok ? "status" : "alert"} className={cx("rounded-md border px-4 py-2 text-sm", signInNote.ok ? "border-ok/40 bg-ok/10 text-ok" : "border-danger/40 bg-danger/10 text-danger")}>
          {signInNote.text}
        </p>
      )}

      {connectors === null ? (
        <Card className="space-y-2">
          <Skeleton className="h-12 w-full" />
          <Skeleton className="h-12 w-full" />
        </Card>
      ) : connectors.length === 0 ? (
        <EmptyState
          title="No sources yet"
          description="Connect Google Drive, Jira, Slack, GitHub, a folder or an MCP server and RippleOps indexes it into the graph."
          action={
            <Button variant="primary" onClick={() => setAdding(true)}>
              Add your first source
            </Button>
          }
        />
      ) : (
        <Card padded={false} className="overflow-hidden">
          <ul aria-label="Connected sources" className="divide-y divide-hairline">
            {connectors.map((c) => {
              const st = connectorState(c);
              const Icon = kindIcon(c.kind);
              return (
                <li key={c.id}>
                  <SpotlightCard frame="" onClick={() => setOpenId(c.id)} className="pressable flex w-full items-center gap-4 px-4 py-3 text-left hover:bg-fg/[0.03] sm:px-5">
                    <span aria-hidden className="flex h-12 w-12 shrink-0 items-center justify-center rounded-lg border border-line bg-surface text-muted shadow-[0_1px_2px_rgba(0,0,0,0.04)]">
                      <Icon size={20} />
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-base font-semibold text-fg">{c.name}</span>
                      <span className="block truncate text-sm text-subtle">
                        {c.kind} · <CountUp to={c.docs_ingested ?? 0} /> documents{c.last_sync_at ? ` · synced ${ago(c.last_sync_at)}` : ""}
                      </span>
                    </span>
                    <StatusChip tone={st.tone} dot>
                      {st.label}
                    </StatusChip>
                  </SpotlightCard>
                </li>
              );
            })}
            <li>
              <button type="button" disabled={!canWrite} onClick={() => setAdding(true)} className="pressable flex w-full items-center gap-4 px-4 py-3 text-left text-sm font-semibold text-fg hover:bg-fg/[0.03] disabled:opacity-50 sm:px-5">
                <span aria-hidden className="flex h-12 w-12 items-center justify-center rounded-full border border-line-control">
                  <Plus size={20} />
                </span>
                Add another source
              </button>
            </li>
          </ul>
        </Card>
      )}

      <p className="text-sm text-muted">
        After a sync, <Link className="font-semibold text-blue-soft underline underline-offset-2" to="/app/ask">ask a question</Link> or look at the{" "}
        <Link className="font-semibold text-blue-soft underline underline-offset-2" to="/app/knowledge/graph">graph</Link>. Pipeline runs are on the{" "}
        <Link className="font-semibold text-blue-soft underline underline-offset-2" to="/app/knowledge/runs">Ingest</Link> page.
      </p>

      <Sheet open={!!open} onClose={() => setOpenId(null)} title={open?.name ?? "Source"} side="right">
        {open && <SourceDetails connector={open} onChanged={refresh} onRemoved={() => { setOpenId(null); void refresh(); }} />}
      </Sheet>
      <Sheet open={adding} onClose={() => setAdding(false)} title="Add a source" side="right">
        <AddSource catalog={catalog} connectors={connectors ?? []} onAdded={async (c) => { setAdding(false); await refresh(); if (c?.id) setOpenId(c.id); }} />
      </Sheet>
    </div>
  );
}

const SCOPE_LABEL: Record<string, string> = { selected: "Only what was chosen", everything: "Everything permitted", references: "Links first" };

/** The last syncs of a connection: when, how each ended, what it brought in. A failure keeps its reason. */
function SyncHistory({ runs }: { runs: SyncRun[] }) {
  if (runs.length === 0) return <p className="text-sm text-muted">No sync yet. Sync now to bring the first documents in.</p>;
  return (
    <ol aria-label="Sync history" className="divide-y divide-line rounded-md border border-line text-sm">
      {runs.map((r, i) => (
        <li key={`${r.at}-${i}`} className="space-y-1 px-3 py-2">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <StatusChip tone={r.status === "ok" ? "ok" : "danger"}>{r.status === "ok" ? "Synced" : "Failed"}</StatusChip>
            <span className="text-fg">{ago(r.at)}</span>
            {r.status === "ok" && (
              <span className="text-muted">
                {r.docs ?? 0} {r.docs === 1 ? "document" : "documents"}
              </span>
            )}
            {r.seconds !== undefined && <span className="ml-auto tabular-nums text-subtle">{r.seconds}s</span>}
          </div>
          {r.error && <p className="break-words text-danger">{r.error}</p>}
        </li>
      ))}
    </ol>
  );
}

/** Disconnect, in two steps, saying plainly what goes and what stays. */
function Disconnect({ connector, onRemoved, disabled }: { connector: Connector; onRemoved: () => void; disabled: boolean }) {
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  async function go() {
    setBusy(true);
    setError(null);
    try {
      await deleteConnector(connector.id);
      onRemoved();
    } catch (e) {
      setError(`Could not disconnect. ${String(e)}`);
      setBusy(false);
    }
  }
  if (!asking) {
    return (
      <Button variant="ghost" disabled={disabled} onClick={() => setAsking(true)} className="text-danger">
        Disconnect…
      </Button>
    );
  }
  return (
    <div role="group" aria-label={`Disconnect ${connector.name}`} className="space-y-3 rounded-lg border border-danger/40 bg-danger/5 p-3 text-sm">
      <p className="text-fg">
        Disconnect <strong>{connector.name}</strong>? Its settings and stored sign-in details are removed and it stops syncing. What it has already added to the graph stays; the graph cannot remove it yet.
      </p>
      {error && <p role="alert" className="text-danger">{error}</p>}
      <div className="flex gap-2">
        <Button variant="danger" disabled={busy} onClick={() => void go()}>
          {busy ? "Disconnecting…" : "Disconnect"}
        </Button>
        <Button variant="ghost" disabled={busy} onClick={() => setAsking(false)}>
          Keep it
        </Button>
      </div>
    </div>
  );
}

function SourceDetails({ connector: c, onChanged, onRemoved }: { connector: Connector; onChanged: () => Promise<void>; onRemoved: () => void }) {
  const st = connectorState(c);
  const { current: graph, canWrite } = useGraph();
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [title, setTitle] = useState("");
  const [text, setText] = useState("");

  async function act(label: string, fn: () => Promise<string>) {
    setBusy(true);
    setNote(null);
    setError(null);
    try {
      setNote(await fn());
      await onChanged();
    } catch (e) {
      setError(`${label} failed. ${String(e)}`);
    } finally {
      setBusy(false);
    }
  }
  const rows: [string, string | undefined][] = [
    ["Id", c.id],
    ["Type", c.kind],
    ["Endpoint", c.endpoint],
    ["Path", c.metadata?.path ? String(c.metadata.path) : undefined],
    ["Documents", String(c.docs_ingested ?? 0)],
    ["Last synced", ago(c.last_sync_at)],
    ["Next sync", c.next_sync_at ? ago(c.next_sync_at) : undefined],
    ["Brings in", c.metadata?.ingest_scope ? SCOPE_LABEL[String(c.metadata.ingest_scope)] : undefined],
    ["Tools found", c.capabilities?.tools?.length ? String(c.capabilities.tools.length) : undefined],
  ];

  return (
    <div className="space-y-5 p-4">
      <StatusChip tone={st.tone} dot>
        {st.label}
      </StatusChip>
      {c.last_error && (
        <p role="alert" className="rounded-md border border-danger/40 bg-danger/10 p-3 text-sm text-danger break-words">
          {c.last_error}
        </p>
      )}
      <dl className="divide-y divide-line rounded-md border border-line text-sm">
        {rows.filter(([, v]) => v).map(([k, v]) => (
          <div key={k} className="grid grid-cols-[110px_minmax(0,1fr)] gap-2 px-3 py-2">
            <dt className="text-muted">{k}</dt>
            <dd className="break-all text-fg">{v}</dd>
          </div>
        ))}
      </dl>
      <div className="flex flex-wrap gap-2">
        <Button variant="primary" disabled={busy || !canWrite} onClick={() => void act("Sync", async () => { const out = await syncConnector(c.id); const s = (out as { sync?: { docs?: number; chunks?: number } }).sync; return `Synced ${s?.docs ?? 0} documents, ${s?.chunks ?? 0} chunks.`; })}>
          {busy ? "Working…" : "Sync now"}
        </Button>
        <Button disabled={busy || !canWrite} onClick={() => void act("Test", async () => { await testConnector(c.id); return "Connection works."; })}>
          Test connection
        </Button>
      </div>
      {note && <p role="status" className="rounded-md border border-ok/40 bg-ok/10 px-3 py-2 text-sm text-ok">{note}</p>}
      {error && <ErrorNotice error={error} />}

      {c.tools_state && c.endpoint && /^https?:/.test(c.endpoint) && <McpSignIn connector={c} canEdit={canWrite} />}

      <ToolApproval connector={c} onChanged={onChanged} canEdit={canWrite} />

      <section aria-labelledby={`hist-${c.id}`} className="space-y-2">
        <h3 id={`hist-${c.id}`} className="text-sm font-semibold text-fg">History</h3>
        <SyncHistory runs={c.history ?? []} />
      </section>

      <details className="rounded-md border border-line">
        <summary className="touch cursor-pointer px-3 py-3 text-sm font-semibold text-fg">Push a document by hand</summary>
        <form
          className="space-y-3 border-t border-line p-3"
          onSubmit={(e: FormEvent) => {
            e.preventDefault();
            void act("Push", async () => {
              const out = (await ingestConnectorDocument({ connector_id: c.id, title: title.trim() || "Untitled", text, content_type: "txt" })) as { chunks?: number };
              setText("");
              return `Pushed into the graph (${out.chunks ?? 0} chunks).`;
            });
          }}
        >
          <label className="block text-sm text-muted">
            Title
            <input value={title} onChange={(e) => setTitle(e.target.value)} className={INPUT} placeholder="Document title" />
          </label>
          <label className="block text-sm text-muted">
            Text
            <textarea value={text} onChange={(e) => setText(e.target.value)} rows={5} className={cx(INPUT, "py-2")} placeholder="Paste knowledge to ground answers…" />
          </label>
          <Button type="submit" disabled={busy || !text.trim() || !canWrite}>
            Push to "{graph.name}"
          </Button>
        </form>
      </details>

      <div className="border-t border-line pt-4">
        <Disconnect connector={c} onRemoved={onRemoved} disabled={busy || !canWrite} />
      </div>
    </div>
  );
}

function AddSource({ catalog, connectors, onAdded }: { catalog: CatalogItem[]; connectors: Connector[]; onAdded: (c?: Connector) => Promise<void> }) {
  const [selected, setSelected] = useState<CatalogItem | null>(null);
  const [filter, setFilter] = useState<"all" | "connected" | "available">("all");
  const [id, setId] = useState("");
  const [name, setName] = useState("");
  const [values, setValues] = useState<Record<string, string>>({});
  const [scope, setScope] = useState<Scope>("selected");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [probe, setProbe] = useState<{ tools: ServerTool[] } | "checking" | null>(null);
  const [probeError, setProbeError] = useState<string | null>(null);

  const isConnected = (item: CatalogItem) => connectors.some((c) => c.kind === item.kind || c.metadata?.template_id === item.id || c.id === item.id);
  const shown = useMemo(() => catalog.filter((i) => (filter === "all" ? true : filter === "connected" ? isConnected(i) : !isConnected(i))), [catalog, connectors, filter]); // eslint-disable-line react-hooks/exhaustive-deps

  function pick(item: CatalogItem) {
    setSelected(item);
    setId(item.id);
    setName(item.name);
    setValues({});
    setScope("selected");
    setError(null);
    setProbe(null);
    setProbeError(null);
  }
  async function check() {
    setProbe("checking");
    setProbeError(null);
    try {
      const out = await probeServer((values.endpoint ?? "").trim(), (values.auth_headers ?? "").trim());
      setProbe({ tools: out.tools });
    } catch (e) {
      setProbe(null);
      setProbeError(String((e as Error).message || e));
    }
  }
  const provider = selected ? OAUTH_BY_KIND[selected.kind] || OAUTH_BY_KIND[selected.id] : undefined;

  async function oauth() {
    if (!selected || !provider) return;
    setBusy(true);
    setError(null);
    try {
      const out = await startOAuth(provider, { redirect_uri: `${window.location.origin}/app/knowledge/connectors`, connector_id: id.trim() || selected.id });
      window.open(out.authorize_url, "_blank", "noopener,noreferrer");
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }

  async function connect(e: FormEvent) {
    e.preventDefault();
    if (!selected) return;
    setBusy(true);
    setError(null);
    try {
      const payload: Record<string, unknown> = { template_id: selected.id, app_id: id.trim() || selected.id, name: name.trim() || selected.name, kind: selected.kind, mode: selected.mode, transport: selected.transport, description: selected.description };
      for (const [k, v] of Object.entries(values)) {
        if (!v.trim() || !selected.fields.includes(k)) continue;
        if (k === "auth_headers") payload.auth_headers = { Authorization: v.trim() };
        else payload[k] = v.trim();
      }
      if (selected.fields.includes("poll_minutes")) payload.ingest_scope = scope;
      const out = (await registerConnector(payload)) as { connector?: Connector };
      await onAdded(out.connector);
    } catch (err) {
      setError(String(err));
      setBusy(false);
    }
  }

  if (!selected) {
    return (
      <div className="space-y-4 p-4">
        <div role="group" aria-label="Show" className="flex gap-1.5">
          {(["all", "available", "connected"] as const).map((f) => (
            <button key={f} type="button" aria-pressed={filter === f} onClick={() => setFilter(f)} className={cx("pressable touch rounded-full border px-3 text-sm capitalize", filter === f ? "border-blue bg-blue/10 font-semibold text-fg" : "border-line text-muted")}>
              {f}
            </button>
          ))}
        </div>
        {shown.length === 0 ? (
          <p className="text-sm text-muted">Nothing in this view.</p>
        ) : (
          <ul className="grid gap-3 sm:grid-cols-2">
            {shown.map((item) => (
              <li key={item.id}>
                <button type="button" onClick={() => pick(item)} className="pressable flex aspect-[3/2] min-h-32 w-full flex-col rounded-xl border border-line bg-surface p-4 text-left hover:border-blue/60">
                  <span className="flex items-start justify-between gap-2">
                    <span className="font-semibold text-fg">{item.name}</span>
                    <span className="text-xs uppercase tracking-wider text-subtle">{item.category}</span>
                  </span>
                  <span className="mt-2 line-clamp-3 flex-1 text-sm text-muted">{item.description}</span>
                  <span className="text-xs font-semibold text-blue-soft">
                    {[item.capabilities.indexing && "Indexing", item.capabilities.tools && "Tools", isConnected(item) && "Already connected"].filter(Boolean).join(" · ")}
                  </span>
                </button>
              </li>
            ))}
          </ul>
        )}
      </div>
    );
  }

  return (
    <form onSubmit={connect} className="space-y-3 p-4">
      <h3 className="text-base font-semibold text-fg">Set up {selected.name}</h3>
      <label className="block text-sm text-muted">
        Source id
        <input required value={id} onChange={(e) => setId(e.target.value)} className={INPUT} />
      </label>
      <label className="block text-sm text-muted">
        Display name
        <input required value={name} onChange={(e) => setName(e.target.value)} className={INPUT} />
      </label>
      {selected.fields.filter((f) => FIELDS[f]).map((f) => (
        <label key={f} className="block text-sm text-muted">
          {FIELDS[f].label}
          <input type={FIELDS[f].secret ? "password" : "text"} autoComplete="off" required={FIELDS[f].required} value={values[f] ?? ""} onChange={(e) => setValues((v) => ({ ...v, [f]: e.target.value }))} placeholder={FIELDS[f].placeholder} className={INPUT} />
        </label>
      ))}
      {selected.fields.includes("endpoint") && selected.fields.includes("tool") && (
        <div className="space-y-2">
          <Button disabled={busy || probe === "checking" || !(values.endpoint ?? "").trim()} onClick={() => void check()}>
            {probe === "checking" ? "Checking…" : "Check the server"}
          </Button>
          {probeError && <p role="alert" className="break-words rounded-md border border-danger/40 bg-danger/10 px-3 py-2 text-sm text-danger">{probeError}</p>}
          {probe && probe !== "checking" && (
            <div role="status" className="space-y-2 rounded-md border border-line p-3 text-sm">
              <p className="text-fg">Reached the server. It offers {probe.tools.length} {probe.tools.length === 1 ? "tool" : "tools"}; choose one to read from.</p>
              <ul aria-label="Tools found" className="space-y-1">
                {probe.tools.map((t) => (
                  <li key={t.name} className="flex flex-wrap items-center gap-2">
                    {t.approvable ? (
                      <button type="button" aria-pressed={values.tool === t.name} onClick={() => setValues((v) => ({ ...v, tool: t.name }))} className="pressable touch rounded-md border border-line px-2 font-medium text-fg aria-pressed:border-blue aria-pressed:bg-blue/10">
                        {t.name}
                      </button>
                    ) : (
                      <span className="font-medium text-muted">{t.name}</span>
                    )}
                    <StatusChip tone={t.hint === "read_only" ? "ok" : t.hint === "writes" ? "danger" : "neutral"}>{t.hint === "read_only" ? "Says it only reads" : t.hint === "writes" ? "Says it changes data" : "No hint"}</StatusChip>
                    {!t.approvable && <span className="text-subtle">Cannot be used: RippleOps only reads.</span>}
                  </li>
                ))}
              </ul>
              <p className="text-muted">Nothing was called. You approve tools after connecting.</p>
            </div>
          )}
        </div>
      )}
      {selected.fields.includes("poll_minutes") && <ScopeChoice value={scope} onChange={setScope} />}
      {error && <ErrorNotice error={error} />}
      <div className="flex flex-wrap gap-2 pt-1">
        <Button type="submit" variant="primary" disabled={busy}>
          {busy ? "Connecting…" : "Connect"}
        </Button>
        {provider && (
          <Button disabled={busy} onClick={() => void oauth()}>
            Sign in with {provider}
          </Button>
        )}
        <Button variant="ghost" onClick={() => setSelected(null)}>
          Back
        </Button>
      </div>
    </form>
  );
}

/** One generic icon per kind of source (no brand logos). */
function kindIcon(kind?: string): LucideIcon {
  switch (kind) {
    case "filesystem":
      return Folder;
    case "slack":
    case "teams":
      return MessageSquare;
    case "jira":
    case "cmms":
      return Ticket;
    case "github":
      return GitBranch;
    case "gdrive":
    case "sharepoint":
      return HardDrive;
    case "mcp":
      return Server;
    case "webhook":
      return Webhook;
    default:
      return FileText;
  }
}
