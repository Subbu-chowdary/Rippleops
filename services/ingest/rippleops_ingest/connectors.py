"""File-backed registry of connected apps / MCP sources (per-org)."""

from __future__ import annotations

import json
import os
import re
import threading
import time
from pathlib import Path
from typing import Any

_lock = threading.Lock()

REDACTED = "[redacted]"

# Key names whose values are credentials. A name ending in "_ref" is a pointer to a stored credential, not the
# credential itself, so it stays visible (the console shows which reference a connector uses).
_SENSITIVE = re.compile(r"(token|secret|password|passwd|api[_-]?key|authorization|cookie|private[_-]?key|credential)", re.I)


def redact_secrets(value: Any) -> Any:
    """A copy of a connector (or any response that embeds one) safe to send to a browser.

    The registry keeps the real values because syncing needs them; nothing that leaves the service over HTTP should.
    Header names in ``auth_headers`` stay visible so a person can see which headers are set, never their values.
    """
    if isinstance(value, dict):
        out: dict[str, Any] = {}
        for k, v in value.items():
            key = str(k)
            if key == "oauth" and isinstance(v, dict):
                out[key] = {"signed_in": bool(v.get("tokens"))}  # the tokens and the registered client never leave the service
            elif key == "auth_headers" and isinstance(v, dict):
                out[key] = {str(h): REDACTED for h in v}
            elif _SENSITIVE.search(key) and not key.lower().endswith("_ref") and isinstance(v, str) and v:
                out[key] = REDACTED
            else:
                out[key] = redact_secrets(v)
        return out
    if isinstance(value, list):
        return [redact_secrets(v) for v in value]
    return value

SERVER_ONLY_METADATA = {"store_key", "watermark", "last_tools_called", "tool_approval", "tool_review", "oauth", "auth_mode"}

ALLOWED_KINDS = {
    "custom",
    "jira",
    "slack",
    "notion",
    "confluence",
    "cmms",
    "sharepoint",
    "gdrive",
    "webhook",
    "sap",
    "github",
    "filesystem",
    "mcp",
}
ALLOWED_MODES = {"inbound_push", "mcp_pull", "manual", "indexing", "tools", "both"}
ALLOWED_TRANSPORTS = {"stdio", "sse", "streamable-http", "manual", ""}
STATUS_VALUES = {"not_connected", "setup_incomplete", "syncing", "ready", "error", "connected", "needs_review"}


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


def _now() -> str:
    return time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())


def register_connector(
    *,
    app_id: str,
    name: str,
    kind: str = "custom",
    description: str = "",
    metadata: dict[str, Any] | None = None,
    org_id: str | None = None,
    mode: str | None = None,
    transport: str | None = None,
    endpoint: str | None = None,
    command: str | None = None,
    auth_headers: dict[str, str] | None = None,
    status: str | None = None,
    template_id: str | None = None,
    capabilities: dict[str, Any] | None = None,
) -> dict[str, Any]:
    cid = _slug(app_id)
    if not cid:
        raise ValueError("app_id required")
    kind = _slug(kind) or "custom"
    if kind not in ALLOWED_KINDS:
        kind = "custom"
    mode_v = (mode or "inbound_push").strip().lower()
    if mode_v not in ALLOWED_MODES:
        mode_v = "inbound_push"
    transport_v = (transport or ("manual" if mode_v in ("inbound_push", "manual") else "streamable-http")).strip().lower()
    if transport_v not in ALLOWED_TRANSPORTS:
        transport_v = "streamable-http"
    status_v = (status or ("setup_incomplete" if mode_v in ("mcp_pull", "indexing", "tools", "both") else "connected")).strip().lower()
    if status_v not in STATUS_VALUES:
        status_v = "setup_incomplete"

    reg = load_registry(org_id)
    existing = reg.setdefault("connectors", {}).get(cid) or {}
    meta = dict(existing.get("metadata") or {})
    if metadata:
        # Set only by the server: which graph a scheduled poll writes to, and where the last poll stopped.
        meta.update({k: v for k, v in metadata.items() if k not in SERVER_ONLY_METADATA})
    if auth_headers:
        meta["auth_headers"] = {str(k): str(v) for k, v in auth_headers.items()}
    if template_id:
        meta["template_id"] = template_id

    conn = {
        "id": cid,
        "org_id": _org_id(org_id),
        "name": name or existing.get("name") or cid,
        "kind": kind,
        "description": description if description is not None else existing.get("description") or "",
        "mode": mode_v,
        "transport": transport_v,
        "endpoint": endpoint if endpoint is not None else existing.get("endpoint") or "",
        "command": command if command is not None else existing.get("command") or "",
        "status": status_v,
        "capabilities": capabilities if capabilities is not None else existing.get("capabilities") or {"tools": [], "resources": []},
        "metadata": meta,
        "created_at": existing.get("created_at") or _now(),
        "updated_at": _now(),
        "last_sync_at": existing.get("last_sync_at"),
        "docs_ingested": int(existing.get("docs_ingested") or 0),
        "last_error": existing.get("last_error"),
    }
    reg["connectors"][cid] = conn
    save_registry(reg, org_id)
    return conn


