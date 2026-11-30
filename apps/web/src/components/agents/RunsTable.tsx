import { useEffect, useState } from "react";
import { downloadRunsCsv, listRuns, type AgentRun } from "../../lib/agents";
import { ErrorNotice } from "../ErrorNotice";
import { RunsChart } from "./RunsChart";
import { RunStatsStrip } from "./RunStatsStrip";
import { Button, DataTable, EmptyState, Skeleton, StatusChip } from "../ui";

const TONE = { answered: "ok", confirmed: "ok", needs_confirm: "info", refused: "warn", blocked: "warn", error: "danger" } as const;

function when(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? "" : d.toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
}

/** What an agent was asked and what it did. Only organisation admins can read this. */
export function RunsTable({ agentId }: { agentId?: string }) {
  const [runs, setRuns] = useState<AgentRun[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [open, setOpen] = useState<AgentRun | null>(null);
  useEffect(() => {
    let alive = true;
    listRuns(agentId, 200).then((r) => alive && setRuns(r)).catch((e) => alive && (setError(String(e instanceof Error ? e.message : e)), setRuns([])));
    return () => {
      alive = false;
    };
  }, [agentId]);

  if (runs === null) return <Skeleton className="h-24 w-full" />;
  return (
    <div className="space-y-3">
      {error && <ErrorNotice error={error} />}
      <RunStatsStrip runs={runs} />
      <RunsChart runs={runs} />
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between sm:gap-3">
        <p className="text-xs text-subtle">Emails, card and ID numbers, phone numbers and keys are replaced before a run is stored. History is kept 90 days by default.</p>
        <Button variant="secondary" className="shrink-0 self-start whitespace-nowrap" onClick={() => void downloadRunsCsv().catch((e) => setError(String(e instanceof Error ? e.message : e)))}>
          Export CSV
        </Button>
      </div>
      <div className="overflow-hidden rounded-md border border-line">
        <DataTable
          caption="Agent runs"
          rows={runs}
          rowKey={(r) => String(r.id)}
          onRowClick={setOpen}
          empty={<EmptyState title="No runs yet" description="Each question an agent answers is listed here, with what it did." />}
          columns={[
            { key: "created_at", label: "When", render: (r) => <span className="text-muted">{when(r.created_at)}</span> },
            { key: "question", label: "Asked", render: (r) => <span className="line-clamp-2">{r.question || "(voice)"}</span> },
            { key: "outcome", label: "Result", render: (r) => <StatusChip tone={TONE[r.outcome as keyof typeof TONE] ?? "neutral"}>{r.outcome.replace("_", " ")}</StatusChip> },
            { key: "channel", label: "Via" },
            { key: "latency_ms", label: "Time", className: "tabular-nums", render: (r) => `${r.latency_ms} ms` },
          ]}
        />
      </div>
      {open && (
        <section aria-label="Run details" className="space-y-2 rounded-md border border-line p-3 text-sm">
          <p className="font-semibold text-fg">{open.question || "(voice)"}</p>
          <p className="text-muted">{open.answer || "No answer was recorded."}</p>
          <p className="text-xs text-subtle">
            {open.channel} · {open.intent || "no intent"} · tools: {open.tools_used.length ? open.tools_used.join(", ") : "none"}
          </p>
          {open.trace && open.trace.length > 0 && (
            <ol className="space-y-0.5 font-mono text-xs text-muted">
              {open.trace.map((t, i) => (
                <li key={i}>
                  {t.name} · {t.ms} ms{t.detail ? ` · ${t.detail}` : ""}
                </li>
              ))}
            </ol>
          )}
        </section>
      )}
    </div>
  );
}
