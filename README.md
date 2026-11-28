# RippleOps

**Voice-Powered Enterprise Knowledge & Decision Agent**

Real-time, voice-to-voice agent for field / plant / site teams in India: ask in the language you speak (including Hinglish / Telugu-English), get an answer grounded in company records (even when those records are in English), and trigger a real follow-up action — hands-free.

Built as a **microservices monorepo** with Gemini Live as the voice layer and a knowledge graph as the memory / reasoning layer.

## Product fit (challenge brief)

| Requirement | How RippleOps addresses it |
|---|---|
| Native real-time voice | Gemini Live API (audio↔audio); local `text_turn` mode for offline/dev |
| Interruptions / barge-in | Live session VAD + tool re-entry |
| Vernacular / code-switch | EN / HI / TE (+ Tanglish stretch); mixed queries in demo |
| Cross-language retrieval | Multilingual embeddings + graph expansion over English corpus |
| Multi-source knowledge | SOPs, tickets, inventory, people/ownership in one graph |
| Grounded action | `propose` → spoken read-back → `confirm` → mock CMMS + graph write |
| Trust & safety | Citations, propose→confirm, API key + service token fence, idempotency keys |
| Visible latency | Per-turn `latency_ms` in API + UI meter |
| Bonus knowledge capture | Spoken fix → new `Fix` node in the graph |

### Target user & setting
Maintenance technicians and shift supervisors on a **noisy plant floor** (headset / rugged tablet), hands busy, PPE on.

### Operational friction
English-only SOPs/tickets across systems; no time to type; after finding the answer they still walk to a terminal to check stock or raise a work order.

### Action path
Spoken intent → Gemini Live → gateway tools → hybrid graph retrieval → spoken grounded answer → `propose_action` → read-back → confirm → work order / inventory adapter → `ActionEvent` in graph.

### Commercial viability (indicative)
Target **&lt; 1 s** to first audio, **₹1–3 / resolved query** vs ~₹60 labor saved on a 10→1 minute lookup (before downtime). Per-seat or per-plant pricing.

## Auth & product shell

1. Start Postgres: `docker compose up -d postgres`
2. `./dev.sh` then open http://127.0.0.1:5173/register
3. Always-allowed referral: `LETMEIN` via `RIPPLEOPS_REFERRAL_CODE` (from `.env`); bootstrap invite `RIPPLE-DEMO` also works
4. After **admin** registration the API returns `invite_code_to_share` — give that code to teammates
5. Signed-in home is the voice-first assistant; Admin is at `/admin`

Ingest pipeline: **data → LLM → ontology → semantics → graph** (Temporal worker when `TEMPORAL_HOST` is set).

## Quick start

```bash
cp .env.example .env          # edit GEMINI_API_KEY for live voice
./scripts/build.sh --all
./dev.sh                      # local microservices + web
./scripts/status.sh
open http://127.0.0.1:5173
```

Production-style:

```bash
./prod.sh up
./prod.sh status
./prod.sh down
```

## Env

| File | Purpose |
|---|---|
| [`.env.example`](./.env.example) | Committed template (no secrets) |
| `.env` | Local secrets — **gitignored** |

Set `RIPPLEOPS_VOICE_MODE=live_audio` and `GEMINI_API_KEY` for Gemini Live. Default `text_turn` works without a key.

**API security (W1):** Gateway requires `X-API-Key` (`RIPPLEOPS_API_KEY` / `VITE_API_KEY`, default `rippleops-dev-key`). Graph mutations require `X-RippleOps-Service-Token` (`RIPPLEOPS_SERVICE_TOKEN`). Work orders need a prior `proposal_id` + `confirm=true`. CORS is allowlisted (not `*`). Compose publishes only gateway `:8080` and web `:5173`.

**Free mic (no Gemini key):** open the web UI in Chrome/Edge, allow the microphone, pick `te-IN` / `hi-IN`, then use **Hold-free mic turn**. Browser Web Speech does STT/TTS; turns still hit `/api/turn` (propose → confirm unchanged). See [UC-12](./usecases/UC-12-free-browser-voice.md).

## Monorepo

