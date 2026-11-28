"""Jira Cloud delta sync: watermark JQL → fetch issues → enqueue fetch→parse stages."""

from __future__ import annotations

import base64
import json
import os
from datetime import datetime, timezone
from typing import Any
from urllib.parse import quote

import httpx

from rippleops_ingest.control_plane import (
    STAGE_DISCOVERY,
    STAGE_FETCH,
    STAGE_PARSE,
    STAGE_RECONCILE,
    idempotency_key,
    record_stage_run,
    set_cursor,
    upsert_source_object,
)
from rippleops_ingest.document_ingest import ingest_text_document
from rippleops_ingest.logging_setup import get_logger
from rippleops_ingest.stage_queue import enqueue

log = get_logger("ingest.jira")


def _resolve_token(meta: dict[str, Any]) -> str:
    """Resolve API token from metadata or RIPPLEOPS_SECRET_<ref> env."""
    if tok := (meta.get("api_token") or "").strip():
        return tok
    ref = (meta.get("secret_ref") or meta.get("api_token_ref") or "").strip()
    if not ref:
        return os.getenv("JIRA_API_TOKEN", "").strip()
    return (
        os.getenv(f"RIPPLEOPS_SECRET_{ref}", "").strip()
        or os.getenv(ref, "").strip()
        or os.getenv("JIRA_API_TOKEN", "").strip()
    )


def _auth_header(email: str, token: str) -> str:
    raw = f"{email}:{token}".encode()
    return "Basic " + base64.b64encode(raw).decode()


def _client(base_url: str, email: str, token: str) -> httpx.Client:
    return httpx.Client(
        base_url=base_url.rstrip("/"),
        headers={
            "Authorization": _auth_header(email, token),
            "Accept": "application/json",
        },
        timeout=60.0,
    )


def _build_jql(project: str, watermark: str | None) -> str:
    parts: list[str] = []
    if project:
        parts.append(f'project = "{project.replace(chr(34), "")}"')
    if watermark:
        # Accept RFC3339; convert to Jira JQL datetime.
        try:
            dt = datetime.fromisoformat(watermark.replace("Z", "+00:00")).astimezone(timezone.utc)
            parts.append(f'updated >= "{dt.strftime("%Y/%m/%d %H:%M")}"')
        except ValueError:
            parts.append(f'updated >= "{watermark}"')
    else:
        parts.append("updated >= -30d")
    return " AND ".join(parts) + " ORDER BY updated ASC"


def _flatten_adf(node: Any) -> str:
    if node is None:
        return ""
    if isinstance(node, str):
        return node
    if isinstance(node, dict):
        if "text" in node:
            return str(node.get("text") or "")
        parts = [_flatten_adf(c) for c in (node.get("content") or [])]
        sep = "\n" if node.get("type") in ("doc", "paragraph", "heading") else ""
        return sep.join(p for p in parts if p)
    if isinstance(node, list):
        return "\n".join(_flatten_adf(x) for x in node)
    return str(node)


def issue_to_text(issue: dict[str, Any]) -> tuple[str, str]:
    key = str(issue.get("key") or "")
    fields = issue.get("fields") or {}
    summary = str(fields.get("summary") or "")
    title = f"{key}: {summary}".strip(": ")
    lines = [f"# {title}", ""]
    desc = fields.get("description")
    if desc:
        lines.append(_flatten_adf(desc))
        lines.append("")
    status = (fields.get("status") or {}).get("name")
    if status:
        lines.append(f"Status: {status}")
    assignee = fields.get("assignee") or {}
    if isinstance(assignee, dict) and assignee.get("displayName"):
        lines.append(f"Assignee: {assignee['displayName']}")
    if fields.get("updated"):
        lines.append(f"Updated: {fields['updated']}")
    return title, "\n".join(lines)


