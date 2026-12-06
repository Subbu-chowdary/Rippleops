# RippleOps architecture

RippleOps is a voice-first knowledge and decision platform for plant maintenance teams. People ask questions by voice or text in English, Hindi or Telugu. Answers come from the organisation's own knowledge graph (in Relate) with their sources cited. Anything that changes a system, such as a work order, is proposed, read back and only done after a person confirms.

The picture: [`diagrams/rippleops-platform.svg`](diagrams/rippleops-platform.svg). Older deep dives: [`PRODUCTION_ARCHITECTURE.md`](PRODUCTION_ARCHITECTURE.md), [`TENANCY.md`](TENANCY.md), [`CAPACITY.md`](CAPACITY.md). What is missing: [`AUDIT.md`](AUDIT.md) and [`PLATFORM_PARITY.md`](PLATFORM_PARITY.md).

## The layers

```
 Browser (React console)            nginx image serves it and proxies /api to the gateway
        |
 Gateway (Go, :8080)                edge auth, tenant and graph resolution, CORS, routing
        |
 +------+--------+-----------+------------+-----------+
 Voice (Go :8083)  Graph (Go :8081)  Actions (Go :8082)  Auth (Go :8085)  Ingest (Python :8084)
 turns, Live       owns the Relate    propose/confirm     users, orgs,      connectors, parse,
 bridge, agents    stores; search     work orders         graphs, agents,   chunk, embed, extract
        |                |                |               runs, queue            |
        +----------------+----------------+---------------+----------------------+
                         Postgres (control plane)     Relate (one store per organisation and graph)
        Gemini: Live (voice), text model (intent, speak, slots), embeddings
```

| Service | Language, port | Owns | Talks to |
|---|---|---|---|
| `apps/web` | React 18, Vite, Tailwind v4 | The console | Gateway only |
| `services/gateway` | Go, 8080 | Edge security, tenant and graph resolution, routing | Every service |
| `services/graph` | Go, 8081 | **Every Relate store** (the only writer). Search, lineage, overview, claims, inventory | Relate (cgo) |
| `services/voice` | Go, 8083 | Typed turns, the Gemini Live bridge, agent enforcement | Graph, Actions, Auth, Gemini |
| `services/actions` | Go, 8082 | Proposals and confirmed work orders (exactly once) | Graph |
| `services/auth` | Go, 8085 | Users, organisations, invites, JWTs, graphs and members, agents, run history, ingest control plane | Postgres |
| `services/ingest` | Python, 8084 | Connectors, parsing, chunking, embeddings, claim extraction, relevance gate | Graph, Auth |
| `services/mcp` | Python, 8086 | MCP server so other tools can register apps and push documents | Ingest |
| `packages/rust/rippleops-fast` | Rust, 8087 | Optional fast intent and ranking path | Voice, Graph |
| `packages/go/*` | Go | Shared rules: `authz` (JWT, headers, graph access), `safe` (tenant rail), `agentpolicy`, `connector`, `trace`, `otelx` | |

Data stores: **Postgres** holds the control plane (tables listed in `services/auth/migrations` and `store.go`). **Relate** holds knowledge, one directory per store (`data/rippleops-store/{store key}`). **Files** hold the corpus (`data/corpus`) and proposals (`data/proposals/{org}`). **The browser** holds conversation history and the selected graph and agent (localStorage).

## What the graph holds

Entities: Plant, Line, Machine, Component, Fault, Ticket, Fix, Step, Part, Bin, Person, WorkOrder, ActionEvent, Document, and Chunks (text with a 768-dimension embedding). Relationships such as `ON_LINE`, `REPORTED_ON`, `RESOLVED_BY`, `USES_PART`, `STOCKED_IN`, and `MENTIONS`/`FROM` from chunks to entities and documents. **Claims** are facts with a source; two claims that disagree are linked by `CONTRADICTS` and both stay live until a person resolves them. Search is hybrid: vector similarity, full text, and a walk through the graph.

Relate rules that shape the code: one writer per store (hence one Go service owns them all); the `.cypherlite.lock` and `.writer` files must be kept; a store cannot be opened inside another store's directory (so graphs are sibling directories); the native library is fetched by `scripts/fetch-relate-ffi.sh` and tests that need it use `-tags relate`.

## How a request travels

