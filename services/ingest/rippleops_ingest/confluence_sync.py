"""Confluence Cloud delta sync: CQL on last-modified watermark -> pages -> indexed documents.

Same Atlassian account as Jira: base_url (https://<site>.atlassian.net), email and an API token. Pages are
fetched with their storage-format body, reduced to plain text and indexed with a link back to the page.
"""

from __future__ import annotations

import os
import re
from datetime import datetime, timezone
from html.parser import HTMLParser
from typing import Any, Callable
from urllib.parse import urlparse

import httpx

from rippleops_ingest.control_plane import (
    STAGE_DISCOVERY,
    STAGE_FETCH,
    STAGE_RECONCILE,
    idempotency_key,
    record_stage_run,
    set_cursor,
    upsert_source_object,
)
from rippleops_ingest.document_ingest import ingest_text_document
from rippleops_ingest.jira_sync import _auth_header
from rippleops_ingest.logging_setup import get_logger

log = get_logger("ingest.confluence")

_SPACE_RE = re.compile(r"^[A-Za-z0-9_~-]{1,64}$")
MAX_TEXT = 200_000
PAGE_LIMIT = 50


def _resolve_token(meta: dict[str, Any]) -> str:
    if tok := (meta.get("api_token") or "").strip():
        return tok
    ref = (meta.get("secret_ref") or meta.get("api_token_ref") or "").strip()
    env = os.getenv("CONFLUENCE_API_TOKEN", "").strip() or os.getenv("JIRA_API_TOKEN", "").strip()
    if not ref:
        return env
    return os.getenv(f"RIPPLEOPS_SECRET_{ref}", "").strip() or os.getenv(ref, "").strip() or env


def build_cql(space: str, watermark: str | None) -> str:
    """CQL for pages in a space changed since the watermark (RFC 3339). Without one, the last 30 days."""
    parts = ["type = page"]
    if space:
        if not _SPACE_RE.match(space):
            raise ValueError("confluence space must be letters, digits, '_', '~' or '-'")
        parts.append(f'space = "{space}"')
    if watermark:
        try:
            dt = datetime.fromisoformat(watermark.replace("Z", "+00:00")).astimezone(timezone.utc)
            parts.append(f'lastmodified >= "{dt.strftime("%Y-%m-%d %H:%M")}"')
        except ValueError:
            parts.append('lastmodified >= "now(-30d)"')
    else:
        parts.append('lastmodified >= "now(-30d)"')
    return " AND ".join(parts) + " order by lastmodified asc"


_BLOCK = {"p", "div", "br", "li", "tr", "h1", "h2", "h3", "h4", "h5", "h6", "ul", "ol", "table", "pre", "blockquote"}
_SKIP = {"script", "style"}


class _Text(HTMLParser):
    def __init__(self) -> None:
        super().__init__(convert_charrefs=True)
        self.out: list[str] = []
        self._skip = 0

    def handle_starttag(self, tag: str, attrs: list) -> None:
        if tag in _SKIP:
            self._skip += 1
        elif tag in _BLOCK:
            self.out.append("\n")
        elif tag in ("td", "th"):
            self.out.append(" | ")

    def handle_endtag(self, tag: str) -> None:
        if tag in _SKIP and self._skip:
            self._skip -= 1
        elif tag in _BLOCK:
            self.out.append("\n")

    def handle_data(self, data: str) -> None:
        if not self._skip:
            self.out.append(data)


def storage_to_text(html: str) -> str:
    """Plain text from Confluence storage format. Macros keep their inner text; scripts and styles are dropped."""
    p = _Text()
    p.feed(html or "")
    p.close()
    text = "".join(p.out)
    text = re.sub(r"[ \t]+\n", "\n", text)
    text = re.sub(r"\n{3,}", "\n\n", text)
    return text.strip()[:MAX_TEXT]


def page_to_text(page: dict[str, Any]) -> tuple[str, str]:
    title = str(page.get("title") or "").strip() or f"Page {page.get('id')}"
    body = ((page.get("body") or {}).get("storage") or {}).get("value") or ""
    lines = [f"# {title}", ""]
    if (space := (page.get("space") or {}).get("name")):
        lines.append(f"Space: {space}")
    if (when := (page.get("version") or {}).get("when")):
        lines.append(f"Updated: {when}")
    lines += ["", storage_to_text(body)]
    return title, "\n".join(lines).strip()


