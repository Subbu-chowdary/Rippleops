# RippleOps delivery sprints

**Product rule:** evidence-grounded enterprise intelligence; voice is the interface — not a chatbot with a graph bolted on.  
**Architecture rule:** Go owns Relate; Python enriches offline; Rust accelerates embed/rank/intent; writes need confirm.  
**Control wrap:** **Ripple Safe** (authz) + **Ripple Trace** (evidence) rail Context Loader → Plant KG → Graph Plane / Exec Factory — [diagram](./diagrams/rippleops-architecture.svg).  
**Production blueprint:** [PRODUCTION_ARCHITECTURE.md](./PRODUCTION_ARCHITECTURE.md) · [ADR-010](./adr/ADR-010-architecture-lock-2026-11-28.md) · [production diagram](./diagrams/rippleops-production-architecture.html).  
**Next code phases:** P0–P8 depth closeout landed (vault FileVault exchange, conflict resolve + confirm gate, webhooks/ACL, RSS capacity). Deferred: cloud SM/DPoP, FullControl CDC, VeriTrail/Claimify, Relate HA migrate, Live real-key e2e.  
**Full review:** [ARCHITECTURE_REVIEW_V2.md](./ARCHITECTURE_REVIEW_V2.md) · Tenancy: [TENANCY.md](./TENANCY.md) · Capacity: [CAPACITY.md](./CAPACITY.md) · Research: [research/README.md](./research/README.md) · P8 report: [../reports/RippleOps P8 enterprise harden.md](../reports/RippleOps%20P8%20enterprise%20harden.md)

Each sprint ships **code + tests + a quality gate**. Do not advance on “it works once.”

---

## Status overview

| Sprint | Focus | Status |
|---|---|---|
| **S1** | Relate graph backend | Done |
| **S2** | Ingest → embeddings → graph | Done |
| **S3** | Voice turn + Live hooks | Mostly done (Live key e2e pending) |
| **S4** | Console UX (voice, evidence, confirm) | Partial — continue in S9 |
| **S5** | Hardening / compose | Partial — fold into S9 |
| **S0** | Latency baseline + instrumentation | **Done** |
| **S6** | Hot hybrid retrieval (embed + Relate vector + Rust rank) | **Done** |
| **S7** | Org semantic cache + Live prefetch | **Done** |
| **S8** | Cross-language framing + multilingual eval | **Done** |
| **S9** | E2E product (Ask UI + smoke + isolation) | **Done** |
| **S10–S12** | Claims / ACL / ingest durability | **Done foundations** — claims, ACL, queue/DLQ, Jira/Slack/Drive, workflows, UNKNOWN_OUTCOME |
| **S13** | Production hardening (mutations, durable propose, isolation) | **Done** |
| **S14** | Backend control wrap (Safe / Trace / Loader / Exec) | **Done** |
| **P8** | Enterprise harden | **Done + depth** — FileVault OAuth exchange, conflict resolve + confirm gate, webhooks/ACL principals, RSS+logical capacity |

**Product delivery path complete:** S0 → S6 → S7 → S8 → S9.  
**Production-grade gate:** S13 (JWT mutation gates, durable proposals, slot hardening, legacy archived).  
**Architecture gate:** S14 — `packages/go/safe`, `packages/go/trace`, Context Loader, Exec Factory wired into gateway/graph/actions/voice.  
**Gap-close (re-audit):** actions JWT + org confirm, per-org connectors, `store_key` binding, seat tests, multilingual CI, compose `fast` auto-wire — see [AUDIT_2026-11-28.md](./AUDIT_2026-11-28.md).

---

## Completed foundations

### S1 — Relate (done)
- [x] Relate FFI + `RelateStore` seed / upsert / hybrid / inventory / WO / fix
- [x] `-tags relate` builds; memory + relate tests
- [x] Idempotent work orders; ingest batch upsert

### S2 — Ingest (done)
- [x] Parse / chunk / Gemini+mock embed @ 768d
- [x] Ontology + semantics + relevance T2 gate
- [x] Batch write to graph; worker pipeline

### S3 — Voice (mostly done)
- [x] Turn runner: search / inventory / propose / confirm / capture
- [x] Gemini Live session + audio endpoints
- [x] Agent unit tests; demo script
- [ ] End-to-end Live with real `GEMINI_API_KEY`

### Multi-tenant (landed; verify in S9)
- [x] Per-org Relate dirs via `TenantStores`
- [x] `X-RippleOps-Org` gateway / voice / actions / ingest
- [x] Postgres `seat_limit` + register enforcement
- [x] Docs: TENANCY.md

---

## Active roadmap

### S0 — Baseline latency (done)

- [x] Break out `intent_ms`, `retrieve_ms`, `speak_ms`, `cache_hit` on `TurnResponse`
- [x] Console latency chip shows breakdown
- [x] Baseline notes in [LATENCY_BASELINE.md](./LATENCY_BASELINE.md)

