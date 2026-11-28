# RippleOps Architecture & Product Review v2.0

**Thesis:** Do not build another enterprise chatbot with a graph behind it. Build an **evidence-grounded enterprise intelligence system** whose primary interface happens to be conversational.

This document folds the PRD v1.0 design review into the **current monorepo** (not a greenfield rewrite). Preserve: Go owns Relate, Python enriches offline, hybrid vector+graph retrieval, propose→confirm writes, multi-tenant per-org stores.

**External landscape + papers:** [research/README.md](./research/README.md) · [research/REPORT.md](./research/REPORT.md) · [research/papers/BIBLIOGRAPHY.md](./research/papers/BIBLIOGRAPHY.md)

**Product architecture diagram:** [diagrams/rippleops-architecture.svg](./diagrams/rippleops-architecture.svg) · [diagrams/rippleops-architecture.html](./diagrams/rippleops-architecture.html)  
**Production planes (Connect→Act):** [diagrams/rippleops-production-architecture.html](./diagrams/rippleops-production-architecture.html) · lock [ADR-010](./adr/ADR-010-architecture-lock-2026-11-28.md) · [PRODUCTION_ARCHITECTURE.md](./PRODUCTION_ARCHITECTURE.md)

### Control surfaces (BKN-style wrap)

RippleOps mirrors the BKN Foundry pattern: **control and evidence wrap the core**; retrieval feeds a knowledge network that maps into execution over shared plant data.

| Surface | RippleOps name | Implementation today |
|---|---|---|
| Access control rail | **Ripple Safe** | [`packages/go/safe`](../packages/go/safe) — `FromRequest`, `MutationGate`, `EdgeGate`; gateway inject; TenantStores isolation |
| Evidence chain rail | **Ripple Trace** | [`packages/go/trace`](../packages/go/trace) — `Decision` / event `Ring`; `EvidenceBundle.decision`; actions propose/confirm events |
| Retrieval | **Context Loader** | [`services/graph/internal/loader`](../services/graph/internal/loader) — cache → embed → hybrid → Rust rank + why_selected |
| Knowledge network | **Plant KG** | Go-owned Relate; facets **Data · Logic · Risk · Action** (chunks/parts, ontology/fixes, confirm posture, WO/fix) |
| Virtualization | **Graph Plane** | Graph service over per-org Relate (inventory, lineage, search, WO write) |
| Tools | **Exec Factory** | [`services/actions/internal/exec`](../services/actions/internal/exec) — tool registry; MCP/ingest remain typed tools only |

S10–S12 deepen Trace (claims/conflicts) and Safe (document ACL); they do not replace this wrap.

---

## 1. Verdict on current codebase

| Area | Score (review) | Repo status |
|---|---|---|
| Product vision | 9/10 | Plant demo specialization; platform primitives stay universal ([PRD_ALIGNMENT.md](./PRD_ALIGNMENT.md)) |
| Architecture | 8/10 | Gateway / graph / voice / actions / auth / ingest / mcp / rust-fast |
| Knowledge model | 8.5/10 | `ChunkEvidence` + `EvidenceBundle` exist; **Claim / contradiction / temporal validity not first-class** |
| AI & retrieval | 7.5/10 | Hybrid in Relate/Memory; voice often **keyword-only** (no query embed); Rust rank unused on hot path |
| Voice | 8/10 | Turn runner + Live hooks; failure/recovery states incomplete |
| Security | 7.5/10 | JWT org + service token; **no document-level ACL in retrieval** |
| Scalability | 7/10 | Single-writer Relate per org ([TENANCY.md](./TENANCY.md)); capacity plan needed |
| Differentiation | 8.5/10 | Workflow discovery = stretch; protect evidence + impact later |

**Keep:** Go single-writer Relate, Python ingest, hybrid expansion, evidence in turn response, explicit WO confirm, org-isolated stores.

**Do not:** Expose Cypher to browser/LLM; let Python open writable Relate; treat Relate as a clustered disk DB; advance sprints without quality gates.

---

## 2. Architectural improvements (mapped to code)

### A. Evidence-first knowledge (not entity-first)

Today entities/chunks can overwrite meaning. Target invariant:

> Extraction confidence ≠ truth confidence. Conflicting assertions are preserved, not collapsed.

Add (graph labels / properties — incremental):

