"""Connector webhook wake-ups — enqueue sync; never advance durable cursors here."""

from __future__ import annotations

import hashlib
import hmac
import json
import os
from typing import Any

from rippleops_ingest.connectors import get_connector, update_connector
from rippleops_ingest.logging_setup import get_logger

log = get_logger("ingest.webhooks")


def verify_github(headers: dict[str, str], body: bytes) -> None:
    secret = os.getenv("GITHUB_WEBHOOK_SECRET", "").strip()
    if not secret:
        return
    sig = headers.get("X-Hub-Signature-256") or headers.get("x-hub-signature-256") or ""
    mac = hmac.new(secret.encode(), body, hashlib.sha256).hexdigest()
    expect = "sha256=" + mac
    if not hmac.compare_digest(expect, sig):
        raise ValueError("github webhook signature mismatch")


def handle_webhook(
    provider: str,
    connector_id: str,
    *,
    headers: dict[str, str],
    body: bytes,
    org_id: str | None = None,
) -> dict[str, Any]:
    """Ack webhook and mark connector for sync without advancing cursor_token."""
    provider = (provider or "").lower().strip()
    conn = get_connector(connector_id, org_id)
    if not conn:
        raise ValueError(f"connector not found: {connector_id}")

    if provider == "github":
        verify_github(headers, body)
        event = headers.get("X-GitHub-Event") or headers.get("x-github-event") or ""
        if event == "ping":
            return {"status": "ok", "event": "ping", "wake": False}
    elif provider in ("sharepoint", "microsoft"):
        # Graph validation handshake: ?validationToken=…
        pass
    else:
        raise ValueError(f"unsupported webhook provider: {provider}")

    meta = dict(conn.get("metadata") or {})
    meta["webhook_wake"] = True
    meta["webhook_at"] = __import__("datetime").datetime.utcnow().isoformat() + "Z"
    # ACL reconcile hint on membership events
    try:
        payload = json.loads(body.decode("utf-8") or "{}")
    except json.JSONDecodeError:
        payload = {}
    gh_event = headers.get("X-GitHub-Event") or headers.get("x-github-event") or ""
    if gh_event in ("member", "membership", "team") or provider in ("sharepoint", "microsoft"):
        meta["acl_reconcile_due"] = True

    update_connector(connector_id, {"metadata": meta, "status": "syncing"}, org_id=org_id)
    # Wake sync asynchronously when possible; caller may also invoke sync.
    wake_sync = os.getenv("RIPPLEOPS_WEBHOOK_AUTO_SYNC", "1").strip() not in ("0", "false", "no")
    sync_result = None
    if wake_sync and gh_event != "ping":
        try:
            from rippleops_ingest.mcp_client import sync_connector

            sync_result = sync_connector(connector_id, org_id=org_id)
        except Exception as e:  # noqa: BLE001
            log.warning("webhook_sync_failed", error=str(e), connector_id=connector_id)
            sync_result = {"error": str(e)}

    return {
        "status": "ok",
        "provider": provider,
        "connector_id": connector_id,
        "wake": True,
        "cursor_advanced": False,
        "payload_keys": list(payload.keys())[:12] if isinstance(payload, dict) else [],
        "sync": sync_result,
    }
