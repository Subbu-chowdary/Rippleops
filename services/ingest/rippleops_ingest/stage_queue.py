"""Client for durable ETL stage queue (claim / complete / fail / enqueue)."""

from __future__ import annotations

import json
import os
from typing import Any

import httpx

from rippleops_ingest.logging_setup import get_logger
from rippleops_ingest.tenant_context import STORE_KEY

log = get_logger("ingest.stage_queue")


def _base() -> str:
    return os.getenv("AUTH_SERVICE_URL", "http://127.0.0.1:8085").rstrip("/")


def _headers() -> dict[str, str]:
    h = {"Content-Type": "application/json"}
    tok = os.getenv("RIPPLEOPS_SERVICE_TOKEN", "")
    if tok:
        h["X-RippleOps-Service-Token"] = tok
    return h


def enqueue(
    *,
    job_id: str,
    org_id: str,
    stage: str,
    idempotency_key: str,
    connector_id: str = "",
    external_id: str = "",
    source_version: str = "",
    next_stage: str = "",
    max_attempts: int = 5,
    payload: dict[str, Any] | None = None,
    store_key: str | None = None,
) -> dict[str, Any] | None:
    """Queue one stage run.

    The run records which graph it writes to, because the request that created it is gone by the time a worker picks it
    up. store_key=None (the usual call) means the graph the current request or stage run is bound to; "" means the
    organisation's default graph on purpose. A store key already inside the payload is ignored: the payload is data,
    it never chooses the graph.

    The graph is also part of the queue key. The queue treats a repeated key as the same job and replaces its payload, so
    without it a second sync of the same document into another graph of the same organisation would silently redirect
    the first job. Jobs without a graph keep their old key, so jobs queued before this change still deduplicate.
    """
    key = ((STORE_KEY.get() if store_key is None else store_key) or "").strip()
    payload = {k: v for k, v in (payload or {}).items() if k != "store_key"}
    if key:
        payload["store_key"] = key
        idempotency_key = f"{idempotency_key}|graph={key}"
    body = {
        "job_id": job_id,
        "org_id": org_id,
        "connector_id": connector_id,
        "external_id": external_id,
        "source_version": source_version,
        "stage": stage,
        "idempotency_key": idempotency_key,
        "next_stage": next_stage,
        "max_attempts": max_attempts,
        "payload": payload,
    }
    try:
        r = httpx.post(
            f"{_base()}/v1/internal/stage-queue/enqueue",
            headers=_headers(),
            content=json.dumps(body),
            timeout=15.0,
        )
        if r.status_code >= 400:
            log.warning("enqueue_failed", status=r.status_code, body=r.text[:200])
            return None
        return r.json()
    except Exception as e:  # noqa: BLE001
        log.warning("enqueue_error", error=str(e))
        return None


def claim(stage: str, *, owner: str = "ingest-worker", limit: int = 5, lease_seconds: int = 120) -> list[dict[str, Any]]:
    try:
        r = httpx.post(
            f"{_base()}/v1/internal/stage-queue/claim",
            headers=_headers(),
            content=json.dumps(
                {"stage": stage, "owner": owner, "limit": limit, "lease_seconds": lease_seconds}
            ),
            timeout=15.0,
        )
        if r.status_code >= 400:
            log.warning("claim_failed", status=r.status_code, body=r.text[:200])
            return []
        return list((r.json() or {}).get("stages") or [])
    except Exception as e:  # noqa: BLE001
        log.warning("claim_error", error=str(e))
        return []


def complete(stage_run_id: int, detail: dict[str, Any] | None = None) -> dict[str, Any] | None:
    try:
        r = httpx.post(
            f"{_base()}/v1/internal/stage-queue/{stage_run_id}/complete",
            headers=_headers(),
            content=json.dumps({"detail": detail or {}}),
            timeout=15.0,
        )
        if r.status_code >= 400:
            log.warning("complete_failed", status=r.status_code, id=stage_run_id)
            return None
        return r.json()
    except Exception as e:  # noqa: BLE001
        log.warning("complete_error", error=str(e), id=stage_run_id)
        return None


def fail(
    stage_run_id: int,
    error: str,
    *,
    detail: dict[str, Any] | None = None,
    backoff_seconds: int = 30,
) -> dict[str, Any] | None:
    try:
        r = httpx.post(
            f"{_base()}/v1/internal/stage-queue/{stage_run_id}/fail",
            headers=_headers(),
            content=json.dumps(
                {"error": error, "detail": detail or {}, "backoff_seconds": backoff_seconds}
            ),
            timeout=15.0,
        )
        if r.status_code >= 400:
            log.warning("fail_failed", status=r.status_code, id=stage_run_id)
            return None
        return r.json()
    except Exception as e:  # noqa: BLE001
        log.warning("fail_error", error=str(e), id=stage_run_id)
        return None