### S6 — Hot retrieval (done)

- [x] Graph search auto-embeds via `rippleops-fast` when `RIPPLEOPS_FAST_URL` set
- [x] Rust `/v1/rank/hybrid` on candidate pool (`ranker=rust|builtin|cache`)
- [x] Voice search timeout ~300 ms; template speak default (`RIPPLEOPS_VOICE_LLM_SPEAK=off`)
- [x] Evidence fields: `embed_ms`, `rank_ms`, `cache_hit`, `ranker`

### S7 — Semantic cache + Live prefetch (done)

- [x] Per-org `TenantCaches` beside tenant stores
- [x] `POST /v1/search/prefetch` + voice Live text_hint prefetch
- [x] Final turn cache-first → hot path → fill cache

### S8 — Cross-language framing + eval (done)

- [x] Expanded Go/Rust bilingual + code-switch synonyms
- [x] Speak templates name machine/part/ticket/citation
- [x] Eval set: [evaluations/multilingual/queries.jsonl](../evaluations/multilingual/queries.jsonl) (20 queries)

### S9 — E2E product (done)

- [x] Ask UI: listening / processing / speaking / awaiting confirm / interrupt / confirm WO
- [x] Latency breakdown + ROI strip + citations + graph path
- [x] Template speak default; org chip in header
- [x] Two-org isolation test (`tenant_isolation_test.go`)
- [x] Product flow test (`product_flow_test.go`)
- [x] Live stack smoke: `./scripts/e2e-smoke.sh`
- [x] Capacity / single-writer notes in [TENANCY.md](./TENANCY.md)

**Product gate:** search → inventory → propose → confirm with vernacular, interrupt, visible latency, tenant isolation. Gemini Live audio remains optional when `GEMINI_API_KEY` is set — browser free voice covers the demo.

---

### S13 — Production hardening (done)

Ships the production-grade control plane without waiting on S10–S12 claims/ACL depth.

- [x] Durable propose→confirm store (`RIPPLEOPS_PROPOSALS_PATH`; memory fallback)
- [x] Gateway JWT-or-service-token on mutations (seed/ingest/WO/actions/connectors/workers)
- [x] Strip client `X-RippleOps-Org` / store-key spoof on API-key-only traffic
- [x] Voice slot extraction from utterance IDs before defaults (`ExtractSlotsFromText`)
- [x] Legacy `server/` + `workers/` moved under `archive/`
- [x] Compose: graph/actions private (`expose`); proposals volume on actions
- [x] Tests: authz mutate, gateway strip, dir store restart, voice slots

**Production gate:** mutations require JWT (or svc token); proposals survive restart; tenant headers cannot be spoofed with API key alone.

### S14 — Backend control wrap (done)

Make Safe / Trace / Context Loader / Exec Factory **code packages**, not diagram labels.

- [x] `packages/go/safe` — tenant resolve, mutation/edge gates (Ripple Safe rail)
- [x] `packages/go/trace` — decision + confirm event ring (Ripple Trace rail)
- [x] `services/graph/internal/loader` — Context Loader; stamps `EvidenceBundle.decision`
- [x] `services/actions/internal/exec` — Exec Factory tool registry + propose/confirm trace
- [x] Gateway uses `safe.MutationGate` / `safe.FromRequest`; voice surfaces `decision` on turns
- [x] Actions: `GET /v1/actions/tools`, `GET /v1/actions/trace`

**Architecture gate:** retrieval always emits why_selected; confirms leave Trace events; mutations go through Safe.

---

## Deferred (post-product depth)

S10 claims/conflicts · S11 document ACL · S12 ingest checkpoints · workflow discovery · impact analysis — see [ARCHITECTURE_REVIEW_V2.md](./ARCHITECTURE_REVIEW_V2.md) and [research/README.md](./research/README.md).

---

## Evaluation matrix (run at S6–S9 / S13 gates)

| Category | Measure |
|---|---|
| Voice | EOS→first audio, interrupt response, turn `latency_ms` breakdown |
| Retrieval | Recall@10, nDCG@10, MRR; vector vs graph vs hybrid ablation |
| Grounding | Unsupported claim rate; citation precision |
| Security | Cross-tenant leakage attempts; unauthorized tool execution |
| Reliability | WO idempotency; ingest replay; store reopen |
| Economics | Cost per resolved query (Flash off vs on) |
| Capacity | RSS per org store; backup/rebuild time |

---

## S4 / S5 legacy checklist (folded into S9 / S13)

### S4 UI
- [x] Voice console: evidence, latency, confirm-action (S9)
- [x] Progressive disclosure (path only when multi-hop)

### S5 Hardening
- [x] Mutation coverage + JWT gates (S13)
- [x] Eval harness scaffolding under `evaluations/` (S8 multilingual)
