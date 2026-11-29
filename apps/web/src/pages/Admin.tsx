import { useEffect, useState } from "react";
import { Link, Navigate } from "react-router-dom";
import {
  adminCreateInvite,
  adminCreateJob,
  adminListInvites,
  adminListJobs,
  adminListUsers,
  runWorkers,
} from "../lib/api";
import { useAuth } from "../lib/auth";
import { ErrorNotice } from "../components/ErrorNotice";

export function Admin() {
  const { isAdmin, user, org, inviteToShare } = useAuth();
  const [users, setUsers] = useState<unknown[]>([]);
  const [invites, setInvites] = useState<unknown[]>([]);
  const [jobs, setJobs] = useState<unknown[]>([]);
  const [msg, setMsg] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  if (!isAdmin) return <Navigate to="/" replace />;

  async function refresh() {
    setError(null);
    try {
      const [u, i, j] = await Promise.all([adminListUsers(), adminListInvites(), adminListJobs()]);
      setUsers((u as { users: unknown[] }).users || []);
      setInvites((i as { invites: unknown[] }).invites || []);
      setJobs((j as { jobs: unknown[] }).jobs || []);
    } catch (e) {
      setError(String(e));
    }
  }

  useEffect(() => {
    void refresh();
  }, []);

  async function createInvite() {
    try {
      const res = (await adminCreateInvite("operator")) as {
        invite?: { code?: string };
        message?: string;
      };
      setMsg(res.message || `Invite: ${res.invite?.code}`);
      await refresh();
    } catch (e) {
      setError(String(e));
    }
  }

  async function startIngest() {
    try {
      const created = (await adminCreateJob()) as { job?: { id?: string } };
      const jobId = created.job?.id;
      const run = await runWorkers(jobId);
      setMsg(`Ingest started: ${JSON.stringify(run)}`);
      await refresh();
    } catch (e) {
      setError(String(e));
    }
  }

  return (
    <div className="admin-page">
      <header className="admin-top">
        <Link to="/app/ask">← Ask</Link>
        <h1>Administration</h1>
        <p>
          {org?.name} · {user?.email} · role {user?.role}
        </p>
      </header>

      {inviteToShare && (
        <div className="invite-share">
          <p>Your post-registration invite code</p>
          <code>{inviteToShare}</code>
        </div>
      )}

      <section>
        <div className="admin-actions">
          <button type="button" onClick={createInvite}>
            Create invite code
          </button>
          <button type="button" onClick={startIngest}>
            Run ingest (data→llm→ontology→semantics→graph)
          </button>
          <button type="button" onClick={() => void refresh()}>
            Refresh
          </button>
        </div>
        {msg && <p className="muted">{msg}</p>}
        {error && <ErrorNotice error={error} />}
      </section>

      <section className="admin-grid">
        <div>
          <h2>Users</h2>
          <pre>{JSON.stringify(users, null, 2)}</pre>
        </div>
        <div>
          <h2>Invite codes</h2>
          <pre>{JSON.stringify(invites, null, 2)}</pre>
        </div>
        <div>
          <h2>Ingest jobs</h2>
          <pre>{JSON.stringify(jobs, null, 2)}</pre>
        </div>
      </section>
    </div>
  );
}
