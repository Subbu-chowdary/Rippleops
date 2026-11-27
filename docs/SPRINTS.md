# RippleOps delivery sprints

**Product rule:** evidence-grounded enterprise intelligence; voice is the interface — not a chatbot with a graph bolted on.  
**Architecture rule:** Go owns Relate; Python enriches offline; Rust accelerates embed/rank/intent; writes need confirm.  
**Full review:** [ARCHITECTURE_REVIEW_V2.md](./ARCHITECTURE_REVIEW_V2.md) · Tenancy: [TENANCY.md](./TENANCY.md)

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
| **S0** | Latency baseline + instrumentation | **Next** |
| **S6** | Hot hybrid retrieval (embed + Relate vector + Rust rank) | Planned |
| **S7** | Org semantic cache + Live prefetch | Planned |
| **S8** | Cross-language framing + multilingual eval | Planned |
| **S9** | Demo / PRD gate + capacity notes | Planned |
| **S10** | Claim / conflict / provenance (evidence-first) | Planned |
| **S11** | Permission-aware retrieval + isolation tests | Planned |
| **S12** | Ingest checkpoints, quarantine, reconciliation | Planned |

Hackathon critical path: **S0 → S6 → S7 → S8 → S9**. S10–S12 harden trust for freeze / post-demo.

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

### S0 — Baseline latency (half-day)

**Why:** Cannot improve what we do not measure; voice search is currently keyword-heavy.

- [ ] Break out `intent_ms`, `retrieve_ms`, `speak_ms`, `cache_hit` on `TurnResponse`
- [ ] Console latency chip shows breakdown
- [ ] Record p50/p95 on demo corpus (keyword-only baseline)

**Gate:** Numbers visible; baseline checked into `docs/` or eval notes.

### S6 — Hot retrieval (Go + Rust)

**Why:** Evidence quality and voice speed both need real hybrid vectors.

- [ ] Graph `POST /v1/search` auto-embeds query via `rippleops-fast` `/v1/embed/hash` (or Gemini when configured)
- [ ] Always pass 768-d vector into `HybridSearch` so Relate VECTOR INDEX is used
- [ ] Wire Rust `/v1/rank/hybrid` on candidate pool
- [ ] Voice search client timeout ~300 ms; template speak default (`RIPPLEOPS_VOICE_LLM_SPEAK=off`)
- [ ] Retrieval decision fields on evidence (`backend`, `ranker`, scores)
- [ ] Tests: vector path on seeded store; rank parity

**Gate:** `retrieve_ms` p50 &lt; 80 ms on demo org; citations present; no Cypher to clients.

**SLO reminder:** µs = cache/rank core; cold hybrid &lt; 80 ms; full template turn &lt; 250 ms p50.

### S7 — Semantic cache + Live prefetch

**Why:** Follow-ups and barge-in must feel instant (VoiceAgentRAG / Stream RAG pattern).

- [ ] Per-org in-memory evidence cache beside `TenantStores` (TTL ~60s)
- [ ] `POST /v1/search/prefetch` from Live partials (non-blocking)
- [ ] Final turn: cache-first → S6 path → fill cache
- [ ] Metrics: `cache_hit`, warm `retrieve_ms` &lt; 1 ms

**Gate:** Warm follow-up sub-ms retrieve; interrupt demo still grounded.

### S8 — Cross-language framing + eval

**Why:** Plant staff speak Te/Hi/Hinglish; SOPs may be English.

- [ ] Expand Rust/Go bilingual + code-switch synonyms for plant terms
- [ ] `speakFromEvidence` always names machine/part/stock + one citation in user language
- [ ] Conflict-aware speak stub: if two claims disagree, say so (hooks S10)
- [ ] Eval set: ≥20 mixed-language queries → language match + citation present

**Gate:** Multilingual demo turn passes; Recall/citation notes for submission.

### S9 — Demo hardening + PRD expected output

**Why:** Submission checklist + operational honesty about Relate.

- [ ] Live barge-in + confirm WO with org header e2e
- [ ] UI states: listening / processing / speaking / interrupted / awaiting confirm / conflict/insufficient evidence
- [ ] Evidence workspace: answer + citations + optional graph path (progressive disclosure)
- [ ] Two-org isolation smoke (no cross-tenant hit)
- [ ] Capacity note: RSS soft cap, backup/rebuild from corpus, single-writer rule
- [ ] ROI / latency / cost-per-query strip for judges
- [ ] Live key e2e or documented fallback

**Gate:** PRD expected output covered (interrupt, vernacular, grounded answer, real/mocked action, visible latency). Workflow discovery remains stretch ([PRD_ALIGNMENT.md](./PRD_ALIGNMENT.md)).

---

## Trust & freeze track (after demo path or parallel if capacity)

### S10 — Claim / evidence / provenance

- [ ] `Claim` + support/contradict edges; `valid_from` / `observed_at` / `ingested_at`
- [ ] Supersession over destructive entity overwrite
- [ ] Voice: conflicting evidence spoken honestly
- [ ] Extraction confidence ≠ truth confidence enforced in model

**Gate:** Conflicting corpus fixture yields conflict bundle, not a silent overwrite.

### S11 — Permission-aware retrieval

- [ ] Document/source ACL fields; filter before vector/lexical merge
- [ ] Re-authz immediately before confirm WO
- [ ] Cross-tenant + cross-ACL retrieval tests must fail closed
- [ ] Decision trace never leaks denied sources

**Gate:** Isolation + ACL test suite green.

### S12 — Ingest durability & quality gates

- [ ] Stage checkpoints (resume after worker crash)
- [ ] Version-aware chunk/claim replacement
- [ ] Quarantine low-confidence merges
- [ ] Per-run reconciliation report (accepted / rejected / conflicts)

**Gate:** Kill worker mid-ingest → resume; report artifact produced.

---

## Post-hackathon (do not block demo)

- Workflow discovery / process mining vs SOPs  
- Impact analysis tools  
- Human knowledge review UI  
- Temporal “what was true at T?” queries  
- Redis session layer; object storage for T0 at scale  

---

## Evaluation matrix (run at S6–S9 gates)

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

## S4 / S5 legacy checklist (fold into S9)

### S4 UI
- [ ] Voice console: evidence, latency, confirm-action
- [ ] Progressive disclosure (path only when multi-hop)

### S5 Hardening
- [ ] Mutation coverage; compose prod profile
- [ ] Eval harness scaffolding under `evaluations/` (start minimal)
