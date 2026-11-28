"""Slack channel delta sync via conversations.history + oldest watermark."""

from __future__ import annotations

import os
from typing import Any

import httpx

from rippleops_ingest.control_plane import (
    STAGE_DISCOVERY,
    STAGE_RECONCILE,
    idempotency_key,
    record_stage_run,
    set_cursor,
    upsert_source_object,
)
from rippleops_ingest.document_ingest import ingest_text_document
from rippleops_ingest.logging_setup import get_logger

log = get_logger("ingest.slack")


def _token(meta: dict[str, Any]) -> str:
    if t := (meta.get("bot_token") or "").strip():
        return t
    ref = (meta.get("secret_ref") or "").strip()
    if ref:
        return os.getenv(f"RIPPLEOPS_SECRET_{ref}", "").strip() or os.getenv(ref, "").strip()
    return os.getenv("SLACK_BOT_TOKEN", "").strip()


def sync_slack(conn: dict[str, Any], org_id: str | None, *, job_id: str = "") -> dict[str, Any]:
    meta = dict(conn.get("metadata") or {})
    channel = (meta.get("channel_id") or "").strip()
    token = _token(meta)
    if not channel or not token:
        raise ValueError("slack requires metadata.channel_id and bot_token/secret_ref")

    org = (org_id or "").strip() or "demo"
    connector_id = conn["id"]
    oldest = (meta.get("cursor_token") or "").strip() or None

    headers = {"Authorization": f"Bearer {token}"}
    params: dict[str, Any] = {"channel": channel, "limit": 100}
    if oldest:
        params["oldest"] = oldest

    with httpx.Client(timeout=60.0) as client:
        auth = client.get("https://slack.com/api/auth.test", headers=headers)
        auth.raise_for_status()
        if not (auth.json() or {}).get("ok"):
            raise ValueError(f"slack auth.test failed: {auth.text[:200]}")

        r = client.get("https://slack.com/api/conversations.history", headers=headers, params=params)
        r.raise_for_status()
        data = r.json()
        if not data.get("ok"):
            raise ValueError(f"slack history failed: {data.get('error')}")

        messages = data.get("messages") or []
        if job_id:
            record_stage_run(
                job_id=job_id,
                org_id=org,
                stage=STAGE_DISCOVERY,
                status="completed",
                idempotency_key=idempotency_key(org, connector_id, "*", "slack-sync", STAGE_DISCOVERY),
                connector_id=connector_id,
                detail={"messages": len(messages), "channel": channel},
            )

        ingested = 0
        chunks = 0
        max_ts = oldest or "0"
        for m in reversed(messages):  # oldest first for cursor
            ts = str(m.get("ts") or "")
            text = str(m.get("text") or "").strip()
            if not ts or not text:
                continue
            if oldest and float(ts) <= float(oldest):
                continue
            ext = f"{channel}:{ts}"
            upsert_source_object(
                org_id=org,
                connector_id=connector_id,
                external_id=ext,
                source_version=ts,
                uri=f"slack://{channel}/{ts}",
                mime_type="text/plain",
                metadata={"user": m.get("user"), "channel": channel},
            )
            result = ingest_text_document(
                connector_id=connector_id,
                title=f"Slack {channel} @ {ts}",
                text=text,
                content_type="txt",
                metadata={"source": "slack", "external_id": ext, "source_version": ts},
                org_id=org_id,
                stage=True,
            )
            ingested += 1
            chunks += int(result.get("chunks") or 0)
            if float(ts) > float(max_ts or "0"):
                max_ts = ts

        if max_ts and max_ts != (oldest or "0"):
            set_cursor(connector_id, token=max_ts)
            from rippleops_ingest.connectors import update_connector

            update_connector(connector_id, {"metadata": {**meta, "cursor_token": max_ts}}, org_id=org_id)

        stats = {"docs": ingested, "chunks": chunks, "messages": len(messages), "cursor": max_ts}
        if job_id:
            record_stage_run(
                job_id=job_id,
                org_id=org,
                stage=STAGE_RECONCILE,
                status="completed",
                idempotency_key=idempotency_key(org, connector_id, "*", "slack-sync", STAGE_RECONCILE),
                connector_id=connector_id,
                detail=stats,
            )
        return stats
