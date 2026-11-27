"""MCP server: connect apps and ingest their data into RippleOps."""

from __future__ import annotations

import json
import os
from typing import Any

from mcp.server.fastmcp import FastMCP

from rippleops_mcp import connectors
from rippleops_mcp import client as ro

mcp = FastMCP("RippleOps")


@mcp.tool()
def rippleops_health() -> str:
    """Check MCP + ingest + graph service health."""
    return json.dumps(ro.health(), indent=2)


@mcp.tool()
def rippleops_list_connectors() -> str:
    """List registered app connectors (Jira, Slack, CMMS, custom, …)."""
    return json.dumps({"connectors": connectors.list_connectors()}, indent=2)


@mcp.tool()
def rippleops_register_connector(
    app_id: str,
    name: str,
    kind: str = "custom",
    description: str = "",
) -> str:
    """Register or update an app connector so its data can be ingested.

    kind: custom | jira | slack | notion | confluence | cmms | sharepoint | gdrive | webhook | sap
    """
    conn = connectors.register_connector(
        app_id=app_id,
        name=name,
        kind=kind,
        description=description,
    )
    return json.dumps({"status": "ok", "connector": conn}, indent=2)


@mcp.tool()
def rippleops_ingest_document(
    connector_id: str,
    title: str,
    text: str,
    language: str = "en",
    content_type: str = "txt",
    doc_id: str = "",
) -> str:
    """Ingest one document from a connected app into the knowledge graph.

    Stages under data/corpus/connectors/<app>/ and runs embed→extract→ontology→graph.
    Auto-registers the connector if missing.
    """
    if not connectors.get_connector(connector_id):
        connectors.register_connector(app_id=connector_id, name=connector_id, kind="custom")
    payload: dict[str, Any] = {
        "connector_id": connector_id,
        "title": title,
        "text": text,
        "language": language,
        "content_type": content_type,
        "stage": True,
    }
    if doc_id:
        payload["doc_id"] = doc_id
    result = ro.ingest_document(payload)
    connectors.bump_docs(connector_id, 1)
    return json.dumps(result, indent=2)


@mcp.tool()
def rippleops_ingest_records(
    connector_id: str,
    records_json: str,
    title: str = "Imported records",
) -> str:
    """Ingest a JSON array/object of app records (tickets, SOPs, inventory rows) as one document."""
    try:
        data = json.loads(records_json)
    except json.JSONDecodeError as e:
        return json.dumps({"error": f"invalid JSON: {e}"})
    text = json.dumps(data, indent=2) if not isinstance(data, str) else data
    if not connectors.get_connector(connector_id):
        connectors.register_connector(app_id=connector_id, name=connector_id, kind="custom")
    result = ro.ingest_document(
        {
            "connector_id": connector_id,
            "title": title,
            "text": text,
            "content_type": "json",
            "stage": True,
            "metadata": {"source": "mcp_records"},
        }
    )
    connectors.bump_docs(connector_id, 1)
    return json.dumps(result, indent=2)


@mcp.tool()
def rippleops_run_ingest(job_id: str = "") -> str:
    """Run the full corpus ingest pipeline (data→llm→ontology→semantics→graph), including staged connector docs."""
    result = ro.run_corpus_ingest(job_id or None)
    return json.dumps(result, indent=2)


@mcp.tool()
def rippleops_search(query: str, top_k: int = 5) -> str:
    """Hybrid search over the plant knowledge graph (chunks + graph expansion)."""
    bundle = ro.search_knowledge(query, top_k=top_k)
    return json.dumps(bundle, indent=2)


@mcp.tool()
def rippleops_schema() -> str:
    """Return graph schema summary (node/edge counts, backend)."""
    return json.dumps(ro.get_schema(), indent=2)


def main() -> None:
    mode = os.getenv("MCP_MODE", "stdio").lower()
    if mode in ("sse", "http", "streamable-http"):
        # Remote MCP for connecting apps / automation hosts.
        host = os.getenv("MCP_HTTP_HOST", "0.0.0.0")
        port = int(os.getenv("MCP_HTTP_PORT", "8086"))
        if hasattr(mcp, "settings"):
            mcp.settings.host = host
            mcp.settings.port = port
        transport = "streamable-http" if mode == "streamable-http" else "sse"
        mcp.run(transport=transport)
    else:
        mcp.run(transport="stdio")


if __name__ == "__main__":
    main()
