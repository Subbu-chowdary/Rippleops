# RippleOps

**A voice-first enterprise knowledge and decision agent whose memory is a Relate graph: ask in your own language, get an answer traced through connected evidence, and act on it only after you confirm.**

Built for plant, field and site teams in India who cannot stop to type. The agent answers in Telugu, Hindi or English from English SOPs, tickets and inventory, shows the graph path that supports each answer, and creates a work order only after an explicit confirmation.

![RippleOps graph model](docs/diagrams/graph-model.svg)

## Use case

A technician on Line 3 says, in Telugu-English: *"Line 3 compressor lo pressure drop vastundi, last time em chesaru?"*

The relationships that matter are not in any single document. The answer is a walk through connected records:

`Machine LINE3-COMP` ← reported on ← `Ticket MT-1042` → resolved by → `Fix (replace discharge valve seal)` → uses → `Part SEAL-DV-22` → stocked in → `Bin B-14`, and the machine is owned by `Suresh`.

A vector search alone finds similar text. The graph answers the follow-ups that make it useful on the floor: who owns this machine, which part did the last fix use, is it in stock and where, and which SOP step does the fix follow. Every claim links back to the source `Chunk` and `Document` it came from.

**Operational friction:** SOPs and tickets are in English, spread over systems, and the person who needs them has gloves on. After finding the answer they still walk to a terminal to check stock or raise a work order.

## How it uses Relate

- **Mode:** directory store, one directory per organisation, opened in-process through the official Go client (`github.com/relatedb/relate/clients/go`, FFI `v1.4.0`).
- **Why this mode:**
  - *Directory, not in-memory:* the graph must survive restarts and be inspectable by judges. The committed demo store is a plain directory of Parquet parts plus a WAL.
  - *Directory, not a single file:* tenants are isolated by directory (`data/rippleops-store/<org_id>`), so one organisation's graph can be backed up, cloned or deleted without touching another's.
  - *Embedded, not a server:* retrieval on the voice path runs in process with no network hop, and there is no database to deploy.
- **One writer:** a single Go service (`services/graph`) owns every store. Python workers and the browser never open the directory; they call the service's HTTP API. This matches Relate's one-writer-per-store rule.
- **What the graph models:**

  | Group | Labels | Purpose |
  |---|---|---|
  | Structure | `Plant`, `Line`, `Machine`, `Component`, `Person` | Who and what exists, and who owns it |
  | Events and knowledge | `Ticket`, `Fault`, `Fix`, `Step`, `Part`, `Bin` | What happened, how it was fixed, what it used, where it is stocked |
  | Evidence | `Chunk`, `Document` | Citable text. `Chunk` carries a 768-dimension embedding |
  | Written at runtime | `WorkOrder`, `ActionEvent`, `Claim` | Confirmed actions and source claims. `Claim` nodes are linked by `CONTRADICTS` when sources disagree |

  Relationship types in the committed store: `MENTIONS`, `FROM`, `PART_OF`, `ON_LINE`, `OWNED_BY`, `USES_PART`, `FOLLOWS`, `STOCKED_IN`, `REPORTED_ON`, `OF_TYPE`, `RESOLVED_BY`, `HANDLED_BY`.
- **Relate features in use:** a cosine vector index and a full-text index on `Chunk`, uniqueness constraints on `Machine.code`, `Part.code`, `Ticket.id`, `WorkOrder.id` and `Chunk.id`, Cypher traversals for evidence expansion, and an idempotent single-statement write that creates the `WorkOrder` and its `ActionEvent` together after confirmation. The schema is in [`data/rippleops-store/demo/.relate/schema/schema.cypher`](data/rippleops-store/demo/.relate/schema/schema.cypher).

## Setup and run

**Prerequisites:** Docker for the full product. For `make inspect` only: Go 1.22, `curl` and a C compiler (the Relate Go client uses cgo).