def sync_jira(conn: dict[str, Any], org_id: str | None, *, job_id: str = "") -> dict[str, Any]:
    meta = dict(conn.get("metadata") or {})
    base = (meta.get("base_url") or conn.get("endpoint") or "").strip()
    email = (meta.get("email") or "").strip()
    project = (meta.get("project") or "").strip()
    token = _resolve_token(meta)
    if not base or not email or not token:
        raise ValueError("jira requires metadata.base_url, metadata.email, and api_token/secret_ref")

    org = (org_id or "").strip() or "demo"
    connector_id = conn["id"]
    watermark = (meta.get("cursor_token") or "").strip() or None

    with _client(base, email, token) as client:
        # Health
        me = client.get("/rest/api/3/myself")
        me.raise_for_status()

        jql = _build_jql(project, watermark)
        r = client.get(
            "/rest/api/3/search",
            params={"jql": jql, "maxResults": 50, "fields": "summary,updated,status,assignee,description,issuetype,project"},
        )
        r.raise_for_status()
        data = r.json()
        issues = data.get("issues") or []

        if job_id:
            record_stage_run(
                job_id=job_id,
                org_id=org,
                stage=STAGE_DISCOVERY,
                status="completed",
                idempotency_key=idempotency_key(org, connector_id, "*", "jira-sync", STAGE_DISCOVERY),
                connector_id=connector_id,
                detail={"jql": jql, "issues": len(issues), "total": data.get("total")},
            )

        ingested = 0
        chunks = 0
        max_updated = watermark
        for issue in issues:
            key = str(issue.get("key") or "")
            fields = issue.get("fields") or {}
            updated = str(fields.get("updated") or "")
            if updated and (not max_updated or updated > max_updated):
                max_updated = updated

            upsert_source_object(
                org_id=org,
                connector_id=connector_id,
                external_id=key,
                source_version=updated,
                uri=f"{base.rstrip('/')}/browse/{quote(key)}",
                mime_type="application/vnd.atlassian.jira.issue+json",
                metadata={"project": project, "summary": fields.get("summary")},
            )

            # Enqueue durable fetch → parse chain (worker may process later).
            if job_id:
                enqueue(
                    job_id=job_id,
                    org_id=org,
                    stage=STAGE_FETCH,
                    idempotency_key=idempotency_key(org, connector_id, key, updated, STAGE_FETCH),
                    connector_id=connector_id,
                    external_id=key,
                    source_version=updated,
                    next_stage=STAGE_PARSE,
                    payload={"provider": "jira", "issue_key": key, "base_url": base},
                )

            # Immediate path: fetch already have issue body from search; enrich if needed.
            title, text = issue_to_text(issue)
            # Full description may be truncated in search; fetch full issue when description missing.
            if not (fields.get("description")):
                fr = client.get(f"/rest/api/3/issue/{quote(key)}")
                if fr.status_code < 400:
                    title, text = issue_to_text(fr.json())

            result = ingest_text_document(
                connector_id=connector_id,
                title=title,
                text=text,
                content_type="md",
                metadata={
                    "source": "jira",
                    "external_id": key,
                    "source_version": updated,
                    "uri": f"{base.rstrip('/')}/browse/{key}",
                },
                org_id=org_id,
                stage=True,
            )
            ingested += 1
            chunks += int(result.get("chunks") or 0)

            if job_id:
                record_stage_run(
                    job_id=job_id,
                    org_id=org,
                    stage=STAGE_FETCH,
                    status="completed",
                    idempotency_key=idempotency_key(org, connector_id, key, updated, STAGE_FETCH),
                    connector_id=connector_id,
                    external_id=key,
                    source_version=updated,
                    detail={"chunks": result.get("chunks")},
                )

        if max_updated:
            set_cursor(connector_id, token=max_updated, watermark=max_updated)
            # Persist cursor on file registry metadata for next sync.
            from rippleops_ingest.connectors import update_connector

            update_connector(
                connector_id,
                {"metadata": {**meta, "cursor_token": max_updated}},
                org_id=org_id,
            )

        stats = {
            "docs": ingested,
            "chunks": chunks,
            "issues": len(issues),
            "jql": jql,
            "cursor": max_updated,
        }
        if job_id:
            record_stage_run(
                job_id=job_id,
                org_id=org,
                stage=STAGE_RECONCILE,
                status="completed",
                idempotency_key=idempotency_key(org, connector_id, "*", "jira-sync", STAGE_RECONCILE),
                connector_id=connector_id,
                detail=stats,
            )
        return stats
