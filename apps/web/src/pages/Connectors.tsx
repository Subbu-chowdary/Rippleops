import { FormEvent, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { ingestConnectorDocument, listConnectors, registerConnector } from "../lib/api";
import { PageHeader } from "../components/PageHeader";

const KINDS = ["custom", "jira", "slack", "notion", "confluence", "cmms", "sharepoint", "gdrive", "webhook", "sap"];

export function Connectors() {
  const [connectors, setConnectors] = useState<
    { id: string; name: string; kind: string; docs_ingested?: number; description?: string }[]
  >([]);
  const [appId, setAppId] = useState("jira");
  const [name, setName] = useState("Jira");
  const [kind, setKind] = useState("jira");
  const [title, setTitle] = useState("MT-2001 pressure drop");
  const [text, setText] = useState("LINE3-COMP pressure drop. Replaced discharge valve seal SEAL-DV-22.");
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  async function refresh() {
    try {
      const out = await listConnectors();
      setConnectors(out.connectors || []);
    } catch (e) {
      setError(String(e));
    }
  }

  useEffect(() => {
    void refresh();
  }, []);

  async function onRegister(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await registerConnector({ app_id: appId, name, kind, description: "Connected via console / MCP" });
      setNote(`Registered connector ${appId}`);
      await refresh();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(false);
    }
  }

  async function onIngest(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const out = await ingestConnectorDocument({
        connector_id: appId,
        title,
        text,
        content_type: "txt",
      });
      setNote(`Ingested ${(out as { doc_id?: string }).doc_id || "doc"} → graph (${(out as { chunks?: number }).chunks || 0} chunks)`);
      await refresh();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-5">
      <PageHeader
        crumbs={[
          { label: "Console", to: "/app" },
          { label: "Knowledge", to: "/app/knowledge/graph" },
          { label: "Connectors" },
        ]}
        title="Connectors"
        description="Connect apps (Jira, Slack, CMMS, …) and ingest their data into the graph. Same path as MCP tools."
        actions={
          <Link to="/app/knowledge/workflows" className="pressable curve-md material px-4 py-2.5 text-[13px] font-semibold">
            Full corpus run →
          </Link>
        }
      />

      <p className="curve-lg border border-blue/25 bg-blue/10 px-4 py-3 text-[13px] text-steel-100">
        MCP: register + push docs from Cursor/Claude via <code className="text-white/80">services/mcp</code>. HTTP:{" "}
        <code className="text-white/80">POST /api/connectors</code> and{" "}
        <code className="text-white/80">POST /api/connectors/documents</code>.
      </p>

      <div className="grid gap-4 lg:grid-cols-2">
        <form onSubmit={onRegister} className="curve-xl material-elevated space-y-3 p-4">
          <h2 className="font-display text-lg text-white">Register app</h2>
          <label className="block text-[12px] text-white/50">
            App id
            <input
              value={appId}
              onChange={(e) => setAppId(e.target.value)}
              className="curve-md mt-1 w-full border border-white/10 bg-black/30 px-3 py-2 text-white"
            />
          </label>
          <label className="block text-[12px] text-white/50">
            Name
            <input
              value={name}
              onChange={(e) => setName(e.target.value)}
              className="curve-md mt-1 w-full border border-white/10 bg-black/30 px-3 py-2 text-white"
            />
          </label>
          <label className="block text-[12px] text-white/50">
            Kind
            <select
              value={kind}
              onChange={(e) => setKind(e.target.value)}
              className="curve-md mt-1 w-full border border-white/10 bg-steel-900 px-3 py-2 text-white"
            >
              {KINDS.map((k) => (
                <option key={k} value={k}>
                  {k}
                </option>
              ))}
            </select>
          </label>
          <button
            type="submit"
            disabled={busy}
            className="pressable curve-md bg-blue px-4 py-2 text-sm font-semibold text-white disabled:opacity-40"
          >
            Register connector
          </button>
        </form>

        <form onSubmit={onIngest} className="curve-xl material-elevated space-y-3 p-4">
          <h2 className="font-display text-lg text-white">Ingest document</h2>
          <label className="block text-[12px] text-white/50">
            Title
            <input
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              className="curve-md mt-1 w-full border border-white/10 bg-black/30 px-3 py-2 text-white"
            />
          </label>
          <label className="block text-[12px] text-white/50">
            Body
            <textarea
              value={text}
              onChange={(e) => setText(e.target.value)}
              rows={6}
              className="curve-md mt-1 w-full border border-white/10 bg-black/30 px-3 py-2 text-white"
            />
          </label>
          <button
            type="submit"
            disabled={busy || !text.trim()}
            className="pressable curve-md bg-blue px-4 py-2 text-sm font-semibold text-white disabled:opacity-40"
          >
            Ingest → graph
          </button>
        </form>
      </div>

      {note && <p className="curve-lg border border-emerald-400/30 bg-emerald-500/10 px-3 py-2 text-sm text-emerald-100">{note}</p>}
      {error && <p className="text-sm text-red-400">{error}</p>}

      <section className="space-y-2">
        <h2 className="font-display text-lg text-white">Connected apps</h2>
        {!connectors.length && <p className="text-sm text-white/45">No connectors yet — register one or use MCP.</p>}
        {connectors.map((c) => (
          <div key={c.id} className="curve-lg material flex items-center justify-between gap-3 px-3 py-2.5">
            <div>
              <p className="text-sm text-white">
                {c.name} <span className="text-white/40">({c.kind})</span>
              </p>
              <p className="font-mono text-xs text-steel-400">
                {c.id} · docs {c.docs_ingested ?? 0}
              </p>
            </div>
            <button
              type="button"
              className="pressable curve-sm px-2 py-1 text-[12px] text-blue-soft"
              onClick={() => {
                setAppId(c.id);
                setName(c.name);
                setKind(c.kind);
              }}
            >
              Use
            </button>
          </div>
        ))}
      </section>
    </div>
  );
}
