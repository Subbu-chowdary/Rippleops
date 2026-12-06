import { useState } from "react";
import { approveTools, discoverTools, type Connector, type ServerTool, type ToolsState } from "../lib/api";
import { Button, StatusChip } from "./ui";

const HINT: Record<ServerTool["hint"], { label: string; tone: "ok" | "danger" | "neutral" }> = {
  read_only: { label: "Says it only reads", tone: "ok" },
  writes: { label: "Says it changes data", tone: "danger" },
  unknown: { label: "No hint from the server", tone: "neutral" },
};

/** Which MCP tools RippleOps may call on a source. A server's own hint is shown but never decides: a person approves. */
export function ToolApproval({ connector, onChanged, canEdit }: { connector: Connector; onChanged: () => Promise<void>; canEdit: boolean }) {
  const [tools, setTools] = useState<ServerTool[] | null>(null);
  const [state, setState] = useState<ToolsState | null>(connector.tools_state ?? null);
  const [chosen, setChosen] = useState<Set<string>>(new Set());
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);
  if (!state) return null;

  function load(r: { tools: ServerTool[]; tools_state: ToolsState }) {
    setTools(r.tools);
    setState(r.tools_state);
    setChosen(new Set(r.tools.filter((t) => t.approved && !t.changed).map((t) => t.name)));
  }
  async function run(fn: () => Promise<{ tools: ServerTool[]; tools_state: ToolsState }>, done?: boolean) {
    setBusy(true);
    setError(null);
    setSaved(false);
    try {
      load(await fn());
      if (done) {
        setSaved(true);
        await onChanged();
      }
    } catch (e) {
      setError(String((e as Error).message || e));
    } finally {
      setBusy(false);
    }
  }
  function toggle(name: string) {
    setChosen((cur) => {
      const n = new Set(cur);
      if (n.has(name)) n.delete(name);
      else n.add(name);
      return n;
    });
    setSaved(false);
  }

  const review = state.state === "needs_review";
  return (
    <section aria-labelledby={`tools-${connector.id}`} className="space-y-3">
      <h3 id={`tools-${connector.id}`} className="text-sm font-semibold text-fg">Tools</h3>
      {review && (
        <div role="alert" className="space-y-1 rounded-md border border-warn/40 bg-warn/10 p-3 text-sm text-fg">
          <p className="font-semibold">Paused: the server changed tools you approved.</p>
          {state.changed.length > 0 && <p>Changed: {state.changed.join(", ")}.</p>}
          {state.removed.length > 0 && <p>No longer offered: {state.removed.join(", ")}.</p>}
          <p className="text-muted">Nothing is called until you review them.</p>
        </div>
      )}
      {!review && state.state === "approved" && (
        <p className="text-sm text-muted">
          {state.approved.length} approved: {state.approved.join(", ")}.{" "}
          {state.first_use ? "Set automatically from this source's read tools." : state.approved_by ? "Approved by a person." : ""}
        </p>
      )}
      {!review && state.state === "none" && <p className="text-sm text-muted">No tool is approved yet, so nothing is called. Review what the server offers and choose.</p>}
      <Button disabled={busy} onClick={() => void run(() => discoverTools(connector.id))}>
        {busy && !tools ? "Asking the server…" : tools ? "Refresh from the server" : review ? "Review changes" : "Review tools"}
      </Button>
      {error && <p role="alert" className="break-words text-sm text-danger">{error}</p>}
      {tools && (
        <>
          <ul aria-label="Tools the server offers" className="divide-y divide-line rounded-md border border-line text-sm">
            {tools.map((t) => {
              const h = HINT[t.hint];
              const id = `tool-${connector.id}-${t.name}`;
              return (
                <li key={t.name} className="space-y-1 px-3 py-2">
                  <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                    <input
                      id={id}
                      type="checkbox"
                      className="h-5 w-5 accent-[var(--primary)]"
                      checked={chosen.has(t.name)}
                      disabled={!t.approvable || !canEdit || busy}
                      onChange={() => toggle(t.name)}
                    />
                    <label htmlFor={id} className="touch flex items-center font-medium text-fg">{t.name}</label>
                    <StatusChip tone={h.tone}>{h.label}</StatusChip>
                    {t.changed && <StatusChip tone="warn">Changed since approved</StatusChip>}
                  </div>
                  {t.description && <p className="break-words text-muted">{t.description}</p>}
                  {t.params.length > 0 && <p className="text-subtle">Takes: {t.params.join(", ")}</p>}
                  {!t.approvable && t.reason && <p className="text-subtle">{t.reason}.</p>}
                </li>
              );
            })}
          </ul>
          <p className="text-sm text-muted">The hint is the server's own claim, not a guarantee. Approve only tools you have read.</p>
          <Button variant="primary" disabled={busy || !canEdit || chosen.size === 0} onClick={() => void run(() => approveTools(connector.id, [...chosen]), true)}>
            Save approval
          </Button>
          {saved && <p role="status" className="text-sm text-ok">Approval saved.</p>}
        </>
      )}
    </section>
  );
}
