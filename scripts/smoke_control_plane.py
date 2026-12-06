#!/usr/bin/env python3
"""End-to-end check of the control plane: the real gateway and the real auth service on a real Postgres.

It builds both Go services, starts them on free local ports, then drives every route the console uses for sign-in,
graphs, agents, run history, personal memory, API keys and admin, through the gateway, with real tokens. The browser
tests use a mock API, so they cannot tell whether the gateway really reaches the right route on the auth service; this does.

    DATABASE_URL=postgres://... python3 scripts/smoke_control_plane.py

Needs: Go, and a Postgres the DATABASE_URL points at (CI has one; locally any throwaway database). No Docker.
It only talks to localhost, writes nothing outside a temporary folder, and stops both services when it finishes.
Exit status 0 means every check passed.
"""
from __future__ import annotations

import json
import os
import shutil
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
import uuid

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SERVICE_TOKEN = "smoke-service-token-" + uuid.uuid4().hex[:12]
JWT_SECRET = "smoke-jwt-signing-value-" + uuid.uuid4().hex
API_KEY = "smoke-api-key-" + uuid.uuid4().hex[:12]  # what the console's build bakes in; sent with every request, like the console
INVITE = "RIPPLE-SMOKE"
PASSWORD = "smoke-test-pass-12"


def free_port() -> int:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


class Run:
    def __init__(self) -> None:
        self.results: list[tuple[bool, str, str]] = []
        self.gateway = ""
        self.auth = ""
        self.second_invite = ""

    # -- one HTTP call -------------------------------------------------------------------------------------------------
    def call(self, base: str, method: str, path: str, *, token: str = "", body=None, headers=None, key: bool = True):
        h = {"Content-Type": "application/json"}
        if key and base == self.gateway:
            h["X-API-Key"] = API_KEY
        if token:
            h["Authorization"] = f"Bearer {token}"
        h.update(headers or {})
        data = json.dumps(body).encode() if body is not None else None
        req = urllib.request.Request(base + path, data=data, method=method, headers=h)
        try:
            with urllib.request.urlopen(req, timeout=15) as r:
                raw = r.read()
                return r.status, raw, dict(r.headers)
        except urllib.error.HTTPError as e:
            return e.code, e.read(), dict(e.headers)

    def gw(self, method: str, path: str, **kw):
        return self.call(self.gateway, method, path, **kw)

    @staticmethod
    def js(raw: bytes):
        try:
            return json.loads(raw or b"null")
        except json.JSONDecodeError:
            return None

    # -- assertions ----------------------------------------------------------------------------------------------------
    def check(self, name: str, ok: bool, detail: str = "") -> bool:
        self.results.append((ok, name, "" if ok else detail))
        print(("  ok    " if ok else "  FAIL  ") + name + ("" if ok else f"\n          {detail}"))
        return ok

    def expect(self, name: str, got, want: int | tuple, raw: bytes = b"") -> bool:
        wants = want if isinstance(want, tuple) else (want,)
        return self.check(name, got in wants, f"got {got}, want {want}: {raw[:200]!r}")


def build(tmp: str) -> tuple[str, str]:
    out = []
    for module, pkg in (("services/auth", "./cmd/auth"), ("services/gateway", "./cmd/gateway")):
        exe = os.path.join(tmp, os.path.basename(module))
        print(f"building {module} ...")
        subprocess.run(["go", "build", "-o", exe, pkg], cwd=os.path.join(ROOT, module), check=True,
                       env={**os.environ, "OTEL_SDK_DISABLED": "true"})
        out.append(exe)
    return out[0], out[1]


def wait_healthy(url: str, proc: subprocess.Popen, name: str, log: str) -> None:
    for _ in range(80):
        if proc.poll() is not None:
            print(open(log).read()[-3000:])
            raise SystemExit(f"{name} exited early (see log above)")
        try:
            with urllib.request.urlopen(url + "/healthz", timeout=2) as r:
                if r.status == 200:
                    return
        except Exception:  # noqa: BLE001
            time.sleep(0.25)
    raise SystemExit(f"{name} did not become healthy")


