# Relate vs mainstream and embedded graph databases (2025–2026)

## What is Relate: positioning, license, bindings, storage, query language, indexes

### Takeaway
Relate (relatedb/Relate) is a newly public (Nov 2026) Apache-2.0, Rust-written, **embedded single-process property-graph engine** aimed at agent-local workloads: Cypher 25, in-RAM working set, `.rl`/directory/WAL+Parquet durability, first-class Go (cgo) plus Python/Node/Rust/Java/.NET/Swift/C/WASM, with native vector + full-text `SEARCH` (hybrid fusion is preview). Docs are unusually explicit about non-goals (no multi-tenant server, no clustering, one graph per store).

### Cited Findings
- Positioning: “embedded local, agent-native graph database supporting Cypher 25”; “query it in Cypher, embed it anywhere, deploy nothing”; optional one-process server speaking Bolt, HTTP, and MCP — [GitHub relatedb/relate](https://github.com/relatedb/relate)
- Explicit non-goals in README: working set fits in memory; one graph per store; a single user or agent per process; “not a larger-than-memory warehouse, an analytics engine, or a multi-tenant server” — [GitHub relatedb/relate](https://github.com/relatedb/relate); [docs/limitations.md](https://raw.githubusercontent.com/relatedb/relate/main/docs/limitations.md)
- License: Apache License 2.0; binary `--version` prints “Apache 2.0”; crates/npm declare Apache-2.0 — [Project reference](https://relatedb.ai/docs/reference/project/)
- Governance/docs thinness signals: no published release cadence; security reports “No address yet”; external PRs not accepted (“Pull requests from outside the maintainer team: No”); issues only; ADRs in `docs/adr/` — [Project reference](https://relatedb.ai/docs/reference/project/)
- Language/runtime: written in Rust; clients cover Python (`relate-db`), Node (`@relate/relate`), browser WASM, Rust crate, Java, .NET, **Go**, Swift, C — [Project reference](https://relatedb.ai/docs/reference/project/); [GitHub relatedb/relate](https://github.com/relatedb/relate)
- Go binding: module `github.com/relatedb/relate/clients/go`, Go 1.22+, **cgo over `librelate_ffi`**, synchronous calls, typed value walker (no JSON); `Open` / `OpenReadOnly`, `Connect`, `Query`/`QueryParams`, `Begin`/`Commit`/`Rollback`; Database shareable across goroutines, Connections caller-serialized; vector + full-text SEARCH supported via C ABI — [Go API](https://relatedb.ai/docs/reference/api/go/)
- Storage model: store is a directory, a single `.rl` file, or `:memory:`; durability via fsync’d WAL + Parquet checkpoints (or `graph.json` codec); live graph held entirely in RAM; no paging/buffer pool/spill — [GitHub relatedb/relate](https://github.com/relatedb/relate); [docs/limitations.md](https://raw.githubusercontent.com/relatedb/relate/main/docs/limitations.md)
- Query language: Cypher 25 (`ALTER DATABASE … SET DEFAULT LANGUAGE CYPHER 25` is the only admitted language value); openCypher TCK compliance claims were retired from product marketing; engine still measures coverage via Neo4j-synced suites — [docs/limitations.md](https://raw.githubusercontent.com/relatedb/relate/main/docs/limitations.md)
- Indexes — vector: `CREATE VECTOR INDEX … ON (prop)` with cosine/euclidean; docs state **exact nearest-neighbor** (scores every indexed vector, top `LIMIT`); dimensions 1–4096; HNSW option keys exist but are “stored and reported only, the search does not use [them]” — [Search reference](https://relatedb.ai/docs/reference/cypher/search/); [Vector search guide](https://relatedb.ai/docs/guides/cypher/vector-search/)
- Indexes — FTS: `CREATE FULLTEXT INDEX`; BM25 scores; wildcards/fuzzy; calibrated against Neo4j full-text scores — [Search reference](https://relatedb.ai/docs/reference/cypher/search/)
- Hybrid: `SEARCH … COMBINE (… VECTOR …, … FULLTEXT …) USING WRRF` behind preview `RELATE_PREVIEW=hybrid-search`; equivalent `CALL` weighted-fusion without opt-in — [Search reference](https://relatedb.ai/docs/reference/cypher/search/); known preview features list includes `hybrid-search`, `vortex-store`, `ontology`, etc. — [Project reference](https://relatedb.ai/docs/reference/project/)
- Agent-oriented controls: optional `--safe` / `RELATE_SAFE_MODE` refuses unlabeled `CREATE`/`MERGE` and `MATCH` without `LIMIT`/reducing aggregate; agent skill install for coding agents — [docs/limitations.md](https://raw.githubusercontent.com/relatedb/relate/main/docs/limitations.md); [GitHub relatedb/relate](https://github.com/relatedb/relate)
- Concurrency (documented): one process per directory-backed DB; concurrent threads may read; overlapping writers get `write-write conflict` at WAL append (retryable); process-wide **256 in-flight snapshot pins**; no RBAC/auth/clustering in embedded engine — [docs/limitations.md](https://raw.githubusercontent.com/relatedb/relate/main/docs/limitations.md)
- Earlier name: releases ≤0.16.1 published as **cypherlite**; first release named relate restarted at 0.1.0; docs verified against relate **1.4.0 / 1.4.1** — [Project reference](https://relatedb.ai/docs/reference/project/); [docs/limitations.md](https://raw.githubusercontent.com/relatedb/relate/main/docs/limitations.md)

### Inferences
- For a **Go-owned voice-agent backend**, Relate’s cgo embed path is a first-class fit for low round-trip retrieval (in-process, no Bolt hop) and for **confirm-gated writes** via explicit `Begin`/`Commit` or app-level “draft then commit” after human confirmation — Conflict/`Retryable` on write-write is designed for that retry loop.
- Exact vector NN + in-RAM graph favors small/medium tenant graphs with predictable latency; HNSW keys being unused means large embedding sets may not scale like FalkorDB/Neo4j approximate indexes (documented fact → capacity planning implication).
- Docs are detailed on engine limits/ADRs but **thin on production ops, security contact, and community contribution path** — treat maturity/ops risk as higher than feature completeness suggests.

### Gaps
- No independent third-party audit of Cypher 25 completeness vs Neo4j after TCK claim retirement.
- No published sizing guide mapping node/rel counts → RSS beyond release-note microbenchmarks.
- Unclear production readiness of optional Bolt/HTTP/MCP serve surface vs pure embed for multi-client Go services.


## How Relate compares to Neo4j, Memgraph, FalkorDB, Kuzu, DuckPGQ, Neptune, TigerGraph for agent/RAG

### Takeaway
As of late 2026, agent/GraphRAG stacks cluster around **server graphs with native vector indexes** (Neo4j, FalkorDB, Memgraph, TigerGraph, Neptune Analytics) versus **embedded** engines (Relate; Kuzu archived Oct 2025 → LadybugDB fork). Relate uniquely combines Apache-2.0 + Cypher 25 + embed + Go among actively documented options; FalkorDB wins multi-graph tenancy; Neo4j wins ecosystem; Kuzu is no longer a safe new dependency.

### Cited Findings

#### Positioning matrix (documented attributes)
- **Relate**: embedded, in-RAM, Cypher 25, Apache-2.0, vector+FTS+hybrid-preview, Go cgo, one graph/store, agent-safe mode — [GitHub relatedb/relate](https://github.com/relatedb/relate); [Project](https://relatedb.ai/docs/reference/project/); [Search](https://relatedb.ai/docs/reference/cypher/search/)
- **Neo4j**: disk page-cache JVM server; Cypher/GQL trajectory; Community GPLv3 + commercial Enterprise; richest GraphRAG ecosystem (`neo4j-graphrag`, LangChain/LlamaIndex); native vector search (2026: quantized vectors GA noted in secondary sources); clustering/HA in Enterprise — [dreaming.press comparison](https://dreaming.press/posts/neo4j-vs-falkordb-vs-memgraph.html); [menuagentic Neo4j/FalkorDB/Memgraph/Ladybug](https://menuagentic.com/blogs/neo4j-vs-memgraph-vs-falkordb-vs-ladybugdb/)
- **Memgraph**: C++ in-memory-first server, Cypher-compatible, BSL 1.1 (Apache 2.0 in 2030 per secondary source); native vector; multi-tenancy is **Enterprise** (isolated DBs under `databases/`) — [Memgraph multi-tenancy docs](https://memgraph.com/docs/database-management/multi-tenancy); [dreaming.press](https://dreaming.press/posts/neo4j-vs-falkordb-vs-memgraph.html)
- **FalkorDB**: Redis/Valkey module, GraphBLAS sparse matrices, OpenCypher subset, **SSPLv1**; native HNSW vector (1–4096 dims) + FTS; marketed for **thousands / 10,000+ isolated graphs per instance**; GraphRAG-SDK / Graphiti default backend in secondary analyses — [FalkorDB product](https://www.falkordb.com/graph-database/); [FalkorDB vector index docs](https://docs.falkordb.com/cypher/indexing/vector-index); [FalkorDB vs Neo4j blog](https://www.falkordb.com/blog/falkordb-vs-neo4j-for-ai-applications/)
- **Kuzu**: MIT embedded Cypher + vector/FTS; **archived Oct 10, 2025** (read-only); Graphiti marked Kuzu driver deprecated; successor fork **LadybugDB** (MIT, embedded, single-writer write txn) — [kuzudb/kuzu](https://github.com/kuzudb/kuzu/); [FalkorDB Kuzu migration post](https://www.falkordb.com/blog/kuzudb-to-falkordb-migration/); [Ladybug concurrency](https://docs.ladybugdb.com/concurrency/); [menuagentic](https://menuagentic.com/blogs/neo4j-vs-memgraph-vs-falkordb-vs-ladybugdb/)
- **DuckPGQ**: DuckDB SQL/PGQ extension; strong for SQL-standard pattern matching / analytics on single node; weak for distributed scale and persistent S3-native graph indexes; community benchmarks show competitive multi-hop latency vs Neo4j on laptop — [graph-research scorecard](https://github.com/tamnd/graph-research/blob/main/docs/research/system-landscape-scorecard.md); [prrao87/graph-benchmark](https://github.com/prrao87/graph-benchmark)
- **Amazon Neptune**: managed AWS; Bedrock Knowledge Bases **GraphRAG GA Mar 2025** with Neptune Analytics (auto entity/relationship graph + semantic chunk retrieval + neighborhood expansion) — [AWS blog](https://aws.amazon.com/blogs/machine-learning/announcing-general-availability-of-amazon-bedrock-knowledge-bases-graphrag-with-amazon-neptune-analytics/)
- **TigerGraph**: MPP native graph; TigerVector in v4.2 (Dec 2024) adds embedding type + vector+GSQL hybrid; vendor arXiv claims higher vector QPS than Neo4j/Neptune on SIFT/Deep100M; official `tigergraph/graphrag` project — [TigerVector paper](https://arxiv.org/html/2501.11216v1); [tigergraph/graphrag](https://github.com/tigergraph/graphrag/)

#### Popularity (not technical fitness)
- DB-Engines graph ranking **Oct 2026**: Neo4j #1 (48.88), Amazon Neptune #5 (2.83), TigerGraph #10 (1.95), Memgraph #12 (1.89), FalkorDB #22 (0.35); **Relate not listed** in the excerpted top ranks — [DB-Engines graph ranking](https://db-engines.com/en/ranking/graph+dbms)

#### License landscape for agent products (secondary but widely cited)
- After Kuzu archive, permissive actively maintained GraphRAG options narrowed; Neo4j GPLv3 Community, Memgraph BSL, FalkorDB SSPL called out as restrictive for SaaS embedding — [dreaming.press](https://dreaming.press/posts/neo4j-vs-falkordb-vs-memgraph.html). Relate’s Apache-2.0 is a documented counterexample among new engines — [Project](https://relatedb.ai/docs/reference/project/).

### Inferences
- **Voice-agent retrieval latency**: Relate (embed) and FalkorDB/Memgraph (in-memory servers) are architecturally closer to sub-10–100ms local hops than Neptune/managed Neo4j Aura (network + cold JVM). Exact Relate NN may be fine for tens/hundreds of thousands of vectors; approximate HNSW (FalkorDB/Neo4j) wins at millions.
- **Confirm-gated writes**: Relate’s single-writer conflict + explicit transactions map cleanly to “propose → confirm → commit”; server graphs need app-level draft graphs or uncommitted staging labels plus RBAC.
- **RAG hybrid**: all of Neo4j, FalkorDB, Memgraph, Relate, TigerGraph document vector+graph composition; Relate hybrid WRRF is preview; Neptune GraphRAG is managed pipeline-first rather than DIY Cypher.

### Gaps
- No head-to-head public latency benchmark including Relate vs FalkorDB/Neo4j on the same GraphRAG workload.
- DuckPGQ and TigerGraph agent-memory ecosystem depth (LangChain/Mem0/Graphiti) is thinner in independent sources than Neo4j/FalkorDB.
- Memgraph “one graph per instance” vs Enterprise multi-DB claims conflict across secondary blogs vs official docs — prefer official Enterprise multi-tenancy page for product decisions.


## Real constraints of embedded in-process graphs vs server graphs

### Takeaway
Embedded engines (Relate, Ladybug/Kuzu lineage) trade ops simplicity and micro-latency for **memory-bound working sets, single-process/single-writer limits, no clustering, and weak multi-tenant server features**. Server graphs add HA, RBAC, multi-client networking, and (sometimes) multi-graph tenancy at the cost of deploy/latency overhead.

### Cited Findings
- Relate: whole graph in RAM; no spill; optional logical graph size cap; one process per directory store; overlapping writers → `write-write conflict`; 256 concurrent snapshot pins; no RBAC/auth/remote/composite/sharded DBs in embedded scope — [docs/limitations.md](https://raw.githubusercontent.com/relatedb/relate/main/docs/limitations.md)
- Ladybug (Kuzu successor): one `READ_WRITE` Database object OR multiple `READ_ONLY`; multiple Connections OK from one Database; **only one write transaction at a time** (extra writers rejected immediately) — [Ladybug concurrency](https://docs.ladybugdb.com/concurrency/); [Ladybug transactions](https://docs.ladybugdb.com/cypher/transaction/); [learn tutorial](https://spareilleux.github.io/learn/ladybugdb/08-persistence/)
- Neo4j embedded blog (vendor): argues multi-tenant physical isolation via multiple active databases as differentiator vs other embedded graphs — [Neo4j embedded blog](https://neo4j.com/blog/graph-database/neo4j-as-an-embedded-database-what-to-look-for-in-an-embedded-graph-database/)
- FalkorDB/Memgraph servers: in-memory with disk persistence; multi-client via Redis protocol / Bolt; still RAM-sized working sets for primary copy; clustering/sharding marketed for scale-out (FalkorDB shards/replicas; Neo4j Enterprise clustering) — [FalkorDB product](https://www.falkordb.com/graph-database/); [dreaming.press](https://dreaming.press/posts/neo4j-vs-falkordb-vs-memgraph.html)
- Community multi-hop latency (laptop, not Relate): embedded engines (Ladybug, DuckPGQ, lance-*) often much lower ms than Neo4j CE Docker on same Mac — [prrao87/graph-benchmark](https://github.com/prrao87/graph-benchmark)

### Inferences
- For voice agents: **read path** benefits from embed (no network); **write path** must serialize confirm-gated commits (single writer). Concurrent speculative writes need queueing/retry.
- Horizontal scale of tenants is either **many processes/directories** (Relate) or **many named graphs in one server** (FalkorDB) or **logical labels** (Neo4j).
- Memory is the hard ceiling for Relate/FalkorDB/Memgraph-style designs; Neo4j page cache and DuckDB/DuckPGQ analytics spill patterns are the escape hatches for >RAM.

### Gaps
- Relate does not document multi-process read replicas or file locking semantics beyond “one writing open across every process” (Go limits page) — [Go API limits](https://relatedb.ai/docs/reference/api/go/).
- No published guidance comparing cold-start latency of Relate directory open vs FalkorDB Redis load vs Neo4j JVM warm-up for voice wake paths.


## Multi-tenant graph isolation patterns

### Takeaway
Teams use three patterns: (1) **physical** separate DB/directory/process per tenant, (2) **named multi-graph** in one server (FalkorDB; Memgraph Enterprise DBs; Neo4j multi-database), (3) **logical** `tenantId` labels/properties with constrained indexes and guarded traversals. Relate’s documented model forces pattern (1) (or labels inside one graph without engine enforcement).

### Cited Findings
- Relate: exactly three fixed namespaces (`neo4j`, `system`, `system_ontologies`); **one graph per store**; no CREATE/DROP DATABASE; no composite/federated; multi-database switching withdrawn — [docs/limitations.md](https://raw.githubusercontent.com/relatedb/relate/main/docs/limitations.md). Practical isolation = separate directory/`.rl` per tenant/agent process.
- FalkorDB: each customer/agent/session in a dedicated graph; queries scoped to one graph; “thousands” / vendor “10,000+” graphs per deployment — [FalkorDB product](https://www.falkordb.com/graph-database/); [FalkorDB cloud features](https://docs.falkordb.com/cloud/features); [FalkorDB vs Neo4j](https://www.falkordb.com/blog/falkordb-vs-neo4j-for-ai-applications/)
- Memgraph Enterprise: isolated databases, separate storage under `databases/`, no cross-database queries, optional per-DB RAM tenant profiles — [Memgraph multi-tenancy](https://memgraph.com/docs/database-management/multi-tenancy)
- Neo4j logical isolation pattern: mandatory `tenantId`, composite NODE KEY, re-assert tenant on every hop; parameterize `$tenantId`; avoid per-tenant labels for plan reuse; dedicated DB per tenant only scales to tens of tenants ops-wise — [graph-data-modeling.org](https://www.graph-data-modeling.org/neo4j-graph-schema-design-architecture/graph-partitioning-strategies/best-practices-for-multi-tenant-graph-schema-isolation/)
- Neo4j vendor claim: multi-active databases for physical tenant isolation in embedded/server product line — [Neo4j embedded blog](https://neo4j.com/blog/graph-database/neo4j-as-an-embedded-database-what-to-look-for-in-an-embedded-graph-database/)
- RDF/Postgres-style: named graphs + RLS + quotas (pg_ripple) as another physical/logical hybrid — [pg_ripple multi-tenant graphs](https://trickle-labs.github.io/pg-ripple/features/multi-tenant-graphs.html)

### Inferences
- Go voice-agent SaaS with hard isolation + Relate → **directory-per-tenant** (or per-session) opened in-process; scale with process pool / shard hosts; confirm-gated writes stay local to that store.
- If tenant count is large and graphs tiny, FalkorDB’s many-graphs-per-instance is the documented architectural match; Relate would multiply OS processes/files.
- Logical `tenantId` inside one Relate graph is possible but **undocumented as a supported tenancy feature** and lacks RBAC — isolation becomes application-only (higher leak risk).

### Gaps
- No Relate-authored tenancy guide or recommended directory layout for multi-tenant agents.
- Independent validation of FalkorDB “10,000+ graphs” performance under mixed vector+traversal load not found in this pass.


## Public benchmarks, GitHub activity, production case studies for Relate

### Takeaway
Relate shows **high early GitHub activity for a brand-new org (created Nov 2026)** and **self-published microbenchmarks in release notes**, but **no independent benchmarks and no verified production case studies** for relatedb/Relate (CRM “Relate” case studies are a different product).

### Cited Findings
- GitHub: `relatedb/relate` — Apache-2.0; homepage relatedb.ai; created **2026-11-04**; ~**502 stars**, ~49 forks, ~17 open issues (snapshot from search fetch); org also has relate-web, relate-gram, forks of graphiti/cognee — [GitHub relatedb/relate](https://github.com/relatedb/relate); [GitHub org relatedb](https://github.com/relatedb)
- Self-reported performance (release notes, not independent):
  - v1.3.0: 1M-node load via `CALL {} IN TRANSACTIONS` — **4.98 s**, **0.99 GB peak RSS** — [Releases](https://github.com/relatedb/relate/releases)
  - v1.2.0: checkpoint reopen **1225 ms → 461 ms** (2.66×); aggregation group-by **17.3 → 6.2 ms**; selective rel aggregation **16.0 → 1.0 ms** — [Releases](https://github.com/relatedb/relate/releases)
  - v1.3.0: warm plan-cache planning **6.5 µs → 0.7 µs p50** — [Releases](https://github.com/relatedb/relate/releases)
- Docs maturity: extensive relatedb.ai references (project, Go API, SEARCH, ADRs, limitations) verified against 1.4.x — [Project](https://relatedb.ai/docs/reference/project/)
- **Not Relate DB**: relate.so CRM customer stories (BBROS, TeamSparta, Crescent Seoul) are a different company/product — [relate.so BBROS](https://www.relate.so/customers/bbros)
- DB-Engines: Relate not appearing in Oct 2026 top graph ranks excerpt — [DB-Engines](https://db-engines.com/en/ranking/graph+dbms)
- External PRs disabled; contribution surface = issues only — [Project](https://relatedb.ai/docs/reference/project/)

### Inferences
- Treat Relate as **early but documentation-rich** (unusual for star count / age); suitable for prototype Go agent memory with explicit risk of breaking changes (changelog marks Breaking even in 1.x minors historically).
- For production voice agents, require own latency SLOs (p50/p99 retrieval under concurrent reads + gated write queue) rather than relying on release-note numbers.
- Confusing “Relate” brand with CRM in search results is a research hazard — filter by relatedb.ai / relatedb GitHub.

### Gaps
- No LDBC / Linked Data Benchmark Council public numbers for Relate.
- No published production deployments, customer logos, or postmortems for relatedb/Relate as of this research pass.
- Star/fork counts move quickly; re-check GitHub at decision time.
- Security disclosure channel still missing per docs — material gap for production adoption.


## Implications for voice-agent retrieval latency and confirm-gated writes (synthesis)

### Takeaway
Relate is a strong **documented fit for Go-owned, low-latency, confirm-gated agent memory** when each agent/tenant graph fits RAM and writes can be single-flighted; choose FalkorDB/Neo4j/Memgraph/Neptune when you need many concurrent writers, managed HA, or large approximate-vector corpora.

### Cited Findings
- In-process Go queries (no server hop); Concurrent readers; write-write conflicts retryable; explicit transactions; Safe Mode for agent query shape — [Go API](https://relatedb.ai/docs/reference/api/go/); [docs/limitations.md](https://raw.githubusercontent.com/relatedb/relate/main/docs/limitations.md)
- Vector `SEARCH` + graph `MATCH` in one statement; hybrid WRRF preview — [Search reference](https://relatedb.ai/docs/reference/cypher/search/)
- Contrasting multi-writer / multi-graph server options — [FalkorDB](https://www.falkordb.com/graph-database/); [Memgraph multi-tenancy](https://memgraph.com/docs/database-management/multi-tenancy); [AWS Neptune GraphRAG](https://aws.amazon.com/blogs/machine-learning/announcing-general-availability-of-amazon-bedrock-knowledge-bases-graphrag-with-amazon-neptune-analytics/)

### Inferences
- **Latency path**: keep hot tenant store open in the Go process; use parameterized `SEARCH`+`MATCH` with hard `LIMIT`; avoid reopen-per-turn (checkpoint reopen still hundreds of ms in self-benchmarks).
- **Confirm-gated writes**: stage proposed triples in app memory or a side draft store; on confirm, `Begin` → mutate → `Commit`; on conflict, retry; never let the LLM autocommit unlabeled bulk `CREATE` without Safe Mode / schema gates.
- **Tenancy**: directory-per-tenant for Relate; migrate to FalkorDB-style multi-graph only if tenant count × process overhead becomes the bottleneck.

### Gaps
- No measured voice-turn p99 budgets published for Relate under concurrent STT/LLM load.
- Interaction of MCP serve mode with confirm-gated human-in-the-loop flows not documented in depth.
