# RippleOps delivery sprints

Finish incomplete product work **one sprint at a time**. Each sprint ships code + tests.

| Sprint | Focus | Exit criteria |
|---|---|---|
| **S1** | Real Relate graph backend | Store opens via Relate FFI; seed + search + inventory + WO mutations; unit/integration tests green |
| **S2** | Ingest → Gemini Embedding pipeline | Corpus parse/chunk/embed → batch write to graph; embedding version stored; worker tests |
| **S3** | Gemini Live voice streaming | Live audio session, barge-in, tool calls; voice service tests |
| **S4** | Production UI/UX | Console for voice, evidence, latency, confirm-action; e2e smoke |
| **S5** | Hardening | Mutation coverage, eval harness, prod compose verification |

**Current:** S3 in progress / largely complete. Next polish: **S4** UI + Live key e2e.

### S1 checklist (done)
- [x] Relate FFI fetch + CGO link (`third_party/relate-ffi`)
- [x] `RelateStore` with Cypher seed / upsert / hybrid search / inventory / WO / fix capture
- [x] Build: `./scripts/build.sh` uses `-tags relate` when FFI present
- [x] Tests: `./scripts/test.sh` (memory) and `./scripts/test.sh --relate`
- [x] Mutations: idempotent work-order create; ingest batch upsert
- [x] `.env` / `.env.example` default `RIPPLEOPS_GRAPH_BACKEND=relate`

### S2 checklist (done)
- [x] Parse md/txt/csv/json corpus
- [x] Chunker + entity extraction
- [x] Gemini Embedding client (`auto`/`mock`/`gemini`) @ 768 dims
- [x] Pipeline posts embedded batches to graph-service
- [x] Vector index dims aligned to 768
- [x] Pytest coverage for parse/chunk/embed/pipeline
- [x] `./scripts/workers.sh run` executes full pipeline

### S3 checklist
- [x] Voice agent turn runner (search / inventory / propose / confirm / capture)
- [x] Gemini Live session dial + setup + realtime audio send (`internal/live`)
- [x] `/v1/turn`, `/v1/live/status`, `/v1/live/session`, `/v1/live/audio`
- [x] Agent unit tests
- [x] Web console demo script with latency + interruption + confirm
- [ ] End-to-end Live audio with real `GEMINI_API_KEY` (requires user key)
