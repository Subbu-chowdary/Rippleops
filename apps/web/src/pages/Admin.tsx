import { useCallback, useEffect, useMemo, useState } from "react";
import { Plus } from "lucide-react";
import { adminCreateInvite, adminListInvites } from "../lib/api";
import { accessKind, assignRole, deleteRole, effective, listPeople, listRoles, saveOverrides, saveRole, sourceOf, toggle, type Override, type Person, type Role } from "../lib/access";
import { ALL_CAPABILITIES, CAPABILITY_INFO, type Capability } from "../lib/capabilities";
import { listGraphs, type GraphInfo } from "../lib/graphs";
import { useAuth } from "../lib/auth";
import { ErrorNotice } from "../components/ErrorNotice";
import { PageHeader } from "../components/PageHeader";
import { Button, Card, DataTable, EmptyState, Sheet, Skeleton, StatusChip, cx } from "../components/ui";
import { Switch } from "../components/ui/Switch";

type Tab = "people" | "roles" | "invites";
const GROUPS = ["Voice", "Console", "Administration"] as const;

/**
 * Members & access: who is here, what role they have, and every switch the admin may flip for one person, everywhere
 * or in one graph. The server enforces all of it (the gateway refuses anything a person does not hold); this page is
 * only where it is decided.
 */
