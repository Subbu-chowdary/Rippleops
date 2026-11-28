# Hybrid retrieval, evidence bundles, and enterprise RAG evaluation (2024–2026)

## What is hybrid retrieval best practice (BM25/vector/graph) and when does graph expansion help?

### Takeaway
State-of-the-art practice is a cascaded hybrid: BM25 + dense retrieval fused by Reciprocal Rank Fusion (RRF), optional cross-encoder rerank of a small candidate pool, then bounded graph expansion only for multi-hop / relational queries—keeping passages and graph objects in separate context sections rather than mixing incompatible scores.

### Cited Findings
- Microsoft GraphRAG **local search** identifies entities semantically related to the query, then expands into connected entities, relationships, covariates, community reports, and associated raw text chunks; candidates are ranked/filtered to fit one context window. It is designed for entity-specific questions, not corpus-wide thematic questions. — [GraphRAG Local Search docs](https://microsoft.github.io/graphrag/query/local_search/)
- GraphRAG **global search** (map-reduce over community reports) targets questions about the whole corpus (“main themes”); vector RAG remains stronger for local who/what/when/where queries. — [LazyGraphRAG (Microsoft Research)](https://www.microsoft.com/en-us/research/blog/lazygraphrag-setting-a-new-standard-for-quality-and-cost/); [From Local to Global (arXiv:2404.16130)](https://arxiv.org/abs/2404.16130v2)
- **DRIFT Search** primes with top-K community reports (HyDE-expanded query), then runs iterative local-search follow-ups (default two iterations). On 50 local questions over 5K+ AP news articles, DRIFT beat GraphRAG local search on LLM-judge comprehensiveness 78% and diversity 81% of the time. — [DRIFT Search (Microsoft Research)](https://www.microsoft.com/en-us/research/blog/introducing-drift-search-combining-global-and-local-search-methods-to-improve-quality-and-efficiency/)
- **LazyGraphRAG** blends best-first vector retrieval with breadth-first community exploration; indexing cost matches vector RAG (~0.1% of full GraphRAG), and at comparable query cost it outperformed vector RAG, RAPTOR, and GraphRAG local/DRIFT on local queries; at ~4% of GraphRAG global query cost it beat competing methods on both local and global queries. — [LazyGraphRAG (Microsoft Research)](https://www.microsoft.com/en-us/research/blog/lazygraphrag-setting-a-new-standard-for-quality-and-cost/)
- Dense embeddings excel at paraphrase/meaning; BM25 remains the default keyword ranker (Lucene/Elasticsearch/OpenSearch) for exact identifiers and rare technical terms. Score fusion by adding BM25 + cosine + PPR masses fails due to incompatible scales; RRF with `k≈60` is the standard score-agnostic fusion. Do not fuse passages and entities into one ranked list—give each type its own context section. — [Hybrid retrieval and Graph RAG designs](https://graphrag.xinbetween.com/chapters/21-hybrid-design-patterns.html)
- Practitioner reports (non-peer-reviewed): hybrid BM25+vector raises fragment quality ~15–30% over pure vector depending on domain; cross-encoder rerank over top 50–100 candidates adds ~10–20% top-5 precision. Weight lexical vs vector by query type (rare terms → lexical; conceptual → vector). — [RAG 2.0: Knowledge Graphs and Hybrid Search](https://jacar.es/en/rag-2-0-knowledge-graphs-vectors-and-hybrid/)
- SAP enterprise GraphRAG (2025): hybrid retrieval fuses vector similarity with graph traversal via RRF, with separate embeddings for entities, chunks, and relations; dependency-parser KG construction reached 94% of LLM extraction performance (61.87% vs 65.83%) and up to +15% / +4.35% over vanilla vector baselines on two legacy-code-migration datasets (LLM-as-Judge). One-hop subgraph selection is framed as classical cascaded IR (recall then precision rerank). — [Towards Practical GraphRAG (arXiv:2507.03226)](https://arxiv.org/abs/2507.03226); [HTML full text](https://arxiv.org/html/2507.03226)
- ORAN telecom benchmark (600 Qs): Hybrid GraphRAG improved factual correctness by ~8% vs traditional vector RAG; GraphRAG improved context relevance by ~7%. Hybrid concatenates vector chunks first, then graph-derived structure, and prompts the model to prioritize vector breadth with graph supplementation. — [Benchmarking Vector/Graph/Hybrid RAG for ORAN (arXiv:2507.03608)](https://arxiv.org/abs/2507.03608)
- Neo4j + LlamaIndex: `Neo4jVectorStore(hybrid_search=True)` combines vector + full-text with reranking/dedup; **metadata filtering cannot be combined with hybrid_search** in current Neo4jVectorStore (raises ValueError). Property-graph path: `VectorContextRetriever` + `TextToCypherRetriever` composed as agent tools. — [LlamaIndex Neo4j vector store docs](https://developers.llamaindex.ai/python/framework/integrations/vector_stores/neo4jvectordemo/); [Neo4j LlamaIndex GenAI page](https://neo4j.com/developer/genai-ecosystem/llamaindex/); [LlamaIndex Neo4j tools/agents](https://neo4j.com/labs/genai-ecosystem/genai-frameworks/llamaindex-agents/)

### Inferences
- Graph expansion helps when answers require multi-hop links (symptom→cause→fix, entity→policy→exception, part→BOM→procedure) that never co-occur in one chunk; it hurts or adds cost when questions are single-hop lexical matches or when the KG is noisy/stale.
- Production best practice as of 2025–2026 is **not** “always GraphRAG”: start with BM25+dense+RRF+rerank; add bounded (often one-hop) expansion or community/global modes for relational / corpus-wide questions; defer expensive LLM community summarization (LazyGraphRAG / dependency extraction) when index cost matters.
- Demo-quality stacks often ship GraphRAG end-to-end; production claim systems need separate passage vs entity contexts, RRF (not raw score sum), and ACL filters that may conflict with vendor “hybrid_search” shortcuts (e.g., Neo4j metadata+hybrid limitation).

### Gaps
- No single public 2025–2026 meta-benchmark establishing universal BM25/vector/graph weight schedules across manufacturing vs legal vs telecom; reported % lifts are dataset-specific.
- Limited primary production SLAs for full Microsoft GraphRAG indexing cost vs LazyGraphRAG in non-Microsoft case studies.

---

## How are evidence bundles, citations, and retrieval decision traces designed?

### Takeaway
Grounded systems increasingly return a dual artifact: a human answer plus a machine/auditor **evidence bundle** (versioned docs, snippets, scores, model/prompt versions, guardrail outcomes) computed **before** generation; citations must come only from retrieved IDs, with sufficiency/conflict validators gating answer vs escalate.

### Cited Findings
- Regulated-market pattern: return (1) natural-language answer and (2) structured evidence bundle with input context, retrieval set (doc IDs/versions/timestamps/snippets), relied-on subset with scores, and model trace (model, prompt template version, timestamp). Prefer **bundle-before-generation**: deterministic pipeline owns authoritative evidence; model may add human-friendly citations but must not invent the relied-on list. — [RAG in regulated markets: evidence bundles (Modexa / Medium)](https://medium.com/@Modexa/rag-in-regulated-markets-evidence-bundles-and-external-links-ef9d0172940d)
- ORCHID (high-risk property classification, 2025): hybrid BM25 + embeddings + RRF over a **whitelisted, versioned** policy corpus; citation packer selects minimally sufficient spans that must be cited; validator measures coverage and conflict → AGREE / REVIEW / CONFLICT; every session writes an audit “run-card” of queries, snippet IDs, prompts, outputs, verdicts for replay. Conflicting snippets stay visible. — [ORCHID (arXiv HTML)](https://arxiv.org/html/2511.04956)
- ScenarioBench (2025): systems must output a discrete decision plus an ordered execution trace of `(clause_id, role)` with roles in `{applies, exception, precedence}`; all trace IDs ⊆ retrieved@k (grounding invariant); evaluator scores decision accuracy, trace completeness/correctness/order (Kendall-τ), Recall@k/MRR/nDCG, policy coverage, latency, and explanation-hallucination rate. Default hybrid weights example: `(w_vec, w_bm25)=(0.6, 0.4)`, `k=10`. — [ScenarioBench (arXiv HTML)](https://arxiv.org/html/2509.24212v1)
- TREC 2025 RAG Answer Generation (WING-II): greedy submodular evidence selection → compress into short “evidence cards” (≤55 words) → citation-first claim generation (each sentence cites cards) → post-check for lexical support. Upstream evidence selection mattered more than surface rewriting for AG metrics. — [Submodular Evidence Selection (TREC 2025)](https://trec.nist.gov/pubs/trec34/papers/WING-II.rag.pdf)
- Faithfulness forensics: split answers into atomic claims; judge ENTAILED / CONTRADICTED / NOT_MENTIONED (and optionally PARTIALLY_ENTAILED for numbers)—binary yes/no support conflates missing evidence with contradiction. Record `{claim, verdict, chunk_id}` provenance; faithfulness ≠ truth (stale docs can yield faithfulness 1.0 on wrong answers). — [RAG First Principles Ch.26](https://ishwarj.com/books/rag-first-principles/26-hallucination-forensics/)
- Research-grade sufficiency: estimate `Sufficiency(Q,E)=Pr(supportive|Q,E)`; if below threshold τ, generate/validate missing premises (abductive path)—still early research, not a production standard. — [Abductive Inference in RAG (arXiv HTML)](https://arxiv.org/html/2511.04020)
- Contradiction detection with LLMs as context validators: models show **high precision, lower recall** (conservative); CoT helps some models and hurts others; still a hard research task. — [Contradiction Detection in RAG Systems (arXiv:2504.00180)](https://arxiv.org/abs/2504.00180)
- HALT-RAG: calibrated NLI ensembles (RoBERTa-MNLI + DeBERTa-v3-large) + lexical features + abstention; ablation found **entailment/support** signals often matter more than contradiction alone for hallucination detection. — [HALT-RAG (arXiv:2509.07475)](https://arxiv.org/abs/2509.07475)

### Inferences
- **Demo-quality**: inline `[1][2]` citations from whatever the model mentions.
- **Production ACL/claim systems**: deterministic retrieval → ACL trim → evidence pack → sufficiency/conflict gate → generate only from packed IDs → append-only audit bundle; optional cryptographic receipts remain research/early product (Policy-Checked RAG papers).
- Claims/contradiction checks and abductive “missing premise” generation are **research-grade**; production systems more often use coverage thresholds + human-in-the-loop REVIEW/CONFLICT than fully automatic contradiction resolution.

### Gaps
- No widely adopted open schema for “evidence bundle” JSON across vendors (ORCHID run-cards and Medium blog are patterns, not standards).
- Cryptographic citation receipts (COSE/JOSE) appear in papers but lack broad enterprise deployment writeups as of sources reviewed.

---

## What about semantic/org caches, prefetch during partial ASR, and Rust/native rankers?

### Takeaway
Voice-grade RAG hides retrieval in the STT/TTS window: speculate on ASR partials, serve from semantic/cross-turn caches at end-of-speech, and use Rust/native BM25 (Tantivy) plus ONNX cross-encoders for the ranker stage—full-index retrieval remains the cache-miss fallback.

### Cited Findings
- **primd** (Rust runtime, Apache-2.0): `observe_partial` during STT speculative scan; `finalize` at end-of-speech (reported p50 **1.6 µs** / p95 2.8 µs on cache hit vs naive SIMD scan 157.8 µs); `warm_next` during TTS (p50 222 µs). Uses 256-bit binary signatures + SIMD Hamming; claims 100% speculative-cache hit on their Pipecat-modeled bench (200 utterances, 100k docs). Positions itself as latency shifter, not replacement for a full vector DB. — [rohansx/primd](https://github.com/rohansx/primd)
- Salesforce **VoiceAgentRAG**: dual-agent Slow Thinker (predict 3–5 follow-up topics, prefetch into semantic cache) + Fast Talker (<200 ms budget, cache-first, vector DB on miss). — [SalesforceAIResearch/VoiceAgentRAG](https://github.com/SalesforceAIResearch/VoiceAgentRAG)
- Enterprise voice RAG guidance: target retrieval under ~200 ms at **P95**; semantic cache keyed on **formulated query** (not raw transcript), invalidated by source changes; speculative retrieve on ASR partials + intent; metadata-scope index before search. — [Dilr: Voice AI RAG architecture](https://www.dilr.ai/blog/voice-ai-knowledge-base-rag-architecture-enterprise)
- **DUPAR** (2026 preprint): fast path = speech encoder → previous-turn evidence cache; slow path = full-index audio + ASR-transcript fusion; cache refresh via **one-hop graph expansion** of selected chunks. Reported 3.75× query-side speedup vs ASR+text encoder; Recall@10 0.771→0.875 on noise bench; evidence-cache retrieval raised accuracy vs full-index in follow-up turns when prior evidence was correct. — [DUPAR (arXiv:2609.18042)](https://arxiv.org/abs/2609.18042)
- Example optimized voice pipeline targets RAG prefetch p95 ≤100 ms with speculative start on ASR partials (project architecture doc—demo/engineering notes, not peer-reviewed). — [Voice-Activated Knowledge System optimized pipeline](https://github.com/ayushmaanbhav/Voice-Activated-Autonomous-Knowledge-System/blob/main/docs/architecture/pipeline/optimized-pipeline.md)
- Rust/native stack practice: Tantivy BM25 ~5–15 ms @10k docs; FastEmbed embedding 5–20 ms; in-memory vector 1–5 ms; Qdrant 10–50 ms; cross-encoder rerank 50–200 ms for ~20 candidates (BGE base). — [kubiyabot skill rag-search.md](https://github.com/kubiyabot/skill/blob/main/docs/rag-search.md)
- Qdrant (2025–2026): FastEmbed CPU throughput for MiniLM/BGE/Jina rerankers varies widely (e.g., MiniLM tens–hundreds docs/s; Jina v2 multilingual often needs GPU); advise measuring p99 on target hardware; 10-candidate MiniLM rerank ~47–156 ms/query on their CPU setup. Rust `cross-encode-rs` ≈1.1–1.5× faster than Python ONNX paths on larger models; cold-start avoids Python interpreter overhead. — [When Is a Reranker Worth It? (Qdrant)](https://qdrant.tech/documentation/search-tuning/when-a-reranker-is-worth-it/); [Oxidizing Cross-Encoders (Qdrant)](https://qdrant.tech/blog/oxidizing-cross-encoders/)
- Canonical 2026 hybrid+rerank latency budget (5M chunks, H100/TEI blog numbers): BM25 top-50 ~8/20 ms p50/p95; dense embed 12/35; HNSW 6/18; RRF <1; cross-encoder top-30 ~60/180; **total without rewrite/HyDE ~90/270 ms**—fits 2–3 s assistant SLOs, tight for 500 ms end-to-end. — [lo0 blog: reranker and hybrid retrieval](https://blog.lo0.es/en/posts/reranker-hybrid-retrieval-five-chunks-llm-reads/)

### Inferences
- Org/semantic caches are production-useful for repeated intents and multi-turn follow-ups; speculative ASR prefetch is increasingly demo-proven and paper-backed (DUPAR, VoiceAgentRAG) but hit-rate depends on domain predictability.
- Native/Rust rankers matter most for cold starts, edge/voice runtimes, and BM25; cross-encoder quality still dominates latency—GPU or small candidate pools are required for sub-200 ms SLOs.
- Separate **demo latency** (cache-hit µs/ms claims) from **production p95** including ACL filters, hybrid fusion, and miss path to full index.

### Gaps
- Limited independent third-party benchmarks of primd / VoiceAgentRAG outside author benches.
- Few published “org-wide” semantic cache invalidation designs for multi-tenant industrial deployments (most blogs assume single-tenant call centers).

---

## Evaluation: Recall@k, nDCG, faithfulness, latency SLOs used in production demos vs papers?

### Takeaway
Papers and vendor demos lean on LLM-judge metrics (faithfulness, answer/context relevance, factual correctness) and GraphRAG-style comprehensiveness/diversity; enterprise retrieval engineering prioritizes **Recall@k** (and nDCG when ranking/citations matter) plus measured **p95 latency**—with explicit caveats that RAGAS-style scores are guidelines, not ground truth.

### Cited Findings
- NVIDIA enterprise retriever guidance: **Recall@k** preferred when chunks are small (~300–500 tokens) and few are retrieved (lost-in-the-middle less critical); **nDCG** when chunks are long (>~4k tokens), many chunks retrieved, or citation order is user-visible. Recall and nDCG often correlate. — [Evaluating Retriever for Enterprise-Grade RAG (NVIDIA)](https://developer.nvidia.com/blog/evaluating-retriever-for-enterprise-grade-rag/)
- RAGAS (2023 foundation, still widely used 2025): reference-free **faithfulness** (claims supported by context), **answer relevance**, **context relevance**; faithfulness = |supported statements|/|statements|. — [RAGAS paper (arXiv HTML)](https://arxiv.org/html/2309.15217v1); [RAGAS context recall docs](https://docs.ragas.io/en/latest/concepts/metrics/available%5Fmetrics/context_recall/)
- Elastic Labs on RAGAS: example averages faithfulness 0.750, context_recall 0.500, context_precision 0.625; “scores above 0.8 typically strong” but domain-dependent. Caveats: simplistic ground truths, small samples, LLM-judging-LLM circularity, weak correlation with UX/latency/ambiguous queries. — [Ragas & Elasticsearch evaluation](https://www.elastic.co/search-labs/blog/elasticsearch-ragas-llm-app-evaluation)
- 2025 RAG evaluation survey: Recall@K formalized as |RD ∩ Top_k| / |RD|; broader metric taxonomy beyond classical IR. — [RAG Evaluation Survey (arXiv HTML:2504.14891)](https://arxiv.org/html/2504.14891)
- Microsoft GraphRAG papers/blogs often report LLM-judge **comprehensiveness** and **diversity**, not classical nDCG, for global/local search comparisons (DRIFT, LazyGraphRAG). — [DRIFT Search](https://www.microsoft.com/en-us/research/blog/introducing-drift-search-combining-global-and-local-search-methods-to-improve-quality-and-efficiency/); [LazyGraphRAG](https://www.microsoft.com/en-us/research/blog/lazygraphrag-setting-a-new-standard-for-quality-and-cost/)
- ORAN hybrid study: faithfulness, answer relevance, context relevance, factual correctness via LLM evaluators across Easy/Intermediate/Hard questions. — [ORAN RAG pipelines (arXiv:2507.03608)](https://arxiv.org/abs/2507.03608)
- ScenarioBench adds **trace quality** and **explanation-hallucination rate** alongside Recall@k/MRR/nDCG and latency for compliance decisions. — [ScenarioBench](https://arxiv.org/html/2509.24212v1)
- Voice/production latency targets cited in engineering sources: retrieval **<200 ms** (often P95); hybrid+rerank pipelines ~90 ms p50 / ~270 ms p95 without rewrite on GPU blogs; 500 ms retrieval SLO is aggressive once rerank+rewrite included. — [Dilr voice RAG](https://www.dilr.ai/blog/voice-ai-knowledge-base-rag-architecture-enterprise); [lo0 hybrid latency budget](https://blog.lo0.es/en/posts/reranker-hybrid-retrieval-five-chunks-llm-reads/)

### Inferences
- **Demo/paper quality**: high RAGAS faithfulness + LLM preference win rates; GraphRAG blogs emphasize comprehensiveness/diversity.
- **Production retrieval quality**: labeled Recall@k / nDCG on domain qrels; online: user flag rate, escalation rate, action success; latency SLOs on p95/p99 of the full retrieve→rerank→pack path.
- Faithfulness alone is insufficient for claim systems (stale/wrong corpus still “faithful”); pair with factual correctness vs gold and/or human review for high-risk actions.

### Gaps
- No consensus numeric thresholds for “production-ready” faithfulness/nDCG across industries.
- Sparse public data on real plant/contact-center p95 retrieval SLOs with ACL filtering enabled (most published numbers omit security trimming cost).

---

## Permissions filtering before LLM context; multi-tenant retrieval isolation?

### Takeaway
Production consensus is hard: enforce tenant + user ACLs **at retrieval time** (early-binding security trimming / query filters / separate namespaces)—never rely on the LLM or post-hoc filtering alone; encapsulate access behind a gatekeeper API and keep permission metadata on every chunk.

### Cited Findings
- Azure Architecture Center (secure multitenant RAG): apply filtering on **every** retrieval; store-per-tenant vs shared multitenant stores (shared stores require tenant discriminator + user filters on every request); recommend an API gatekeeper that routes stores, enforces trimming, and logs grounding access for audit; do not let app code query stores directly. — [Design a Secure Multitenant RAG Inferencing Solution](https://learn.microsoft.com/en-us/azure/architecture/ai-ml/guide/secure-multitenant-rag)
- OWASP RAG Security Cheat Sheet: inherit ACLs to **every vector chunk**; enforce at retrieval (permissions change after ingest); tenant isolation via namespaces/collections; **don’t** rely on post-retrieval filter alone (leaks similarity scores of restricted docs); **don’t** rely on the LLM to enforce access; log identity + ACL metadata of retrieved chunks; re-sync when source ACLs change. — [OWASP RAG Security Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/RAG_Security_Cheat_Sheet.html)
- Enterprise search early-binding pattern: document index stores allow/deny ACL tokens; principal index maps user→groups (transitive hull); at query time enrich filter: `(query) AND (allow_acl:…) AND NOT (deny_acl:…)`—same pattern applies to vector search with filterable engines. — [RheinInsights Permission-Based RAG](https://www.rheininsights.com/blog/en/Permission-Based%2BRetrieval%2BAugmented%2BGeneration%2BRAG.php)
- Azure AI Search (REST 2025-05-01-preview): native Microsoft Entra ACL/RBAC metadata with query-time token validation and automatic security trimming; ADLS Gen2 indexer can capture ACLs; permission resync without full content re-crawl (`/resync` options: permissions). — [Entra document-level security in Azure AI Search](https://techcommunity.microsoft.com/blog/azure-ai-foundry-blog/announcing-enterprise-grade-microsoft-entra-based-document-level-security-in-azu/4418584)
- AWS SaaS pattern: multi-tenant RAG with Bedrock + OpenSearch using JWT and fine-grained access control roles per tenant (`tenant_id` attribute mapping). — [AWS multi-tenant RAG with JWT](https://aws.amazon.com/blogs/machine-learning/multi-tenant-rag-implementation-with-amazon-bedrock-and-amazon-opensearch-service-for-saas-using-jwt/)

### Inferences
- **Demo systems**: single shared index, no ACLs, “filter in prompt.”
- **Production claim/action systems**: identity → principal expansion → filtered hybrid retrieval → only then evidence pack/LLM; graph expansion must also be ACL-aware (neighbor nodes inherit or re-check permissions) or expansion becomes a bypass.
- Framework hybrid helpers that disable metadata filters when hybrid is on (Neo4j+LlamaIndex) are a footgun for enterprise ACL—prefer engines that fuse and filter in one query plan.

### Gaps
- Few public writeups of ACL-aware **graph expansion** (one-hop neighbors) under deny ACLs; most guidance covers vector/keyword document indexes.
- Limited quantitative latency cost of large ACL OR-clauses vs namespace isolation at 10M+ chunks.

---

## Industrial/manufacturing knowledge assistant case studies?

### Takeaway
2025–2026 shows multiple manufacturing GraphRAG/hybrid assistants—Bosch production-line SuSi-RAG is the strongest in-use case; Mintres and Elektroautomatik are solid academic/prototype studies—generally stronger on maintenance Q&A quality than on full production ACL/claim stacks.

### Cited Findings
- **SuSi-RAG (Bosch, hybrid Graph RAG for equipment maintenance)**: subgraph-similarity matching for maintenance records; PoC top-1 retrieval **96.2%** vs Azure AI Search vector+rerank baseline **61.5%** (26 expert queries); expert-rated answer quality 44.9%→84.1%. In-use on an active Bosch line **>8 months**, **10,664** Q&A across **8,034** sessions (as of April 2026 reporting); users flagged 529; experts confirmed **400** incorrect → **3.75%** confirmed error rate (96.25% is an **upper bound**, unflagged answers not verified). Operational feedback loop for knowledge gaps and error mapping. Addresses complex causal chains and cross-domain synthesis where vector RAG is weak. — [SuSi-RAG (arXiv PDF)](https://arxiv.org/pdf/2611.30588)
- **Mintres BV (Ion Beam Machine fault diagnosis)**: GraphRAG over multilingual maintenance logs (Dutch) + English manuals; LLM few-shot + BAML entity extraction accuracy **>69%**; conversational troubleshooting linking symptoms→causes→actions; thesis + industry brief. — [Mintres thesis abstract](https://essay.utwente.nl/essays/108118); [FIP TechInno brief PDF](https://fip.utwente.nl/wp-content/uploads/2025/07/IN15_TECHINNO_GraphRAG-Mintres_Wan_EN.pdf)
- **Elektroautomatik (Swedish manufacturing automation)**: Neo4j GraphRAG chatbot over bilingual OneNote knowledge bank; evaluated with RAGAS (context precision/recall, semantic similarity, factual correctness, faithfulness); **bilingual GraphRAG** best overall (reported factual correctness up to ~0.89 in synthesis sources); prototype not full production app. — [DiVA fulltext thesis PDF](https://his.diva-portal.org/smash/get/diva2:2096121/FULLTEXT01.pdf)
- Vendor/engineering marketing: hybrid graph+vector for machines/parts/incidents/procedures (illustrative, lighter evidence). — [Koyotec GraphRAG knowledge engine](https://www.koyotec.digital/engineering/en/ai/graphrag-knowledge-engine/)
- Adjacent industrial telecom: ORAN Hybrid GraphRAG factual correctness gains (~+8%) on standards QA—relevant to industrial networking stacks but not shopfloor maintenance. — [ORAN hybrid RAG (arXiv:2507.03608)](https://arxiv.org/abs/2507.03608)
- SAP Practical GraphRAG targets enterprise ERP/legacy migration (finance/procurement/HR/manufacturing modules cited as motivation), with hybrid RRF retrieval—enterprise software domain rather than a named plant case study. — [Towards Practical GraphRAG (arXiv:2507.03226)](https://arxiv.org/abs/2507.03226)

### Inferences
- Manufacturing assistants benefit most from graph structure for **fault chains** and **cross-document procedures**; bilingual/multilingual retrieval is a recurring real requirement.
- Even the best in-use case (Bosch) reports user-flag-based error rates, not full gold-label faithfulness audits or ACL isolation details—treat as strong operational evidence, not a complete claim-system blueprint.
- Academic prototypes (Mintres, Elektroautomatik) validate GraphRAG value but remain below production ACL/evidence-bundle maturity.

### Gaps
- Scarcity of public manufacturing case studies that document **permissions filtering**, multi-tenant plant isolation, or evidence bundles for regulated actions (e.g., lockout/tagout advice).
- Limited published latency SLOs for shopfloor voice assistants combining ASR prefetch with hybrid graph retrieval.

---

## Cross-cutting: demo-quality vs production ACL/claim systems (and what remains research-grade)

### Takeaway
Ship hybrid BM25+vector+RRF+rerank with ACL-trimmed retrieval and deterministic evidence packs for production; treat full GraphRAG community summarization, automatic contradiction resolution, abductive missing-premise generation, and cryptographic citation receipts as optional/research until domain ROI and governance are proven.

### Cited Findings
- Cost/quality spectrum: full GraphRAG indexing ≫ LazyGraphRAG/vector indexing; DRIFT/LazyGraphRAG exist specifically because classic GraphRAG query/index costs are high. — [LazyGraphRAG](https://www.microsoft.com/en-us/research/blog/lazygraphrag-setting-a-new-standard-for-quality-and-cost/); [DRIFT Search](https://www.microsoft.com/en-us/research/blog/introducing-drift-search-combining-global-and-local-search-methods-to-improve-quality-and-efficiency/)
- Security sources unanimously reject LLM-enforced ACL and post-only filtering. — [OWASP RAG Security](https://cheatsheetseries.owasp.org/cheatsheets/RAG_Security_Cheat_Sheet.html); [Azure secure multitenant RAG](https://learn.microsoft.com/en-us/azure/architecture/ai-ml/guide/secure-multitenant-rag)
- Contradiction/sufficiency automation: LLMs as validators still miss many contradictions (low recall); three-way NLI and calibrated abstention are active research. — [Contradiction Detection (arXiv:2504.00180)](https://arxiv.org/abs/2504.00180); [HALT-RAG](https://arxiv.org/abs/2509.07475); [Abductive premises](https://arxiv.org/html/2511.04020)
- RAGAS caveats documented by practitioners (circular LLM judging, weak real-world correlation). — [Elastic RAGAS blog](https://www.elastic.co/search-labs/blog/elasticsearch-ragas-llm-app-evaluation)

### Inferences
| Layer | Demo-quality | Production claim/action |
| --- | --- | --- |
| Retrieval | Vector-only or unfiltered GraphRAG | BM25+dense+RRF → rerank → optional bounded graph expand |
| AuthZ | None / prompt trust | Early-binding ACL + tenant isolation before context pack |
| Evidence | Soft citations | Bundle-before-gen + run-card / audit log |
| Sufficiency | Always answer | Coverage/conflict gates + human REVIEW |
| Eval | Single RAGAS score | Recall@k + faithfulness + factual/human + p95 latency |
| Voice | Wait for final ASR | Partial-ASR speculate + semantic cache + miss fallback |

### Gaps
- Unified public reference architecture combining ACL-trimmed hybrid retrieval, evidence bundles, voice speculative cache, and manufacturing KG maintenance feedback loops was not found as a single primary source; pieces exist separately as of 2025–2026.
