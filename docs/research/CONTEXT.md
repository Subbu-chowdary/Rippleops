# Research → RippleOps context

How the landscape research lands on this monorepo. Not a feature claim beyond what the code/docs already say.

## Alignment (already in product path)

| Research theme | RippleOps today |
|---|---|
| Property KG + hybrid retrieve | Go graph / Relate (or memory) + vector/FTS hybrid; Rust rank optional |
| Per-tenant isolation | `TenantStores` + `store_key` / JWT `sk` |
| Confirm-gated writes | Actions propose → confirm; service token or JWT |
| Evidence before speak | `EvidenceBundle` + template `spoken_text` + citations / graph_path |
| Free voice prototype | Web Speech; Gemini Live optional |
| Typed tools, no browser Cypher | Gateway tools → graph/actions only |
| Latency floor | Local demo ~0.3 ms search / ~0.8 ms turn ([PERFORMANCE.md](../PERFORMANCE.md)) |

## “Context graph” responsibilities (partial → deferred)

Industry “context graph” = KG **plus** validity, provenance, permissions, decision traces.

| Responsibility | Status |
|---|---|
| Org / store binding | Done |
| Relevance T2 gate (ingest) | Done |
| Propose→confirm audit path | Done (proposal in-memory) |
| Claims / contradictions (S10) | Deferred |
| Document ACL at retrieval hops (S11) | Deferred (org isolation only) |
| Ingest checkpoints / human review (S12) | Deferred |

## Papers that most inform next sprints

1. **Microsoft GraphRAG** — extract → communities → local/global; claim covariates off by default → model for S10.  
   https://arxiv.org/abs/2404.16130
2. **Zep / Graphiti** — temporal validity + contradiction invalidation → claim versioning.  
   https://arxiv.org/abs/2501.13956
3. **Retrieval Pivot Attacks** — multi-hop ACL leaks → S11 per-hop auth.  
   https://arxiv.org/html/2602.08668
4. **SuSi-RAG (Bosch)** — plant maintenance hybrid GraphRAG in production.  
   https://arxiv.org/pdf/2611.30588
5. **LazyGraphRAG** — cost/quality tradeoff vs full community GraphRAG.  
   (see bibliography + Microsoft Research blog in notes)

## Judge / narrative line (unchanged)

Evidence-grounded plant agent with confirm-gated writes and per-org Relate stores — **demo-hardened**, not enterprise ACL / claim-conflict complete. Research folder is the external warrant for that honesty and for S10–S12.
