"""Outbound MCP host: test + sync external MCP servers into the org graph."""

from __future__ import annotations

import asyncio
import os
import time
from pathlib import Path
from typing import Any

from rippleops_ingest.parse import SUPPORTED, parse_file
from rippleops_ingest.connectors import get_connector, record_history, update_connector
from rippleops_ingest.document_ingest import ingest_text_document
from rippleops_ingest.mcp_oauth import NeedsSignIn
from rippleops_ingest.mcp_tools import NotApproved, ToolsChanged
from rippleops_ingest.logging_setup import get_logger

log = get_logger("ingest.mcp_client")


def _auth_headers(conn: dict[str, Any]) -> dict[str, str]:
    meta = conn.get("metadata") or {}
    raw = meta.get("auth_headers") or {}
    return {str(k): str(v) for k, v in raw.items()} if isinstance(raw, dict) else {}


async def _probe_mcp(url: str, headers: dict[str, str], transport: str) -> dict[str, Any]:
    from mcp import ClientSession

    from rippleops_ingest.url_guard import check_url, guarded_client

    check_url(url)
    tools: list[dict[str, Any]] = []
    resources: list[dict[str, Any]] = []
    transport = (transport or "streamable-http").lower()

    if transport == "sse":
        from mcp.client.sse import sse_client

        async with sse_client(url, headers=headers or None, httpx_client_factory=guarded_client) as streams:
            async with ClientSession(streams[0], streams[1]) as session:
                await session.initialize()
                tools, resources = await _list_caps(session)
    else:
        from mcp.client.streamable_http import streamablehttp_client

        async with streamablehttp_client(url, headers=headers or None, httpx_client_factory=guarded_client) as (read, write, _):
            async with ClientSession(read, write) as session:
                await session.initialize()
                tools, resources = await _list_caps(session)

    return {"tools": tools, "resources": resources}


async def _list_caps(session: Any) -> tuple[list[dict[str, Any]], list[dict[str, Any]]]:
    tools: list[dict[str, Any]] = []
    resources: list[dict[str, Any]] = []
    try:
        listed = await session.list_tools()
        for t in getattr(listed, "tools", []) or []:
            tools.append(
                {
                    "name": getattr(t, "name", ""),
                    "description": getattr(t, "description", "") or "",
                }
            )
    except Exception as e:  # noqa: BLE001
        log.warning("mcp_list_tools_failed", error=str(e))
    try:
        listed = await session.list_resources()
        for r in getattr(listed, "resources", []) or []:
            resources.append(
                {
                    "uri": str(getattr(r, "uri", "")),
                    "name": getattr(r, "name", "") or "",
                    "description": getattr(r, "description", "") or "",
                    "mimeType": getattr(r, "mimeType", None),
                }
            )
    except Exception as e:  # noqa: BLE001
        log.warning("mcp_list_resources_failed", error=str(e))
    return tools, resources


async def _read_resources(url: str, headers: dict[str, str], transport: str, limit: int = 20) -> list[dict[str, Any]]:
    from mcp import ClientSession

    from rippleops_ingest.url_guard import check_url, guarded_client

    check_url(url)
    docs: list[dict[str, Any]] = []
    transport = (transport or "streamable-http").lower()

    async def pull(session: Any) -> None:
        listed = await session.list_resources()
        for r in (getattr(listed, "resources", []) or [])[:limit]:
            uri = str(getattr(r, "uri", ""))
            name = getattr(r, "name", "") or uri
            try:
                content = await session.read_resource(uri)
                texts: list[str] = []
                for block in getattr(content, "contents", []) or []:
                    text = getattr(block, "text", None)
                    if text:
                        texts.append(str(text))
                body = "\n\n".join(texts).strip()
                if body:
                    docs.append({"title": name or uri, "text": body, "uri": uri})
            except Exception as e:  # noqa: BLE001
                log.warning("mcp_read_resource_failed", uri=uri, error=str(e))

    if transport == "sse":
        from mcp.client.sse import sse_client

        async with sse_client(url, headers=headers or None, httpx_client_factory=guarded_client) as streams:
            async with ClientSession(streams[0], streams[1]) as session:
                await session.initialize()
                await pull(session)
    else:
        from mcp.client.streamable_http import streamablehttp_client

        async with streamablehttp_client(url, headers=headers or None, httpx_client_factory=guarded_client) as (read, write, _):
            async with ClientSession(read, write) as session:
                await session.initialize()
                await pull(session)
    return docs


