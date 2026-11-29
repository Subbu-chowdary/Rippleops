import { useEffect, useState } from "react";
import { Navigate } from "react-router-dom";
import { adminCreateInvite, adminCreateJob, adminListInvites, adminListJobs, adminListUsers, runWorkers } from "../lib/api";
import { useAuth } from "../lib/auth";
import { ErrorNotice } from "../components/ErrorNotice";
import { PageHeader } from "../components/PageHeader";
import { Button, Card, DataTable } from "../components/ui";

type Row = Record<string, unknown>;

export function Admin() {
  const { isAdmin, user, org, inviteToShare } = useAuth();
  const [users, setUsers] = useState<Row[]>([]);
  const [invites, setInvites] = useState<Row[]>([]);
  const [jobs, setJobs] = useState<Row[]>([]);
  const [msg, setMsg] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function refresh() {
    setError(null);
    try {
      const [u, i, j] = await Promise.all([adminListUsers(), adminListInvites(), adminListJobs()]);
      setUsers((u as { users?: Row[] }).users || []);
      setInvites((i as { invites?: Row[] }).invites || []);
      setJobs((j as { jobs?: Row[] }).jobs || []);
    } catch (e) {
      setError(String(e));
    }
  }

  useEffect(() => {
    if (isAdmin) void refresh();
  }, [isAdmin]);

  if (!isAdmin) return <Navigate to="/app" replace />;

  async function run<T>(fn: () => Promise<T>, ok: (r: T) => string) {
    setBusy(true);
    setError(null);
    try {
      setMsg(ok(await fn()));
      await refresh();
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title="Admin"
        description={`${org?.name ?? "Workspace"} · ${user?.email} · role ${user?.role}`}
        actions={
          <>
            <Button disabled={busy} onClick={() => void run(() => adminCreateInvite("operator"), (r) => (r as { message?: string; invite?: { code?: string } }).message || `Invite: ${(r as { invite?: { code?: string } }).invite?.code}`)}>
              Create invite code
            </Button>
            <Button
              variant="primary"
              disabled={busy}
              onClick={() =>
                void run(async () => {
                  const created = (await adminCreateJob()) as { job?: { id?: string } };
                  return runWorkers(created.job?.id);
                }, () => "Ingest started. Follow it under Ingest runs.")
              }
            >
              Run ingest
            </Button>
            <Button variant="ghost" onClick={() => void refresh()}>
              Refresh
            </Button>
          </>
        }
      />
      {inviteToShare && (
        <p className="rounded-xl border border-blue/30 bg-blue/10 p-4 text-sm text-fg">
          Your invite code to share: <code className="font-mono font-semibold">{inviteToShare}</code>
        </p>
      )}
      {msg && (
        <p role="status" className="rounded-xl border border-ok/40 bg-ok/10 px-4 py-2 text-sm text-ok">
          {msg}
        </p>
      )}
      {error && <ErrorNotice error={error} />}

      <section aria-labelledby="adm-users">
        <h2 id="adm-users" className="mb-2 text-lg font-semibold text-fg">
          Users
        </h2>
        <Card padded={false}>
          <DataTable
            caption="Users"
            rows={users}
            rowKey={(r, i) => String(r.id ?? r.email ?? i)}
            columns={[
              { key: "name", label: "Name" },
              { key: "email", label: "Email" },
              { key: "role", label: "Role" },
            ]}
          />
        </Card>
      </section>

      <section aria-labelledby="adm-invites">
        <h2 id="adm-invites" className="mb-2 text-lg font-semibold text-fg">
          Invite codes
        </h2>
        <Card padded={false}>
          <DataTable
            caption="Invite codes"
            rows={invites}
            rowKey={(r, i) => String(r.code ?? i)}
            columns={[
              { key: "code", label: "Code", render: (r) => <code className="font-mono">{String(r.code ?? "—")}</code> },
              { key: "role", label: "Role" },
              { key: "uses", label: "Used", render: (r) => `${r.uses ?? 0} / ${r.max_uses ?? "∞"}` },
            ]}
          />
        </Card>
      </section>

      <section aria-labelledby="adm-jobs">
        <h2 id="adm-jobs" className="mb-2 text-lg font-semibold text-fg">
          Ingest jobs
        </h2>
        <Card padded={false}>
          <DataTable
            caption="Ingest jobs"
            rows={jobs}
            rowKey={(r, i) => String(r.id ?? i)}
            columns={[
              { key: "id", label: "Job", render: (r) => <code className="font-mono">{String(r.id ?? "—")}</code> },
              { key: "status", label: "Status" },
              { key: "stage", label: "Stage" },
              { key: "created_at", label: "Started" },
            ]}
          />
        </Card>
      </section>
    </div>
  );
}
