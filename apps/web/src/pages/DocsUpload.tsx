import { useState } from "react";
import { Link } from "react-router-dom";
import { adminCreateJob, runWorkers } from "../lib/api";
import { PageHeader } from "../components/PageHeader";
import { ErrorNotice } from "../components/ErrorNotice";

export function DocsUpload() {
  const [note, setNote] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [lastRun, setLastRun] = useState<Record<string, unknown> | null>(null);

  async function runIngest() {
    setBusy(true);
    setNote(null);
    setError(null);
    try {
      let jobId: string | undefined;
      try {
        const job = (await adminCreateJob()) as { id?: string };
        jobId = job.id;
      } catch {
        /* admin optional in local demos */
      }
      const out = await runWorkers(jobId);
      setLastRun(out as Record<string, unknown>);
      setNote(
        jobId
          ? `Ingest started (job ${jobId}). Pipeline: ${String((out as { pipeline?: string }).pipeline || "ok")}.`
          : `Ingest completed. Status: ${String((out as { status?: string }).status || "ok")}.`,
      );
    } catch (e) {
      setError(String(e));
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
          { label: "Docs" },
        ]}
        title="Docs"
        description="Trigger the ingest pipeline to embed and write your corpus into the graph."
        actions={
          <button
            type="button"
            disabled={busy}
            onClick={() => void runIngest()}
            className="pressable rounded-xl bg-blue px-4 py-2.5 text-sm font-semibold text-on-accent disabled:opacity-40"
          >
            {busy ? "Running ingest…" : "Run ingest → graph"}
          </button>
        }
      />

      <div className="rounded-xl border border-line bg-surface p-5 space-y-3">
        <p className="text-sm font-semibold text-fg">How documents reach the graph</p>
        <ol className="list-decimal list-inside space-y-1.5 text-sm text-muted">
          <li>Place files in <code className="text-fg">data/corpus/</code> on the server (PDF, Markdown, CSV, TXT).</li>
          <li>Use a <Link to="/app/knowledge/connectors" className="text-blue-soft underline underline-offset-2">Connector</Link> to push documents from Google Drive, Jira, Slack, or GitHub.</li>
          <li>Click <strong className="text-fg">Run ingest</strong> to parse, chunk, embed, and write chunks into the graph.</li>
        </ol>
        <div className="rounded-md border border-warn/30 bg-warn/10 px-3 py-2 text-xs text-warn">
          Browser file upload is not yet wired — files dropped here would not reach the server. Use connectors or place files in <code>data/corpus/</code> directly.
        </div>
      </div>

      {error && <ErrorNotice error={error} onRetry={() => void runIngest()} />}
      {note && <p className="rounded-xl border border-blue/30 bg-blue/10 px-3 py-2 text-sm text-fg">{note}</p>}

      {lastRun && (
        <pre className="rounded-xl overflow-auto bg-sunken p-3 font-mono text-xs text-fg">
          {JSON.stringify(lastRun, null, 2)}
        </pre>
      )}
    </div>
  );
}