**A typed question.** Browser to gateway. The gateway checks an API key or a signed-in token, resolves the organisation and store from the token (never from the client), and sends `X-RippleOps-Org`, `X-RippleOps-Store-Key` and `X-RippleOps-User` onward. Voice resolves the intent (fast path, rules, then a model if the phrase is ambiguous), calls the tool for it (graph search, inventory, propose), and writes the reply from a template, or through Gemini when an agent has instructions. Citations and a measured trace come back with it. The turn is recorded to the agent run history in the background.

**A spoken question (Gemini Live).** The browser streams 16 kHz microphone audio over a WebSocket (credentials travel as subprotocols because browsers cannot set headers on WebSockets). The gateway turns them into headers and proxies to the Voice bridge, which opens a Gemini Live session, relays audio both ways, and runs the model's tool calls through the same code as typed turns. Interrupting (barge-in) stops playback at once. Transcripts can arrive late and are attached to the right turn.

**A work order.** Propose (a preview and a read-back, no side effect), then confirm. Confirm reserves the proposal atomically, checks the graph for unresolved conflicts on that machine (and refuses while any exist), writes the work order with an idempotency key derived from the proposal id, and records an `ActionEvent`. In a Live session the confirm is held until the person presses the console button. An agent needs the work-order tool both to propose and to confirm.

**Ingest.** A connector fetches documents. Python parses, chunks, embeds and extracts claims, drops content that is not relevant, then posts a batch to the graph with the internal service token. Work is tracked in Postgres stage tables so it can retry and dead-letter. The target graph travels as the request's store key.

No language model is needed to build the graph:

