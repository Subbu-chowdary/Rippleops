"""HTTP client to RippleOps ingest / graph / gateway."""

from __future__ import annotations

import os
from typing import Any

import httpx


def _ingest() -> str:
    return os.getenv("INGEST_SERVICE_URL", "http://127.0.0.1:8084").rstrip("/")


def _graph() -> str:
    return os.getenv("GRAPH_SERVICE_URL", "http://127.0.0.1:8081").rstrip("/")


def _gateway() -> str:
    return os.getenv("GATEWAY_SERVICE_URL", os.getenv("GATEWAY_URL", "http://127.0.0.1:8080")).rstrip("/")


def _headers() -> dict[str, str]:
    h: dict[str, str] = {"Content-Type": "application/json"}
    api_key = os.getenv("RIPPLEOPS_API_KEY", "").strip()
    token = os.getenv("RIPPLEOPS_SERVICE_TOKEN", "").strip()
    org = os.getenv("RIPPLEOPS_ORG_ID", "").strip()
    if api_key:
        h["X-API-Key"] = api_key
    if token:
        h["X-RippleOps-Service-Token"] = token
    if org:
        h["X-RippleOps-Org"] = org
    return h


def list_connectors() -> dict[str, Any]:
    r = httpx.get(f"{_ingest()}/v1/connectors", headers=_headers(), timeout=30.0)
    r.raise_for_status()
    return r.json()


def register_connector(payload: dict[str, Any]) -> dict[str, Any]:
    r = httpx.post(f"{_ingest()}/v1/connectors", json=payload, headers=_headers(), timeout=30.0)
    r.raise_for_status()
    return r.json()


def ingest_document(payload: dict[str, Any]) -> dict[str, Any]:
    r = httpx.post(f"{_ingest()}/v1/connectors/documents", json=payload, headers=_headers(), timeout=120.0)
    r.raise_for_status()
    return r.json()


def run_corpus_ingest(job_id: str | None = None) -> dict[str, Any]:
    body: dict[str, Any] = {}
    if job_id:
        body["job_id"] = job_id
        body["temporal"] = True
    r = httpx.post(f"{_ingest()}/v1/workers/run", json=body, headers=_headers(), timeout=300.0)
    r.raise_for_status()
    return r.json()


def search_knowledge(query: str, top_k: int = 5) -> dict[str, Any]:
    # Prefer direct graph (no JWT) for service-to-service MCP.
    r = httpx.post(
        f"{_graph()}/v1/search",
        json={"query": query, "top_k": top_k},
        headers=_headers(),
        timeout=60.0,
    )
    r.raise_for_status()
    return r.json()


def get_schema() -> dict[str, Any]:
    r = httpx.get(f"{_graph()}/v1/schema", headers=_headers(), timeout=30.0)
    r.raise_for_status()
    return r.json()


def health() -> dict[str, Any]:
    out: dict[str, Any] = {"mcp": "ok"}
    for name, url in (("ingest", f"{_ingest()}/healthz"), ("graph", f"{_graph()}/healthz")):
        try:
            r = httpx.get(url, timeout=5.0)
            out[name] = r.json() if r.status_code < 300 else {"status": "error", "code": r.status_code}
        except Exception as e:  # noqa: BLE001
            out[name] = {"status": "unreachable", "error": str(e)}
    return out
