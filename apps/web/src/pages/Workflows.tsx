import { useState } from "react";
import { Link } from "react-router-dom";
import { runWorkers } from "../lib/api";
import { PageHeader } from "../components/PageHeader";
import { Inspector } from "../components/Inspector";
import { ErrorNotice } from "../components/ErrorNotice";

const STAGES = ["parse", "chunk", "embed", "extract", "graph write"] as const;

type RunState = "idle" | "running" | "ok" | "error";

export function Workflows() {
  const [status, setStatus] = useState<RunState>("idle");
  const [result, setResult] = useState<Record<string, unknown> | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [inspectorOpen, setInspectorOpen] = useState(false);
  const [tab, setTab] = useState("runs");

  async function run() {
    setStatus("running");
    setError(null);
    setResult(null);
    setInspectorOpen(true);
    setTab("runs");
    try {
      const out = await runWorkers();
      setResult(out as Record<string, unknown>);
      setStatus("ok");
    } catch (e) {
      setError(String(e));
      setStatus("error");
    }
  }

  return (
    <div>
      <PageHeader
        crumbs={[
          { label: "Console", to: "/app" },
          { label: "Knowledge", to: "/app/knowledge/graph" },
          { label: "Workflows" },
        ]}
        title="Workflows"
        description="Ingest pipeline: parse → chunk → embed → extract → graph write."
        actions={
          <button
            type="button"
            disabled={status === "running"}
            onClick={run}
            className="pressable rounded-xl bg-blue px-4 py-2.5 text-sm font-semibold text-on-accent shadow-[0_10px_28px_rgba(23,54,239,0.35)] disabled:opacity-40"
          >
            {status === "running" ? "Running…" : "Run ingest"}
          </button>
        }
      />

      <div className="flex flex-col gap-4 lg:flex-row">
        <section className="rounded-xl border border-line bg-surface min-w-0 flex-1 p-5">
          <p className="text-xs text-subtle mb-4 uppercase tracking-[0.16em]">Pipeline stages</p>
          <ol className="relative space-y-0 border-l border-fg/10 pl-5">
            {STAGES.map((stage, i) => {
              const done = status === "ok";
              const current = status === "running";
              return (
                <li key={stage} className="relative pb-6 last:pb-0">
                  <span
                    className={`absolute -left-[1.4rem] top-1 h-3 w-3 rounded-full border-2 ${
                      done
                        ? "border-ok bg-ok"
                        : current
                          ? "border-blue bg-blue animate-pulse"
                          : "border-fg/30 bg-canvas"
                    }`}
                  />
                  <p className="font-display text-base font-semibold text-fg capitalize">{stage}</p>
                  <p className="mt-0.5 text-xs text-subtle">
                    {done ? "Complete" : current ? "In progress" : "Pending"}
                  </p>
                </li>
              );
            })}
          </ol>

          <div className="mt-4 flex flex-wrap gap-2">
            <StatusChip status={status} />
            <Link to="/app/knowledge/docs" className="pressable rounded-md border border-line bg-surface px-3 py-1.5 text-xs font-semibold">
              Stage docs first →
            </Link>
            <Link to="/app/ask" className="pressable rounded-md px-3 py-1.5 text-xs font-semibold text-subtle hover:text-fg">
              Then Ask →
            </Link>
          </div>
          {error && <ErrorNotice error={error} />}
        </section>

        <Inspector
          open={inspectorOpen}
          title="Ingest run"
          subtitle={status === "idle" ? "No run yet" : `status=${status}`}
          chips={[status]}
          activeTab={tab}
          onTabChange={setTab}
          onClose={() => setInspectorOpen(false)}
          tabs={[
            {
              id: "runs",
              label: "Runs",
              content: (
                <div className="space-y-2 text-xs">
                  <p>Latest worker invocation against the corpus → graph batch upsert.</p>
                  {result ? (
                    <pre className="max-h-64 overflow-auto rounded-md bg-sunken p-2 font-mono text-xs text-fg">
                      {JSON.stringify(result, null, 2)}
                    </pre>
                  ) : (
                    <p className="text-subtle">Run ingest to populate this panel.</p>
                  )}
                </div>
              ),
            },
            {
              id: "raw",
              label: "Raw",
              content: (
                <pre className="max-h-72 overflow-auto font-mono text-xs text-subtle">
                  {JSON.stringify({ status, stages: STAGES, result, error }, null, 2)}
                </pre>
              ),
            },
          ]}
        />
      </div>
    </div>
  );
}

function StatusChip({ status }: { status: RunState }) {
  const map: Record<RunState, string> = {
    idle: "bg-fg/10 text-muted",
    running: "bg-blue/30 text-blue-soft",
    ok: "bg-ok/20 text-ok",
    error: "bg-danger/20 text-danger",
  };
  return <span className={`rounded-md px-2.5 py-1 text-xs font-semibold uppercase ${map[status]}`}>{status}</span>;
}
