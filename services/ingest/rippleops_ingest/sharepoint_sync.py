"""SharePoint / OneDrive sync via Graph driveItem deltaLink (P8 research)."""

from __future__ import annotations

import os
from typing import Any

import httpx

from rippleops_ingest.parse import MIME_SUFFIX, text_from_bytes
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

log = get_logger("ingest.sharepoint")


def _token(meta: dict[str, Any]) -> str:
    if t := (meta.get("access_token") or "").strip():
        return t
    ref = (meta.get("secret_ref") or "").strip()
    if ref:
        return os.getenv(f"RIPPLEOPS_SECRET_{ref}", "").strip() or os.getenv(ref, "").strip()
    return os.getenv("MICROSOFT_ACCESS_TOKEN", "").strip()


def sync_sharepoint(conn: dict[str, Any], org_id: str | None, *, job_id: str = "") -> dict[str, Any]:
    meta = dict(conn.get("metadata") or {})
    token = _token(meta)
    drive_id = (meta.get("drive_id") or "").strip()
    site_id = (meta.get("site_id") or "").strip()
    if not token or (not drive_id and not site_id):
        raise ValueError("sharepoint requires access_token/secret_ref and drive_id or site_id")

    org = (org_id or "").strip() or "demo"
    connector_id = conn["id"]
    delta = (meta.get("cursor_token") or "").strip()
    headers = {"Authorization": f"Bearer {token}"}

    if delta.startswith("http"):
        url = delta
    elif drive_id:
        url = f"https://graph.microsoft.com/v1.0/drives/{drive_id}/root/delta"
    else:
        url = f"https://graph.microsoft.com/v1.0/sites/{site_id}/drive/root/delta"

    with httpx.Client(timeout=60.0) as client:
        r = client.get(url, headers=headers)
        r.raise_for_status()
        data = r.json() or {}
        items = data.get("value") or []
        next_link = data.get("@odata.nextLink") or ""
        delta_link = data.get("@odata.deltaLink") or ""

        if job_id:
            record_stage_run(
                job_id=job_id,
                org_id=org,
                stage=STAGE_DISCOVERY,
                status="completed",
                idempotency_key=idempotency_key(org, connector_id, "*", "sp-sync", STAGE_DISCOVERY),
                connector_id=connector_id,
                detail={"items": len(items)},
            )

        ingested = 0
        chunks = 0
        for it in items:
            if it.get("deleted"):
                continue
            if not it.get("file"):
                continue  # folders
            fid = str(it.get("id") or "")
            name = str(it.get("name") or fid)
            modified = str(it.get("lastModifiedDateTime") or "")
            mime = str((it.get("file") or {}).get("mimeType") or "application/octet-stream")
            upsert_source_object(
                org_id=org,
                connector_id=connector_id,
                external_id=fid,
                source_version=modified,
                uri=str((it.get("webUrl") or "")),
                mime_type=mime,
                metadata={"name": name},
            )
            text = f"SharePoint file: {name}\nModified: {modified}\nMIME: {mime}\n"
            content_type = "txt"
            # Download and parse what the parser understands: text, HTML, JSON, PDF, Word and Excel.
            suffix = MIME_SUFFIX.get(mime.split(";")[0].strip())
            if suffix:
                drive = drive_id or "me"
                cr = client.get(
                    f"https://graph.microsoft.com/v1.0/drives/{drive}/items/{fid}/content",
                    headers=headers,
                )
                if cr.status_code < 400:
                    body, content_type = text_from_bytes(cr.content, suffix)
                    if body.strip():
                        text = f"{name}\n\n{body}"
            principals = ["*"]
            if drive_id and fid:
                try:
                    pr = client.get(
                        f"https://graph.microsoft.com/v1.0/drives/{drive_id}/items/{fid}/permissions",
                        headers=headers,
                    )
                    if pr.status_code < 300:
                        vals = (pr.json() or {}).get("value") or []
                        principals = []
                        for p in vals:
                            user = ((p.get("grantedToV2") or {}).get("user") or {})
                            if user.get("id"):
                                principals.append(f"aad:{user['id']}")
                        if not principals:
                            principals = ["*"]
                except Exception:  # noqa: BLE001
                    principals = ["*"]
            result = ingest_text_document(
                connector_id=connector_id,
                title=name,
                text=text,
                content_type=content_type,
                metadata={
                    "source": "sharepoint",
                    "external_id": fid,
                    "source_version": modified,
                    "principals": principals,
                },
                org_id=org_id,
                stage=True,
            )
            ingested += 1
            chunks += int(result.get("chunks") or 0)

        # Persist deltaLink only (advance after durable ingest — research rule).
        new_cursor = delta_link or next_link or delta
        if new_cursor:
            set_cursor(connector_id, token=new_cursor)
            from rippleops_ingest.connectors import update_connector

            new_meta = {**meta, "cursor_token": new_cursor, "webhook_wake": False}
            if meta.get("acl_reconcile_due"):
                new_meta["acl_reconcile_due"] = False
                new_meta["acl_reconciled_at"] = __import__("datetime").datetime.utcnow().isoformat() + "Z"
            update_connector(connector_id, {"metadata": new_meta}, org_id=org_id)

        stats = {"docs": ingested, "chunks": chunks, "items": len(items), "cursor": bool(new_cursor)}
        if job_id:
            record_stage_run(
                job_id=job_id,
                org_id=org,
                stage=STAGE_RECONCILE,
                status="completed",
                idempotency_key=idempotency_key(org, connector_id, "*", "sp-sync", STAGE_RECONCILE),
                connector_id=connector_id,
                detail=stats,
            )
        return stats