| Concept | Purpose |
|---|---|
| `Claim` | Atomic assertion (`subject`, `predicate`, `object` / text) |
| `ClaimVersion` | Supersession chain; never destructive overwrite of prior claim |
| `EvidenceSupport` / `EvidenceContradiction` | Edges from `Chunk`/`Document` → `Claim` |
| `valid_from`, `valid_to`, `observed_at`, `ingested_at` | Temporal truth |
| `source_authority`, `freshness` | Rerank / speak conflict |
| Human `verified` / `disputed` | Review gate |

Voice behaviour on conflict: speak **both** sides + timestamps; never invent a winner.

**Code anchors:** [model.go](../services/graph/internal/graph/model.go) `EvidenceBundle`; ingest [relevance.py](../services/ingest/rippleops_ingest/relevance.py) (T2 gate — extend to claim gate).

### B. Formal knowledge lifecycle

```mermaid
flowchart TD
  raw[T0_RawSource] --> parse[ParseNormalize]
  parse --> candidate[T1_CandidateKnowledge]
  candidate --> resolve[EntityResolution]
  resolve --> claims[EvidenceAndClaim]
  claims --> gate[QualityPolicyGate]
  gate -->|pass| accepted[T2_AcceptedInRelate]
  gate -->|uncertain| review[HumanReview]
  gate -->|reject| quarantine[Quarantined]
  review -->|approve| accepted
  review -->|reject| quarantine
  accepted --> retrieve[RetrievalReasoning]
  retrieve --> answer[EvidenceGroundedAnswer]
  accepted --> retract[RetractionOnSourceDelete]
```

Stages already partial: corpus → chunk → embed → ontology → relevance → graph. Missing: durable checkpoints, claim validation, quarantine, retraction/rebuild from immutable sources.

### C. Policy-aware retrieval pipeline

Replace “search then hope” with staged retrieval (all inside Go graph owner + thin Rust rank):

1. Intent + risk class (voice rules / Rust intent)
2. Identity + tenant (`X-RippleOps-Org` / JWT `oid`) — **done**
3. Permission-filtered lexical search
4. Permission-filtered vector search (query embed → Relate VECTOR INDEX)
5. Bounded graph expansion
6. Evidence dedupe + source diversity
7. Temporal / authority rerank (+ Rust `hybrid_rank`)
8. Evidence sufficiency check
9. Answer + citation validation (templates first; Flash optional)

**Rule:** Permissions filter **before** content reaches any model. Emit a **retrieval decision trace** (`why_selected`, scores, cache hit) on `EvidenceBundle`.

### D. Relate as architectural constraint

| Fact | Implication |
|---|---|
| Graph + indexes in process memory | Track RSS vs logical size; set soft caps per org |
| One writer per store | Only graph-service opens Relate; workers HTTP ingest |
| No clustering/replication | Scale = more org stores / API replicas **without** shared write |
| Recovery | Rebuild from T0 object/corpus + Postgres metadata |

**Evolution (concrete):**

| Stage | Architecture |
|---|---|
| MVP (now) | One Go process, `TenantStores` LRU, Postgres seats |
| Growth | Scale gateway/voice/ingest; still one writer per `{org_id}` dir |
| Multi-tenant hardened | Isolation tests; memory budgets; `store_key` binding |
| Beyond one-store | App-level partition or migrate engine — plan before hit |

See [TENANCY.md](./TENANCY.md) + capacity section below.

---

## 3. AI & voice advancements

| Area | Decision for RippleOps |
|---|---|
| Live model | Prefer current Gemini Live / 3.x Live when key available; keep text-turn fallback |
| Tools | Retrieval = NON_BLOCKING / prefetch; WO confirm = BLOCKING |
| Session | Resume + reconnect states in UI |
| Language | Dynamic Te/Hi/En + code-switch; template speak default |
| Reasoning | Cheap turn path vs deferred “investigate” (post-hackathon) |
| Safety | Typed tool contracts only — no free Cypher |

Split roles: conversational surface → intent router → Go tool gateway → retrieval planner → evidence validator → action executor (propose/confirm). Avoid one unrestricted mega-agent.

**Latency (from VoiceRAG / VoiceAgentRAG research):** µs for cache/rank; ~50–80 ms cold hybrid; &lt;250 ms knowledge turn with templates; &lt;1 s Live first audio. Flash speak off by default.

---

## 4. UX: conversational surface + intelligence workspace

Progressive disclosure (not “always show the graph”):

