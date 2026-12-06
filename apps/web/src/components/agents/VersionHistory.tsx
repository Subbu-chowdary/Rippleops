import { useEffect, useState } from "react";
import { changedFields, differsFrom, listAgentVersions, type Agent, type AgentVersion } from "../../lib/agents";
import { useAuth } from "../../lib/auth";
import { Button, SkeletonText, StatusChip } from "../ui";

function when(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? "" : d.toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
}

/** Every saved state of an agent, newest first: what changed, who changed it, and a way back to an earlier one. */
export function VersionHistory({ agent, onRestore }: { agent: Agent; onRestore: (v: AgentVersion) => Promise<void> }) {
  const { user } = useAuth();
  const [versions, setVersions] = useState<AgentVersion[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [asking, setAsking] = useState<number | null>(null);
  const [busy, setBusy] = useState(false);

  // Read again whenever the agent itself changes (a save, a restore, a publish).
  useEffect(() => {
    let cancelled = false;
    listAgentVersions(agent.id)
      .then((v) => !cancelled && (setVersions(v), setError(null)))
      .catch((e) => !cancelled && setError(String(e instanceof Error ? e.message : e)));
    return () => {
      cancelled = true;
    };
  }, [agent.id, agent.updated_at, agent.status]);

  async function restore(v: AgentVersion) {
    setBusy(true);
    setError(null);
    try {
      await onRestore(v);
      setAsking(null);
    } catch (e) {
      setError(String(e instanceof Error ? e.message : e));
    } finally {
      setBusy(false);
    }
  }

  if (error && !versions) return <p role="alert" className="text-sm text-danger">Could not load the history. {error}</p>;
  if (!versions) return <SkeletonText lines={3} label="Loading history" />;
  return (
    <div className="space-y-2">
      {error && <p role="alert" className="text-sm text-danger">{error}</p>}
      <ol aria-label="Versions" className="divide-y divide-line rounded-md border border-line text-sm">
        {versions.map((v, i) => {
          const changed = changedFields(v, versions[i + 1]);
          const mine = v.created_by && v.created_by === user?.id;
          const canRestore = i > 0 && differsFrom(v, agent);
          return (
            <li key={v.version} className="space-y-1 px-3 py-2">
              <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                <span className="font-semibold tabular-nums text-fg">v{v.version}</span>
                <StatusChip tone={v.status === "published" ? "ok" : "neutral"}>{v.status === "published" ? "Published" : "Draft"}</StatusChip>
                <span className="text-fg">{v.note || "Edited"}</span>
                {i === 0 && <span className="text-xs text-subtle">current</span>}
                <span className="ml-auto text-xs text-subtle">{when(v.created_at)}</span>
              </div>
              <p className="text-xs text-muted">
                {[v.created_by ? (mine ? "You" : "A teammate") : "", changed.length ? `changed ${changed.join(", ")}` : ""].filter(Boolean).join(" · ") || " "}
              </p>
              {canRestore &&
                (asking === v.version ? (
                  <div role="group" aria-label={`Restore v${v.version}`} className="space-y-2 rounded-md bg-sunken p-2">
                    <p className="text-fg">
                      Restore v{v.version}? Its name, instructions, tools and models become the agent's, as a new version. The agent stays {agent.status === "published" ? "published" : "a draft"}.
                    </p>
                    <div className="flex gap-2">
                      <Button variant="primary" disabled={busy} onClick={() => void restore(v)}>
                        {busy ? "Restoring…" : "Restore"}
                      </Button>
                      <Button variant="ghost" disabled={busy} onClick={() => setAsking(null)}>
                        Keep current
                      </Button>
                    </div>
                  </div>
                ) : (
                  <Button variant="ghost" className="min-h-8 px-2" aria-label={`Restore v${v.version}…`} onClick={() => setAsking(v.version)}>
                    Restore…
                  </Button>
                ))}
            </li>
          );
        })}
      </ol>
    </div>
  );
}