def run_checks(r: Run) -> None:
    print("\n== health")
    s, raw, _ = r.gw("GET", "/healthz")
    r.expect("gateway /healthz", s, 200, raw)
    s, raw, _ = r.call(r.auth, "GET", "/healthz")
    r.expect("auth /healthz", s, 200, raw)

    print("\n== sign-up and sign-in (public routes)")
    weak = {"email": "weak@smoke.example", "password": "short", "name": "Weak", "invite_code": INVITE}
    s, raw, _ = r.gw("POST", "/api/auth/register", body=weak)
    r.expect("a weak password is refused", s, 400, raw)
    admin_email = f"admin-{uuid.uuid4().hex[:6]}@smoke.example"
    s, raw, _ = r.gw("POST", "/api/auth/register", body={"email": admin_email, "password": PASSWORD, "name": "Smoke Admin", "invite_code": INVITE})
    r.expect("register the first user with the invite code", s, 200, raw)
    reg = r.js(raw) or {}
    admin_tok, admin_user = reg.get("token", ""), reg.get("user") or {}
    r.check("registration returns a token and an admin user", bool(admin_tok) and admin_user.get("role") == "admin", f"{reg}")
    s, raw, _ = r.gw("POST", "/api/auth/login", body={"email": admin_email, "password": "wrong-password-1"})
    r.expect("a wrong password is refused", s, 401, raw)
    s, raw, _ = r.gw("POST", "/api/auth/login", body={"email": admin_email, "password": PASSWORD})
    r.expect("login", s, 200, raw)
    admin_tok = (r.js(raw) or {}).get("token", admin_tok)
    s, raw, _ = r.gw("GET", "/api/auth/me", token=admin_tok)
    r.expect("GET /api/auth/me", s, 200, raw)
    s, raw, _ = r.gw("GET", "/api/agents", key=False)
    r.expect("no token and no API key is refused", s, 401, raw)

    print("\n== admin: invites and users (/v1/admin/*)")
    s, raw, _ = r.gw("POST", "/v1/admin/invites", token=admin_tok, body={"role": "operator", "max_uses": 3})
    r.expect("create an operator invite", s, 200, raw)
    code = ((r.js(raw) or {}).get("invite") or {}).get("code", "")
    s, raw, _ = r.gw("GET", "/v1/admin/invites", token=admin_tok)
    r.expect("list invites", s, 200, raw)
    s, raw, _ = r.gw("GET", "/v1/admin/users", token=admin_tok)
    r.expect("list users", s, 200, raw)
    op_email = f"op-{uuid.uuid4().hex[:6]}@smoke.example"
    s, raw, _ = r.gw("POST", "/api/auth/register", body={"email": op_email, "password": PASSWORD, "name": "Smoke Operator", "invite_code": code})
    r.expect("register an operator with that invite", s, 200, raw)
    op = r.js(raw) or {}
    op_tok, op_id = op.get("token", ""), (op.get("user") or {}).get("id", "")
    r.check("the operator is not an admin", (op.get("user") or {}).get("role") == "operator", f"{op}")
    s, raw, _ = r.gw("GET", "/v1/admin/users", token=op_tok)
    r.expect("an operator cannot list users", s, (401, 403), raw)

    print("\n== graphs")
    s, raw, _ = r.gw("GET", "/api/graphs", token=admin_tok)
    r.expect("GET /api/graphs (the list the graph switcher loads)", s, 200, raw)
    graphs = (r.js(raw) or {}).get("graphs") or []
    r.check("the default graph is listed", any(g.get("is_default") for g in graphs), f"{graphs}")
    s, raw, _ = r.gw("POST", "/api/graphs", token=admin_tok, body={"name": "Engineering", "description": "smoke"})
    r.expect("create a graph", s, 201, raw)
    gid = (r.js(raw) or {}).get("id", "")
    s, raw, _ = r.gw("GET", f"/api/graphs/{gid}", token=admin_tok)
    r.expect("GET one graph", s, 200, raw)
    s, raw, _ = r.gw("GET", f"/api/graphs/{gid}/members", token=admin_tok)
    r.expect("list members", s, 200, raw)
    s, raw, _ = r.gw("PUT", f"/api/graphs/{gid}/members/{op_id}", token=admin_tok, body={"role": "viewer"})
    r.expect("add the operator as a viewer", s, 204, raw)
    s, raw, _ = r.gw("GET", f"/api/graphs/{gid}", token=op_tok)
    r.expect("a member can open the graph", s, 200, raw)
    s, raw, _ = r.gw("POST", "/api/graphs", token=op_tok, body={"name": "Mine"})
    r.expect("an operator cannot create graphs", s, (401, 403), raw)

    print("\n== graph scoping header on data routes (the gateway asks the auth service for access)")
    # The graph service is not running here, so a request that gets past the gateway's check ends in 502. What matters is
    # whether the gateway lets it through (502) or answers itself (404 not found, 403 read-only, 401 signed out).
    scope = lambda g: {"X-RippleOps-Graph": g}  # noqa: E731
    s, raw, _ = r.gw("GET", "/api/schema", token=admin_tok, headers=scope("g" + "f" * 12))
    r.expect("a graph that does not exist answers 404", s, 404, raw)
    s, raw, _ = r.gw("GET", "/api/schema", token=admin_tok, headers=scope("../../etc"))
    r.expect("a malformed graph id answers 404", s, 404, raw)
    s, raw, _ = r.gw("GET", "/api/schema", token=admin_tok, headers=scope(gid))
    r.expect("an admin passes the check for their graph", s, 502, raw)
    s, raw, _ = r.gw("GET", "/api/schema", token=op_tok, headers=scope(gid))
    r.expect("a viewer member can read the graph", s, 502, raw)
    s, raw, _ = r.gw("POST", "/api/search", token=op_tok, headers=scope(gid), body={"query": "seal"})
    r.expect("a viewer can search the graph (search is a POST but only reads)", s, 502, raw)
    s, raw, _ = r.gw("POST", "/api/turn", token=op_tok, headers=scope(gid), body={"text": "hello"})
    r.expect("a viewer can ask a question in the graph", s, 502, raw)
    s, raw, _ = r.gw("POST", "/api/work-orders", token=op_tok, headers=scope(gid), body={"machine_code": "X"})
    r.expect("a viewer cannot write to the graph", s, (401, 403), raw)

    print("\n== agents")
    s, raw, _ = r.gw("GET", "/api/agents/options", token=admin_tok)
    r.expect("GET /api/agents/options", s, 200, raw)
    s, raw, _ = r.gw("GET", "/api/agents/templates", token=admin_tok)
    r.expect("GET /api/agents/templates", s, 200, raw)
    s, raw, _ = r.gw("GET", "/api/agents", token=admin_tok)
    r.expect("GET /api/agents (the list)", s, 200, raw)
    s, raw, _ = r.gw("POST", "/api/agents", token=admin_tok, body={"name": "Stores", "description": "d", "instructions": "Give the bin first.", "tools": ["check_inventory", "search_knowledge"]})
    r.expect("create an agent", s, 201, raw)
    aid = (r.js(raw) or {}).get("id", "")
    s, raw, _ = r.gw("GET", f"/api/agents/{aid}", token=admin_tok)
    r.expect("GET one agent", s, 200, raw)
    s, raw, _ = r.gw("PUT", f"/api/agents/{aid}", token=admin_tok, body={"name": "Stores 2", "description": "d", "instructions": "x", "tools": ["check_inventory"]})
    r.expect("update the agent", s, 200, raw)
    s, raw, _ = r.gw("POST", f"/api/agents/{aid}/publish", token=admin_tok)
    r.expect("publish", s, 200, raw)
    s, raw, _ = r.gw("GET", f"/v1/agents/{aid}/policy", token=op_tok)
    r.expect("a member fetches the policy (what the voice service does)", s, 200, raw)
    pol = r.js(raw) or {}
    r.check("the policy carries the allowed tools", pol.get("tools") == ["check_inventory"], f"{pol}")
    s, raw, _ = r.gw("POST", f"/api/agents/{aid}/unpublish", token=admin_tok)
    r.expect("unpublish", s, 200, raw)
    s, raw, _ = r.gw("GET", f"/v1/agents/{aid}/policy", token=op_tok)
    r.expect("an unpublished agent is not visible to a member", s, 404, raw)
    s, raw, _ = r.gw("POST", "/api/agents", token=op_tok, body={"name": "Nope", "tools": ["search_knowledge"]})
    r.expect("an operator cannot create agents", s, (401, 403), raw)

    print("\n== agent run history")
    s, raw, _ = r.gw("GET", "/api/agent-runs?limit=5", token=admin_tok)
    r.expect("GET /api/agent-runs", s, 200, raw)
    s, raw, h = r.gw("GET", "/api/agent-runs/export", token=admin_tok)
    r.expect("GET /api/agent-runs/export", s, 200, raw)
    r.check("the export is CSV", "text/csv" in h.get("Content-Type", ""), f"{h.get('Content-Type')}")
    s, raw, _ = r.gw("GET", "/api/agent-runs", token=op_tok)
    r.expect("an operator cannot read run history", s, (401, 403), raw)
    s, raw, _ = r.gw("DELETE", f"/api/agents/{aid}", token=admin_tok)
    r.expect("delete the agent", s, 204, raw)
    s, raw, _ = r.gw("GET", f"/api/agents/{aid}", token=admin_tok)
    r.expect("a deleted agent is gone", s, 404, raw)

    print("\n== personal memory")
    s, raw, _ = r.gw("GET", "/api/me/memory", token=op_tok)
    r.expect("GET /api/me/memory", s, 200, raw)
    r.check("memory is off by default", (r.js(raw) or {}).get("enabled") is False, f"{r.js(raw)}")
    s, raw, _ = r.gw("POST", "/api/me/memory", token=op_tok, body={"text": "Keep answers short"})
    r.expect("saving before consent is refused", s, 409, raw)
    s, raw, _ = r.gw("PUT", "/api/me/memory/settings", token=op_tok, body={"enabled": True})
    r.expect("turn memory on", s, 200, raw)
    s, raw, _ = r.gw("POST", "/api/me/memory", token=op_tok, body={"text": "Keep answers short"})
    r.expect("save a preference", s, 201, raw)
    mid = (r.js(raw) or {}).get("id", "")
    s, raw, _ = r.gw("POST", "/api/me/memory", token=op_tok, body={"text": "mail me at ravi@plant.example"})
    r.expect("personal data is refused", s, 400, raw)
    s, raw, _ = r.gw("GET", "/api/me/memory/context", token=op_tok)
    r.expect("GET /api/me/memory/context", s, 200, raw)
    r.check("the assistant sees the saved preference", (r.js(raw) or {}).get("items") == ["Keep answers short"], f"{r.js(raw)}")
    s, raw, _ = r.gw("GET", "/api/me/memory", token=admin_tok)
    r.check("another user (even an admin) does not see it", "Keep answers short" not in raw.decode(), raw.decode()[:200])
    s, raw, _ = r.gw("DELETE", f"/api/me/memory/{mid}", token=op_tok)
    r.expect("delete one item", s, 204, raw)
    s, raw, _ = r.gw("DELETE", "/api/me/memory", token=op_tok)
    r.expect("delete everything", s, 200, raw)

    print("\n== API keys")
    s, raw, _ = r.gw("GET", "/api/api-clients", token=admin_tok)
    r.expect("GET /api/api-clients", s, 200, raw)
    s, raw, _ = r.gw("POST", "/api/api-clients", token=admin_tok, body={"name": "Smoke dashboard", "scopes": ["search"]})
    r.expect("create an API key", s, 201, raw)
    made = r.js(raw) or {}
    key, kid = made.get("key", ""), (made.get("client") or {}).get("id", "")
    r.check("the key is shown once and looks like a key", key.startswith("rop_") and len(key) > 40, "no key in the response")
    s, raw, _ = r.gw("GET", "/api/api-clients", token=admin_tok)
    r.check("the list never shows the key", key not in raw.decode() and kid in raw.decode(), "")
    s, raw, _ = r.gw("GET", "/v1/public/whoami", key=False, headers={"Authorization": f"Bearer {key}"})
    r.expect("the key works on the public API", s, 200, raw)
    r.check("whoami reports a read-only key", (r.js(raw) or {}).get("read_only") is True, f"{r.js(raw)}")
    s, raw, _ = r.gw("GET", "/api/agents", key=False, headers={"Authorization": f"Bearer {key}"})
    r.expect("the same key opens nothing on the console routes", s, 401, raw)
    s, raw, _ = r.gw("POST", "/v1/internal/api-keys/verify", token=admin_tok, body={"key": key})
    r.check("the internal key check is not reachable through the gateway", s in (401, 404, 405), f"got {s}: {raw[:120]!r}")
    s, raw, _ = r.gw("DELETE", f"/api/api-clients/{kid}", token=admin_tok)
    r.expect("revoke the key", s, 204, raw)

    print("\n== another organisation cannot reach this one's data")
    s, raw, _ = r.gw("POST", "/api/auth/register", body={"email": f"other-{uuid.uuid4().hex[:6]}@smoke.example", "password": PASSWORD, "name": "Other Org", "invite_code": r.second_invite})
    r.expect("register the first user of a second organisation", s, 200, raw)
    other = r.js(raw) or {}
    other_tok = other.get("token", "")
    r.check("it is a different organisation", (other.get("org") or {}).get("id") not in ("", (admin_user or {}).get("org_id")), f"{other.get('org')} vs {admin_user.get('org_id')}")
    s, raw, _ = r.gw("GET", f"/api/graphs/{gid}", token=other_tok)
    r.expect("it cannot open this organisation's graph", s, 404, raw)
    s, raw, _ = r.gw("GET", "/api/graphs", token=other_tok)
    r.check("its graph list holds none of ours", gid not in raw.decode(), raw.decode()[:200])
    s, raw, _ = r.gw("GET", "/api/schema", token=other_tok, headers=scope(gid))
    r.expect("it cannot scope a data request to our graph", s, 404, raw)
    s, raw, _ = r.gw("GET", "/api/agents", token=other_tok)
    r.check("its agent list holds none of ours", "Stores" not in raw.decode(), raw.decode()[:200])
    s, raw, _ = r.gw("GET", "/v1/admin/users", token=other_tok)
    r.check("its admin user list holds none of ours", admin_email not in raw.decode() and op_email not in raw.decode(), raw.decode()[:200])
    s, raw, _ = r.gw("GET", "/api/me/memory/context", token=other_tok)
    r.check("it cannot read anyone's memory", "Keep answers short" not in raw.decode(), raw.decode()[:200])

    s, raw, _ = r.gw("DELETE", f"/api/graphs/{gid}", token=admin_tok)
    r.expect("delete the graph", s, 204, raw)
    s, raw, _ = r.gw("GET", f"/api/graphs/{gid}", token=admin_tok)
    r.expect("a deleted graph is gone", s, 404, raw)

    print("\n== audit trail (the record admins read of who did what)")
    s, raw, _ = r.gw("GET", "/api/audit-events?limit=200", token=admin_tok)
    r.expect("GET /api/audit-events (through the gateway)", s, 200, raw)
    trail = r.js(raw) or {}
    events = trail.get("events") or []
    seen = {e.get("action") for e in events}
    wanted = {"user.register", "auth.login", "invite.create", "graph.create", "graph.member.set", "graph.delete", "agent.create",
              "agent.update", "agent.publish", "agent.unpublish", "agent.delete", "apikey.create", "apikey.revoke"}
    r.check("every admin action above was recorded", wanted <= seen, f"missing: {sorted(wanted - seen)}")
    ids = [e.get("id", 0) for e in events]
    r.check("newest first", ids == sorted(ids, reverse=True) and len(ids) > 5, f"{ids[:8]}")
    r.check("every event belongs to this organisation and names its actor", all(e.get("org_id") == admin_user.get("org_id") and e.get("action") for e in events), f"{events[:2]}")
    text = raw.decode()
    leaks = [name for name, v in (("the invite code", code), ("the API key", key), ("a password", PASSWORD), ("agent instructions", "Give the bin first")) if v and v in text]
    r.check("no invite code, API key, password or agent instructions in the trail", not leaks, f"found {leaks}")
    s, raw, _ = r.gw("GET", "/api/audit-events?action=agent.create", token=admin_tok)
    only = (r.js(raw) or {}).get("events") or []
    r.check("filtering by action returns only that action", s == 200 and len(only) >= 1 and all(e.get("action") == "agent.create" for e in only), f"{s} {only[:1]}")
    s, raw, _ = r.gw("GET", "/api/audit-events?limit=2", token=admin_tok)
    page1 = r.js(raw) or {}
    s2, raw2, _ = r.gw("GET", f"/api/audit-events?limit=2&before={page1.get('next_before', 0)}", token=admin_tok)
    page2 = (r.js(raw2) or {}).get("events") or []
    r.check("paging continues with older events", len(page1.get("events") or []) == 2 and page2 and max(e["id"] for e in page2) < min(e["id"] for e in page1["events"]), f"{page1} {page2[:1]}")
    s, raw, h = r.gw("GET", "/api/audit-events/export", token=admin_tok)
    r.expect("GET /api/audit-events/export", s, 200, raw)
    r.check("the export is CSV and holds the actions", "text/csv" in h.get("Content-Type", "") and b"agent.create" in raw and raw.startswith(b"time,user,action,detail"), f"{h.get('Content-Type')} {raw[:60]!r}")
    s, raw, _ = r.gw("GET", "/api/audit-events", token=op_tok)
    r.expect("an operator cannot read the trail", s, (401, 403), raw)
    s, raw, _ = r.gw("GET", "/api/audit-events", key=False)
    r.expect("nobody signed out can read the trail", s, 401, raw)
    s, raw, _ = r.gw("GET", "/api/audit-events?limit=200", token=other_tok)
    theirs = raw.decode()
    r.check("another organisation's trail holds none of ours", s == 200 and gid not in theirs and aid not in theirs and admin_email not in theirs and kid not in theirs, theirs[:200])
    s, raw, _ = r.gw("GET", "/api/audit-events?limit=200&org_id=" + str(admin_user.get("org_id")), token=other_tok)
    r.check("a query parameter cannot choose the organisation", s == 200 and gid not in raw.decode() and aid not in raw.decode(), raw.decode()[:200])

    print("\n== roles and capabilities (what each person may do, enforced by the gateway)")
    s, raw, _ = r.gw("GET", "/api/auth/me", token=op_tok)
    me = r.js(raw) or {}
    r.check("a worker's /me lists ask, work orders and own history, and no console", s == 200
            and set(me.get("capabilities") or []) == {"ask", "work_orders", "own_history"} and me.get("console") is False, f"{s} {me.get('capabilities')} {me.get('console')}")
    s, raw, _ = r.gw("GET", "/api/auth/me", token=admin_tok)
    r.check("the admin's /me holds every capability and the console", s == 200 and "members_manage" in ((r.js(raw) or {}).get("capabilities") or []) and (r.js(raw) or {}).get("console") is True, raw.decode()[:200])
    s, raw, _ = r.gw("GET", "/v1/admin/roles", token=admin_tok)
    roles = {x.get("preset"): x for x in ((r.js(raw) or {}).get("roles") or [])}
    r.check("an organisation starts with the Admin, Manager and Worker roles", s == 200 and {"admin", "manager", "worker"} <= set(roles), raw.decode()[:200])
    # A worker is kept out of everything that is not the voice page, at the gateway, whatever the browser shows.
    for method, path, body in [
        ("GET", "/api/graph/overview", None), ("GET", "/api/lineage", None), ("GET", "/api/store/stats", None),
        ("GET", "/api/graph/entity?id=x", None), ("GET", "/api/graph/entities?q=x", None), ("GET", "/api/graph/path?from=a&to=b", None),
        ("GET", "/api/graph/hierarchy", None), ("POST", "/api/semantics", {}),
        ("DELETE", "/api/connectors/x", None), ("POST", "/v1/admin/dead-letters/1/requeue", {}), ("GET", "/v1/admin/ingest-jobs/x/stages", None),
        ("GET", "/api/agents/x/versions", None), ("GET", "/api/workflows", None), ("POST", "/api/workflows", {}), ("POST", "/api/workflows/x/run", {}),
        ("GET", "/api/connectors", None), ("POST", "/api/connectors", {"app_id": "x"}), ("POST", "/v1/ingest/batch", {}),
        ("POST", "/v1/workers/run", {}), ("POST", "/v1/seed", {}), ("GET", "/api/claims/contradictions", None),
        ("POST", "/api/claims/conflicts/resolve", {}), ("GET", "/v1/admin/ingest-jobs", None), ("GET", "/v1/auth/oauth/refs", None),
        ("GET", "/v1/admin/roles", None), ("GET", "/v1/admin/access", None), ("GET", "/api/agent-runs/export", None),
    ]:
        s, raw, _ = r.gw(method, path, token=op_tok, body=body)
        r.expect(f"a worker is refused {method} {path}", s, 403, raw)
    s, raw, _ = r.gw("GET", "/api/nothing-here", token=admin_tok)
    r.expect("a route the gateway does not know is refused, even for an admin", s, 404, raw)
    # A client cannot borrow the internal service header to choose another organisation.
    s, raw, _ = r.gw("POST", "/api/search", headers={"X-RippleOps-Service-Token": "guess", "X-RippleOps-Org": str(admin_user.get("org_id"))}, body={"query": "seal"})
    r.expect("a request with no sign-in and a made-up service header is refused", s, 401, raw)

    # The admin turns one capability on for one person; it applies within the gateway's short cache window.
    s, raw, _ = r.gw("PUT", f"/v1/admin/users/{op_id}/capabilities", token=admin_tok, body={"overrides": [{"capability": "knowledge_explore", "granted": True}]})
    r.expect("the admin grants a worker knowledge_explore", s, 204, raw)
    time.sleep(11)
    s, raw, _ = r.gw("GET", "/api/graph/overview", token=op_tok)
    r.check("after the cache window the worker reaches the graph explorer (no graph service runs here, so not 403)", s != 403, f"{s} {raw[:120]!r}")
    s, raw, _ = r.gw("PUT", f"/v1/admin/users/{op_id}/capabilities", token=admin_tok, body={"overrides": []})
    r.expect("the admin clears the override", s, 204, raw)

    # Manager: the whole console except people, access, API keys and the audit trail.
    s, raw, _ = r.gw("PUT", f"/v1/admin/users/{op_id}/role", token=admin_tok, body={"role_id": (roles.get("manager") or {}).get("id", "")})
    r.expect("the admin makes the worker a manager", s, 204, raw)
    time.sleep(11)
    s, raw, _ = r.gw("GET", "/api/agent-runs", token=op_tok)
    r.expect("a manager reads run history", s, 200, raw)
    for path in ["/api/audit-events", "/v1/admin/roles", "/api/api-clients", "/v1/admin/users"]:
        s, raw, _ = r.gw("GET", path, token=op_tok)
        r.expect(f"a manager is refused {path}", s, 403, raw)
    s, raw, _ = r.gw("PUT", f"/v1/admin/users/{op_id}/role", token=admin_tok, body={"role_id": (roles.get("worker") or {}).get("id", "")})
    r.expect("the admin makes them a worker again", s, 204, raw)

    s, raw, _ = r.gw("PUT", f"/v1/admin/users/{admin_user.get('id')}/role", token=admin_tok, body={"role_id": (roles.get("worker") or {}).get("id", "")})
    r.expect("the admin cannot demote themselves", s, 409, raw)
    s, raw, _ = r.gw("PUT", f"/v1/admin/users/{op_id}/role", token=other_tok, body={"role_id": (roles.get("manager") or {}).get("id", "")})
    r.expect("another organisation cannot change this organisation's people", s, (403, 404), raw)
    s, raw, _ = r.gw("GET", "/api/audit-events?limit=200", token=admin_tok)
    acts = {e.get("action") for e in ((r.js(raw) or {}).get("events") or [])}
    r.check("role changes are in the audit trail", {"member.role.set", "member.capabilities.set"} <= acts, str(sorted(a for a in acts if a))[:200])


