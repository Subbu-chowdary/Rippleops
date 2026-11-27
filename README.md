# RippleOps

Voice-first knowledge & action agent for the shop floor.

**Two pillars:**

1. **Graph DB — Relate** (embedded): persistent directory store with vector + full-text indexes and multi-hop traversal (machine → fault → fix → part → stock → owner).
2. **Voice agent — Gemini Live**: native audio in/out, barge-in, Indic / code-switched speech, function calling into a Go tool gateway.

Submitted to **Relate by Neo4j** and **Build with Google Gemini — PS 01**. One codebase, one demo corpus, one README, one demo video.

> Planning docs: [RippleOps_Unified_Hackathon_Plan.md](./RippleOps_Unified_Hackathon_Plan.md) · [RippleOps_Project_Description.md](./RippleOps_Project_Description.md) · [docs/PRD_ALIGNMENT.md](./docs/PRD_ALIGNMENT.md)

---

## How we use Relate and why

Relate is the single memory layer: entities, relationships, evidence chunks, embeddings, and action events live in one embedded store. There is **no separate vector database**. Hybrid retrieval does vector `SEARCH` over `Chunk.embedding`, then graph expansion for actionable context.

- **Storage mode:** directory store at `data/rippleops-store/`
- **Single writer:** the Go service (`server/`) is the only process that opens the store for writes (ADR-001)
- **Python workers** call Go APIs for enrichment batches — they never open the writable store

## What the graph models

Plant demo instance of the universal ontology (ADR-004):

`Plant → Line → Machine → Component` · `Ticket → Fault / Fix / Part / Bin` · `Chunk → Document` · `WorkOrder / ActionEvent`

See [RippleOps_Unified_Hackathon_Plan.md](./RippleOps_Unified_Hackathon_Plan.md) §2 and [scripts/demo-queries.cypher](./scripts/demo-queries.cypher).

## How Gemini Live is used (voice agent)

- Bidirectional native audio, VAD, interruption / barge-in
- Tools (MVP freeze): `search_knowledge`, `check_inventory`, `propose_action`, `confirm_and_execute` (+ optional `get_relationships`)
- Writes require spoken read-back + explicit confirmation
- Every turn carries a `trace_id` through voice → tools → Relate → action

## Observability (production-grade, e2e)

| Layer | What |
|---|---|
| Structured logs | Go `slog` JSON · Python `structlog` JSON |
| Traces | OpenTelemetry OTLP → collector → Jaeger (`localhost:16686`) |
| Correlation | `trace_id` / `span_id` on every voice turn, tool call, graph query, action |
| Eval | `eval/` latency, retrieval, citation, action correctness tables |

```bash
docker compose up otel-collector jaeger   # local trace sink
```

## Setup

```bash
cp .env.example .env   # add GEMINI_API_KEY
docker compose up --build
# or: make run  (local Go + workers + web)
./scripts/ingest.sh    # rebuild store from data/corpus
```

## Where the data lives

| Path | Contents |
|---|---|
| `data/corpus/` | Synthetic SOPs, tickets, inventory |
| `data/rippleops-store/` | Persistent Relate directory store |
| Metadata DB | SQLite/Postgres via `RIPPLEOPS_METADATA_DSN` |

## Example Cypher

See [scripts/demo-queries.cypher](./scripts/demo-queries.cypher). Run against the committed store with the `relate` CLI once the store is built.

## Measured results

| Metric | Target | Measured |
|---|---|---|
| Voice first response p50 / p95 | < 1 s / ≤ 3 s | _TBD_ |
| Recall@10 | ≥ 0.85 | _TBD_ |
| Citation correctness | ≥ 95% | _TBD_ |
| Writes without confirmation | 0 | _TBD_ |
| Duplicate actions on retry | 0 | _TBD_ |

## Known limitations

- Single-node Relate; one writable process per store
- Synthetic plant corpus for the hackathon demo
- Workflow discovery is **out of hackathon DoD** (stretch / post-MVP) — see [docs/PRD_ALIGNMENT.md](./docs/PRD_ALIGNMENT.md)
- Mock CMMS for work-order creation

## Repo layout

```
server/     Go — Relate owner, voice session/tool gateway, action adapters, slog + OTel
workers/    Python — extraction, embeddings, evaluation, structlog + OTel
web/        React — voice console, evidence, graph path, latency meter
data/       corpus + rippleops-store
scripts/    ingest + demo Cypher
eval/       measured results
docs/       PRD, alignment, OTel collector config
```

## Branches

| Branch | Purpose |
|---|---|
| `main` | Stable submission line |
| `planning/docs` | PRD / plan / description alignment |
| `feature/graph-store` | Relate store, schema, hybrid retrieval |
| `feature/voice-agent` | Gemini Live session, tools, interruption |
| `feature/ingestion` | Corpus parse → embed → graph write |
| `feature/actions` | Inventory check, WO propose/confirm |
| `feature/observability` | Logging, traces, eval harness |
