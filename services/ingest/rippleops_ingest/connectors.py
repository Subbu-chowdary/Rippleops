"""File-backed registry of connected apps / data sources (per-org)."""

from __future__ import annotations

import json
import os
import re
import threading
import time
from pathlib import Path
from typing import Any

_lock = threading.Lock()


def _slug(s: str) -> str:
    s = re.sub(r"[^a-zA-Z0-9._-]+", "-", (s or "").strip().lower())
    return (s.strip("-") or "app")[:64]


def _org_id(org_id: str | None = None) -> str:
    org = (org_id or os.getenv("RIPPLEOPS_ORG_ID", "") or "demo").strip()
    return _slug(org) or "demo"


def registry_path(org_id: str | None = None) -> Path:
    root = Path(os.getenv("RIPPLEOPS_CONNECTORS_PATH", "./data/connectors"))
    org = _org_id(org_id)
    path = root / org
    path.mkdir(parents=True, exist_ok=True)
    return path / "registry.json"


def load_registry(org_id: str | None = None) -> dict[str, Any]:
    path = registry_path(org_id)
    if not path.exists():
        # Migrate legacy global registry once into default org.
        legacy = Path(os.getenv("RIPPLEOPS_CONNECTORS_PATH", "./data/connectors")) / "registry.json"
        if legacy.exists() and _org_id(org_id) == "demo":
            with _lock:
                data = json.loads(legacy.read_text(encoding="utf-8"))
            save_registry(data, org_id)
            return data
        return {"org_id": _org_id(org_id), "connectors": {}, "updated_at": None}
    with _lock:
        return json.loads(path.read_text(encoding="utf-8"))


def save_registry(data: dict[str, Any], org_id: str | None = None) -> None:
    path = registry_path(org_id)
    data["org_id"] = _org_id(org_id)
    data["updated_at"] = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())
    with _lock:
        path.write_text(json.dumps(data, indent=2), encoding="utf-8")


def list_connectors(org_id: str | None = None) -> list[dict[str, Any]]:
    reg = load_registry(org_id)
    return sorted(reg.get("connectors", {}).values(), key=lambda c: c.get("id", ""))


def get_connector(connector_id: str, org_id: str | None = None) -> dict[str, Any] | None:
    reg = load_registry(org_id)
    return reg.get("connectors", {}).get(_slug(connector_id))


def register_connector(
    *,
    app_id: str,
    name: str,
    kind: str = "custom",
    description: str = "",
    metadata: dict[str, Any] | None = None,
    org_id: str | None = None,
) -> dict[str, Any]:
    cid = _slug(app_id)
    if not cid:
        raise ValueError("app_id required")
    kind = _slug(kind) or "custom"
    allowed = {"custom", "jira", "slack", "notion", "confluence", "cmms", "sharepoint", "gdrive", "webhook", "sap"}
    if kind not in allowed:
        kind = "custom"
    reg = load_registry(org_id)
    existing = reg.setdefault("connectors", {}).get(cid)
    conn = {
        "id": cid,
        "org_id": _org_id(org_id),
        "name": name or cid,
        "kind": kind,
        "description": description or "",
        "metadata": metadata or {},
        "created_at": (existing or {}).get("created_at") or time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "updated_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "docs_ingested": int((existing or {}).get("docs_ingested") or 0),
    }
    reg["connectors"][cid] = conn
    save_registry(reg, org_id)
    return conn


def bump_docs(connector_id: str, n: int = 1, org_id: str | None = None) -> None:
    reg = load_registry(org_id)
    cid = _slug(connector_id)
    conn = reg.get("connectors", {}).get(cid)
    if not conn:
        return
    conn["docs_ingested"] = int(conn.get("docs_ingested") or 0) + n
    conn["updated_at"] = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())
    reg["connectors"][cid] = conn
    save_registry(reg, org_id)