def main() -> int:
    dsn = os.environ.get("DATABASE_URL", "")
    if not dsn:
        print("DATABASE_URL is not set: point it at a throwaway Postgres.", file=sys.stderr)
        return 2
    tmp = tempfile.mkdtemp(prefix="rippleops-smoke-")
    procs: list[subprocess.Popen] = []
    try:
        auth_bin, gw_bin = build(tmp)
        ap, gp = free_port(), free_port()
        base_env = {**os.environ, "OTEL_SDK_DISABLED": "true", "RIPPLEOPS_ENV": "development", "RIPPLEOPS_JWT_SECRET": JWT_SECRET,
                    "RIPPLEOPS_SERVICE_TOKEN": SERVICE_TOKEN, "RIPPLEOPS_API_KEY": API_KEY, "RIPPLEOPS_LOG_LEVEL": "warn"}
        auth_log, gw_log = os.path.join(tmp, "auth.log"), os.path.join(tmp, "gateway.log")
        auth = subprocess.Popen([auth_bin], cwd=os.path.join(ROOT, "services/auth"), stdout=open(auth_log, "w"), stderr=subprocess.STDOUT,
                                env={**base_env, "DATABASE_URL": dsn, "AUTH_HTTP_ADDR": f"127.0.0.1:{ap}", "RIPPLEOPS_BOOTSTRAP_INVITE": INVITE,
                                     "RIPPLEOPS_REFERRAL_CODE": "LETMEIN", "RIPPLEOPS_BOOTSTRAP_ORG_ID": "org-smoke-" + uuid.uuid4().hex[:6]})
        procs.append(auth)
        r = Run()
        r.auth = f"http://127.0.0.1:{ap}"
        wait_healthy(r.auth, auth, "auth", auth_log)
        # A second organisation exists only through its own start-up invite, so start another auth service for a moment
        # with a different invite and organisation id (they share the database), then stop it.
        r.second_invite = "RIPPLE-SMOKE-B"
        ap2 = free_port()
        auth2_log = os.path.join(tmp, "auth2.log")
        auth2 = subprocess.Popen([auth_bin], cwd=os.path.join(ROOT, "services/auth"), stdout=open(auth2_log, "w"), stderr=subprocess.STDOUT,
                                 env={**base_env, "DATABASE_URL": dsn, "AUTH_HTTP_ADDR": f"127.0.0.1:{ap2}", "RIPPLEOPS_BOOTSTRAP_INVITE": r.second_invite,
                                      "RIPPLEOPS_BOOTSTRAP_ORG": "Second Org", "RIPPLEOPS_BOOTSTRAP_ORG_ID": "org-smoke-b-" + uuid.uuid4().hex[:6]})
        wait_healthy(f"http://127.0.0.1:{ap2}", auth2, "second auth", auth2_log)
        auth2.terminate()
        auth2.wait(timeout=10)
        gw = subprocess.Popen([gw_bin], cwd=tmp, stdout=open(gw_log, "w"), stderr=subprocess.STDOUT,
                              env={**base_env, "GATEWAY_HTTP_ADDR": f"127.0.0.1:{gp}", "AUTH_SERVICE_URL": r.auth,
                                   # nothing else runs: these only need to be well-formed
                                   "GRAPH_SERVICE_URL": "http://127.0.0.1:9", "ACTIONS_SERVICE_URL": "http://127.0.0.1:9",
                                   "VOICE_SERVICE_URL": "http://127.0.0.1:9", "INGEST_SERVICE_URL": "http://127.0.0.1:9"})
        procs.append(gw)
        r.gateway = f"http://127.0.0.1:{gp}"
        wait_healthy(r.gateway, gw, "gateway", gw_log)
        run_checks(r)
        failed = [x for x in r.results if not x[0]]
        print(f"\n{len(r.results) - len(failed)} of {len(r.results)} checks passed")
        if failed:
            print("\nFailed:")
            for _, name, detail in failed:
                print(f" - {name}: {detail}")
            print("\ngateway log (tail):\n" + open(gw_log).read()[-1500:])
            print("auth log (tail):\n" + open(auth_log).read()[-1500:])
        return 1 if failed else 0
    finally:
        for p in procs:
            p.terminate()
        for p in procs:
            try:
                p.wait(timeout=5)
            except subprocess.TimeoutExpired:
                p.kill()
        shutil.rmtree(tmp, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