**No Docker on your machine?** Open the repository in a GitHub Codespace and run `./scripts/codespace-up.sh`; see [docs/CODESPACES.md](docs/CODESPACES.md) (written, not yet run in a real Codespace).

### See the graph (no stack needed)

```bash
git clone <this repo> && cd Rippleops
make inspect                                    # node and relationship counts by type
make inspect Q='"MATCH (m:Machine)<-[:REPORTED_ON]-(t:Ticket)-[:RESOLVED_BY]->(f:Fix)-[:USES_PART]->(p:Part)-[:STOCKED_IN]->(b:Bin) RETURN m.code, t.id, f.description, p.code, b.code"'
```

`make inspect` downloads the Relate native library for your platform on first run, then runs Cypher against a throwaway copy of the committed store, so it never modifies it. More queries are in [`scripts/demo-queries.cypher`](scripts/demo-queries.cypher).

### Run the full product

```bash
make demo        # builds the Relate-backed stack in Docker, then prints the URL and login
make demo-down
```

Open http://127.0.0.1:5173 and sign in with `demo@rippleops.dev` / `rippleops-demo`. The graph service runs with `RIPPLEOPS_RELATE_REQUIRED=1`, so it fails to start rather than silently falling back to the in-memory backend.

`make demo` needs no Gemini key. Without one, voice uses your browser's speech recognition and synthesis (Chrome or Edge) and typed input always works.

### The console

Five size classes are designed and tested equally: phone, tablet portrait, tablet landscape or laptop, desktop and wide. Ask is three panes on a large screen (history, thread, evidence) and the evidence becomes a sheet on smaller ones. Graph and Lineage fill the screen. Light, dark and a large-controls mode are in the account menu.

![Ask at 1440 wide](docs/screenshots/ask-1440.png)
![Ask on a phone](docs/screenshots/ask-390.png)

Agent run history with the runs-per-day chart, personal memory, and API keys:

![Agent runs at 1440 wide](docs/screenshots/agent-runs-1440.png)
![Agent runs on a phone](docs/screenshots/agent-runs-390.png)
![Personal memory](docs/screenshots/memory-1440.png)
![API keys](docs/screenshots/api-keys-1440.png)

The screenshots are rendered by `npm run screenshots` from fixture data (the same demo domain as the committed Relate store), not from a live stack.

```bash
make accept                 # one command: PASS / FAIL / NOT RUN for every check (FULL=1 adds the browser suite)
cd apps/web
npm test                    # unit tests
npx playwright test         # layout, keyboard and axe accessibility at 7 viewports, light and dark
npm run check:bundle        # first-load JS budget
```

### Develop locally

```bash
cp .env.example .env              # add GEMINI_API_KEY for Gemini features
docker compose up -d postgres     # auth needs Postgres
./scripts/build.sh --all          # uses Relate automatically when the native library is present
./dev.sh && ./scripts/status.sh
make test                         # Go + Python + Rust unit tests
make e2e                          # smoke test against the running gateway
```

## Where the data lives

| Path | What |
|---|---|
| [`data/rippleops-store/demo/`](data/rippleops-store/demo) | **The committed Relate store** for the demo organisation (`manifest.json`, `nodes/`, `relationships/` Parquet parts, `wal/`, `.relate/schema/`). The `.cypherlite.*` lock files must stay: Relate will not open the store without them |
| `data/rippleops-store/<org_id>/` | Created at runtime for each other organisation (git-ignored) |
| [`data/corpus/`](data/corpus) | Source documents the demo graph was built from (SOP, ticket, inventory CSV) |
| `data/proposals/` | Pending and confirmed work-order proposals (git-ignored) |

Running the stack writes to the demo store (new work orders, WAL). Reset it with `git checkout data/rippleops-store/demo` or rebuild it from the built-in plant graph with `make seed`.

## Challenge fit: Build with Gemini, voice and conversational AI

Honest status of each requirement:

