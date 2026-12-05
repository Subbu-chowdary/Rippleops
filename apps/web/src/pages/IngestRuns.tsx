import { useCallback, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { adminCreateJob, getJobStages, listDeadLetters, listIngestJobs, requeueDeadLetter, runWorkers, type DeadLetter, type IngestJob, type StageRun } from "../lib/api";
import { PageHeader } from "../components/PageHeader";
import { ErrorNotice } from "../components/ErrorNotice";
import { Button, Card, EmptyState, Sheet, Skeleton, SkeletonText, StatusChip } from "../components/ui";

type Tone = "neutral" | "ok" | "warn" | "danger" | "info";

/** Plain words for the states a run or a stage can be in. Anything unexpected is shown as it came, never hidden. */
function describe(status: string): { label: string; tone: Tone } {
  const s = status.toLowerCase();
  if (["completed", "complete", "succeeded", "ok", "done"].includes(s)) return { label: "Finished", tone: "ok" };
  if (["running", "leased", "in_progress"].includes(s)) return { label: "Running", tone: "info" };
  if (["queued", "pending", "waiting"].includes(s)) return { label: "Waiting", tone: "neutral" };
  if (["failed", "error", "dead", "dead_lettered"].includes(s)) return { label: "Failed", tone: "danger" };
  return { label: status, tone: "neutral" };
}

function when(iso?: string): string {
  const d = iso ? new Date(iso) : null;
  return d && !Number.isNaN(d.getTime()) ? d.toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }) : "";
}

const NAMES: Record<string, string> = { files: "Files read", chunks: "Passages kept", entities: "Things found", edges: "Links made" };

/** What a finished run did, in numbers a person recognises. */
function summary(result: Record<string, unknown>): { label: string; value: number }[] {
  const out = Object.entries(NAMES).flatMap(([k, label]) => (typeof result[k] === "number" ? [{ label, value: result[k] as number }] : []));
  const dropped = (result.relevance as { dropped?: number } | undefined)?.dropped;
  if (typeof dropped === "number" && dropped > 0) out.push({ label: "Passages skipped as off-topic", value: dropped });
  return out;
}

/** Ingest runs: start one, see what recent ones did stage by stage, and retry what failed. */
export function IngestRuns() {
  const [jobs, setJobs] = useState<IngestJob[] | null>(null);
  const [dead, setDead] = useState<DeadLetter[] | null>(null);
  const [openId, setOpenId] = useState<string | null>(null);
  const [running, setRunning] = useState(false);
  const [result, setResult] = useState<Record<string, unknown> | null>(null);
  const [error, setError] = useState<string | null>(null);

  const refresh = useCallback(async () => {
    try {
      const [j, d] = await Promise.all([listIngestJobs(), listDeadLetters()]);
      setJobs(j);
      setDead(d.filter((x) => !x.resolved_at));
    } catch (e) {
      setError(String((e as Error).message ?? e));
      setJobs((j) => j ?? []);
      setDead((d) => d ?? []);
    }
  }, []);
  useEffect(() => {
    void refresh();
  }, [refresh]);

  async function run() {
    setRunning(true);
    setError(null);
    setResult(null);
    try {
      let id: string | undefined;
      try {
        id = ((await adminCreateJob()) as { job?: { id?: string } }).job?.id;
      } catch {
        /* a job record is optional for a local run */
      }
      setResult((await runWorkers(id)) as Record<string, unknown>);
    } catch (e) {
      setError(String((e as Error).message ?? e));
    } finally {
      setRunning(false);
      await refresh();
    }
  }

  const open = jobs?.find((j) => j.id === openId) ?? null;
  const nums = result ? summary(result) : [];

  return (
    <div className="space-y-6">
      <PageHeader
        title="Ingest runs"
        description="Each run reads what is staged, finds the things in it and writes them to the graph. Sources sync on their own page; this reads everything staged."
        actions={
          <Button variant="primary" disabled={running} onClick={() => void run()}>
            {running ? "Running…" : "Run ingest"}
          </Button>
        }
      />
      {error && <ErrorNotice error={error} onRetry={() => void refresh()} />}

      {result && (
        <section aria-label="Latest result" role="status" className="rounded-xl border border-ok/40 bg-ok/10 p-4">
          <p className="text-sm font-semibold text-ok">Finished</p>
          {nums.length > 0 ? (
            <dl className="mt-2 flex flex-wrap gap-x-8 gap-y-2">
              {nums.map((n) => (
                <div key={n.label}>
                  <dt className="text-xs text-muted">{n.label}</dt>
                  <dd className="text-xl font-semibold tabular-nums text-fg">{n.value}</dd>
                </div>
              ))}
            </dl>
          ) : (
            <p className="mt-1 text-sm text-muted">The run finished and reported no counts.</p>
          )}
        </section>
      )}

      {dead && dead.length > 0 && <NeedsAttention items={dead} onChanged={refresh} />}

      <section aria-labelledby="runs-h" className="space-y-2">
        <h2 id="runs-h" className="text-base font-semibold text-fg">Recent runs</h2>
        {jobs === null ? (
          <Card className="space-y-2">
            <Skeleton className="h-10 w-full" />
            <Skeleton className="h-10 w-full" />
          </Card>
        ) : jobs.length === 0 ? (
          <EmptyState
            title="No runs yet"
            description="A run reads what is staged and writes it to the graph. Stage files from a source or by hand, then run ingest."
            action={
              <Link to="/app/knowledge/connectors" className="pressable touch inline-flex items-center rounded-full border border-line px-5 text-sm font-semibold text-fg hover:bg-sunken">
                Go to Sources
              </Link>
            }
          />
        ) : (
          <Card padded={false} className="overflow-hidden">
            <ul aria-label="Recent runs" className="divide-y divide-hairline">
              {jobs.map((j) => {
                const st = describe(j.status);
                return (
                  <li key={j.id}>
                    <button type="button" onClick={() => setOpenId(j.id)} className="pressable flex min-h-14 w-full items-center gap-3 px-4 py-2 text-left hover:bg-fg/[0.03] sm:px-5">
                      <StatusChip tone={st.tone} dot>
                        {st.label}
                      </StatusChip>
                      <span className="min-w-0 flex-1">
                        <span className="block truncate text-sm font-medium text-fg">Run {j.id.slice(0, 8)}</span>
                        <span className="block truncate text-xs text-muted">
                          Started {when(j.created_at)}
                          {j.stage ? ` · at ${j.stage}` : ""}
                        </span>
                      </span>
                    </button>
                  </li>
                );
              })}
            </ul>
          </Card>
        )}
      </section>

      <Sheet open={!!open} onClose={() => setOpenId(null)} title={open ? `Run ${open.id.slice(0, 8)}` : "Run"} side="right">
        {open && <RunDetails job={open} onRunAgain={() => { setOpenId(null); void run(); }} running={running} />}
      </Sheet>
    </div>
  );
}

