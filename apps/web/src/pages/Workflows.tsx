import { useState } from "react";
import { Link } from "react-router-dom";
import { runWorkers } from "../lib/api";
import { PageHeader } from "../components/PageHeader";
import { Inspector } from "../components/Inspector";

const STAGES = ["parse", "chunk", "embed", "extract", "graph write"] as const;

type RunState = "idle" | "running" | "ok" | "error";

export function Workflows() {
  const [status, setStatus] = useState<RunState>("idle");
  const [activeStage, setActiveStage] = useState(-1);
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
    for (let i = 0; i < STAGES.length; i++) {
      setActiveStage(i);
      await new Promise((r) => setTimeout(r, 180));
    }
    try {
      const out = await runWorkers();
      setResult(out as Record<string, unknown>);
      setStatus("ok");
      setActiveStage(STAGES.length);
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
        description="Ingest pipeline: parse → chunk → embed → extract → graph write. Select the run for details."
        actions={
          <button
            type="button"
            disabled={status === "running"}
            onClick={run}
            className="pressable curve-md bg-blue px-4 py-2.5 text-[13px] font-semibold text-white shadow-[0_10px_28px_rgba(23,54,239,0.35)] disabled:opacity-40"
          >
            {status === "running" ? "Running…" : "Run ingest"}
          </button>
        }
      />

      <div className="flex flex-col gap-4 lg:flex-row">
        <section className="curve-xl material-elevated min-w-0 flex-1 p-5">
          <p className="caption mb-4 uppercase tracking-[0.16em]">Pipeline stages</p>
          <ol className="relative space-y-0 border-l border-white/10 pl-5">
            {STAGES.map((stage, i) => {
              const done = activeStage > i || status === "ok";
              const current = status === "running" && activeStage === i;
              return (
                <li key={stage} className="relative pb-6 last:pb-0">
                  <span
                    className={`absolute -left-[1.4rem] top-1 h-3 w-3 rounded-full border-2 ${
                      done ? "border-emerald-400 bg-emerald-400" : current ? "border-blue bg-blue animate-pulse" : "border-white/30 bg-[#070b12]"
                    }`}
                  />
                  <button
                    type="button"
                    onClick={() => {
                      setInspectorOpen(true);
                      setTab("runs");
                    }}
                    className="text-left"
                  >
                    <p className="font-display text-[15px] font-semibold text-white capitalize">{stage}</p>
                    <p className="mt-0.5 text-[12px] text-white/40">
                      {done ? "Complete" : current ? "In progress" : "Pending"}
                    </p>
                  </button>
                </li>
              );
            })}
          </ol>

          <div className="mt-4 flex flex-wrap gap-2">
            <StatusChip status={status} />
            <Link to="/app/knowledge/docs" className="pressable curve-sm material px-3 py-1.5 text-[12px] font-semibold">
              Stage docs first →
            </Link>
            <Link to="/app/ask" className="pressable curve-sm px-3 py-1.5 text-[12px] font-semibold text-white/50 hover:text-white">
              Then Ask →
            </Link>
          </div>
          {error && <pre className="mt-3 text-sm text-red-400">{error}</pre>}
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
                <div className="space-y-2 text-[12px]">
                  <p>Latest worker invocation against the corpus → graph batch upsert.</p>
                  {result ? (
                    <pre className="max-h-64 overflow-auto rounded-lg bg-black/40 p-2 font-mono text-[10px] text-steel-200">
                      {JSON.stringify(result, null, 2)}
                    </pre>
                  ) : (
                    <p className="text-white/40">Run ingest to populate this panel.</p>
                  )}
                </div>
              ),
            },
            {
              id: "raw",
              label: "Raw",
              content: (
                <pre className="max-h-72 overflow-auto font-mono text-[10px] text-white/55">
                  {JSON.stringify({ status, activeStage, stages: STAGES, result, error }, null, 2)}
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
    idle: "bg-white/10 text-white/60",
    running: "bg-blue/30 text-blue-soft",
    ok: "bg-emerald-500/20 text-emerald-300",
    error: "bg-red-500/20 text-red-300",
  };
  return <span className={`curve-sm px-2.5 py-1 text-[11px] font-semibold uppercase ${map[status]}`}>{status}</span>;
}