export function Admin() {
  const { org } = useAuth();
  const [tab, setTab] = useState<Tab>("people");
  const [people, setPeople] = useState<Person[] | null>(null);
  const [roles, setRoles] = useState<Role[]>([]);
  const [graphs, setGraphs] = useState<GraphInfo[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [editing, setEditing] = useState<Person | null>(null);
  const [editingRole, setEditingRole] = useState<Role | "new" | null>(null);

  const load = useCallback(async () => {
    setError(null);
    try {
      const [p, r, g] = await Promise.all([listPeople(), listRoles(), listGraphs().catch(() => [] as GraphInfo[])]);
      setPeople(p);
      setRoles(r);
      setGraphs(g);
    } catch (e) {
      setError(String(e));
      setPeople([]);
    }
  }, []);
  useEffect(() => void load(), [load]);

  async function changeRole(p: Person, roleId: string) {
    setError(null);
    try {
      await assignRole(p.user_id, roleId);
      await load();
    } catch (e) {
      setError(String(e));
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader title="Members & access" description={`Who is in ${org?.name ?? "this organisation"}, their role, and what each person may do. Changes apply within seconds.`} />
      <div role="tablist" aria-label="Members & access" className="flex gap-1 border-b border-line">
        {(["people", "roles", "invites"] as const).map((t) => (
          <button key={t} type="button" role="tab" aria-selected={tab === t} onClick={() => setTab(t)} className={cx("touch -mb-px border-b-2 px-4 text-sm font-semibold", tab === t ? "border-fg text-fg" : "border-transparent text-muted hover:text-fg")}>
            {t === "people" ? "People" : t === "roles" ? "Roles" : "Invites"}
          </button>
        ))}
      </div>
      {error && <ErrorNotice error={error} onRetry={() => void load()} />}

      {tab === "people" && (
        <Card padded={false} className="overflow-hidden">
          {people === null ? (
            <div className="space-y-2 p-4">
              <Skeleton className="h-10 w-full" />
              <Skeleton className="h-10 w-full" />
            </div>
          ) : people.length === 0 ? (
            <EmptyState title="Nobody here yet" description="Create an invite code and share it; people who register with it appear here." action={<Button onClick={() => setTab("invites")}>Invites</Button>} />
          ) : (
            <DataTable
              caption="People"
              rows={people}
              rowKey={(p) => p.user_id}
              columns={[
                {
                  key: "name",
                  label: "Person",
                  render: (p) => (
                    <span className="block min-w-0">
                      <span className="block truncate font-medium text-fg">{p.name || p.email}</span>
                      <span className="block truncate text-xs text-subtle">{p.email}</span>
                    </span>
                  ),
                },
                {
                  key: "role",
                  label: "Role",
                  render: (p) => (
                    <select aria-label={`Role for ${p.name || p.email}`} value={p.role?.id ?? ""} onChange={(e) => void changeRole(p, e.target.value)} className="touch rounded-md border border-line-control bg-surface px-2 text-sm text-fg">
                      {!p.role && <option value="">{p.legacy_role} (before roles)</option>}
                      {roles.map((r) => (
                        <option key={r.id} value={r.id}>
                          {r.name}
                        </option>
                      ))}
                    </select>
                  ),
                },
                { key: "access", label: "Gets", render: (p) => <StatusChip tone={p.console ? "info" : "neutral"}>{accessKind(p.effective)}</StatusChip> },
                {
                  key: "changes",
                  label: "Changes",
                  render: (p) => (p.overrides.length ? `${p.overrides.length} changed` : <span className="text-subtle">As role</span>),
                },
                { key: "edit", label: "", render: (p) => <Button onClick={() => setEditing(p)}>Customize</Button> },
              ]}
            />
          )}
        </Card>
      )}

      {tab === "roles" && <RolesTab roles={roles} onEdit={setEditingRole} />}
      {tab === "invites" && <InvitesTab />}

      <Sheet open={editing !== null} onClose={() => setEditing(null)} title={editing ? `Access for ${editing.name || editing.email}` : "Access"} side="right">
        {editing && (
          <PersonAccess
            person={editing}
            graphs={graphs}
            onSaved={async () => {
              setEditing(null);
              await load();
            }}
          />
        )}
      </Sheet>
      <Sheet open={editingRole !== null} onClose={() => setEditingRole(null)} title={editingRole === "new" ? "New role" : editingRole ? `Role: ${editingRole.name}` : "Role"} side="right">
        {editingRole && (
          <RoleEditor
            role={editingRole === "new" ? null : editingRole}
            onDone={async () => {
              setEditingRole(null);
              await load();
            }}
          />
        )}
      </Sheet>
    </div>
  );
}

function CapabilitySwitches({ value, base, onChange, lockedFor, source }: {
  value: Capability[];
  base?: Capability[];
  onChange: (c: Capability, on: boolean) => void;
  lockedFor?: (c: Capability) => string | undefined;
  source?: (c: Capability) => "role" | "person" | "graph";
}) {
  return (
    <div className="space-y-5">
      {GROUPS.map((g) => (
        <section key={g} aria-label={g} className="space-y-1">
          <h3 className="text-xs font-medium uppercase tracking-wider text-subtle">{g}</h3>
          <ul className="divide-y divide-hairline rounded-lg border border-line">
            {ALL_CAPABILITIES.filter((c) => CAPABILITY_INFO[c].group === g).map((c) => {
              const locked = lockedFor?.(c);
              const src = source?.(c);
              return (
                <li key={c} className="flex items-center gap-3 px-3 py-2">
                  <span className="min-w-0 flex-1">
                    <span className="block text-sm font-medium text-fg">{CAPABILITY_INFO[c].label}</span>
                    <span className="block text-xs text-subtle">{CAPABILITY_INFO[c].description}</span>
                  </span>
                  {src && src !== "role" && <StatusChip tone="warn">{src === "graph" ? "This graph" : "Changed"}</StatusChip>}
                  {src === "role" && base && <span className="text-xs text-subtle">From role</span>}
                  <Switch checked={value.includes(c)} onChange={(on) => onChange(c, on)} label={CAPABILITY_INFO[c].label} disabled={!!locked} reason={locked} />
                </li>
              );
            })}
          </ul>
        </section>
      ))}
    </div>
  );
}

function PersonAccess({ person, graphs, onSaved }: { person: Person; graphs: GraphInfo[]; onSaved: () => Promise<void> }) {
  const { user } = useAuth();
  const [overrides, setOverrides] = useState<Override[]>(person.overrides);
  const [graph, setGraph] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const roleCaps = person.role?.capabilities ?? person.effective;
  const value = useMemo(() => effective(roleCaps, overrides, graph), [roleCaps, overrides, graph]);
  const self = person.user_id === user?.id;

  async function save() {
    setBusy(true);
    setError(null);
    try {
      await saveOverrides(person.user_id, overrides);
      await onSaved();
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-4 p-4">
      <p className="text-sm text-muted">
        Role <strong className="text-fg">{person.role?.name ?? person.legacy_role}</strong>. Switches start from the role; anything you change is listed as changed. They get the{" "}
        <strong className="text-fg">{accessKind(effective(roleCaps, overrides))}</strong> app.
      </p>
      <label className="block space-y-1 text-sm">
        <span className="font-medium text-fg">Applies to</span>
        <select value={graph} onChange={(e) => setGraph(e.target.value)} className="touch w-full rounded-md border border-line-control bg-surface px-2 text-sm text-fg">
          <option value="">Everywhere</option>
          {graphs.map((g) => (
            <option key={g.id} value={g.id === "default" ? "default" : g.id}>
              Only in {g.name}
            </option>
          ))}
        </select>
      </label>
      <CapabilitySwitches
        value={value}
        base={roleCaps}
        source={(c) => sourceOf(roleCaps, overrides, c, graph)}
        onChange={(c, on) => setOverrides((o) => toggle(roleCaps, o, c, on, graph))}
        lockedFor={(c) => (self && c === "members_manage" ? "You cannot remove your own right to manage people. Ask another admin." : undefined)}
      />
      {error && <ErrorNotice error={error} />}
      <div className="flex flex-wrap justify-end gap-2 border-t border-line pt-3">
        <Button variant="ghost" disabled={busy || overrides.length === 0} onClick={() => setOverrides([])}>
          Reset to role
        </Button>
        <Button variant="primary" disabled={busy} onClick={() => void save()}>
          Save
        </Button>
      </div>
    </div>
  );
}

function RolesTab({ roles, onEdit }: { roles: Role[]; onEdit: (r: Role | "new") => void }) {
  return (
    <div className="space-y-3">
      <div className="flex justify-end">
        <Button variant="primary" onClick={() => onEdit("new")}>
          <Plus aria-hidden size={16} /> New role
        </Button>
      </div>
      <Card padded={false} className="overflow-hidden">
        <DataTable
          caption="Roles"
          rows={roles}
          rowKey={(r) => r.id}
          columns={[
            {
              key: "name",
              label: "Role",
              render: (r) => (
                <span className="block min-w-0">
                  <span className="block font-medium text-fg">
                    {r.name} {r.preset ? <span className="ml-1 text-xs font-normal text-subtle">built in</span> : null}
                  </span>
                  <span className="block truncate text-xs text-subtle">{r.description}</span>
                </span>
              ),
            },
            { key: "gets", label: "Gets", render: (r) => <StatusChip tone={accessKind(r.capabilities) === "Console" ? "info" : "neutral"}>{accessKind(r.capabilities)}</StatusChip> },
            { key: "count", label: "Switches on", render: (r) => `${r.capabilities.length} of ${ALL_CAPABILITIES.length}` },
            { key: "edit", label: "", render: (r) => <Button onClick={() => onEdit(r)}>Edit</Button> },
          ]}
        />
      </Card>
    </div>
  );
}

function RoleEditor({ role, onDone }: { role: Role | null; onDone: () => Promise<void> }) {
  const [name, setName] = useState(role?.name ?? "");
  const [description, setDescription] = useState(role?.description ?? "");
  const [caps, setCaps] = useState<Capability[]>(role?.capabilities ?? ["ask", "own_history"]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const isAdminRole = role?.preset === "admin";

  async function run(fn: () => Promise<unknown>) {
    setBusy(true);
    setError(null);
    try {
      await fn();
      await onDone();
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-4 p-4">
      <label className="block space-y-1 text-sm">
        <span className="font-medium text-fg">Name</span>
        <input value={name} maxLength={60} onChange={(e) => setName(e.target.value)} className="touch w-full rounded-md border border-line-control bg-surface px-3 text-sm text-fg" />
      </label>
      <label className="block space-y-1 text-sm">
        <span className="font-medium text-fg">What this role is for</span>
        <textarea value={description} maxLength={300} rows={2} onChange={(e) => setDescription(e.target.value)} className="w-full rounded-md border border-line-control bg-surface px-3 py-2 text-sm text-fg" />
      </label>
      <CapabilitySwitches
        value={caps}
        onChange={(c, on) => setCaps((s) => (on ? [...new Set([...s, c])] : s.filter((x) => x !== c)))}
        lockedFor={() => (isAdminRole ? "The Admin role always has every switch on, so nobody can lock the organisation out." : undefined)}
      />
      {error && <ErrorNotice error={error} />}
      <div className="flex flex-wrap justify-end gap-2 border-t border-line pt-3">
        {role && !role.preset && (
          <Button variant="ghost" disabled={busy} onClick={() => void run(() => deleteRole(role.id))}>
            Delete role
          </Button>
        )}
        <Button variant="primary" disabled={busy || !name.trim()} onClick={() => void run(() => saveRole({ id: role?.id, name, description, capabilities: caps }))}>
          {role ? "Save" : "Create role"}
        </Button>
      </div>
    </div>
  );
}

function InvitesTab() {
  const [invites, setInvites] = useState<Record<string, unknown>[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [made, setMade] = useState<string | null>(null);
  const load = useCallback(async () => {
    try {
      const r = (await adminListInvites()) as { invites?: Record<string, unknown>[] };
      setInvites(r.invites ?? []);
    } catch (e) {
      setError(String(e));
      setInvites([]);
    }
  }, []);
  useEffect(() => void load(), [load]);
  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between gap-3">
        <p className="text-sm text-muted">People who register with an invite start as Workers. Give them another role on the People tab.</p>
        <Button
          variant="primary"
          onClick={async () => {
            setError(null);
            try {
              const r = (await adminCreateInvite("operator")) as { invite?: { code?: string } };
              setMade(r.invite?.code ?? null);
              await load();
            } catch (e) {
              setError(String(e));
            }
          }}
        >
          <Plus aria-hidden size={16} /> Create invite
        </Button>
      </div>
      {made && (
        <p role="status" className="rounded-lg border border-line bg-sunken p-3 text-sm text-fg">
          New invite code: <code className="font-mono font-semibold">{made}</code>
        </p>
      )}
      {error && <ErrorNotice error={error} />}
      <Card padded={false} className="overflow-hidden">
        <DataTable
          caption="Invite codes"
          rows={invites ?? []}
          rowKey={(r, i) => String(r.code ?? i)}
          columns={[
            { key: "code", label: "Code", render: (r) => <code className="font-mono">{String(r.code ?? "—")}</code> },
            { key: "uses", label: "Used", render: (r) => `${r.uses ?? 0} of ${r.max_uses ?? "unlimited"}` },
          ]}
        />
      </Card>
    </div>
  );
}