def _sync_filesystem(conn: dict[str, Any], org_id: str | None, *, job_id: str = "") -> dict[str, Any]:
    from rippleops_ingest.control_plane import (
        STAGE_FETCH,
        STAGE_RECONCILE,
        idempotency_key,
        record_stage_run,
        set_cursor,
        upsert_source_object,
    )

    meta = conn.get("metadata") or {}
    path = Path(str(meta.get("path") or conn.get("endpoint") or "").strip())
    if not path.exists() or not path.is_dir():
        raise ValueError(f"filesystem path not found: {path}")
    org = (org_id or "").strip() or "demo"
    connector_id = conn["id"]
    ingested = 0
    chunks = 0
    last_version = "0"
    files = sorted(
        [p for p in path.rglob("*") if p.is_file() and not p.name.startswith(".") and p.suffix.lower() in SUPPORTED],
    )[:50]
    for f in files:
        parsed = parse_file(f)
        text = parsed.text if parsed else ""
        if not text.strip():
            continue
        rel = str(f.relative_to(path))
        version = str(int(f.stat().st_mtime_ns))
        last_version = version
        if job_id:
            record_stage_run(
                job_id=job_id,
                org_id=org,
                stage=STAGE_FETCH,
                status="running",
                idempotency_key=idempotency_key(org, connector_id, rel, version, STAGE_FETCH),
                connector_id=connector_id,
                external_id=rel,
                source_version=version,
                detail={"path": str(f)},
            )
        upsert_source_object(
            org_id=org,
            connector_id=connector_id,
            external_id=rel,
            source_version=version,
            uri=f"file://{f}",
            mime_type="text/markdown" if f.suffix.lower() == ".md" else "text/plain",
            metadata={"template": "filesystem"},
        )
        result = ingest_text_document(
            connector_id=connector_id,
            title=f.name,
            text=text,
            content_type=parsed.content_type if parsed else "txt",
            metadata={
                "source_path": str(f),
                "template": "filesystem",
                "external_id": rel,
                "source_version": version,
            },
            org_id=org_id,
            stage=True,
        )
        if job_id:
            record_stage_run(
                job_id=job_id,
                org_id=org,
                stage=STAGE_FETCH,
                status="completed",
                idempotency_key=idempotency_key(org, connector_id, rel, version, STAGE_FETCH),
                connector_id=connector_id,
                external_id=rel,
                source_version=version,
                detail={"chunks": result.get("chunks")},
            )
        ingested += 1
        chunks += int(result.get("chunks") or 0)
    if job_id:
        record_stage_run(
            job_id=job_id,
            org_id=org,
            stage=STAGE_RECONCILE,
            status="completed",
            idempotency_key=idempotency_key(org, connector_id, "*", last_version, STAGE_RECONCILE),
            connector_id=connector_id,
            detail={"docs": ingested, "chunks": chunks, "files": len(files)},
        )
        set_cursor(connector_id, token=f"files:{len(files)}:{ingested}")
    return {"docs": ingested, "chunks": chunks, "files": len(files)}