/** Work that failed for good. Each item says which stage, how many tries and why; Retry puts it back in the queue. */
function NeedsAttention({ items, onChanged }: { items: DeadLetter[]; onChanged: () => Promise<void> }) {
  const [busy, setBusy] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  async function retry(id: number) {
    setBusy(id);
    setError(null);
    try {
      await requeueDeadLetter(id);
      await onChanged();
    } catch (e) {
      setError(String((e as Error).message ?? e));
    } finally {
      setBusy(null);
    }
  }
  return (
    <section aria-labelledby="attn-h" className="space-y-2">
      <h2 id="attn-h" className="text-base font-semibold text-fg">
        Needs attention <span className="tabular-nums text-muted">({items.length})</span>
      </h2>
      {error && <ErrorNotice error={error} />}
      <ul aria-label="Failed work" className="divide-y divide-hairline overflow-hidden rounded-xl border border-danger/40 bg-surface">
        {items.map((d) => (
          <li key={d.id} className="flex flex-wrap items-center gap-3 px-4 py-3">
            <span className="min-w-0 flex-1">
              <span className="block text-sm font-medium text-fg">
                {d.stage} failed after {d.attempts} {d.attempts === 1 ? "try" : "tries"}
              </span>
              {d.last_error && <span className="block break-words text-sm text-danger">{d.last_error}</span>}
              <span className="block truncate text-xs text-muted">{[d.connector_id, d.external_id, when(d.created_at)].filter(Boolean).join(" · ")}</span>
            </span>
            <Button disabled={busy === d.id} onClick={() => void retry(d.id)} aria-label={`Retry ${d.stage}${d.external_id ? ` for ${d.external_id}` : ""}`}>
              {busy === d.id ? "Retrying…" : "Retry"}
            </Button>
          </li>
        ))}
      </ul>
    </section>
  );
}

/** One run, stage by stage. */
function RunDetails({ job, onRunAgain, running }: { job: IngestJob; onRunAgain: () => void; running: boolean }) {
  const [stages, setStages] = useState<StageRun[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    let cancelled = false;
    setStages(null);
    setError(null);
    getJobStages(job.id)
      .then((s) => !cancelled && setStages(s))
      .catch((e) => !cancelled && setError(String((e as Error).message ?? e)));
    return () => {
      cancelled = true;
    };
  }, [job.id]);
  const st = describe(job.status);
  return (
    <div className="space-y-5 p-4">
      <div className="flex flex-wrap items-center gap-3">
        <StatusChip tone={st.tone} dot>
          {st.label}
        </StatusChip>
        <span className="text-sm text-muted">Started {when(job.created_at)}</span>
      </div>
      <section aria-labelledby={`stg-${job.id}`} className="space-y-2">
        <h3 id={`stg-${job.id}`} className="text-sm font-semibold text-fg">Stages</h3>
        {error && <ErrorNotice error={error} />}
        {stages === null && !error ? (
          <SkeletonText lines={4} label="Loading stages" />
        ) : stages && stages.length === 0 ? (
          <p className="text-sm text-muted">No stage was recorded for this run. A run started by hand on one machine does not record stages.</p>
        ) : (
          stages && (
            <ol aria-label="Stages" className="divide-y divide-line rounded-md border border-line text-sm">
              {stages.map((s) => {
                const d = describe(s.status);
                return (
                  <li key={s.id} className="space-y-1 px-3 py-2">
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                      <span className="font-medium text-fg">{s.stage}</span>
                      <StatusChip tone={d.tone}>{d.label}</StatusChip>
                      {s.attempt > 1 && <span className="text-muted">attempt {s.attempt}</span>}
                      <span className="ml-auto text-xs text-subtle">{when(s.updated_at)}</span>
                    </div>
                    {s.external_id && <p className="truncate text-xs text-muted">{s.external_id}</p>}
                    {s.error && <p className="break-words text-danger">{s.error}</p>}
                  </li>
                );
              })}
            </ol>
          )
        )}
      </section>
      <Button variant="primary" disabled={running} onClick={onRunAgain}>
        Run ingest again
      </Button>
    </div>
  );
}
