import { CheckCircle2, Circle, Loader2 } from "lucide-react";
import { useState } from "react";
import { Link } from "react-router-dom";
import { adminCreateJob, runWorkers } from "../lib/api";
import { PageHeader } from "../components/PageHeader";
import { ErrorNotice } from "../components/ErrorNotice";
import { Button, Card, StatusChip } from "../components/ui";

const STAGES = ["Parse", "Chunk", "Embed", "Extract", "Write to graph"] as const;
type RunState = "idle" | "running" | "ok" | "error";

/** The one place that runs ingest: files and connector content go in, graph and index come out. */
export function Workflows() {
  const [status, setStatus] = useState<RunState>("idle");
  const [result, setResult] = useState<Record<string, unknown> | null>(null);
  const [jobId, setJobId] = useState<string | undefined>();
  const [error, setError] = useState<string | null>(null);

  async function run() {
    setStatus("running");
    setError(null);
    setResult(null);
    try {
      let id: string | undefined;
      try {
        id = ((await adminCreateJob()) as { job?: { id?: string }; id?: string }).job?.id;
      } catch {
        /* a job record is optional for a local run */
      }
      setJobId(id);
      setResult((await runWorkers(id)) as Record<string, unknown>);
      setStatus("ok");
    } catch (e) {
      setError(String(e));
      setStatus("error");
    }
  }

  const tone = { idle: "neutral", running: "info", ok: "ok", error: "danger" } as const;
  const label = { idle: "Not run yet", running: "Running", ok: "Finished", error: "Failed" } as const;

  return (
    <div className="space-y-5">
      <PageHeader
        title="Ingest runs"
        description="Parse, chunk, embed and write your documents into the graph. Sources sync on their own page; this runs the pipeline over everything staged."
        actions={
          <Button variant="primary" disabled={status === "running"} onClick={() => void run()}>
            {status === "running" ? "Running…" : "Run ingest"}
          </Button>
        }
      />
      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <div className="mb-4 flex items-center justify-between">
            <h2 className="text-base font-semibold text-fg">Pipeline</h2>
            <StatusChip tone={tone[status]} dot>
              {label[status]}
            </StatusChip>
          </div>
          <ol className="space-y-3">
            {STAGES.map((stage) => {
              const Icon = status === "ok" ? CheckCircle2 : status === "running" ? Loader2 : Circle;
              return (
                <li key={stage} className="flex items-center gap-3 text-sm">
                  <Icon aria-hidden size={18} className={status === "ok" ? "text-ok" : status === "running" ? "animate-spin text-blue-soft" : "text-subtle"} />
                  <span className="text-fg">{stage}</span>
                </li>
              );
            })}
          </ol>
          <p className="mt-4 text-sm text-muted">
            Stage files from <Link to="/app/knowledge/docs" className="font-semibold text-blue-soft underline underline-offset-2">Documents</Link> or{" "}
            <Link to="/app/knowledge/connectors" className="font-semibold text-blue-soft underline underline-offset-2">Sources</Link>, then ask in{" "}
            <Link to="/app/ask" className="font-semibold text-blue-soft underline underline-offset-2">Ask</Link>.
          </p>
        </Card>
        <Card>
          <h2 className="mb-3 text-base font-semibold text-fg">Latest run</h2>
          {error && <ErrorNotice error={error} onRetry={() => void run()} />}
          {jobId && <p className="mb-2 font-mono text-xs text-subtle">job {jobId}</p>}
          {result ? (
            <pre className="max-h-80 overflow-auto rounded-md bg-sunken p-3 font-mono text-xs text-fg">{JSON.stringify(result, null, 2)}</pre>
          ) : (
            !error && <p className="text-sm text-muted">Nothing yet. Run ingest to see what it did.</p>
          )}
        </Card>
      </div>
    </div>
  );
}
