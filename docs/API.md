# Public API and MCP

Other systems and AI tools can read from RippleOps with a per-client key. Keys are made by organisation admins on the **API keys** page. A key belongs to one organisation, one graph and optionally one published agent, and holds some of three scopes: `search`, `chat`, `mcp`.

**Keys can only read.** Nothing here proposes, confirms or records anything, so there is no path from a key to a change in another system. Writes need a person to confirm, which an API call cannot give.

Base URL: your console's address, then `/v1/public`. Send the key as `Authorization: Bearer rop_...` (or `X-API-Key: rop_...`). The key is shown once when created; only a hash is stored.

| Call | Scope | Body | Returns |
|---|---|---|---|
| `GET /v1/public/whoami` | any | none | the key's graph, scopes and agent |
| `POST /v1/public/search` | `search` | `{"query": "...", "limit": 5}` (query up to 500 characters, limit 1 to 10) | cited excerpts and the graph path |
| `POST /v1/public/chat` | `chat` | `{"text": "...", "language": "en-IN"}` (text up to 2000 characters) | the assistant's grounded answer with sources; follows the key's agent if it has one |
| `POST /v1/public/mcp` | `mcp` | JSON-RPC 2.0 | Model Context Protocol server (see below) |

Errors: `401` missing, invalid or revoked key; `403` the key lacks the scope; `409` the key's agent is no longer published; `429` too many requests (`Retry-After` is set; default 60 per minute, burst 30 per key, tune with `RIPPLEOPS_RATE_APIKEY_PER_MIN` and `_BURST`); `503` the key service is down (the API fails closed).

## MCP

`POST /v1/public/mcp` speaks MCP over HTTP (protocol 2025-03-26, JSON responses, no streaming; `GET` returns 405). Methods: `initialize`, `ping`, `tools/list`, `tools/call`, and the `notifications/*` messages. Tools:

- `search_knowledge(query, limit?)`: cited excerpts.
- `check_inventory(part_code)`: quantity and bin.
- `ask(question, language?)`: a grounded answer from the assistant, or from the key's agent.

A key with an agent only gets the read tools that agent was given. Tools that change data (`propose_action`, `confirm_and_execute`, `capture_fix`) are never listed and are refused if called.

Client configuration (Claude Desktop, Cursor and similar):

```json
{ "mcpServers": { "rippleops": { "url": "https://YOUR-HOST/v1/public/mcp", "headers": { "Authorization": "Bearer rop_..." } } } }
```

## How it is protected

- The tenant (organisation, store, graph) comes from the key. Headers a client sends for these are ignored.
- Requests to the services are rebuilt from validated fields; nothing the client sends is forwarded as it is.
- Chat is read-only by construction: the voice service restricts the agent's policy to read tools for every public request (`X-RippleOps-Read-Only`), and a test shows a write is refused with no service touched.
- A key works only on `/v1/public/`. On the normal console routes it is rejected.
- Revoking a key takes effect within about 10 seconds (the gateway caches answers that long). Keys for a deleted graph, or whose agent was unpublished, stop working.
- Keys can only be made for an agent on the default graph for now.

## Not covered

Per-user permissions inside a graph (the key sees what its graph holds, like a member of the whole organisation), usage reporting per key beyond "last used", per-key quotas beyond the rate limit, streaming responses, an OpenAPI file, and Postgres-backed tests for key storage (they are skipped without `DATABASE_URL`).
