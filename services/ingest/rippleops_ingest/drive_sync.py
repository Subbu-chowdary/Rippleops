"""Google Drive delta sync via files.list + modifiedTime watermark."""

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

log = get_logger("ingest.gdrive")

_TEXT_MIMES = {
    "text/plain",
    "text/markdown",
    "text/csv",
    "application/json",
    "application/vnd.google-apps.document",
}


def _token(meta: dict[str, Any]) -> str:
    if t := (meta.get("access_token") or "").strip():
        return t
    ref = (meta.get("secret_ref") or "").strip()
    if ref:
        return os.getenv(f"RIPPLEOPS_SECRET_{ref}", "").strip() or os.getenv(ref, "").strip()
    return os.getenv("GOOGLE_ACCESS_TOKEN", "").strip()


def sync_drive(conn: dict[str, Any], org_id: str | None, *, job_id: str = "") -> dict[str, Any]:
    meta = dict(conn.get("metadata") or {})
    token = _token(meta)
    folder = (meta.get("folder_id") or "").strip()
    if not token:
        raise ValueError("gdrive requires access_token/secret_ref")

    org = (org_id or "").strip() or "demo"
    connector_id = conn["id"]
    watermark = (meta.get("cursor_token") or "").strip() or None

    q_parts = ["trashed = false"]
    if folder:
        q_parts.append(f"'{folder}' in parents")
    if watermark:
        q_parts.append(f"modifiedTime > '{watermark}'")
    params = {
        "q": " and ".join(q_parts),
        "pageSize": 50,
        "fields": "files(id,name,mimeType,modifiedTime,md5Checksum)",
        "orderBy": "modifiedTime",
    }
    headers = {"Authorization": f"Bearer {token}"}

    with httpx.Client(timeout=60.0) as client:
        about = client.get("https://www.googleapis.com/drive/v3/about", headers=headers, params={"fields": "user"})
        about.raise_for_status()

        r = client.get("https://www.googleapis.com/drive/v3/files", headers=headers, params=params)
        r.raise_for_status()
        files = (r.json() or {}).get("files") or []

        if job_id:
            record_stage_run(
                job_id=job_id,
                org_id=org,
                stage=STAGE_DISCOVERY,
                status="completed",
                idempotency_key=idempotency_key(org, connector_id, "*", "drive-sync", STAGE_DISCOVERY),
                connector_id=connector_id,
                detail={"files": len(files)},
            )

        ingested = 0
        chunks = 0
        max_mod = watermark
        for f in files:
            fid = str(f.get("id") or "")
            name = str(f.get("name") or fid)
            mime = str(f.get("mimeType") or "")
            modified = str(f.get("modifiedTime") or "")
            if not fid:
                continue
            upsert_source_object(
                org_id=org,
                connector_id=connector_id,
                external_id=fid,
                source_version=modified,
                uri=f"https://drive.google.com/file/d/{fid}",
                mime_type=mime,
                metadata={"name": name},
            )
            text = ""
            if mime == "application/vnd.google-apps.document":
                exp = client.get(
                    f"https://www.googleapis.com/drive/v3/files/{fid}/export",
                    headers=headers,
                    params={"mimeType": "text/plain"},
                )
                if exp.status_code < 400:
                    text = exp.text
            elif mime in _TEXT_MIMES or mime.startswith("text/"):
                media = client.get(
                    f"https://www.googleapis.com/drive/v3/files/{fid}",
                    headers=headers,
                    params={"alt": "media"},
                )
                if media.status_code < 400:
                    text = media.text
            else:
                text = f"Google Drive file {name} ({mime}) — binary content not indexed in this sync path."

            if not text.strip():
                continue
            result = ingest_text_document(
                connector_id=connector_id,
                title=name,
                text=text,
                content_type="txt",
                metadata={"source": "gdrive", "external_id": fid, "source_version": modified},
                org_id=org_id,
                stage=True,
            )
            ingested += 1
            chunks += int(result.get("chunks") or 0)
            if modified and (not max_mod or modified > max_mod):
                max_mod = modified

        if max_mod:
            set_cursor(connector_id, token=max_mod, watermark=max_mod)
            from rippleops_ingest.connectors import update_connector

            update_connector(connector_id, {"metadata": {**meta, "cursor_token": max_mod}}, org_id=org_id)

        stats = {"docs": ingested, "chunks": chunks, "files": len(files), "cursor": max_mod}
        if job_id:
            record_stage_run(
                job_id=job_id,
                org_id=org,
                stage=STAGE_RECONCILE,
                status="completed",
                idempotency_key=idempotency_key(org, connector_id, "*", "drive-sync", STAGE_RECONCILE),
                connector_id=connector_id,
                detail=stats,
            )
        return stats
