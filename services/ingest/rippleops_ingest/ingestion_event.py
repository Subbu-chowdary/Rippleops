"""The boundary between where records come from and the knowledge graph.

Whatever fetches records (an MCP server, a connector platform such as Nango or Airbyte, a webhook, a file watcher)
hands them over as ``IngestionEvent`` values. Everything after this point (reading text out of the record, extracting
entities, resolving them against the graph, writing) is the same for every source, and nothing here depends on which
platform produced the record. Replacing a platform means writing a new adapter that yields events, nothing else.

Three rules the boundary enforces:

- The original record is kept (``raw/<org>/<connection>/``) so it can be reprocessed when extraction improves.
- Credentials never pass through: a payload key that looks like one is rejected, not stored, logged or ingested.
- Evidence has a kind. A chat message is a *report* that someone said something; a ticket or document is a *record*.
  Typed relationships taken from a report carry ``evidence_kind: reported`` so nothing treats "Ravi said the seal is
  replaced" as proof that the work order was completed. Only a confirmed work order is that.
"""

from __future__ import annotations

import hashlib
import json
import os
import re
import time
from collections.abc import Callable
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

SCHEMA_VERSION = 1
OPERATIONS = {"upsert", "delete"}
SCOPES = {"selected", "everything", "references"}
MAX_PAYLOAD_BYTES = 2_000_000

# Source types whose content is what someone said, not a system of record.
REPORT_TYPES = {"message", "thread", "comment", "chat", "email", "note"}

_SECRET_KEY = re.compile(r"(token|secret|password|passwd|api[_-]?key|authorization|cookie|private[_-]?key|credential)", re.I)


class EventRejected(ValueError):
    """The event cannot be ingested; the message says why and never contains the rejected value."""


@dataclass
class IngestionEvent:
    tenant_id: str
    connection_id: str
    provider: str
    source_type: str
    source_record_id: str
    payload: dict[str, Any]
    operation: str = "upsert"
    source_timestamp: str = ""
    schema_version: int = SCHEMA_VERSION
    # How much of the record the connection takes: "selected" (the chosen objects and fields), "everything"
    # (all the granted scopes allow) or "references" (a link and metadata now, full content when a question needs it).
    scope: str = "selected"
    permissions: dict[str, Any] = field(default_factory=lambda: {"visibility": "organization"})
    graph_store_key: str = ""

    @property
    def evidence_kind(self) -> str:
        return "reported" if self.source_type.lower() in REPORT_TYPES else "recorded"

    def validate(self) -> None:
        for name in ("tenant_id", "connection_id", "provider", "source_type", "source_record_id"):
            if not str(getattr(self, name) or "").strip():
                raise EventRejected(f"{name} is required")
        if self.operation not in OPERATIONS:
            raise EventRejected(f"operation must be one of {sorted(OPERATIONS)}")
        if self.scope not in SCOPES:
            raise EventRejected(f"scope must be one of {sorted(SCOPES)}")
        if self.schema_version != SCHEMA_VERSION:
            raise EventRejected(f"schema_version {self.schema_version} is not supported (this service reads {SCHEMA_VERSION})")
        if not isinstance(self.payload, dict):
            raise EventRejected("payload must be an object")
        bad = find_secret_key(self.payload)
        if bad:
            raise EventRejected(f"payload holds a credential-like field ({bad}); credentials must stay with the connection service")
        if len(json.dumps(self.payload, default=str)) > MAX_PAYLOAD_BYTES:
            raise EventRejected("payload is too large")

    @property
    def doc_key(self) -> str:
        return f"{self.provider}:{self.source_type}:{self.source_record_id}"


def find_secret_key(value: Any, path: str = "") -> str | None:
    """The path of the first payload key that looks like a credential, or None."""
    if isinstance(value, dict):
        for k, v in value.items():
            here = f"{path}.{k}" if path else str(k)
            if _SECRET_KEY.search(str(k)) and not str(k).lower().endswith("_ref"):
                return here
            hit = find_secret_key(v, here)
            if hit:
                return hit
    elif isinstance(value, list):
        for i, v in enumerate(value):
            hit = find_secret_key(v, f"{path}[{i}]")
            if hit:
                return hit
    return None


# --- normalisers: a provider's record -> a title and readable text --------------------------------------------------

Normalizer = Callable[[IngestionEvent], tuple[str, str]]
_NORMALIZERS: dict[tuple[str, str], Normalizer] = {}


def normalizer(provider: str, source_type: str) -> Callable[[Normalizer], Normalizer]:
    def register(fn: Normalizer) -> Normalizer:
        _NORMALIZERS[(provider, source_type)] = fn
        return fn

    return register


def _line(label: str, value: Any) -> str:
    return f"{label}: {value}" if value not in (None, "", [], {}) else ""


@normalizer("slack", "message")
def _slack_message(e: IngestionEvent) -> tuple[str, str]:
    p = e.payload
    if not ({"channel_name", "channel_id", "user_name", "user_id"} & set(p)):
        return _generic(e)
    when = e.source_timestamp or str(p.get("ts") or "")
    text = "\n".join(x for x in [_line("Channel", p.get("channel_name") or p.get("channel_id")), _line("From", p.get("user_name") or p.get("user_id")), _line("At", when), "", str(p.get("text") or "")] if x is not None)
    return f"Slack {p.get('channel_name') or p.get('channel_id') or ''} {when}".strip(), text.strip()


