#!/usr/bin/env python3
"""Load the demo organisation through the public API, so every console page has real content.

Run against a running stack (./dev.sh) after the first admin has registered:

    RIPPLEOPS_API_KEY=... DEMO_ADMIN_EMAIL=admin@rippleops.demo DEMO_PASS=... python3 scripts/demo_setup.py

It is safe to run again (after a restart the in-memory graph is empty, so run it again then). It does only what a
person could do in the console:
  1. seeds the demo plant into the graph (machine, ticket, fix, part, bin, SOP);
  2. connects the folder data/corpus as a real source with the filesystem connector and syncs it;
  3. makes sure a manager and a worker exist, with the Manager and Worker roles.
Nothing is invented: the documents are the files in data/corpus, and the people are ordinary accounts.
"""

from __future__ import annotations

import json
import os
import sys
import urllib.error
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
GATEWAY = os.environ.get("RIPPLEOPS_GATEWAY", "http://127.0.0.1:8080").rstrip("/")
API_KEY = os.environ.get("RIPPLEOPS_API_KEY", "")
ADMIN = os.environ.get("DEMO_ADMIN_EMAIL", "admin@rippleops.demo")
PASS = os.environ.get("DEMO_PASS", "")
PEOPLE = [
    ("manager@rippleops.demo", "Demo Manager", "manager"),
    ("worker@rippleops.demo", "Demo Worker", "worker"),
]
# Accounts that already exist get an explicit role instead of the "before roles" fallback.
EXISTING_ROLES = {ADMIN: "admin", "operator@rippleops.demo": "worker"}


def call(method: str, path: str, token: str = "", body: dict | None = None) -> tuple[int, dict]:
    headers = {"Content-Type": "application/json"}
    if API_KEY:
        headers["X-API-Key"] = API_KEY
    if token:
        headers["Authorization"] = "Bearer " + token
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(GATEWAY + path, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=120) as r:
            raw = r.read()
            return r.status, (json.loads(raw) if raw.strip() else {})
    except urllib.error.HTTPError as e:
        raw = e.read().decode(errors="replace")
        try:
            return e.code, json.loads(raw)
        except json.JSONDecodeError:
            return e.code, {"error": raw[:200]}


def step(name: str, ok: bool, detail: str = "") -> None:
    print(("  ok    " if ok else "  FAIL  ") + name + (f"  ({detail})" if detail else ""))
    if not ok:
        sys.exit(1)


def main() -> int:
    if not PASS:
        print("Set DEMO_PASS to the demo accounts' password (the admin's, reused for the demo people).")
        return 2
    print(f"Demo setup against {GATEWAY}")
    s, body = call("POST", "/api/auth/login", body={"email": ADMIN, "password": PASS})
    step(f"sign in as {ADMIN}", s == 200, str(s))
    tok = body["token"]

    s, body = call("POST", "/v1/seed", tok, {})
    counts = body.get("node_counts") or {}
    step("seed the demo plant into the graph", s == 200, ", ".join(f"{k} {v}" for k, v in sorted(counts.items())))

    corpus = ROOT / "data" / "corpus"
    s, body = call("POST", "/api/connectors", tok, {
        "template_id": "filesystem", "app_id": "plant-documents", "name": "Plant documents",
        "kind": "filesystem", "path": str(corpus), "description": "SOPs, tickets and stock lists from data/corpus",
    })
    step("connect data/corpus as a folder source", s == 200, str(s))
    s, body = call("POST", "/api/connectors/plant-documents/sync", tok, {})
    sync = body.get("sync") or {}
    step("sync it into the graph", s == 200, f"{sync.get('docs', 0)} documents" if s == 200 else str(body)[:160])

    s, body = call("GET", "/v1/admin/roles", tok)
    roles = {r.get("preset"): r for r in body.get("roles", [])}
    step("read the organisation's roles", s == 200 and {"manager", "worker"} <= set(roles), str(s))
    s, body = call("GET", "/v1/admin/access", tok)
    existing = {p["email"]: p for p in body.get("people", [])}
    for email, name, preset in PEOPLE:
        if email not in existing:
            s, inv = call("POST", "/v1/admin/invites", tok, {"role": "operator", "max_uses": 1})
            code = (inv.get("invite") or {}).get("code", "")
            s, reg = call("POST", "/api/auth/register", body={"email": email, "password": PASS, "name": name, "invite_code": code})
            step(f"create {email}", s == 200, str(s))
            uid = (reg.get("user") or {}).get("id", "")
        else:
            uid = existing[email]["user_id"]
        s, _ = call("PUT", f"/v1/admin/users/{uid}/role", tok, {"role_id": roles[preset]["id"]})
        step(f"give {email} the {roles[preset]['name']} role", s == 204, str(s))

    for email, preset in EXISTING_ROLES.items():
        if email in existing:
            s, _ = call("PUT", f"/v1/admin/users/{existing[email]['user_id']}/role", tok, {"role_id": roles[preset]["id"]})
            step(f"give {email} the {roles[preset]['name']} role", s == 204, str(s))

    print("\nDone. Sign in as the admin, the manager or the worker to see each product.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