def test_connector(connector_id: str, org_id: str | None = None) -> dict[str, Any]:
    conn = get_connector(connector_id, org_id)
    if not conn:
        raise ValueError(f"connector not found: {connector_id}")

    kind = conn.get("kind") or ""
    mode = conn.get("mode") or ""

    if kind == "filesystem" or (conn.get("metadata") or {}).get("template_id") == "filesystem":
        meta = conn.get("metadata") or {}
        path = str(meta.get("path") or conn.get("endpoint") or "").strip()
        ok = bool(path) and Path(path).exists()
        caps = {"tools": [], "resources": [{"uri": f"file://{path}", "name": "folder"}] if ok else []}
        status = "ready" if ok else "setup_incomplete"
        update_connector(
            connector_id,
            {"status": status, "capabilities": caps, "last_error": None if ok else "path missing or not found"},
            org_id=org_id,
        )
        return {"status": "ok" if ok else "error", "connector_id": connector_id, "capabilities": caps, "ready": ok}

    if kind == "jira" or (conn.get("metadata") or {}).get("template_id") == "jira":
        meta = conn.get("metadata") or {}
        base = str(meta.get("base_url") or conn.get("endpoint") or "").strip()
        email = str(meta.get("email") or "").strip()
        has_secret = bool(
            meta.get("api_token")
            or meta.get("secret_ref")
            or meta.get("api_token_ref")
            or os.getenv("JIRA_API_TOKEN")
        )
        ok = bool(base and email and has_secret)
        caps = {"tools": [], "resources": [{"uri": f"{base}/browse", "name": "jira"}] if ok else [], "delta": True}
        status = "ready" if ok else "setup_incomplete"
        err = None if ok else "jira needs base_url, email, and api_token/secret_ref"
        update_connector(
            connector_id,
            {"status": status, "capabilities": caps, "last_error": err},
            org_id=org_id,
        )
        return {"status": "ok" if ok else "error", "connector_id": connector_id, "capabilities": caps, "ready": ok}

    if mode in ("inbound_push", "manual") and not (conn.get("endpoint") or "").strip():
        caps = {"tools": [], "resources": []}
        update_connector(connector_id, {"status": "ready", "capabilities": caps, "last_error": None}, org_id=org_id)
        return {"status": "ok", "connector_id": connector_id, "capabilities": caps, "ready": True, "mode": mode}

    endpoint = (conn.get("endpoint") or "").strip()
    if not endpoint:
        update_connector(
            connector_id,
            {"status": "setup_incomplete", "last_error": "endpoint required for MCP pull"},
            org_id=org_id,
        )
        raise ValueError("endpoint required for MCP pull")

    try:
        caps = asyncio.run(_probe_mcp(endpoint, _auth_headers(conn), str(conn.get("transport") or "streamable-http")))
        update_connector(
            connector_id,
            {"status": "ready", "capabilities": caps, "last_error": None},
            org_id=org_id,
        )
        return {"status": "ok", "connector_id": connector_id, "capabilities": caps, "ready": True}
    except Exception as e:  # noqa: BLE001
        update_connector(connector_id, {"status": "error", "last_error": str(e)}, org_id=org_id)
        raise


# What each recipe's records are, so the boundary knows a Slack message is a report and a Jira issue is a record.
_RECIPE_SOURCE_TYPE = {"slack-mcp": "message", "jira-mcp": "issue", "confluence-mcp": "page", "github-mcp": "issue", "custom-mcp-tool": "record"}


def _sync_recipe(conn: dict[str, Any], recipe: Any, org_id: str | None, *, job_id: str = "") -> dict[str, Any]:
    """Poll an MCP server through its fixed recipe, hand each record to the ingestion boundary, keep the watermark."""
    from rippleops_ingest.ingestion_event import IngestionEvent, ingest_event
    from rippleops_ingest.mcp_pull import pull
    from rippleops_ingest.tenant_context import STORE_KEY

    def remember(approval: dict[str, Any]) -> None:
        # A ready-made source approves its own read tools the first time, as found; later changes are compared to this.
        update_connector(conn["id"], {"metadata": {"tool_approval": approval}}, org_id=org_id)

    docs, mark, calls = pull(conn, recipe, on_first_use=remember)
    # A good poll means the approved tools are as approved: a review that was pending is over.
    if (conn.get("metadata") or {}).get("tool_review"):
        update_connector(conn["id"], {"metadata": {"tool_review": {}}}, org_id=org_id)
    scope = str((conn.get("metadata") or {}).get("ingest_scope") or "selected")
    ingested = 0
    chunks = 0
    for d in docs:
        if not d.text.strip():
            continue
        result = ingest_event(
            IngestionEvent(
                tenant_id=(org_id or "demo"),
                connection_id=conn["id"],
                provider=recipe.kind,
                source_type=_RECIPE_SOURCE_TYPE.get(recipe.id, "record"),
                source_record_id=d.external_id,
                source_timestamp=d.version,
                scope=scope if scope in {"selected", "everything", "references"} else "selected",
                payload={"title": d.title, "text": d.text, "url": d.uri, **d.extra},
            )
        )
        if result.get("status") == "ok":
            ingested += 1
            chunks += int(result.get("chunks") or 0)
    # The next poll (by hand or on the schedule) starts from here, into the same graph as this one.
    meta_patch: dict[str, Any] = {"watermark": mark, "last_tools_called": calls}
    store_key = (STORE_KEY.get() or "").strip()
    if store_key:
        meta_patch["store_key"] = store_key
    update_connector(conn["id"], {"metadata": meta_patch}, org_id=org_id)
    return {"docs": ingested, "chunks": chunks, "tools_called": calls, "recipe": recipe.id}