@normalizer("jira", "issue")
def _jira_issue(e: IngestionEvent) -> tuple[str, str]:
    p = e.payload
    if not ({"summary", "key"} & set(p)):
        return _generic(e)
    key = str(p.get("key") or e.source_record_id)
    body = "\n".join(x for x in [f"{key}: {p.get('summary') or ''}", _line("Status", p.get("status")), _line("Assignee", p.get("assignee")), str(p.get("description") or "")] if x)
    return f"{key} {p.get('summary') or ''}".strip(), body


_BODY_KEYS = ("text", "body", "description", "content")


def _generic(e: IngestionEvent) -> tuple[str, str]:
    """Any other record: simple fields as "name: value", then its body fields (text, description...) as they are."""
    p = e.payload
    title = str(p.get("title") or p.get("name") or p.get("subject") or p.get("key") or e.source_record_id)
    body = [str(p[k]) for k in _BODY_KEYS if isinstance(p.get(k), str) and p[k].strip()]
    long_fields = [str(v) for k, v in p.items() if isinstance(v, str) and len(v) > 80 and k not in {"title", "name", *_BODY_KEYS}]
    skip = {"title", *_BODY_KEYS}
    simple = [f"{k}: {v}" for k, v in p.items() if k not in skip and isinstance(v, (str, int, float, bool)) and not (isinstance(v, str) and len(v) > 80)]
    return title, "\n".join(simple + [""] + body + long_fields).strip()


def render(event: IngestionEvent) -> tuple[str, str]:
    """(title, text) for the record. In "references" scope only the metadata and a link are kept."""
    fn = _NORMALIZERS.get((event.provider, event.source_type), _generic)
    title, text = fn(event)
    if event.scope == "references":
        keep = {k: v for k, v in event.payload.items() if isinstance(v, (str, int, float, bool)) and not (isinstance(v, str) and len(v) > 200)}
        link = str(event.payload.get("url") or event.payload.get("permalink") or event.payload.get("html_url") or "")
        text = "\n".join([f"{k}: {v}" for k, v in keep.items() if k != "text"] + ([f"Open in {event.provider}: {link}"] if link else []))
        text = text or f"{event.provider} {event.source_type} {event.source_record_id}"
    return title, text


# --- raw store ------------------------------------------------------------------------------------------------------


def raw_root() -> Path:
    return Path(os.getenv("RIPPLEOPS_RAW_PATH", "./data/raw"))


def _safe(s: str) -> str:
    return re.sub(r"[^a-zA-Z0-9._-]+", "-", s).strip("-")[:80] or "x"


def store_raw(event: IngestionEvent) -> Path:
    """Keep the record exactly as it arrived, one file per record and version, so it can be reprocessed later."""
    digest = hashlib.sha1(json.dumps(event.payload, sort_keys=True, default=str).encode()).hexdigest()[:10]
    d = raw_root() / _safe(event.tenant_id) / _safe(event.connection_id)
    d.mkdir(parents=True, exist_ok=True)
    path = d / f"{_safe(event.doc_key)}@{digest}.json"
    if not path.exists():
        body = {"provider": event.provider, "source_type": event.source_type, "source_record_id": event.source_record_id, "source_timestamp": event.source_timestamp, "stored_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()), "scope": event.scope, "payload": event.payload}
        path.write_text(json.dumps(body, indent=2, default=str), encoding="utf-8")
    return path


# --- ingest ---------------------------------------------------------------------------------------------------------


def ingest_event(event: IngestionEvent, *, ingest: Callable[..., dict[str, Any]] | None = None) -> dict[str, Any]:
    """Validate, keep the original, turn the record into text and send it through the one ingestion pipeline."""
    event.validate()
    raw = store_raw(event)
    if event.operation == "delete":
        # The graph has no delete yet; say so instead of pretending. The tombstone is in the raw store for the day it does.
        tomb = raw.with_name(raw.name.replace(".json", ".deleted.json"))
        tomb.write_text(json.dumps({"deleted_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()), "doc_key": event.doc_key}), encoding="utf-8")
        return {"status": "recorded", "operation": "delete", "note": "the graph keeps what it learned; the deletion is recorded", "raw": str(raw)}
    title, text = render(event)
    if not text.strip():
        return {"status": "skipped", "reason": "nothing readable in the record", "raw": str(raw)}
    if ingest is None:
        from rippleops_ingest.document_ingest import ingest_text_document as ingest
    digest = hashlib.sha1(event.doc_key.encode()).hexdigest()[:16]
    result = ingest(
        connector_id=event.connection_id,
        title=title,
        text=text,
        doc_id=f"doc-{_safe(event.connection_id)}-{digest}",
        content_type="txt",
        metadata={
            "source": event.provider,
            "source_type": event.source_type,
            "external_id": event.source_record_id,
            "source_version": event.source_timestamp or "1",
            "evidence_kind": event.evidence_kind,
            "ingest_scope": event.scope,
            "principals": event.permissions.get("principals") if isinstance(event.permissions.get("principals"), list) else None,
        },
        org_id=event.tenant_id,
        stage=False,
    )
    return {**result, "raw": str(raw), "evidence_kind": event.evidence_kind}