def update_connector(connector_id: str, patch: dict[str, Any], org_id: str | None = None) -> dict[str, Any]:
    reg = load_registry(org_id)
    cid = _slug(connector_id)
    conn = reg.get("connectors", {}).get(cid)
    if not conn:
        raise ValueError(f"connector not found: {cid}")
    for key in ("name", "description", "mode", "transport", "endpoint", "command", "status", "last_error", "last_sync_at"):
        if key in patch and patch[key] is not None:
            conn[key] = patch[key]
    if "capabilities" in patch and isinstance(patch["capabilities"], dict):
        conn["capabilities"] = patch["capabilities"]
    if "metadata" in patch and isinstance(patch["metadata"], dict):
        meta = dict(conn.get("metadata") or {})
        meta.update(patch["metadata"])
        conn["metadata"] = meta
    if "auth_headers" in patch and isinstance(patch["auth_headers"], dict):
        meta = dict(conn.get("metadata") or {})
        meta["auth_headers"] = {str(k): str(v) for k, v in patch["auth_headers"].items()}
        conn["metadata"] = meta
    if "docs_ingested" in patch:
        conn["docs_ingested"] = int(patch["docs_ingested"])
    conn["updated_at"] = _now()
    reg["connectors"][cid] = conn
    save_registry(reg, org_id)
    return conn


HISTORY_LIMIT = 20


def record_history(connector_id: str, entry: dict[str, Any], org_id: str | None = None) -> None:
    """Remember one sync (newest first, the last twenty): when, how it ended, what it brought in, how long it took."""
    reg = load_registry(org_id)
    cid = _slug(connector_id)
    conn = reg.get("connectors", {}).get(cid)
    if not conn:
        return
    row = {"at": _now(), **entry}
    if row.get("error"):
        row["error"] = str(row["error"])[:300]
    conn["history"] = ([row] + list(conn.get("history") or []))[:HISTORY_LIMIT]
    reg["connectors"][cid] = conn
    save_registry(reg, org_id)


def delete_connector(connector_id: str, org_id: str | None = None) -> bool:
    """Remove a connection and everything stored with it, sign-in details included. False when it does not exist."""
    reg = load_registry(org_id)
    cid = _slug(connector_id)
    if cid not in reg.get("connectors", {}):
        return False
    del reg["connectors"][cid]
    save_registry(reg, org_id)
    return True


def next_sync_at(conn: dict[str, Any]) -> str | None:
    """When the scheduler will poll this connection next, or None when it will not (off, or never synced by hand)."""
    from rippleops_ingest import poller

    if not poller.enabled():
        return None
    ok, why = poller.due(conn, 0.0)
    if why in {"not an MCP recipe", "polling off for this connector", "sync once by hand first"}:
        return None
    try:
        minutes = max(poller.MIN_MINUTES, int((conn.get("metadata") or {}).get("poll_minutes") or 0))
    except (TypeError, ValueError):
        return None
    last = poller._last_sync(conn)
    return time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(last + minutes * 60)) if last else None


def tools_state(conn: dict[str, Any]) -> dict[str, Any] | None:
    """Where the connection's tool approval stands, for the console. None for a source that does not use MCP tools."""
    from rippleops_ingest.mcp_pull import recipe_for

    if recipe_for(conn) is None:
        return None
    meta = conn.get("metadata") or {}
    approval = meta.get("tool_approval") or {}
    review = meta.get("tool_review") or {}
    state = "needs_review" if (review.get("changed") or review.get("removed")) else ("approved" if approval.get("tools") else "none")
    return {
        "state": state,
        "approved": sorted((approval.get("tools") or {}).keys()),
        "approved_by": approval.get("approved_by") or "",
        "approved_at": approval.get("approved_at") or "",
        "first_use": bool(approval.get("first_use")),
        "changed": review.get("changed") or [],
        "removed": review.get("removed") or [],
    }


def with_schedule(conn: dict[str, Any]) -> dict[str, Any]:
    """The connection as the console sees it: with the next scheduled sync and the state of its tool approval."""
    return {**conn, "next_sync_at": next_sync_at(conn), "tools_state": tools_state(conn)}


