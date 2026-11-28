"""ADR-010 control-plane client: stage runs, connectors, cursors, source objects."""

from __future__ import annotations

import json
import os
from typing import Any

import httpx

from rippleops_ingest.logging_setup import get_logger

log = get_logger("ingest.control_plane")

TRANSFORM_VERSION = os.getenv("RIPPLEOPS_TRANSFORM_VERSION", "ontology-1.0")

# Stage names match packages/go/connector and contracts/ingestion/stage_run.schema.json
STAGE_DISCOVERY = "connector-discovery"
STAGE_FETCH = "connector-fetch"
STAGE_PARSE = "document-parse"
STAGE_CHUNK = "document-chunk"
STAGE_EMBED = "embedding-generate"
STAGE_EXTRACT = "knowledge-extract"
STAGE_RESOLVE = "entity-resolve"
STAGE_VALIDATE = "knowledge-validate"
STAGE_GRAPH_WRITE = "graph-write"
STAGE_RECONCILE = "reconciliation"


def idempotency_key(
    tenant_id: str,
    source_id: str,
    external_id: str,
    source_version: str,
    stage: str,
    transform_version: str | None = None,
) -> str:
    tv = transform_version or TRANSFORM_VERSION
    return "|".join(
        [
            tenant_id or "",
            source_id or "",
            external_id or "",
            source_version or "",
            tv,
            stage,
        ]
    )


def _auth_base() -> str:
    return os.getenv("AUTH_SERVICE_URL", "http://127.0.0.1:8085").rstrip("/")


def _headers() -> dict[str, str]:
    h = {"Content-Type": "application/json"}
    tok = os.getenv("RIPPLEOPS_SERVICE_TOKEN", "")
    if tok:
        h["X-RippleOps-Service-Token"] = tok
    return h


def record_stage_run(
    *,
    job_id: str,
    org_id: str,
    stage: str,
    status: str,
    idempotency_key: str,
    connector_id: str = "",
    external_id: str = "",
    source_version: str = "",
    attempt: int = 1,
    error: str | None = None,
    detail: dict[str, Any] | None = None,
) -> dict[str, Any] | None:
    """Best-effort durable stage recording; never fails the pipeline."""
    body = {
        "job_id": job_id,
        "org_id": org_id,
        "connector_id": connector_id,
        "external_id": external_id,
        "source_version": source_version,
        "stage": stage,
        "status": status,
        "idempotency_key": idempotency_key,
        "attempt": attempt,
        "error": error,
        "detail": detail or {},
    }
    try:
        r = httpx.post(
            f"{_auth_base()}/v1/internal/stage-runs",
            headers=_headers(),
            content=json.dumps(body),
            timeout=15.0,
        )
        if r.status_code >= 400:
            log.warning("stage_run_failed", status=r.status_code, body=r.text[:200])
            return None
        return r.json()
    except Exception as e:  # noqa: BLE001
        log.warning("stage_run_notify_failed", error=str(e), stage=stage, job_id=job_id)
        return None


def upsert_control_connector(
    connector_id: str,
    org_id: str,
    provider: str,
    *,
    display_name: str = "",
    status: str = "active",
    capabilities: int = 0,
    config: dict[str, Any] | None = None,
) -> None:
    try:
        httpx.put(
            f"{_auth_base()}/v1/internal/connectors/{connector_id}",
            headers=_headers(),
            content=json.dumps(
                {
                    "org_id": org_id,
                    "provider": provider,
                    "display_name": display_name or connector_id,
                    "status": status,
                    "capabilities": capabilities,
                    "config": config or {},
                }
            ),
            timeout=15.0,
        )
    except Exception as e:  # noqa: BLE001
        log.warning("connector_upsert_failed", error=str(e), connector_id=connector_id)


def set_cursor(connector_id: str, token: str, watermark: str | None = None, stream: str = "default") -> None:
    body: dict[str, Any] = {"stream": stream, "token": token}
    if watermark:
        body["watermark"] = watermark
    try:
        httpx.put(
            f"{_auth_base()}/v1/internal/connectors/{connector_id}/cursor",
            headers=_headers(),
            content=json.dumps(body),
            timeout=15.0,
        )
    except Exception as e:  # noqa: BLE001
        log.warning("cursor_set_failed", error=str(e), connector_id=connector_id)


def upsert_source_object(
    *,
    org_id: str,
    connector_id: str,
    external_id: str,
    source_version: str = "",
    content_hash: str = "",
    uri: str = "",
    mime_type: str = "",
    metadata: dict[str, Any] | None = None,
) -> None:
    try:
        httpx.post(
            f"{_auth_base()}/v1/internal/source-objects",
            headers=_headers(),
            content=json.dumps(
                {
                    "org_id": org_id,
                    "connector_id": connector_id,
                    "external_id": external_id,
                    "source_version": source_version,
                    "content_hash": content_hash,
                    "uri": uri,
                    "mime_type": mime_type,
                    "metadata": metadata or {},
                }
            ),
            timeout=15.0,
        )
    except Exception as e:  # noqa: BLE001
        log.warning("source_object_upsert_failed", error=str(e), external_id=external_id)
