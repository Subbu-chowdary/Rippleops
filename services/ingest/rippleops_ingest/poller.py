"""Scheduled polling of MCP connectors. Off unless RIPPLEOPS_CONNECTOR_POLL=on.

A connector is polled when it uses an MCP recipe, has poll_minutes set (5 or more), and has been synced by hand once:
that first sync records which graph it writes to (the gateway decides that from the person's sign-in), and a scheduled
poll writes to the same graph. Each connector is polled by one thread at a time; a failure waits twice as long before
the next try (up to six hours) and is shown on the connector as its last error.
"""

from __future__ import annotations

import calendar
import json
import os
import threading
import time
from pathlib import Path
from typing import Any

from rippleops_ingest.logging_setup import get_logger

log = get_logger("rippleops.poller")

MIN_MINUTES = 5
MAX_BACKOFF_S = 6 * 3600
TICK_S = 60

_locks: dict[tuple[str, str], threading.Lock] = {}
_backoff: dict[tuple[str, str], tuple[float, float]] = {}  # key -> (not before, current delay)
_guard = threading.Lock()


def enabled() -> bool:
    return os.getenv("RIPPLEOPS_CONNECTOR_POLL", "off").strip().lower() in {"on", "1", "true", "yes"}


def _last_sync(conn: dict[str, Any]) -> float:
    raw = str(conn.get("last_sync_at") or "")
    try:
        return float(calendar.timegm(time.strptime(raw, "%Y-%m-%dT%H:%M:%SZ")))
    except ValueError:
        return 0.0


def due(conn: dict[str, Any], now: float) -> tuple[bool, str]:
    """Whether this connector should be polled now, and if not, why."""
    from rippleops_ingest.mcp_pull import recipe_for

    meta = conn.get("metadata") or {}
    if recipe_for(conn) is None:
        return False, "not an MCP recipe"
    try:
        minutes = int(meta.get("poll_minutes") or 0)
    except (TypeError, ValueError):
        minutes = 0
    if minutes <= 0:
        return False, "polling off for this connector"
    minutes = max(MIN_MINUTES, minutes)
    if not str(meta.get("store_key") or "").strip():
        return False, "sync once by hand first"
    if now - _last_sync(conn) < minutes * 60:
        return False, "not yet"
    return True, ""


def poll_once(root: Path | None = None, now: float | None = None) -> list[dict[str, Any]]:
    """One pass over every organisation's connectors. Returns what was done, for tests and logs."""
    from rippleops_ingest.mcp_client import sync_connector
    from rippleops_ingest.tenant_context import STORE_KEY

    root = root or Path(os.getenv("RIPPLEOPS_CONNECTORS_PATH", "./data/connectors"))
    now = now if now is not None else time.time()
    done: list[dict[str, Any]] = []
    if not root.is_dir():
        return done
    for org_dir in sorted(p for p in root.iterdir() if p.is_dir()):
        reg_path = org_dir / "registry.json"
        if not reg_path.is_file():
            continue
        try:
            reg = json.loads(reg_path.read_text(encoding="utf-8"))
        except (OSError, ValueError):
            continue
        org = org_dir.name
        for cid, conn in sorted((reg.get("connectors") or {}).items()):
            ok, why = due(conn, now)
            key = (org, cid)
            if not ok:
                continue
            with _guard:
                not_before, delay = _backoff.get(key, (0.0, 0.0))
                lock = _locks.setdefault(key, threading.Lock())
            if now < not_before or not lock.acquire(blocking=False):
                continue
            token = STORE_KEY.set(str((conn.get("metadata") or {}).get("store_key") or "").strip() or None)
            try:
                result = sync_connector(cid, org_id=org)
                with _guard:
                    _backoff.pop(key, None)
                done.append({"org": org, "connector": cid, "status": "ok", "docs": (result.get("sync") or {}).get("docs", 0)})
            except Exception as e:  # noqa: BLE001 - one connector failing never stops the others
                delay = min(MAX_BACKOFF_S, max(300.0, delay * 2))
                with _guard:
                    _backoff[key] = (now + delay, delay)
                log.warning("connector_poll_failed", org=org, connector=cid, error=str(e)[:300], retry_in_s=int(delay))
                done.append({"org": org, "connector": cid, "status": "failed", "retry_in_s": int(delay)})
            finally:
                STORE_KEY.reset(token)
                lock.release()
    return done


def start() -> threading.Thread | None:
    """Start the background loop when polling is on; returns the thread, or None when it is off."""
    if not enabled():
        log.info("connector_poller_off")
        return None

    def loop() -> None:
        while True:
            try:
                poll_once()
            except Exception:  # noqa: BLE001
                log.exception("connector_poll_pass_failed")
            time.sleep(TICK_S)

    t = threading.Thread(target=loop, name="connector-poller", daemon=True)
    t.start()
    log.info("connector_poller_on", tick_s=TICK_S)
    return t
