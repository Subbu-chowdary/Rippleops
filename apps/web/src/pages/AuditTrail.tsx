import { useCallback, useEffect, useState } from "react";
import { Download } from "lucide-react";
import { describeAction, downloadAuditCsv, listAudit, type AuditEvent } from "../lib/audit";
import { listPeople } from "../lib/access";
import { useAuth } from "../lib/auth";
import { ErrorNotice } from "../components/ErrorNotice";
import { PageHeader } from "../components/PageHeader";
import { Button, Card, EmptyState, Skeleton } from "../components/ui";

function day(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? "" : d.toLocaleDateString(undefined, { weekday: "short", day: "numeric", month: "short", year: "numeric" });
}

function time(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? "" : d.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" });
}

/** "Signed in" reads "Demo Judge signed in" after a name. */
function lowerFirst(s: string): string {
  return s ? s[0].toLowerCase() + s.slice(1) : s;
}

/** Who did what in this organisation, newest first, grouped by day. Read-only; nothing here can be changed. */
export function AuditTrail() {
  const [events, setEvents] = useState<AuditEvent[] | null>(null);
  const [next, setNext] = useState<number | undefined>();
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [names, setNames] = useState<Record<string, string>>({});
  const { can } = useAuth();
  const mayListPeople = can("members_manage");

  // Names instead of ids when the viewer may see the people list; otherwise the ids stay, nothing is guessed.
  useEffect(() => {
    if (!mayListPeople) return;
    listPeople()
      .then((ps) => setNames(Object.fromEntries(ps.map((p) => [p.user_id, p.name || p.email]))))
      .catch(() => setNames({}));
  }, [mayListPeople]);
  const who = (id?: string) => (id ? names[id] ?? id : "");

  const load = useCallback(async (before?: number) => {
    setBusy(true);
    setError(null);
    try {
      const page = await listAudit(before);
      setEvents((prev) => (before ? [...(prev ?? []), ...page.events] : page.events));
      setNext(page.nextBefore);
    } catch (e) {
      setError(String(e));
      setEvents((prev) => prev ?? []);
    } finally {
      setBusy(false);
    }
  }, []);
  useEffect(() => void load(), [load]);

  const groups: { day: string; items: AuditEvent[] }[] = [];
  for (const e of events ?? []) {
    const d = day(e.created_at);
    if (groups.at(-1)?.day !== d) groups.push({ day: d, items: [] });
    groups.at(-1)!.items.push(e);
  }

  return (
    <div className="space-y-5">
      <PageHeader
        title="Audit trail"
        description="Who did what: sign-ins, people and access, graphs, agents and keys. Answers and personal memory are never recorded here."
        actions={
          <Button onClick={() => downloadAuditCsv().catch((e) => setError(String(e)))}>
            <Download aria-hidden size={16} /> Export CSV
          </Button>
        }
      />
      {error && <ErrorNotice error={error} onRetry={() => void load()} />}
      {events === null ? (
        <Card className="space-y-2">
          <Skeleton className="h-6 w-1/3" />
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-10 w-full" />
        </Card>
      ) : events.length === 0 ? (
        <EmptyState title="Nothing recorded yet" description="Admin and security actions appear here as they happen." />
      ) : (
        <div className="space-y-6">
          {groups.map((g) => (
            <section key={g.day} aria-label={g.day} className="space-y-2">
              <h2 className="text-sm font-semibold text-muted">{g.day}</h2>
              <ol className="relative space-y-1 border-l border-line pl-5">
                {g.items.map((e) => (
                  <li key={e.id} className="relative rounded-md py-2">
                    <span aria-hidden className="absolute -left-[25px] top-3.5 h-2 w-2 rounded-full bg-fg/40" />
                    <div className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5">
                      <span className="font-mono text-xs tabular-nums text-subtle">{time(e.created_at)}</span>
                      <span className="text-sm text-fg">
                        {e.user_id && <strong className="font-semibold">{who(e.user_id)} </strong>}
                        {e.user_id ? lowerFirst(describeAction(e.action)) : describeAction(e.action)}
                      </span>
                      {e.detail?.target && <span className="truncate text-xs text-subtle">{names[e.detail.target] ?? e.detail.target}</span>}
                    </div>
                  </li>
                ))}
              </ol>
            </section>
          ))}
          {next && (
            <div className="flex justify-center">
              <Button disabled={busy} onClick={() => void load(next)}>
                Load older
              </Button>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