def _page_url(base: str, page: dict[str, Any]) -> str:
    webui = (page.get("_links") or {}).get("webui") or f"/pages/viewpage.action?pageId={page.get('id')}"
    return f"{base.rstrip('/')}/wiki{webui}" if not webui.startswith("http") else webui


def _client(base_url: str, email: str, token: str) -> httpx.Client:
    return httpx.Client(
        base_url=base_url.rstrip("/"),
        headers={"Authorization": _auth_header(email, token), "Accept": "application/json"},
        timeout=60.0,
    )


def sync_confluence(
    conn: dict[str, Any],
    org_id: str | None,
    *,
    job_id: str = "",
    client_factory: Callable[[str, str, str], httpx.Client] = _client,
) -> dict[str, Any]:
    meta = dict(conn.get("metadata") or {})
    base = (meta.get("base_url") or conn.get("endpoint") or "").strip()
    email = (meta.get("email") or "").strip()
    space = (meta.get("space") or meta.get("project") or "").strip()
    token = _resolve_token(meta)
    if not base or not email or not token:
        raise ValueError("confluence requires metadata.base_url, metadata.email, and api_token/secret_ref")
    if urlparse(base).scheme not in ("https", "http"):
        raise ValueError("confluence base_url must start with https://")

    org = (org_id or "").strip() or "demo"
    connector_id = conn["id"]
    watermark = (meta.get("cursor_token") or "").strip() or None
    cql = build_cql(space, watermark)

    with client_factory(base, email, token) as client:
        r = client.get(
            "/wiki/rest/api/content/search",
            params={"cql": cql, "limit": PAGE_LIMIT, "expand": "body.storage,version,space"},
        )
        r.raise_for_status()
        pages = (r.json() or {}).get("results") or []
        if job_id:
            record_stage_run(
                job_id=job_id, org_id=org, stage=STAGE_DISCOVERY, status="completed",
                idempotency_key=idempotency_key(org, connector_id, "*", "confluence-sync", STAGE_DISCOVERY),
                connector_id=connector_id, detail={"cql": cql, "pages": len(pages)},
            )

        ingested = chunks = 0
        max_updated = watermark
        for page in pages:
            pid = str(page.get("id") or "")
            if not pid:
                continue
            updated = str((page.get("version") or {}).get("when") or "")
            if updated and (not max_updated or updated > max_updated):
                max_updated = updated
            uri = _page_url(base, page)
            upsert_source_object(
                org_id=org, connector_id=connector_id, external_id=pid, source_version=updated, uri=uri,
                mime_type="application/vnd.atlassian.confluence.page+html",
                metadata={"space": (page.get("space") or {}).get("key"), "title": page.get("title")},
            )
            title, text = page_to_text(page)
            result = ingest_text_document(
                connector_id=connector_id, title=title, text=text, content_type="md",
                metadata={"source": "confluence", "external_id": pid, "source_version": updated, "uri": uri},
                org_id=org_id, stage=True,
            )
            ingested += 1
            chunks += int(result.get("chunks") or 0)
            if job_id:
                record_stage_run(
                    job_id=job_id, org_id=org, stage=STAGE_FETCH, status="completed",
                    idempotency_key=idempotency_key(org, connector_id, pid, updated, STAGE_FETCH),
                    connector_id=connector_id, external_id=pid, source_version=updated,
                    detail={"chunks": result.get("chunks")},
                )

        if max_updated and max_updated != watermark:
            set_cursor(connector_id, token=max_updated, watermark=max_updated)
            from rippleops_ingest.connectors import update_connector

            update_connector(connector_id, {"metadata": {**meta, "cursor_token": max_updated}}, org_id=org_id)

        stats = {"docs": ingested, "chunks": chunks, "pages": len(pages), "cql": cql, "cursor": max_updated}
        if job_id:
            record_stage_run(
                job_id=job_id, org_id=org, stage=STAGE_RECONCILE, status="completed",
                idempotency_key=idempotency_key(org, connector_id, "*", "confluence-sync", STAGE_RECONCILE),
                connector_id=connector_id, detail=stats,
            )
        return stats
