import { FormEvent, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import {
  getConnectorCatalog,
  ingestConnectorDocument,
  listConnectors,
  registerConnector,
  startOAuth,
  syncConnector,
  testConnector,
  type CatalogItem,
  type Connector,
} from "../lib/api";

const OAUTH_BY_KIND: Record<string, string> = {
  gdrive: "google",
  "google-drive": "google",
  slack: "slack",
  jira: "atlassian",
  sharepoint: "microsoft",
  github: "github",
};
import { PageHeader } from "../components/PageHeader";
import { ErrorNotice } from "../components/ErrorNotice";

function statusChip(status?: string) {
  const s = (status || "not_connected").toLowerCase();
  const styles: Record<string, string> = {
    ready: "border-ok/40 bg-ok/15 text-ok",
    syncing: "border-blue/40 bg-blue/15 text-blue-soft",
    setup_incomplete: "border-warn/40 bg-warn/15 text-warn",
    error: "border-danger/40 bg-danger/15 text-danger",
    connected: "border-ok/40 bg-ok/15 text-ok",
    not_connected: "border-fg/15 bg-fg/5 text-muted",
  };
  const label = s.replace(/_/g, " ");
  return (
    <span className={`rounded-md border px-2 py-0.5 text-xs font-semibold capitalize ${styles[s] || styles.not_connected}`}>
      {label}
    </span>
  );
}

export function Connectors() {
  const [connectors, setConnectors] = useState<Connector[]>([]);
  const [catalog, setCatalog] = useState<CatalogItem[]>([]);
  const [showCatalog, setShowCatalog] = useState(false);
  const [selected, setSelected] = useState<CatalogItem | null>(null);
  const [appId, setAppId] = useState("");
  const [name, setName] = useState("");
  const [endpoint, setEndpoint] = useState("");
  const [path, setPath] = useState("");
  const [baseUrl, setBaseUrl] = useState("");
  const [email, setEmail] = useState("");
  const [project, setProject] = useState("");
  const [secretRef, setSecretRef] = useState("");
  const [channelId, setChannelId] = useState("");
  const [folderId, setFolderId] = useState("");
  const [owner, setOwner] = useState("");
  const [repo, setRepo] = useState("");
  const [driveId, setDriveId] = useState("");
  const [siteId, setSiteId] = useState("");
  const [authHeader, setAuthHeader] = useState("");
  const [title, setTitle] = useState("");
  const [text, setText] = useState("");
  const [pushId, setPushId] = useState("");
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [filter, setFilter] = useState<"all" | "connected" | "available">("all");

  async function refresh() {
    try {
      const [listed, cat] = await Promise.all([listConnectors(), getConnectorCatalog()]);
      setConnectors(listed.connectors || []);
      setCatalog(cat.catalog || []);
      if (!pushId && listed.connectors?.[0]?.id) setPushId(listed.connectors[0].id);
    } catch (e) {
      setError(String(e));
    }
  }

  useEffect(() => {
    void refresh();
  }, []);

  function openTemplate(item: CatalogItem) {
    setSelected(item);
    setAppId(item.id);
    setName(item.name);
    setEndpoint("");
    setPath("");
    setBaseUrl("");
    setEmail("");
    setProject("");
    setSecretRef("");
    setChannelId("");
    setFolderId("");
    setOwner("");
    setRepo("");
    setDriveId("");
    setSiteId("");
    setAuthHeader("");
    setShowCatalog(true);
  }

  async function onOAuthConsent() {
    if (!selected) return;
    const provider = OAUTH_BY_KIND[selected.kind] || OAUTH_BY_KIND[selected.id];
    if (!provider) return;
    setBusy(true);
    setError(null);
    try {
      const out = await startOAuth(provider, {
        redirect_uri: `${window.location.origin}/app/knowledge/connectors`,
        connector_id: appId.trim() || selected.id,
      });
      setNote(`OAuth ready for ${provider} — opening consent…`);
      window.open(out.authorize_url, "_blank", "noopener,noreferrer");
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(false);
    }
  }

  async function onConnect(e: FormEvent) {
    e.preventDefault();
    if (!selected) return;
    setBusy(true);
    setError(null);
    try {
      const payload: Record<string, unknown> = {
        template_id: selected.id,
        app_id: appId.trim() || selected.id,
        name: name.trim() || selected.name,
        kind: selected.kind,
        mode: selected.mode,
        transport: selected.transport,
        description: selected.description,
      };
      if (endpoint.trim()) payload.endpoint = endpoint.trim();
      if (path.trim()) payload.path = path.trim();
      if (baseUrl.trim()) payload.base_url = baseUrl.trim();
      if (email.trim()) payload.email = email.trim();
      if (project.trim()) payload.project = project.trim();
      if (secretRef.trim()) payload.secret_ref = secretRef.trim();
      if (channelId.trim()) payload.channel_id = channelId.trim();
      if (folderId.trim()) payload.folder_id = folderId.trim();
      if (owner.trim()) payload.owner = owner.trim();
      if (repo.trim()) payload.repo = repo.trim();
      if (driveId.trim()) payload.drive_id = driveId.trim();
      if (siteId.trim()) payload.site_id = siteId.trim();
      if (authHeader.trim()) {
        payload.auth_headers = { Authorization: authHeader.trim() };
      }
      const out = await registerConnector(payload);
      const conn = (out as { connector?: Connector }).connector;
      setNote(`Connected ${conn?.name || appId}`);
      setShowCatalog(false);
      setSelected(null);
      await refresh();
      if (conn?.id) setPushId(conn.id);
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(false);
    }
  }

  async function onTest(id: string) {
    setBusy(true);
    setError(null);
    try {
      const out = await testConnector(id);
      setNote(`Test ${id}: ${JSON.stringify(out.capabilities || out)}`);
      await refresh();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(false);
    }
  }

  async function onSync(id: string) {
    setBusy(true);
    setError(null);
    try {
      const out = await syncConnector(id);
      const sync = (out as { sync?: { docs?: number; chunks?: number } }).sync;
      setNote(`Synced ${id}: ${sync?.docs ?? 0} docs · ${sync?.chunks ?? 0} chunks`);
      await refresh();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(false);
    }
  }

  async function onIngest(e: FormEvent) {
    e.preventDefault();
    if (!pushId.trim() || !text.trim()) return;
    setBusy(true);
    setError(null);
    try {
      const out = await ingestConnectorDocument({
        connector_id: pushId.trim(),
        title: title.trim() || "Untitled",
        text,
        content_type: "txt",
      });
      setNote(`Pushed ${(out as { doc_id?: string }).doc_id || "doc"} → graph (${(out as { chunks?: number }).chunks || 0} chunks)`);
      setText("");
      await refresh();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(false);
    }
  }

  const connectedIds = new Set(connectors.map((c) => (c.metadata?.template_id as string) || c.kind || c.id));
  const catalogView = catalog.filter((item) => {
    if (filter === "all") return true;
    const connected = connectors.some((c) => c.kind === item.kind || c.metadata?.template_id === item.id || c.id === item.id);
    return filter === "connected" ? connected : !connected;
  });

  return (
    <div className="space-y-5">
      <PageHeader
        crumbs={[
          { label: "Console", to: "/app" },
          { label: "Knowledge", to: "/app/knowledge/graph" },
          { label: "Connectors" },
        ]}
        title="Connectors"
        description="Catalog → setup → test → sync into your org graph. Indexing pulls knowledge; MCP tools stay live."
        actions={
          <button
            type="button"
            onClick={() => {
              setShowCatalog(true);
              setSelected(null);
            }}
            className="pressable rounded-xl bg-blue px-4 py-2.5 text-sm font-semibold text-on-accent"
          >
            Add connector
          </button>
        }
      />

      <p className="rounded-xl border border-blue/25 bg-blue/10 px-4 py-3 text-sm text-fg">
        Keep inbound push from Cursor/Claude via <code className="text-fg">services/mcp</code>. Outbound MCP
        hosts sync resources into the graph with <strong>Sync now</strong>.
      </p>

      <section className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="font-display text-lg text-fg">Your sources</h2>
          <div className="flex gap-1 text-xs">
            {(["all", "connected", "available"] as const).map((f) => (
              <button
                key={f}
                type="button"
                onClick={() => setFilter(f)}
                className={`rounded-md px-2.5 py-1 capitalize ${filter === f ? "bg-blue text-on-accent" : "text-subtle hover:text-on-accent"}`}
              >
                {f}
              </button>
            ))}
          </div>
        </div>

        {!connectors.length && (
          <div className="rounded-xl border border-line bg-surface p-5">
            <p className="text-sm text-muted">No sources yet — pick from the catalog to ground answers.</p>
            <button
              type="button"
              className="pressable rounded-xl mt-3 bg-blue px-4 py-2 text-sm font-semibold text-on-accent"
              onClick={() => setShowCatalog(true)}
            >
              Browse catalog
            </button>
          </div>
        )}

        {connectors.map((c) => (
          <div key={c.id} className="rounded-xl border border-line bg-surface flex flex-wrap items-center justify-between gap-3 px-4 py-3">
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <p className="text-sm font-semibold text-fg">{c.name}</p>
                {statusChip(c.status)}
                <span className="text-xs text-subtle">{c.kind}</span>
              </div>
              <p className="mt-1 font-mono text-xs text-subtle">
                {c.id}
                {c.endpoint ? ` · ${c.endpoint}` : ""}
                {c.metadata?.path ? ` · ${String(c.metadata.path)}` : ""}
                {" · "}docs {c.docs_ingested ?? 0}
                {c.last_sync_at ? ` · synced ${c.last_sync_at}` : ""}
              </p>
              {c.last_error && <p className="mt-1 text-xs text-danger">{c.last_error}</p>}
              {!!c.capabilities?.tools?.length && (
                <p className="mt-1 text-xs text-subtle">{c.capabilities.tools.length} tools discovered</p>
              )}
            </div>
            <div className="flex flex-wrap gap-2">
              <button
                type="button"
                disabled={busy}
                className="pressable rounded-md border border-fg/15 px-3 py-1.5 text-xs font-semibold text-fg disabled:opacity-40"
                onClick={() => void onTest(c.id)}
              >
                Test
              </button>
              <button
                type="button"
                disabled={busy}
                className="pressable rounded-md bg-blue px-3 py-1.5 text-xs font-semibold text-on-accent disabled:opacity-40"
                onClick={() => void onSync(c.id)}
              >
                Sync now
              </button>
              <button
                type="button"
                className="pressable rounded-md px-2 py-1.5 text-xs text-blue-soft"
                onClick={() => setPushId(c.id)}
              >
                Push into…
              </button>
            </div>
          </div>
        ))}
      </section>

      {showCatalog && (
        <section className="rounded-xl border border-line bg-surface space-y-4 p-4 md:p-5">
          <div className="flex items-center justify-between gap-2">
            <h2 className="font-display text-lg text-fg">{selected ? `Setup · ${selected.name}` : "Add connector"}</h2>
            <button type="button" className="text-xs text-subtle" onClick={() => { setShowCatalog(false); setSelected(null); }}>
              Close
            </button>
          </div>

          {!selected && (
            <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {catalogView.map((item) => {
                const connected = connectedIds.has(item.id) || connectors.some((c) => c.kind === item.kind);
                return (
                  <button
                    key={item.id}
                    type="button"
                    onClick={() => openTemplate(item)}
                    className="rounded-xl border border-line bg-black/20 p-4 text-left hover:bg-fg/[0.04]"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <p className="font-semibold text-fg">{item.name}</p>
                      <span className="text-xs uppercase tracking-wider text-subtle">{item.category}</span>
                    </div>
                    <p className="mt-2 text-xs leading-relaxed text-subtle">{item.description}</p>
                    <p className="mt-3 text-xs text-blue-soft">
                      {item.capabilities.indexing ? "Indexing" : ""}
                      {item.capabilities.indexing && item.capabilities.tools ? " · " : ""}
                      {item.capabilities.tools ? "Tools" : ""}
                      {connected ? " · already used" : ""}
                    </p>
                  </button>
                );
              })}
            </div>
          )}

          {selected && (
            <form onSubmit={onConnect} className="grid max-w-xl gap-3">
              <label className="block text-xs text-subtle">
                Connector id
                <input
                  value={appId}
                  onChange={(e) => setAppId(e.target.value)}
                  className="rounded-xl mt-1 w-full border border-fg/10 bg-sunken px-3 py-2 text-fg"
                  required
                />
              </label>
              <label className="block text-xs text-subtle">
                Display name
                <input
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  className="rounded-xl mt-1 w-full border border-fg/10 bg-sunken px-3 py-2 text-fg"
                  required
                />
              </label>
              {selected.fields.includes("path") && (
                <label className="block text-xs text-subtle">
                  Folder path
                  <input
                    value={path}
                    onChange={(e) => setPath(e.target.value)}
                    placeholder="/path/to/docs"
                    className="rounded-xl mt-1 w-full border border-fg/10 bg-sunken px-3 py-2 text-fg"
                    required
                  />
                </label>
              )}
              {selected.fields.includes("endpoint") && (
                <label className="block text-xs text-subtle">
                  MCP endpoint URL
                  <input
                    value={endpoint}
                    onChange={(e) => setEndpoint(e.target.value)}
                    placeholder="https://…/mcp"
                    className="rounded-xl mt-1 w-full border border-fg/10 bg-sunken px-3 py-2 text-fg"
                  />
                </label>
              )}
              {selected.fields.includes("base_url") && (
                <label className="block text-xs text-subtle">
                  Jira base URL
                  <input
                    value={baseUrl}
                    onChange={(e) => setBaseUrl(e.target.value)}
                    placeholder="https://your-domain.atlassian.net"
                    className="rounded-xl mt-1 w-full border border-fg/10 bg-sunken px-3 py-2 text-fg"
                    required
                  />
                </label>
              )}
              {selected.fields.includes("email") && (
                <label className="block text-xs text-subtle">
                  Atlassian email
                  <input
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                    placeholder="you@company.com"
                    className="rounded-xl mt-1 w-full border border-fg/10 bg-sunken px-3 py-2 text-fg"
                    required
                  />
                </label>
              )}
              {selected.fields.includes("project") && (
                <label className="block text-xs text-subtle">
                  Project key (optional)
                  <input
                    value={project}
                    onChange={(e) => setProject(e.target.value)}
                    placeholder="PAY"
                    className="rounded-xl mt-1 w-full border border-fg/10 bg-sunken px-3 py-2 text-fg"
                  />
                </label>
              )}
              {selected.fields.includes("secret_ref") && (
                <label className="block text-xs text-subtle">
                  Secret ref (token)
                  <input
                    value={secretRef}
                    onChange={(e) => setSecretRef(e.target.value)}
                    placeholder="jira_tok → RIPPLEOPS_SECRET_jira_tok"
                    className="rounded-xl mt-1 w-full border border-fg/10 bg-sunken px-3 py-2 text-fg"
                    required
                  />
                </label>
              )}
              {selected.fields.includes("channel_id") && (
                <label className="block text-xs text-subtle">
                  Slack channel ID
                  <input
                    value={channelId}
                    onChange={(e) => setChannelId(e.target.value)}
                    placeholder="C01234567"
                    className="rounded-xl mt-1 w-full border border-fg/10 bg-sunken px-3 py-2 text-fg"
                    required
                  />
                </label>
              )}
              {selected.fields.includes("owner") && (
                <label className="block text-xs text-subtle">
                  GitHub owner
                  <input
                    value={owner}
                    onChange={(e) => setOwner(e.target.value)}
                    placeholder="acme"
                    className="rounded-xl mt-1 w-full border border-fg/10 bg-sunken px-3 py-2 text-fg"
                    required
                  />
                </label>
              )}
              {selected.fields.includes("repo") && (
                <label className="block text-xs text-subtle">
                  GitHub repo
                  <input
                    value={repo}
                    onChange={(e) => setRepo(e.target.value)}
                    placeholder="platform"
                    className="rounded-xl mt-1 w-full border border-fg/10 bg-sunken px-3 py-2 text-fg"
                    required
                  />
                </label>
              )}
              {selected.fields.includes("drive_id") && (
                <label className="block text-xs text-subtle">
                  SharePoint drive ID
                  <input
                    value={driveId}
                    onChange={(e) => setDriveId(e.target.value)}
                    placeholder="b!…"
                    className="rounded-xl mt-1 w-full border border-fg/10 bg-sunken px-3 py-2 text-fg"
                  />
                </label>
              )}
              {selected.fields.includes("site_id") && (
                <label className="block text-xs text-subtle">
                  SharePoint site ID (if no drive)
                  <input
                    value={siteId}
                    onChange={(e) => setSiteId(e.target.value)}
                    placeholder="contoso.sharepoint.com,…"
                    className="rounded-xl mt-1 w-full border border-fg/10 bg-sunken px-3 py-2 text-fg"
                  />
                </label>
              )}
              {selected.fields.includes("folder_id") && (
                <label className="block text-xs text-subtle">
                  Drive folder ID (optional)
                  <input
                    value={folderId}
                    onChange={(e) => setFolderId(e.target.value)}
                    placeholder="1abc…"
                    className="rounded-xl mt-1 w-full border border-fg/10 bg-sunken px-3 py-2 text-fg"
                  />
                </label>
              )}
              {selected.fields.includes("auth_headers") && (
                <label className="block text-xs text-subtle">
                  Authorization header (optional)
                  <input
                    value={authHeader}
                    onChange={(e) => setAuthHeader(e.target.value)}
                    placeholder="Bearer …"
                    className="rounded-xl mt-1 w-full border border-fg/10 bg-sunken px-3 py-2 text-fg"
                  />
                </label>
              )}
              <div className="flex flex-wrap gap-2">
                {(OAUTH_BY_KIND[selected.kind] || OAUTH_BY_KIND[selected.id]) && (
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => void onOAuthConsent()}
                    className="pressable rounded-xl border border-line bg-surface px-4 py-2 text-sm font-semibold disabled:opacity-40"
                  >
                    Browser OAuth
                  </button>
                )}
                <button
                  type="submit"
                  disabled={busy}
                  className="pressable rounded-xl bg-blue px-4 py-2 text-sm font-semibold text-on-accent disabled:opacity-40"
                >
                  Finish setup
                </button>
                <button
                  type="button"
                  className="pressable rounded-xl px-3 py-2 text-sm text-subtle"
                  onClick={() => setSelected(null)}
                >
                  Back
                </button>
              </div>
            </form>
          )}
        </section>
      )}

      <form onSubmit={onIngest} className="rounded-xl border border-line bg-surface space-y-3 p-4">
        <h2 className="font-display text-lg text-fg">Push document</h2>
        <p className="text-xs text-subtle">Manual inbound paste — secondary to Sync now.</p>
        <label className="block text-xs text-subtle">
          Connector id
          <input
            value={pushId}
            onChange={(e) => setPushId(e.target.value)}
            className="rounded-xl mt-1 w-full border border-fg/10 bg-sunken px-3 py-2 text-fg"
            placeholder="Select via Push into… or type id"
          />
        </label>
        <label className="block text-xs text-subtle">
          Title
          <input
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            className="rounded-xl mt-1 w-full border border-fg/10 bg-sunken px-3 py-2 text-fg"
            placeholder="Document title"
          />
        </label>
        <label className="block text-xs text-subtle">
          Body
          <textarea
            value={text}
            onChange={(e) => setText(e.target.value)}
            rows={5}
            placeholder="Paste knowledge to ground answers…"
            className="rounded-xl mt-1 w-full border border-fg/10 bg-sunken px-3 py-2 text-fg"
          />
        </label>
        <button
          type="submit"
          disabled={busy || !text.trim() || !pushId.trim()}
          className="pressable rounded-xl bg-blue px-4 py-2 text-sm font-semibold text-on-accent disabled:opacity-40"
        >
          Push → graph
        </button>
      </form>

      {note && <p className="rounded-xl border border-ok/30 bg-ok/10 px-3 py-2 text-sm text-ok">{note}</p>}
      {error && <ErrorNotice error={error} />}

      <p className="text-xs text-subtle">
        After sync, ask on{" "}
        <Link className="underline underline-offset-2" to="/app/ask">
          Ask
        </Link>{" "}
        or explore the{" "}
        <Link className="underline underline-offset-2" to="/app/knowledge/graph">
          Graph
        </Link>
        .
      </p>
    </div>
  );
}
