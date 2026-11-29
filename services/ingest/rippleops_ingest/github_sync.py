"""GitHub issues/PR delta sync via REST since= watermark (P8 research)."""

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

log = get_logger("ingest.github")


def _token(meta: dict[str, Any]) -> str:
    if t := (meta.get("access_token") or "").strip():
        return t
    ref = (meta.get("secret_ref") or "").strip()
    if ref:
        return os.getenv(f"RIPPLEOPS_SECRET_{ref}", "").strip() or os.getenv(ref, "").strip()
    return os.getenv("GITHUB_TOKEN", "").strip()


def _collaborator_principals(client: httpx.Client, owner: str, repo: str, headers: dict[str, str]) -> list[str]:
    try:
        r = client.get(f"https://api.github.com/repos/{owner}/{repo}/collaborators", headers=headers, params={"per_page": 100})
        if r.status_code >= 300:
            return ["*"]
        users = r.json() or []
        out = [f"github:{u.get('login')}" for u in users if u.get("login")]
        return out or ["*"]
    except Exception:  # noqa: BLE001
        return ["*"]


def sync_github(conn: dict[str, Any], org_id: str | None, *, job_id: str = "") -> dict[str, Any]:
    meta = dict(conn.get("metadata") or {})
    owner = (meta.get("owner") or "").strip()
    repo = (meta.get("repo") or "").strip()
    token = _token(meta)
    if not owner or not repo or not token:
        raise ValueError("github requires metadata.owner, metadata.repo, and access_token/secret_ref")

    org = (org_id or "").strip() or "demo"
    connector_id = conn["id"]
    since = (meta.get("cursor_token") or "").strip() or None
    headers = {
        "Authorization": f"Bearer {token}",
        "Accept": "application/vnd.github+json",
        "X-GitHub-Api-Version": "2022-11-28",
    }
    params: dict[str, Any] = {"state": "all", "sort": "updated", "direction": "asc", "per_page": 50}
    if since:
        params["since"] = since

    with httpx.Client(timeout=60.0) as client:
        r = client.get(f"https://api.github.com/repos/{owner}/{repo}/issues", headers=headers, params=params)
        r.raise_for_status()
        issues = r.json() or []
        if job_id:
            record_stage_run(
                job_id=job_id,
                org_id=org,
                stage=STAGE_DISCOVERY,
                status="completed",
                idempotency_key=idempotency_key(org, connector_id, "*", "github-sync", STAGE_DISCOVERY),
                connector_id=connector_id,
                detail={"issues": len(issues)},
            )

        principals = _collaborator_principals(client, owner, repo, headers)
        acl_due = bool(meta.get("acl_reconcile_due"))
        ingested = 0
        chunks = 0
        max_updated = since
        for iss in issues:
            num = iss.get("number")
            updated = str(iss.get("updated_at") or "")
            title = str(iss.get("title") or f"#{num}")
            body = str(iss.get("body") or "")
            kind = "pull_request" if iss.get("pull_request") else "issue"
            ext = f"{kind}-{num}"
            text = f"# {title}\n\n{body}\n\nState: {iss.get('state')}\nUpdated: {updated}\n"
            upsert_source_object(
                org_id=org,
                connector_id=connector_id,
                external_id=ext,
                source_version=updated,
                uri=str(iss.get("html_url") or ""),
                mime_type="text/markdown",
                metadata={"kind": kind, "number": num},
            )
            result = ingest_text_document(
                connector_id=connector_id,
                title=f"{owner}/{repo}#{num}: {title}",
                text=text,
                content_type="md",
                metadata={
                    "source": "github",
                    "external_id": ext,
                    "source_version": updated,
                    "principals": principals,
                },
                org_id=org_id,
                stage=True,
            )
            ingested += 1
            chunks += int(result.get("chunks") or 0)
            if updated and (not max_updated or updated > max_updated):
                max_updated = updated

        if max_updated:
            set_cursor(connector_id, token=max_updated, watermark=max_updated)
            from rippleops_ingest.connectors import update_connector

            new_meta = {**meta, "cursor_token": max_updated, "webhook_wake": False}
            if acl_due:
                new_meta["acl_reconcile_due"] = False
                new_meta["acl_principals"] = principals
                new_meta["acl_reconciled_at"] = __import__("datetime").datetime.utcnow().isoformat() + "Z"
            update_connector(connector_id, {"metadata": new_meta}, org_id=org_id)

        stats = {
            "docs": ingested,
            "chunks": chunks,
            "issues": len(issues),
            "cursor": max_updated,
            "principals": len(principals),
            "acl_reconciled": acl_due,
        }
        if job_id:
            record_stage_run(
                job_id=job_id,
                org_id=org,
                stage=STAGE_RECONCILE,
                status="completed",
                idempotency_key=idempotency_key(org, connector_id, "*", "github-sync", STAGE_RECONCILE),
                connector_id=connector_id,
                detail=stats,
            )
        return stats
