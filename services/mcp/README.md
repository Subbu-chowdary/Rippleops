# RippleOps MCP

Model Context Protocol server for **connecting apps** and **ingesting their data** into the RippleOps knowledge graph.

## Tools

| Tool | Purpose |
|---|---|
| `rippleops_register_connector` | Register Jira / Slack / CMMS / custom app |
| `rippleops_list_connectors` | List connected apps |
| `rippleops_ingest_document` | Push one doc → embed → ontology → graph |
| `rippleops_ingest_records` | Push JSON records from an app |
| `rippleops_run_ingest` | Full corpus pipeline (includes staged connector files) |
| `rippleops_search` | Hybrid search over the plant graph |
| `rippleops_schema` | Graph schema summary |
| `rippleops_health` | MCP + ingest + graph health |

## Cursor / Claude Desktop (stdio)

Add to MCP config:

```json
{
  "mcpServers": {
    "rippleops": {
      "command": "python",
      "args": ["-m", "rippleops_mcp"],
      "cwd": "/absolute/path/to/Rippleops/services/mcp",
      "env": {
        "GRAPH_SERVICE_URL": "http://127.0.0.1:8081",
        "INGEST_SERVICE_URL": "http://127.0.0.1:8084",
        "RIPPLEOPS_SERVICE_TOKEN": "rippleops-svc-dev",
        "RIPPLEOPS_API_KEY": "rippleops-dev-key",
        "RIPPLEOPS_CONNECTORS_PATH": "/absolute/path/to/Rippleops/data/connectors",
        "MCP_MODE": "stdio"
      }
    }
  }
}
```

Repo helper: [`.cursor/mcp.rippleops.json.example`](../../.cursor/mcp.rippleops.json.example).

## Remote SSE (compose)

```bash
MCP_MODE=sse MCP_HTTP_PORT=8086 python -m rippleops_mcp
# or: docker compose up mcp
```

## HTTP (same ingest APIs, no MCP client required)

```bash
# register
curl -s -X POST http://127.0.0.1:8084/v1/connectors \
  -H 'Content-Type: application/json' \
  -d '{"app_id":"jira","name":"Jira","kind":"jira"}'

# ingest
curl -s -X POST http://127.0.0.1:8084/v1/connectors/documents \
  -H 'Content-Type: application/json' \
  -d '{"connector_id":"jira","title":"MT-2001","text":"LINE3 seal fix"}'
```

Gateway aliases: `/v1/connectors`, `/api/connectors` (when stack is up).