def sync_connector(connector_id: str, org_id: str | None = None) -> dict[str, Any]:
    from uuid import uuid4

    from rippleops_ingest.control_plane import (
        STAGE_DISCOVERY,
        STAGE_RECONCILE,
        idempotency_key,
        record_stage_run,
        upsert_control_connector,
    )

    conn = get_connector(connector_id, org_id)
    if not conn:
        raise ValueError(f"connector not found: {connector_id}")

    org = (org_id or "").strip() or "demo"
    started = time.time()
    job_id = f"sync-{uuid4().hex[:12]}"
    provider = str(conn.get("kind") or (conn.get("metadata") or {}).get("template_id") or "mcp")
    upsert_control_connector(
        connector_id,
        org,
        provider,
        display_name=str(conn.get("name") or connector_id),
        status="syncing",
        config={"endpoint": conn.get("endpoint"), "mode": conn.get("mode")},
    )
    record_stage_run(
        job_id=job_id,
        org_id=org,
        stage=STAGE_DISCOVERY,
        status="running",
        idempotency_key=idempotency_key(org, connector_id, "*", "sync", STAGE_DISCOVERY),
        connector_id=connector_id,
        detail={"provider": provider},
    )

    update_connector(connector_id, {"status": "syncing", "last_error": None}, org_id=org_id)
    try:
        kind = conn.get("kind") or ""
        template = (conn.get("metadata") or {}).get("template_id")
        from rippleops_ingest.mcp_pull import recipe_for

        recipe = recipe_for(conn)
        if recipe is not None:
            stats = _sync_recipe(conn, recipe, org_id, job_id=job_id)
        elif kind == "filesystem" or template == "filesystem":
            record_stage_run(
                job_id=job_id,
                org_id=org,
                stage=STAGE_DISCOVERY,
                status="completed",
                idempotency_key=idempotency_key(org, connector_id, "*", "sync", STAGE_DISCOVERY),
                connector_id=connector_id,
                detail={"mode": "filesystem"},
            )
            stats = _sync_filesystem(conn, org_id, job_id=job_id)
        elif kind == "jira" or template == "jira":
            from rippleops_ingest.jira_sync import sync_jira

            stats = sync_jira(conn, org_id, job_id=job_id)
        elif kind == "confluence" or template == "confluence":
            from rippleops_ingest.confluence_sync import sync_confluence

            stats = sync_confluence(conn, org_id, job_id=job_id)
        elif kind == "slack" or template == "slack":
            from rippleops_ingest.slack_sync import sync_slack

            stats = sync_slack(conn, org_id, job_id=job_id)
        elif kind in ("gdrive", "google-drive") or template in ("gdrive", "google-drive"):
            from rippleops_ingest.drive_sync import sync_drive

            stats = sync_drive(conn, org_id, job_id=job_id)
        elif kind == "github" or template == "github":
            from rippleops_ingest.github_sync import sync_github

            stats = sync_github(conn, org_id, job_id=job_id)
        elif kind == "sharepoint" or template == "sharepoint":
            from rippleops_ingest.sharepoint_sync import sync_sharepoint

            stats = sync_sharepoint(conn, org_id, job_id=job_id)
        elif (conn.get("mode") or "") in ("inbound_push", "manual") and not (conn.get("endpoint") or "").strip():
            stats = {"docs": 0, "chunks": 0, "note": "inbound_push — use Push document or MCP push tools"}
            record_stage_run(
                job_id=job_id,
                org_id=org,
                stage=STAGE_RECONCILE,
                status="completed",
                idempotency_key=idempotency_key(org, connector_id, "*", "sync", STAGE_RECONCILE),
                connector_id=connector_id,
                detail=stats,
            )
        else:
            endpoint = (conn.get("endpoint") or "").strip()
            if not endpoint:
                raise ValueError("endpoint required to sync MCP resources")
            docs = asyncio.run(
                _read_resources(endpoint, _auth_headers(conn), str(conn.get("transport") or "streamable-http"))
            )
            record_stage_run(
                job_id=job_id,
                org_id=org,
                stage=STAGE_DISCOVERY,
                status="completed",
                idempotency_key=idempotency_key(org, connector_id, "*", "sync", STAGE_DISCOVERY),
                connector_id=connector_id,
                detail={"resources": len(docs)},
            )
            ingested = 0
            chunks = 0
            for doc in docs:
                result = ingest_text_document(
                    connector_id=conn["id"],
                    title=str(doc.get("title") or "MCP resource"),
                    text=str(doc.get("text") or ""),
                    metadata={"uri": doc.get("uri"), "source": "mcp_pull"},
                    org_id=org_id,
                    stage=True,
                )
                ingested += 1
                chunks += int(result.get("chunks") or 0)
            # Also record tool catalog as a knowledge doc when resources are empty.
            if not docs:
                caps = conn.get("capabilities") or {}
                tools = caps.get("tools") or []
                if tools:
                    catalog_text = "\n".join(
                        f"- {t.get('name')}: {t.get('description') or ''}" for t in tools if isinstance(t, dict)
                    )
                    result = ingest_text_document(
                        connector_id=conn["id"],
                        title=f"{conn.get('name') or conn['id']} MCP tools",
                        text=f"MCP tools available from {endpoint}:\n{catalog_text}",
                        metadata={"source": "mcp_tools_catalog"},
                        org_id=org_id,
                        stage=True,
                    )
                    ingested = 1
                    chunks = int(result.get("chunks") or 0)
            stats = {"docs": ingested, "chunks": chunks, "resources_seen": len(docs)}
            record_stage_run(
                job_id=job_id,
                org_id=org,
                stage=STAGE_RECONCILE,
                status="completed",
                idempotency_key=idempotency_key(org, connector_id, "*", "sync", STAGE_RECONCILE),
                connector_id=connector_id,
                detail=stats,
            )

        from rippleops_ingest.connectors import _now, bump_docs

        if int(stats.get("docs") or 0) > 0:
            bump_docs(connector_id, int(stats["docs"]), org_id=org_id)
        update_connector(
            connector_id,
            {"status": "ready", "last_sync_at": _now(), "last_error": None},
            org_id=org_id,
        )
        upsert_control_connector(
            connector_id, org, provider, display_name=str(conn.get("name") or connector_id), status="ready"
        )
        record_history(
            connector_id,
            {"status": "ok", "docs": int(stats.get("docs") or 0), "chunks": int(stats.get("chunks") or 0), "seconds": round(time.time() - started, 1), "job_id": job_id},
            org_id=org_id,
        )
        refreshed = get_connector(connector_id, org_id)
        return {
            "status": "ok",
            "connector_id": connector_id,
            "job_id": job_id,
            "sync": stats,
            "connector": refreshed,
        }
    except Exception as e:  # noqa: BLE001
        record_stage_run(
            job_id=job_id,
            org_id=org,
            stage=STAGE_RECONCILE,
            status="failed",
            idempotency_key=idempotency_key(org, connector_id, "*", "sync-fail", STAGE_RECONCILE),
            connector_id=connector_id,
            error=str(e),
        )
        review = {"tool_review": {"changed": e.changed, "removed": e.removed}} if isinstance(e, ToolsChanged) else {}
        update_connector(connector_id, {"status": "needs_review" if isinstance(e, (ToolsChanged, NotApproved)) else "needs_reauth" if isinstance(e, NeedsSignIn) else "error", "last_error": str(e), **({"metadata": review} if review else {})}, org_id=org_id)
        record_history(connector_id, {"status": "failed", "error": str(e), "seconds": round(time.time() - started, 1), "job_id": job_id}, org_id=org_id)
        raise


def corpus_connector_dir(org_id: str | None, connector_id: str) -> Path:
    corpus = Path(os.getenv("RIPPLEOPS_CORPUS_PATH", "./data/corpus"))
    org = (org_id or os.getenv("RIPPLEOPS_ORG_ID", "") or "demo").strip() or "demo"
    path = corpus / org / "connectors" / connector_id
    path.mkdir(parents=True, exist_ok=True)
    return path
