import { useState } from "react";
import { AlertTriangle, Check, ClipboardCheck, Volume2 } from "lucide-react";
import { Link } from "react-router-dom";
import { Button } from "../ui";
import { canConfirm, describeConflict, type PendingAction } from "../../lib/askModel";

type Props = {
  action: PendingAction;
  busy: boolean;
  onConfirm: () => void;
  onDiscard: () => void;
  onRecheck?: () => Promise<void>;
  waitingForYou?: boolean;
};

export function ActionCard({ action, busy, onConfirm, onDiscard, onRecheck, waitingForYou }: Props) {
  const [armed, setArmed] = useState(false);
  const [checking, setChecking] = useState(false);
  const { proposal, readBack, conflicts } = action;
  const allowed = canConfirm(action);
  const fields: [string, string | undefined][] = [
    ["Machine", proposal.machine_code],
    ["Assigned to", proposal.assignee],
    ["Due", proposal.due],
    ["Task", proposal.description],
  ];

  const issues = conflicts.length;
  return (
    <section
      aria-label="Work order awaiting confirmation"
      className="space-y-4 rounded-xl border border-line bg-surface p-4 shadow-[0_8px_30px_rgba(0,0,0,0.06)] md:p-5"
    >
      {/* Header like a workflow node: icon tile, what it is, and one status pill. */}
      <header className="flex items-start gap-3">
        <span aria-hidden className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-blue/10 text-blue-soft">
          <ClipboardCheck size={18} />
        </span>
        <div className="min-w-0 flex-1">
          <h2 className="text-base font-semibold text-fg">Create a work order</h2>
          <p className="text-xs text-subtle">Nothing is written until you confirm.</p>
        </div>
        {allowed ? (
          <span className="inline-flex shrink-0 items-center gap-1.5 rounded-full bg-blue/10 px-2.5 py-1 text-xs font-semibold text-blue-soft">
            <span aria-hidden className="h-1.5 w-1.5 rounded-full bg-blue" />
            Waiting for you
          </span>
        ) : (
          <span className="inline-flex shrink-0 items-center gap-1.5 rounded-full bg-danger/10 px-2.5 py-1 text-xs font-semibold text-danger">
            <AlertTriangle aria-hidden size={12} />
            Blocked
          </span>
        )}
      </header>

      <dl className="divide-y divide-hairline rounded-lg border border-line text-sm">
        {fields
          .filter(([, v]) => v)
          .map(([k, v]) => (
            <div key={k} className="flex items-baseline gap-4 px-3 py-2.5">
              <dt className="w-24 shrink-0 text-subtle">{k}</dt>
              <dd className="min-w-0 flex-1 font-medium text-fg">{v}</dd>
            </div>
          ))}
      </dl>
      {readBack && (
        <p className="flex gap-2 text-sm text-muted">
          <Volume2 aria-hidden size={16} className="mt-0.5 shrink-0 text-subtle" />
          <span>&ldquo;{readBack}&rdquo;</span>
        </p>
      )}

      {!allowed && (
        <div role="alert" className="space-y-2 rounded-lg border border-danger/30 bg-danger/[0.06] p-3 text-sm">
          <p className="inline-flex items-center gap-1.5 rounded-md bg-danger/10 px-2 py-0.5 text-xs font-semibold text-danger">
            <AlertTriangle aria-hidden size={12} />
            {issues === 1 ? "1 conflict to resolve before creating" : `${issues} conflicts to resolve before creating`}
          </p>
          {conflicts.map((c) => {
            const v = describeConflict(c);
            return (
              <div key={v.id}>
                <p className="text-fg">{v.headline.replace("Sources disagree on ", "")}</p>
                {v.sides.some((s) => s.source) && (
                  <p className="text-muted">{v.sides.map((s) => `${s.source ?? "unknown source"}: ${s.value}`).join(" · ")}</p>
                )}
              </div>
            );
          })}
          <div className="flex flex-wrap items-center gap-3 pt-1">
            <Link to="/app/knowledge/conflicts" className="font-semibold text-fg underline underline-offset-2">
              Review the conflict
            </Link>
            {onRecheck && (
              <button
                type="button"
                disabled={checking}
                onClick={async () => {
                  setChecking(true);
                  try {
                    await onRecheck();
                  } finally {
                    setChecking(false);
                  }
                }}
                className="pressable touch rounded-md border border-line-control px-3 text-sm font-medium text-fg hover:bg-fg/[0.05] disabled:opacity-50"
              >
                {checking ? "Checking…" : "I resolved it, check again"}
              </button>
            )}
          </div>
        </div>
      )}

      {armed && allowed ? (
        <div className="space-y-3 rounded-lg bg-sunken p-3">
          <p className="text-sm text-fg">This writes the work order to the graph. Create it now?</p>
          <div className="flex flex-col gap-4 sm:flex-row">
            <Button
              variant="primary"
              size="lg"
              className="min-h-16 sm:min-w-48"
              disabled={busy}
              onClick={() => {
                setArmed(false);
                onConfirm();
              }}
            >
              <Check aria-hidden size={18} /> Yes, create it
            </Button>
            <Button size="lg" disabled={busy} onClick={() => setArmed(false)}>
              Back
            </Button>
          </div>
        </div>
      ) : (
        <div className="flex flex-col gap-4 sm:flex-row">
          <Button variant="primary" size="lg" className="min-h-16 sm:min-w-48" disabled={busy || !allowed} onClick={() => setArmed(true)}>
            Create work order
          </Button>
          <Button size="lg" disabled={busy} onClick={onDiscard}>
            Discard
          </Button>
        </div>
      )}
      {waitingForYou && (
        <p role="status" className="text-sm font-medium text-blue-soft">
          The assistant heard your yes. Press Create work order to finish.
        </p>
      )}
      <p className="text-xs text-subtle">You can also say &ldquo;yes&rdquo; or &ldquo;haan&rdquo; to confirm by voice.</p>
    </section>
  );
}