| Step | How | Setting |
|---|---|---|
| Parse | Text, Markdown, CSV, JSON, HTML (tags stripped), PDF (`pypdf`), Word (`python-docx`), Excel (`openpyxl`); pure Python, 20 MB cap, a damaged file is skipped | — |
| Extract | Rules (`rules_extract.py`): part, machine, ticket and bin codes, lines, faults, people named in a role, e-mails and @handles. Typed relationships only where the text says how things relate (a ticket's entry: REPORTED_ON, OF_TYPE, HANDLED_BY, USES_PART; a sentence: STOCKED_IN with quantity, ON_LINE, OWNED_BY). Things that only appear together are not linked | `RIPPLEOPS_EXTRACT_MODE=rules` (default), `llm` or `auto`; extra code prefixes in `RIPPLEOPS_EXTRACT_PART_PREFIXES` and `RIPPLEOPS_EXTRACT_MACHINE_PREFIXES` |
| Resolve | Each code is looked up in the graph (`/v1/graph/entity`) so a new document joins the part or machine that already exists | `RIPPLEOPS_EXTRACT_RESOLVE=off` to skip |
| Relevance | Chunks without plant keywords are dropped unless they mention an entity | `RIPPLEOPS_RELEVANCE_GATE=off` keeps every chunk |
| Embed | `local`: a multilingual model on this machine (fastembed, ONNX on CPU; `paraphrase-multilingual-MiniLM-L12-v2`, 384 numbers padded with zeros to the store's 768, which leaves cosine unchanged). Questions are embedded by the same model through ingest's internal `/v1/embed`, so search matches meaning, not only words. `mock` is a word hash; `gemini` uses the API | `RIPPLEOPS_EMBEDDING_MODE=local` on **both** ingest and graph; `pip install -r services/ingest/requirements-local-embed.txt`; `RIPPLEOPS_LOCAL_EMBED_MODEL` to change the model (then re-ingest) |

Measured on the development Mac (Apple silicon, CPU only): first load about 10 s including a one-time 220 MB download, then about 6 ms per question. "The pump is making a grinding sound" scores 0.42 against "bearing noise on the drive end" and −0.02 against "canteen menu"; Telugu written in Latin letters lands near the same text (0.43 against 0.07). Vectors from different models are never compared: the memory store scores them 0.

**Polling MCP servers** (`mcp_pull.py`, `poller.py`). RippleOps acts as an MCP client: it starts or connects to a source's MCP server, calls its read tools, and ingests what comes back like any other document.

| Source | Server | Runs as | Tools RippleOps may call |
|---|---|---|---|
| Slack | korotovsky/slack-mcp-server 1.3.0 | `npx`, stdio | `channels_list`, `conversations_history`, `conversations_replies` |
| Jira | sooperset/mcp-atlassian | `uvx`, stdio | `jira_search`, `jira_get_issue` |
| Confluence | sooperset/mcp-atlassian | `uvx`, stdio | `confluence_search`, `confluence_get_page` |
| GitHub | github/github-mcp-server, hosted | HTTPS | `list_issues`, `get_issue`, `search_issues` |
| Any other | the server's URL | HTTPS | one tool named as a read (`list_`, `get_`, `search_`, `read_`, `fetch_`, `query_` …) with no write verb |

- The command, arguments and tool list are fixed in code per source. Nothing in a connector's settings can change what runs, and a poll can never call a tool that writes.
- A stdio server gets a minimal environment plus only the settings its recipe maps (for example the Slack token). Token settings are redacted whenever a connector leaves the service.
- Each poll starts from where the last stopped (a watermark kept on the connector) and writes to the graph the first manual sync used. `store_key`, `watermark` and `last_tools_called` can only be set by the service.
- Scheduled polling is off unless `RIPPLEOPS_CONNECTOR_POLL=on`, and then only for connectors with `poll_minutes` set (5 or more) that have been synced by hand once. A failure waits twice as long before the next try, up to six hours. Every stdio poll starts a Node or Python process, so keep intervals long on small machines.
- Tested against a stand-in server over real stdio (`tests/fixtures/fake_slack_mcp.py`). The real Slack, Atlassian and GitHub servers have not been run against live accounts yet, so their tool argument shapes are taken from their documentation.

**Graphs.** An organisation owns its default graph (the original store) and others as sibling directories `{org key}--{graph id}`. The browser names a graph in a header. The gateway asks Auth whether this user may open it and with what role, then swaps the store key. A graph the user may not open answers 404. Viewers cannot write.

**Agents.** An agent is a stored definition (instructions, tool allow list, graph, models). For each turn Voice asks Auth for the agent's policy using the caller's own token. Gemini Live is shown only the allowed tools; typed requests for a missing tool are refused before any service is called; models must be on an operator's list. Every turn is recorded.

## The security model in one list

1. **Edge:** an API key or a signed-in token. The key is not a secret (it is in the web bundle); it only separates the app from random traffic. See `AUDIT.md`.
2. **Tenant:** organisation and store come from the verified token, set by the gateway. A client-sent tenant header is overwritten or stripped.
3. **Internal calls:** services trust each other through a service token. Writes through the gateway need a signed-in user or that token.
4. **Graph access:** roles viewer, editor, admin per graph, plus organisation admins for their own organisation.
5. **Agent policy:** what a configured agent may do, enforced in Voice, twice for tools.
6. **Evidence:** chunks carry principals; retrieval filters by the caller.
7. **Action safety:** propose, read back, confirm; exactly once; blocked by unresolved conflicts.

## The console

React 18 with Vite 5, Tailwind v4, react-router 7 (pages lazy-loaded), lucide icons, Inter and IBM Plex Mono self-hosted, light and dark themes plus a large-controls mode. Five size classes (phone under 640, tablet portrait, tablet landscape and laptop, large, extra large) drive the layout: a rail or sidebar and top bar, bottom tabs on phones, and Ask as three panes (history, conversation, evidence) that become sheets on smaller screens. State: `AuthProvider`, `GraphProvider` (changing graph remounts the page so data is re-read), conversations per graph in localStorage. `lib/api.ts` adds the token and the selected graph header to every call. Tests: vitest for logic, Playwright against a mock API at seven viewports in both themes with axe accessibility checks.

## Running and deploying

Local: `docker compose` (or `./dev.sh`), demo login in the README. Server: `docker-compose.yml` plus `docker-compose.prod.yml` plus `docker-compose.server.yml` (ports bound to localhost), prepared by `scripts/server-setup.sh`, deployed by `.github/workflows/deploy.yml` over SSH from the `dev` and `prod` branches into the `dev` and `production` environments. See [`BRANCHING.md`](BRANCHING.md).

## Where to extend it

| To add | Do this |
|---|---|
| A tool the voice agent can use | Declare it in `services/voice/internal/livebridge/prompt.go`, handle it in `agent/tools.go` `CallTool`, add it to `packages/go/agentpolicy` (`Tools`, `ToolForIntent`), and add a refusal test |
| A ready-made agent | Add it to `services/auth/internal/store/agent_templates.go` |
| A connector | `services/ingest/rippleops_ingest/*_sync.py` plus a catalog entry in `connectors.py`; fields appear in the Sources wizard from the catalog |
| An API endpoint | Handler in the owning service, route in the gateway, a cross-tenant test, and a browser or unit test for any UI |
| A console page | `apps/web/src/pages`, a lazy route in `App.tsx`, an entry in `components/shell/nav.ts`, a Playwright spec at all viewports |
| A graph entity type | Colour token in `styles/tokens.css`, `KIND_COLOR` and `ONTOLOGY` in `lib/graphModel.ts` |
