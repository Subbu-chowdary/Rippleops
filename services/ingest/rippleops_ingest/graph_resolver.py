"""Map an extracted code to the id the graph already uses, so new documents join existing entities."""

from __future__ import annotations

import os
from typing import Any

import httpx

from rippleops_ingest.rules_extract import Resolver

# Only kinds that carry a stable code are looked up; names (people, faults, lines) use the shared slug ids.
_LOOKUP_KINDS = {"Part", "Machine", "Bin", "Ticket"}


def make_graph_resolver(api: str, headers: dict[str, str], timeout: float = 2.0) -> Resolver | None:
    """A resolver for one ingest run. Answers are cached; any error means "not known" and the default id is used.

    RIPPLEOPS_EXTRACT_RESOLVE=off turns lookups off (extracted ids are used as they are).
    """
    if os.getenv("RIPPLEOPS_EXTRACT_RESOLVE", "on").strip().lower() in {"off", "0", "false", "no"}:
        return None
    cache: dict[tuple[str, str], str | None] = {}
    client = httpx.Client(timeout=timeout)

    def resolve(kind: str, code: str) -> str | None:
        if kind not in _LOOKUP_KINDS or not code:
            return None
        key = (kind, code.upper())
        if key in cache:
            return cache[key]
        found: str | None = None
        try:
            r = client.get(f"{api.rstrip('/')}/v1/graph/entity", params={"id": code}, headers=headers)
            if r.status_code == 200:
                node: dict[str, Any] = (r.json() or {}).get("node") or {}
                if kind in (node.get("labels") or []):
                    found = str(node.get("id") or "") or None
        except (httpx.HTTPError, ValueError):
            found = None
        cache[key] = found
        return found

    return resolve
