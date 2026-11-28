# Bibliography — papers & primary research

Curated from the 2025–2026 landscape research. Prefer abs links; HTML/PDF variants listed when used in notes.

## Knowledge graphs / GraphRAG / claims

| Paper / work | Link | Why it matters |
|---|---|---|
| From Local to Global: GraphRAG (Microsoft) | https://arxiv.org/abs/2404.16130 | Reference GraphRAG pipeline; TextUnits; optional claims |
| GraphRAG (HTML) | https://arxiv.org/html/2404.16130v2 | Same + readable |
| LazyGraphRAG (see MSR blog in SOURCES) | notes cite MSR | Cheap indexing vs full GraphRAG |
| Evaluating KG-RAG under Knowledge Incompleteness | https://doi.org/10.48550/arxiv.2504.05163 | Path fragility when triples missing |
| T-GRAG / temporal | https://doi.org/10.1145/3746027.3755628 | Temporal conflict in RAG |
| RAG Meets Temporal Graphs | https://arxiv.org/abs/2510.13590 | Time-stamped knowledge conflicts |
| Zep: Temporal KG for Agent Memory | https://arxiv.org/abs/2501.13956 | Bi-temporal edges; contradiction invalidation |
| Related temporal / memory | https://arxiv.org/abs/2501.13958 | Companion / adjacent work cited in notes |
| Claim / evidence ORCHID | https://arxiv.org/html/2511.04956 | AGREE / REVIEW / CONFLICT style bundles |
| ScenarioBench | https://arxiv.org/html/2509.24212v1 | Decision-trace style evaluation |
| Retrieval Pivot Attacks | https://arxiv.org/html/2602.08668 | Multi-hop ACL pivot risk |
| Towards Practical GraphRAG (SAP) | https://arxiv.org/abs/2507.03226 | RRF hybrid vector+graph |
| ORAN Hybrid GraphRAG | https://arxiv.org/abs/2507.03608 | Telecom hybrid factuality gains |
| SuSi-RAG (Bosch manufacturing) | https://arxiv.org/pdf/2611.30588 | Plant maintenance Graph RAG in production |
| Additional GraphRAG / agent cites | https://arxiv.org/abs/2504.00180 · https://arxiv.org/abs/2509.07475 · https://arxiv.org/abs/2512.09148 · https://arxiv.org/abs/2609.18042 · https://arxiv.org/html/2501.11216v1 · https://arxiv.org/html/2504.14891 · https://arxiv.org/html/2511.04020 · https://arxiv.org/html/2309.15217v1 | Supporting literature from notes |

## Industrial / SPE

| Work | Link | Notes |
|---|---|---|
| Baker Hughes plant KG / OEE agents (SPE-228135-MS) | https://doi.org/10.2118/228135-ms | Asset hub digital-twin KG; Cypher agents |

## Voice / latency (selected primary)

Human turn-taking baselines and product latency guides are mostly vendor/docs (see [SOURCES.md](./SOURCES.md)). No single canonical “voice GraphRAG” paper; cite Twilio / Picovoice / OpenAI / Gemini docs for budgets.

## How to use

- Deep dives: open [../notes/](../notes/) for quoted findings + URLs.
- Synthesis: [../REPORT.md](../REPORT.md).
- Product mapping: [../CONTEXT.md](../CONTEXT.md).

Machine-extracted URL dumps (complete): `_arxiv.txt`, `_doi.txt`, `_urls.txt` in this folder.
