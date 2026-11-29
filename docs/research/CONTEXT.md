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
| OAuth + vault refs | PKCE start/callback + FileVault (`RIPPLEOPS_SECRETS_DIR`); env fallback |
| Claim contradictions | Detect `CONTRADICTS`, Conflicts UI, resolve API, confirm gate |
| Connector ACL | GitHub collaborators + SharePoint permissions → chunk `principals` |
| Capacity | Chunk/entity/RSS gates + tenant max-open |

## Context-graph responsibilities

| Responsibility | Status |
|---|---|
| Org / store binding | Done |
| Relevance T2 gate (ingest) | Done |
| Propose→confirm audit path | Done |
| Claims / contradictions | Done foundations — detect, disclose, resolve, gate confirm |
| Document ACL at retrieval hops | Done foundations — principals on chunks; re-filter after rank |
| Ingest checkpoints / queue / DLQ | Done foundations |
| Webhook wake (no cursor advance) | Done foundations — `/v1/webhooks/{provider}/{connector_id}` |
| Vault cloud SM / DPoP | Deferred — FileVault + env for now |
| VeriTrail / Claimify / NLI ensembles | Deferred |
| Relate → server graph migrate | Deferred until capacity gates trip |
| Executable workflows | Deferred — discovery candidates only |
| Gemini Live real-key e2e | Soft leftover — needs `GEMINI_API_KEY` |

## Papers that most inform next depth

1. **Microsoft GraphRAG** — extract → communities → local/global.  
   https://arxiv.org/abs/2404.16130
2. **Zep / Graphiti** — temporal validity + contradiction handling.  
   https://arxiv.org/abs/2501.13956
3. **Retrieval Pivot Attacks** — multi-hop ACL leaks → per-hop auth.  
   https://arxiv.org/html/2602.08668
4. **SuSi-RAG (Bosch)** — plant maintenance hybrid GraphRAG.  
   https://arxiv.org/pdf/2611.30588

## Judge / narrative line

Evidence-grounded plant agent with confirm-gated writes, dual-live claim conflicts, vault-backed OAuth refs, and per-org capacity gates — **demo-hardened with enterprise foundations**. Remaining depth is cloud vault, HA graph migrate, and Live e2e with a real key.