def bump_docs(connector_id: str, n: int = 1, org_id: str | None = None) -> None:
    reg = load_registry(org_id)
    cid = _slug(connector_id)
    conn = reg.get("connectors", {}).get(cid)
    if not conn:
        return
    conn["docs_ingested"] = int(conn.get("docs_ingested") or 0) + n
    conn["updated_at"] = _now()
    reg["connectors"][cid] = conn
    save_registry(reg, org_id)


def catalog_templates() -> list[dict[str, Any]]:
    """Curated connector catalog (ADR-010 first-connector set + local/MCP escape hatches)."""
    return [
        {
            "id": "gdrive",
            "name": "Google Drive",
            "kind": "gdrive",
            "category": "Docs",
            "description": "Delta-sync Drive files via modifiedTime watermark. Set folder_id + secret_ref (OAuth access token).",
            "mode": "mcp_pull",
            "transport": "manual",
            "fields": ["folder_id", "secret_ref"],
            "capabilities": {"indexing": True, "tools": False, "delta": True},
        },
        {
            "id": "sharepoint",
            "name": "SharePoint",
            "kind": "sharepoint",
            "category": "Docs",
            "description": "Graph driveItem deltaLink sync. Set drive_id or site_id + secret_ref (OAuth token).",
            "mode": "mcp_pull",
            "transport": "manual",
            "fields": ["drive_id", "site_id", "secret_ref"],
            "capabilities": {"indexing": True, "tools": False, "delta": True},
        },
        {
            "id": "slack",
            "name": "Slack",
            "kind": "slack",
            "category": "Chat",
            "description": "Delta-sync channel history via oldest watermark. Set channel_id + secret_ref (bot token).",
            "mode": "mcp_pull",
            "transport": "manual",
            "fields": ["channel_id", "secret_ref"],
            "capabilities": {"indexing": True, "tools": False, "delta": True},
        },
        {
            "id": "jira",
            "name": "Jira",
            "kind": "jira",
            "category": "Workflow",
            "description": "Delta-sync issues via Jira Cloud REST (watermark JQL). Set base_url, email, secret_ref.",
            "mode": "mcp_pull",
            "transport": "manual",
            "fields": ["base_url", "email", "project", "secret_ref"],
            "capabilities": {"indexing": True, "tools": False, "delta": True},
        },
        {
            "id": "confluence",
            "name": "Confluence",
            "kind": "confluence",
            "category": "Docs",
            "description": "Delta-sync pages via Confluence Cloud REST (last-modified watermark). Set base_url, email, space, secret_ref.",
            "mode": "mcp_pull",
            "transport": "manual",
            "fields": ["base_url", "email", "space", "secret_ref"],
            "capabilities": {"indexing": True, "tools": False, "delta": True},
        },
        {
            "id": "github",
            "name": "GitHub",
            "kind": "github",
            "category": "Code",
            "description": "Delta-sync issues/PRs via REST since= watermark. Set owner, repo, secret_ref.",
            "mode": "mcp_pull",
            "transport": "manual",
            "fields": ["owner", "repo", "secret_ref"],
            "capabilities": {"indexing": True, "tools": False, "delta": True},
        },
        {
            "id": "postgres",
            "name": "PostgreSQL",
            "kind": "custom",
            "category": "Database",
            "description": "Structured enterprise records via MCP/API adapter (CDC later).",
            "mode": "both",
            "transport": "streamable-http",
            "fields": ["endpoint", "auth_headers"],
            "capabilities": {"indexing": True, "tools": True},
        },
        {
            "id": "custom-mcp",
            "name": "Custom MCP server",
            "kind": "mcp",
            "category": "Custom MCP",
            "description": "Connect any MCP server (streamable-http or SSE) and pull tools/resources.",
            "mode": "both",
            "transport": "streamable-http",
            "fields": ["endpoint", "auth_headers"],
            "capabilities": {"indexing": True, "tools": True},
        },
        {
            "id": "filesystem",
            "name": "Filesystem",
            "kind": "filesystem",
            "category": "Docs",
            "description": "Sync markdown/text files from a local folder into your org graph.",
            "mode": "mcp_pull",
            "transport": "manual",
            "fields": ["path"],
            "capabilities": {"indexing": True, "tools": False},
        },
        {
            "id": "inbound",
            "name": "RippleOps inbound MCP",
            "kind": "mcp",
            "category": "Custom MCP",
            "description": "Accept pushes from Cursor/Claude via services/mcp (inbound FastMCP).",
            "mode": "inbound_push",
            "transport": "manual",
            "fields": [],
            "capabilities": {"indexing": True, "tools": False},
        },
        *_mcp_recipes(),
    ]


def _mcp_recipes() -> list[dict[str, Any]]:
    from rippleops_ingest.mcp_pull import catalog_entries

    return catalog_entries()
