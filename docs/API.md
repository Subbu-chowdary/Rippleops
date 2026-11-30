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

## Slack and Microsoft Teams

People can ask RippleOps from chat and get the same cited, read-only answer. One workspace or team per deployment. Calls are verified with each platform's own signature, so they need no RippleOps sign-in, and they answer as the API key in `RIPPLEOPS_CHAT_KEY` (a key with the `chat` scope; its graph and agent decide what is used, and revoking it switches the chat apps off).

**Slack** (create a Slack app):
1. Slash command `/rippleops`, request URL `https://YOUR-HOST/v1/integrations/slack/commands`. The reply is private to the person who asked. Set `RIPPLEOPS_SLACK_SIGNING_SECRET` from the app's Basic Information page.
2. Optional @mentions: enable Event Subscriptions with request URL `https://YOUR-HOST/v1/integrations/slack/events`, subscribe to `app_mention`, add the `chat:write` scope, and set `RIPPLEOPS_SLACK_BOT_TOKEN`. Replies go in the thread.

**Teams** (create an Outgoing webhook in a team): callback URL `https://YOUR-HOST/v1/integrations/teams/webhook`. Copy the security token Teams shows into `RIPPLEOPS_TEAMS_SECURITY_TOKEN`. Teams waits only a few seconds, so a slow answer gets a short "try the console" reply.

Protections: Slack requests must carry a valid signature and a timestamp within 5 minutes (no replay); the slash command's reply URL must be Slack's own `https://hooks.slack.com` host (so a forged request cannot make the gateway call another address); bot messages and edits are ignored (no loops); redelivered events are answered once; Teams requests are checked with HMAC-SHA256 over the exact body. Nothing in chat can create or confirm a work order.

## Not covered

A Slack or Teams user is not mapped to a RippleOps user, so everyone in the workspace sees what the chat key sees; several workspaces per deployment; Teams bots using the Bot Framework (only the outgoing webhook is built); Slack interactive buttons; per-user permissions inside a graph (the key sees what its graph holds, like a member of the whole organisation), usage reporting per key beyond "last used", per-key quotas beyond the rate limit, streaming responses, an OpenAPI file, and Postgres-backed tests for key storage (they are skipped without `DATABASE_URL`).