```text
apps/web                 Operator console (:5173)
services/gateway         API gateway (:8080)
services/graph           Knowledge graph (:8081)
services/actions         Propose / confirm WO (:8082)
services/voice           Voice agent turns (:8083)
services/ingest          Corpus + connector ingest (:8084)
services/mcp             MCP server — connect apps & ingest data (:8086 / stdio)
packages/rust/rippleops-fast  Rust fast-path — hash embed + hybrid rank (:8087)
packages/go              Shared logging / OTel
data/corpus              Enterprise sample sources (+ connectors/)
data/connectors          MCP / app connector registry
dev.sh / prod.sh         Root start scripts
scripts/                 build, stop, restart, status, workers
```

## MCP — connect apps & ingest data

Use the RippleOps MCP server so Cursor / Claude / automation can register apps (Jira, Slack, CMMS, …) and push documents into the graph:

```bash
# stdio (Cursor) — see services/mcp/README.md and .cursor/mcp.rippleops.json.example
cd services/mcp && pip install -r requirements.txt && python -m rippleops_mcp

# remote SSE via compose profile
docker compose --profile mcp up -d mcp
```

HTTP without an MCP client: `POST /v1/connectors` + `POST /v1/connectors/documents` on ingest (also via gateway `/api/connectors`).

## Rust fast-path

Optional native service for faster mock embeddings, hybrid ranking, and voice intent:

```bash
make fast                      # cargo run --release → :8087
export RIPPLEOPS_FAST_URL=http://127.0.0.1:8087
# or: docker compose --profile fast up -d fast
```

Ingest `MockEmbedder` uses it automatically when reachable; otherwise falls back to Python.

## Voice LLM micro-APIs (faster Flash calls)

Low-latency Gemini Flash helpers used by the voice agent (gateway aliases under `/api/llm/*`):

| API | Purpose |
|---|---|
| `POST /v1/llm/intent` | Classify intent — rules → Rust fast → Flash only if ambiguous |
| `POST /v1/llm/speak` | Polish spoken answer from evidence (≤96 tokens, cached) |
| `POST /v1/llm/slots` | Extract machine/part/assignee slots |

```bash
export GEMINI_API_KEY=...
export RIPPLEOPS_VOICE_LLM=on
export RIPPLEOPS_FAST_URL=http://127.0.0.1:8087   # optional pre-filter
curl -s localhost:8083/v1/llm/intent -H 'content-type: application/json' \
  -d '{"text":"seal stock unda?","language":"te-IN"}'
```

## Demo use cases

See [`usecases/`](./usecases/) for core demos (UC-01–05) and advanced scenarios (conflicting evidence, zero-stock escalate, abort/idempotency, ingest→voice, multi-hop audit, injection resistance).

## Demo script (plant floor) — e2e product

1. Ask (Telugu-English): *“Line 3 compressor lo pressure drop vastundi, last time em chesaru?”*
2. Agent answers with ticket/SOP citations + graph path; latency + ROI strip shown.
3. Interrupt: *“Wait — seal stock unda?”* (or tap Interrupt) → inventory from graph.
4. *“Work order create cheyyi, Ravi ki assign cheyyi”* → awaiting confirm → *“Haan”* / Confirm → WO written.
5. Optional: Gemini Live when `GEMINI_API_KEY` is set; otherwise browser mic (Web Speech) is the product path.

```bash
./dev.sh
# another terminal:
./scripts/e2e-smoke.sh
make test   # includes product_flow + tenant isolation
```

## Scripts

| Command | Purpose |
|---|---|
| `./dev.sh` | Local multi-process stack |
| `./scripts/e2e-smoke.sh` | Product turn smoke (search→stock→WO→interrupt) |
| `./dev.sh` | Local microservices using **`.env.dev`** (few workers) |
| `./prod.sh up\|down\|restart\|logs\|status\|scale\|worker` | Compose using **`.env.production`** + `docker-compose.prod.yml` (more workers/resources) |
| `./scripts/build.sh --all` | Compile Go + ingest venv + web |
| `./scripts/stop.sh` / `restart.sh` / `status.sh` | Ops helpers |
