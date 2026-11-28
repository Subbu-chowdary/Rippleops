# Research — graphs, voice agents, Relate

Landscape research for RippleOps: knowledge graphs, context graphs, graph DBs (Relate), voice agents, and hybrid retrieval / evidence.

| Doc | What |
|---|---|
| [REPORT.md](./REPORT.md) | Synthesized landscape report (start here) |
| [CONTEXT.md](./CONTEXT.md) | How findings map to RippleOps (done vs deferred) |
| [papers/BIBLIOGRAPHY.md](./papers/BIBLIOGRAPHY.md) | Papers & primary sources (arXiv / DOI) |
| [papers/SOURCES.md](./papers/SOURCES.md) | Broader source index (docs, vendors, blogs) |
| [notes/](./notes/) | Researcher note packs (dense citations) |

## Notes packs

| File | Topic |
|---|---|
| [knowledge_context_graphs.md](./notes/knowledge_context_graphs.md) | KG vs context graph, GraphRAG, claims, plant ops |
| [relate_graph_databases.md](./notes/relate_graph_databases.md) | Relate + Neo4j / FalkorDB / Memgraph / Kuzu / Neptune |
| [voice_agents.md](./notes/voice_agents.md) | Web Speech, Live/Realtime, tools, HITL, Indic |
| [hybrid_retrieval_evidence.md](./notes/hybrid_retrieval_evidence.md) | BM25+dense+graph, evidence bundles, ACL, eval |

## Related product docs

- [ARCHITECTURE_REVIEW_V2.md](../ARCHITECTURE_REVIEW_V2.md)
- [TENANCY.md](../TENANCY.md)
- [PERFORMANCE.md](../PERFORMANCE.md)
- [AUDIT_2026-11-28.md](../AUDIT_2026-11-28.md)
- [diagrams/rippleops-architecture.html](../diagrams/rippleops-architecture.html)

Raw coordinator folders (optional duplicates): `research_notes/`, `reports/` at repo root.

## P8 enterprise harden (applied)

| Artifact | Topic |
|---|---|
| [reports/RippleOps P8 enterprise harden.md](../../reports/RippleOps%20P8%20enterprise%20harden.md) | Synthesis: OAuth, SharePoint/GitHub, claims UX, capacity |
| [research_notes/RippleOps P8 enterprise harden/](../../research_notes/RippleOps%20P8%20enterprise%20harden/) | Per-topic researcher notes |

**Shipped from research:** vault-backed OAuth authorize + PKCE (token exchange deferred to vault worker); SharePoint `driveItem` delta + GitHub `since=` watermarks; dual-live `CONTRADICTS` + Conflicts console; per-org chunk/entity caps + `RIPPLEOPS_TENANT_MAX_OPEN` default 16.