| Requirement | Status |
|---|---|
| Grounded answers with sources | **Working.** Citations, source excerpts and the graph path are returned per turn |
| Action with confirmation | **Working.** `propose` → read-back → `confirm` → work order written to the graph; idempotency keys; mutations need a signed-in user |
| Cross-language retrieval | **Working for Latin-script Telugu and Hindi** (for example "seal stock unda?") over English documents. A 20-query intent evaluation runs in CI. Native-script Telugu and Hindi evaluation is not done yet |
| Visible latency | **Working.** Each turn reports intent, retrieve and speak milliseconds. The numbers in [`docs/LATENCY_BASELINE.md`](docs/LATENCY_BASELINE.md) are targets, not published measurements |
| Interruption | **Working in the console, verified against a simulator.** Talking over a reply makes the server report `interrupted` and the console silences playback at once; the turn is marked "Interrupted". In browser-speech mode, the Stop button and the mic interrupt a spoken reply |
| Native real-time voice (Gemini Live audio-to-audio) | **`make live-check` passes against real Gemini Live (2026-11-29); the full browser flow has only been run against a simulator.** The console streams microphone audio (AudioWorklet, 16 kHz PCM16) through the gateway to a bridge in the voice service, which relays it to Gemini Live and plays the model's audio back. Gemini's function calls run the same graph and actions logic as typed turns, and work orders still need your explicit Confirm. It needs a key and a model: see [Enable Gemini Live](#enable-gemini-live). Without them the console falls back to browser speech and says why |
| Conflicting sources | **Working end to end on the Relate backend.** Contradictions are `CONTRADICTS` edges between `Claim` nodes. When a proposal touches a machine with an unresolved conflict, the agent says so, the console names the conflict and disables Confirm, and the server refuses the write until an operator resolves it. Escalating to an owner keeps it blocked. The Conflicts screen for resolving them is still the older design |

**Target user and setting:** maintenance technicians and shift supervisors on a noisy plant floor, using a headset or rugged tablet with PPE on.

**Indicative economics (assumptions, not measurements):** about ₹1 to ₹3 of model and infrastructure cost per resolved query against roughly ₹60 of labour for a ten-minute manual lookup. Pricing would be per seat or per plant.

## Enable Gemini Live

1. Put the key and model in `.env`, then switch the voice mode:

   ```bash
   GEMINI_API_KEY=...
   GEMINI_LIVE_MODEL=gemini-3.8-live     # use the Live model your project has access to
   RIPPLEOPS_VOICE_MODE=live_audio
   # optional: GEMINI_LIVE_VOICE=Puck  RIPPLEOPS_LIVE_CONFIRM=ui  GEMINI_LIVE_SETUP_JSON='{...}'
   ```
2. Check the real service before starting the stack: `make live-check`. It verifies that the session setup is accepted, that the model answers with audio (and reports time to first audio and the sample rate), and that it calls a tool. If something differs from what this code expects, the failure says what to change; most API differences can be fixed with `GEMINI_LIVE_SETUP_JSON` (a JSON merge patch on the setup message) without a code change.
3. Start the stack (`make demo` or `./dev.sh`), open the Ask screen, switch **Voice engine** to **Gemini Live** and tap the mic. Talk naturally; talk over a reply to interrupt it.

Notes:
- Model ids change and some previews are retired; there is deliberately no built-in default model.
- Confirmation: `RIPPLEOPS_LIVE_CONFIRM=ui` (default) holds `confirm_and_execute` until you press **Create work order** in the console, even if you said yes aloud. `voice` accepts a spoken yes. The server only confirms proposals it issued in that session.
- Cost guards: `RIPPLEOPS_LIVE_MAX_SESSIONS` (default 8) and `RIPPLEOPS_LIVE_MAX_SECONDS` (default 900).
- The microphone needs HTTPS or `localhost`. On a phone over plain HTTP, the console explains this and uses browser speech.
- No key? `go run ./services/voice/cmd/fakelive` is a simulator of the Live protocol for developing the audio path. It says nothing about Gemini's behaviour or latency.
- Verified against real Google on 2026-11-29 with `make live-check` (model `gemini-2.5-flash-native-audio-preview-09-2025`): setup accepted, spoken reply as 24 kHz PCM (first audio 1167 ms after a typed prompt), output transcript, a `search_knowledge` function call and its round trip. That is one run from a laptop, not a latency benchmark.
- Verified end to end with the real model in real Chrome through the nginx image (2026-11-29, four runs, `scripts/live-e2e/run.sh`; the microphone is real speech from macOS `say`, played into the page): the question was transcribed correctly, answered from the graph with three sources, barge-in interrupted the reply and answered the new question, a spoken work order produced the right proposal, the Confirm button created exactly one work order in Relate (four runs, four orders), and the card locked while the reply finished. Time from the end of the spoken question to the first spoken reply was 3.6 to 4.4 s in those runs (headless Chrome on a laptop; it includes end-of-speech detection, the graph search and the model). That is a small sample, not a benchmark. The "Total" on a Live answer card is the whole turn including audio playback, not time to first audio.
- Not tested: echo cancellation on laptop speakers and a real microphone (the console requests echoCancellation, noiseSuppression and autoGainControl from the browser, but nothing here played the model's voice back into a microphone), Safari, noisy rooms, and real Telugu or Hindi speech.
- First real-key checklist: run `make live-check`; then talk to it on a headset first. On laptop speakers, check that the model does not interrupt itself on its own echo; if it does, use a headset or set `GEMINI_LIVE_SETUP_JSON='{"realtimeInputConfig":{"activityHandling":"NO_INTERRUPTION"}}'`.
- Input transcription can arrive before, during or after the reply; the console attaches it to the right turn.
- Not implemented: Vertex AI Live (needs OAuth, a different endpoint) and session resumption.

## Demo script

1. Ask in Telugu-English: *"Line 3 compressor lo pressure drop vastundi, last time em chesaru?"* The answer cites the ticket and SOP and shows the graph path.
2. Interrupt: *"Wait, seal stock unda?"* The answer comes from `Part` → `Bin`.
3. *"Work order create cheyyi, Ravi ki assign cheyyi."* The agent reads back the order and waits.
4. Confirm. The work order and an `ActionEvent` are written to the graph. Verify with `make inspect Q='"MATCH (w:WorkOrder) RETURN w.id"'` after stopping the stack.

**Optional beat: sources that disagree.** Run `make demo-conflict` before step 3. It adds an OEM bulletin that contradicts the SOP (torque 52 Nm against 45 Nm). The agent then warns by voice, the work order card names both sources and disables Confirm, and Confirm only unlocks after you pick a source on the Conflicts screen. Verify the trail with `make inspect Q='"MATCH (a:Chunk)-[:SUPPORTS]->(c:Claim)-[:CONTRADICTS]->(d:Claim)<-[:SUPPORTS]-(b:Chunk) RETURN c.object, a.doc_id, d.object, b.doc_id"'`. Reset with `make demo-down && git checkout data/rippleops-store/demo`.

More scenarios (conflicting evidence, zero stock, abort and idempotency, prompt injection) are in [`usecases/`](usecases).

## Video storyboard (about 2 minutes)

See [`docs/DEMO_VIDEO.md`](docs/DEMO_VIDEO.md).

## Architecture

![RippleOps platform: surfaces, agents, the Relate knowledge graph, protection, data](docs/diagrams/rippleops-platform.svg)

For a written walkthrough see [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md); for what is missing see [docs/AUDIT.md](docs/AUDIT.md); for coding agents and new contributors see [AGENTS.md](AGENTS.md). Solid chips are built and tested; dashed chips are planned. The diagram source is the SVG itself ([docs/diagrams/rippleops-platform.svg](docs/diagrams/rippleops-platform.svg)).

```text
apps/web                      Operator console (React, :5173)
services/gateway              API gateway, auth, CORS (:8080)
services/graph                Owns the Relate stores; search, lineage, claims (:8081)
services/actions              Propose / confirm work orders (:8082)
services/voice                Voice turns, Gemini Live client (:8083)
services/ingest               Corpus and connector ingest, Python (:8084)
services/auth                 Users, orgs, JWT, control plane (Postgres) (:8085)
services/mcp                  MCP server to connect apps and push documents (:8086)
packages/rust/rippleops-fast  Optional hash-embed and rank fast path (:8087)
packages/go                   Shared auth, logging, tracing, connectors
data/                         Corpus, committed Relate demo store
contracts/ docs/ usecases/    Contracts, architecture notes, scenarios
```

Writes need confirmation. The gateway requires `X-API-Key`; graph mutations require a signed-in user or the internal service token; work orders need a prior `proposal_id` with `confirm=true`. See [`docs/PRODUCTION_ARCHITECTURE.md`](docs/PRODUCTION_ARCHITECTURE.md), [`docs/TENANCY.md`](docs/TENANCY.md) and [`docs/CAPACITY.md`](docs/CAPACITY.md).

## Known limitations

- Relate is single-node and single-writer per store, and holds the working set in memory. Capacity limits and the migration path are in [`docs/CAPACITY.md`](docs/CAPACITY.md).
- The graph service image builds and starts with the Relate backend on Linux arm64 (native) and Linux amd64 (checked under emulation on 2026-11-29). It uses Debian trixie because the prebuilt x86-64 Relate library needs glibc 2.38 or newer. It has not been load-tested on real amd64 hardware.
- Voice quality in noisy environments and in native-script Indic languages has not been evaluated.

## Reference

<details>
<summary>Environment, MCP, Rust fast path, voice LLM APIs, scripts</summary>

**Environment:** [`.env.example`](.env.example), [`.env.dev.example`](.env.dev.example) and [`.env.production.example`](.env.production.example) are the committed templates. Your real `.env`, `.env.dev`, `.env.production` and `*.local` files are git-ignored and never committed; `./dev.sh` creates `.env.dev` from its template, and on a server `scripts/server-setup.sh` writes real secrets.

**Registering:** the referral code `LETMEIN` (`RIPPLEOPS_REFERRAL_CODE`) and the bootstrap invite `RIPPLE-DEMO` are development defaults, and both are admin invites. With `RIPPLEOPS_ENV=production` the service ignores the default referral code, refuses to start with the default or a short bootstrap invite, and closes any open code left in the database by an earlier run. The first account of an organisation is its admin and receives an invite code to share.

**MCP:** connect Cursor, Claude or automation to register apps and push documents into the graph. See [`services/mcp/README.md`](services/mcp/README.md).

```bash
cd services/mcp && pip install -r requirements.txt && python -m rippleops_mcp   # stdio
docker compose --profile mcp up -d mcp                                           # SSE
```

**Rust fast path (optional):** `make fast`, then `export RIPPLEOPS_FAST_URL=http://127.0.0.1:8087`. Ingest and the graph service use it when reachable and fall back otherwise.

**Voice LLM helpers:** `POST /v1/llm/intent`, `/v1/llm/speak` and `/v1/llm/slots` (also under `/api/llm/*` on the gateway) use Gemini Flash only when rules are ambiguous. Set `GEMINI_API_KEY` and `RIPPLEOPS_VOICE_LLM=on`.

| Command | Purpose |
|---|---|
| `make demo` / `make demo-down` | Relate-backed Docker stack and demo login |
| `make inspect` | Cypher over the committed store |
| `make seed` | Rebuild the demo store |
| `make fetch-ffi` | Download the Relate native library |
| `make test` / `make test-relate` | Unit tests, with and without the Relate backend |
| `make e2e` | Search → stock → propose → confirm smoke test |
| `./dev.sh`, `./prod.sh up\|down\|status` | Local multi-process stack, production-style compose |

</details>
