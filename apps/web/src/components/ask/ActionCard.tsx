import { useState } from "react";
import { Link } from "react-router-dom";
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

  return (
    <section
      aria-label="Work order awaiting confirmation"
      className="space-y-3 rounded-2xl border-2 border-blue/50 bg-surface p-4 shadow-md md:p-5"
    >
      <div>
        <p className="text-[11px] font-bold uppercase tracking-wider text-blue-soft">Awaiting your confirmation</p>
        <h2 className="font-display text-[17px] font-semibold text-fg">Create a work order</h2>
      </div>

      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5 text-[13px]">
        {fields
          .filter(([, v]) => v)
          .map(([k, v]) => (
            <div key={k} className="contents">
              <dt className="text-subtle">{k}</dt>
              <dd className="font-medium text-fg">{v}</dd>
            </div>
          ))}
      </dl>
      {readBack && <p className="rounded-xl bg-fg/[0.05] p-3 text-[13px] italic text-muted">&ldquo;{readBack}&rdquo;</p>}

      {!allowed && (
        <div role="alert" className="rounded-xl border border-warn/40 bg-warn/10 p-3 text-[13px]">
          <p className="font-semibold text-warn">Blocked until sources agree</p>
          {conflicts.map((c) => {
            const v = describeConflict(c);
            return (
              <div key={v.id} className="mt-1">
                <p className="text-fg">{v.headline.replace("Sources disagree on ", "")}</p>
                {v.sides.some((s) => s.source) && (
                  <p className="text-muted">{v.sides.map((s) => `${s.source ?? "unknown source"}: ${s.value}`).join(" · ")}</p>
                )}
                <p className="font-mono text-[11px] text-subtle">{v.id}</p>
              </div>
            );
          })}
          <p className="mt-2 text-muted">
            This proposal stays pending until an operator resolves it.{" "}
            <Link to="/app/knowledge/conflicts" className="font-semibold text-blue-soft underline underline-offset-2">
              Open Conflicts
            </Link>
          </p>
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
              className="pressable touch mt-2 rounded-lg border border-warn/40 px-3 py-1 text-[13px] font-semibold text-warn hover:bg-warn/10 disabled:opacity-50"
            >
              {checking ? "Checking…" : "I resolved it, check again"}
            </button>
          )}
        </div>
      )}

      {armed && allowed ? (
        <div className="space-y-2 rounded-xl bg-blue/10 p-3">
          <p className="text-[13px] text-fg">This writes the work order to the graph. Create it now?</p>
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              disabled={busy}
              onClick={() => {
                setArmed(false);
                onConfirm();
              }}
              className="pressable touch rounded-xl bg-blue px-5 py-2 text-[14px] font-semibold text-on-accent disabled:opacity-50"
            >
              Yes, create it
            </button>
            <button
              type="button"
              onClick={() => setArmed(false)}
              className="pressable touch rounded-xl border border-line px-4 py-2 text-[14px] font-semibold text-muted hover:bg-fg/[0.06]"
            >
              Back
            </button>
          </div>
        </div>
      ) : (
        <div className="flex flex-wrap gap-2">
          <button
            type="button"
            disabled={busy || !allowed}
            onClick={() => setArmed(true)}
            className="pressable touch rounded-xl bg-blue px-5 py-2 text-[14px] font-semibold text-on-accent disabled:cursor-not-allowed disabled:opacity-40"
          >
            Create work order
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={onDiscard}
            className="pressable touch rounded-xl border border-line px-4 py-2 text-[14px] font-semibold text-muted hover:bg-fg/[0.06]"
          >
            Discard
          </button>
        </div>
      )}
      {waitingForYou && (
        <p role="status" className="rounded-xl bg-blue/10 p-2 text-[13px] font-semibold text-blue-soft">
          The assistant heard your yes and is waiting for you to press Create work order.
        </p>
      )}
      <p className="text-[12px] text-subtle">You can also say &ldquo;yes&rdquo; or &ldquo;haan&rdquo; to confirm by voice.</p>
    </section>
  );
}