| Question type | UI |
|---|---|
| Simple | Concise spoken/text answer |
| Needs proof | Answer + citations |
| Multi-hop | Graph path |
| Workflow / impact | Process / dependency view (post-MVP) |
| Action | Proposal + spoken confirm |

Five surfaces (ship progressively): Universal assistant → Evidence workspace → Knowledge explorer → Knowledge management → Admin (seats, ingest, audit, cost).

**Required voice states:** listening, processing, speaking, interrupted, reconnecting, access denied, insufficient/conflicting evidence, retrieval running, action awaiting confirm, action success/fail, ingest warnings, human review required.

---

## 5. Data ownership (explicit)

| Data | Owner |
|---|---|
| Users, orgs, seats, invites, roles | Postgres (`services/auth`) |
| Connectors, jobs, cursors | Postgres (+ Temporal when on) |
| Entities, claims, relationships, chunk vectors | Relate per org |
| Original files | Object / `data/corpus/{org_id}/` |
| Conversation metadata | Postgres (extend) |
| Ephemeral Live session | In-memory / Redis later |
| Action proposals + audit | Postgres; graph event after verified WO |

Graph is **not** system of record for ERP/tickets — connected systems stay authoritative after confirm.

---

## 6. Ingestion upgrades

Already: hash, parse, chunk, embed, extract, ontology, relevance T2, batch write.

Add:

1. Durable stage checkpoints (resume mid-doc)
2. Version-aware supersession (replace chunks/claims on doc change)
3. Quality gates → quarantine low-confidence merges
4. Reconciliation report per run (accepted / rejected / conflicts)
5. Dead-letter + bounded retries (partially via ingest retries)

---

## 7. Security enforcement (testable)

- Tenant isolation tests (cross-org retrieval must fail)
- Re-check authz immediately before `confirm_and_execute`
- Treat retrieved text as untrusted (prompt-injection resistant prompts)
- Separate read vs write tool auth paths (service token + role)
- No unrestricted Cypher to clients
- Deletion propagates: files, claims, embeddings, caches
- Redact secrets from logs/traces

---

## 8. Evaluation & capacity

**PRD targets (gates, not claims):** voice p50 ≤ 1.5 s; tool p95 ≤ 250 ms; Recall@10 ≥ 0.85; grounded ≥ 90%; citation ≥ 95%; confirmed writes 100%; zero duplicate WO on retry.

**Extra measurements:** EOS→first audio, interrupt latency, nDCG/MRR, permission-filter correctness, unsupported claim rate, ingest MB/s, RSS per org store, cost/query.

**Four retrieval ablations:** vector-only | graph-only | hybrid | hybrid+evidence rerank — prove graph helps.

**Capacity model (measure before scale claims):**

- Graph RSS per 1M nodes/rels
- Memory per 1M embedded chunks
- Peak RSS during ingest/index build
- Concurrent read throughput; single-writer write rate
- Backup size + restore/rebuild time
- Soft max graph size under fixed RAM

---

## 9. Differentiators to protect

1. Universal knowledge discovery (learn domain; plant labels are demo instance)
2. Evidence-grounded intelligence (inspect, cite, challenge, conflict)
3. Conversational decision + safe action (propose → confirm → audit)

Post-hackathon: temporal intelligence, workflow discovery, impact analysis, human knowledge governance.

---

## 10. Open product decisions (frozen for hackathon)

| Question | Decision |
|---|---|
| Graph workspace visibility | Operators: answer + citations + path on demand; admins: explorer/ingest |
| Tenancy | Multi-org from day one (per-org Relate + seats) |
| Demo shape | End-to-end plant ops workflow (search → stock → WO), not generic chat |

---

## 11. Top 10 pre-freeze changes → sprint IDs

| # | Change | Sprint |
|---|---|---|
| 1 | Claim/evidence/provenance model | S10 |
| 2 | Permission-aware retrieval | S11 |
| 3 | Relate capacity + migration notes | S9 / ops |
| 4 | Durable ingest checkpoints | S12 |
| 5 | Evidence sufficiency + citation validation | S6–S8 |
| 6 | Action policy + idempotency | Done + S9 verify |
| 7 | Voice session recovery / interrupt | S9 |
| 8 | Multilingual retrieval benchmark | S8 |
| 9 | Human knowledge review UI | Post / stretch |
| 10 | Eval + observability framework | S0 + S9 |

Delivery sequence and exit gates: [SPRINTS.md](./SPRINTS.md).
