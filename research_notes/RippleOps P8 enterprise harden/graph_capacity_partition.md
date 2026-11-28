# Capacity planning & partitioning for single-process in-memory graph DBs (Relate-like) — RippleOps P8

## How do embedded/in-memory graphs fail under growth?

### Takeaway
Relate-class engines fail first by exhausting process RAM (whole graph + indexes stay resident, no spill), then by single-writer / single-process contention and reopen cost—not by “disk fill.” Soft logical caps and process RSS circuit breakers convert silent OOM kills into rejectable `capacity` errors before the kernel intervenes.

### Cited Findings
- Relate holds the entire open graph and indexes in RAM; there is no buffer pool, paging, or spill to disk, so the working set must fit in process memory — [Relate limitations](https://relatedb.ai/docs/reference/limitations/); [Relate limits and sizing](https://relatedb.ai/docs/reference/storage/limits-and-sizing/)
- Without a logical size cap, the process grows until the machine runs out of memory; with `--logical-graph-size-limit` / `RELATE_LOGICAL_GRAPH_SIZE_LIMIT`, growing writes fail with `capacity exceeded: used=… limit=…` (exit code 1, kind `capacity`, `retryable: false`) while reads and deletes still run — [Relate sizing guide](https://relatedb.ai/docs/guides/operate/sizing-and-memory/); [Relate limits and sizing](https://relatedb.ai/docs/reference/storage/limits-and-sizing/)
- Opening a store already over the cap still loads the whole graph; until deletes free room, every non-delete write fails (including SET/REMOVE that do not grow the graph) — [Relate sizing guide](https://relatedb.ai/docs/guides/operate/sizing-and-memory/)
- Process RSS is **higher** than logical size: once loaded ≈ **1.22–1.54×** logical (cypherlite 0.16.1 measurement); open/decode peak for large graphs ≈ **1.23×** logical at 1M nodes (relate 1.2.0); small stores can peak **2.45×** because process baseline dominates — [Relate sizing guide](https://relatedb.ai/docs/guides/operate/sizing-and-memory/)
- Disk size is **not** a memory guide: a 1M-node worked example was **~167 MB** on disk (`.rl`) but **~2.03 GB** logical in RAM — [Relate sizing guide](https://relatedb.ai/docs/guides/operate/sizing-and-memory/)
- Per-element logical costs (relate 1.2.0 measurements): node +1 label ≈ 173 B; rel with no props ≈ 208–373 B depending on degree; 384-float embedding property ≈ **3,144 B**; range index entry ≈ 61–64 B — [Relate sizing guide](https://relatedb.ai/docs/guides/operate/sizing-and-memory/)
- Fixed engine traps under growth: one WAL commit record max **64 MiB**; expression value default **256 MiB**; concurrent snapshot pins process-wide **256**; one writing open per directory store across processes — [Relate limits and sizing](https://relatedb.ai/docs/reference/storage/limits-and-sizing/); [Relate Go API limits](https://relatedb.ai/docs/reference/api/go/); prior Relate research note — [relate_graph_databases.md](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/docs/research/notes/relate_graph_databases.md)
- Self-published reopen cost: checkpoint reopen improved **1225 ms → 461 ms** in v1.2.0 release notes (still hundreds of ms)—cold open is a latency cliff if LRU thrashing — [Relate releases](https://github.com/relatedb/relate/releases); [relate_graph_databases.md](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/docs/research/notes/relate_graph_databases.md)
- Memgraph (in-memory-first server) documents the same class of failure: HOT tenants keep full graphs in RAM; instance `--memory-limit` aborts queries that need more memory; without per-tenant profiles one tenant can starve others — [Memgraph storage memory usage](https://github.com/memgraph/documentation/blob/main/pages/fundamentals/storage-memory-usage.mdx); [Memgraph multi-tenancy](https://memgraph.com/docs/database-management/multi-tenancy)
- LadybugDB / Kuzu lineage **does** page via a buffer pool (default **80% of physical RAM**), so OOM mode differs (pool thrashing / I/O) from Relate’s all-resident model — [Ladybug CLI](https://docs.ladybugdb.com/client-apis/cli/); [Kuzu system config](https://deepwiki.com/kuzudb/kuzu/3.1-client-context-and-main-apis)
- Neo4j (page-cache server) fails differently: heap GC thrashing and page-cache misses under undersized configs rather than “whole DB must fit RAM”; vector indexes additionally consume OS memory outside page cache — [Neo4j memory configuration](https://neo4j.com/docs/operations-manual/current/performance/memory-configuration/)
- RippleOps already treats this as architectural law: graph+indexes in process memory; one writer per store; scale APIs/workers ≠ multi-writer Relate; decide partition/migrate **before** OOM — [TENANCY.md](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/docs/TENANCY.md); [ADR-010](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/docs/adr/ADR-010-architecture-lock-2026-11-28.md); [PRODUCTION_ARCHITECTURE.md](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/docs/PRODUCTION_ARCHITECTURE.md)

### Inferences
- **Primary failure sequence for RippleOps:** (1) relevance-gated T2 graph grows → logical size climbs; (2) open RSS ≈ 1.3–1.5× logical × N open tenants; (3) ingest peaks (index builds, large batch commits, embedding props) spike above steady state; (4) Linux OOM killer / container kill with no Cypher error if no logical cap; (5) secondary: write-write conflicts + 64 MiB WAL record refusals under unbatched ingest; (6) tertiary: LRU eviction (`RIPPLEOPS_TENANT_MAX_OPEN`) causes reopen latency storms.
- **P8 metric before OOM (Go):** enforce on **process RSS / cgroup `memory.current`**, not `runtime.MemStats` alone—Relate is **cgo**, so non-Go RSS dominates; Datadog and memlimiter both state Go heap metrics understate cgo/mmap RSS — [Datadog Go memory metrics](https://www.datadoghq.com/blog/go-memory-metrics/); [memlimiter](https://github.com/newcloudtechnologies/memlimiter)
- Size each tenant’s `RELATE_LOGICAL_GRAPH_SIZE_LIMIT` to ≈ **(tenant RSS budget) / 1.54**, leave headroom for expression workspace (default 256 MiB) and concurrent open tenants.

### Gaps
- No independent third-party RSS measurements for Relate 1.4.x under RippleOps-like Claim/Evidence/vector workloads (vendor sizing used 1.2.0 / cypherlite 0.16.1 mixes).
- Relate Go client docs for 1.2.0/1.4.0 do not clearly expose `OpenOptions.logical_graph_size_limit` in the published Go API synopsis (engine/CLI/env do); how RippleOps sets the cap via cgo needs verification in the FFI surface — [Go API](https://relatedb.ai/docs/reference/api/go/); [storage-engine.md](https://github.com/relatedb/relate/blob/main/docs/guides/storage-engine.md)


## Best practice: one store per tenant, capacity budgets, circuit breakers?

### Takeaway
For Relate, **one directory store per tenant (org)** is the only engine-enforced isolation pattern. Pair it with (a) per-store logical size caps, (b) process-wide open-tenant LRU + sum-of-budgets RSS ceiling, (c) ingest admission that rejects before OOM—mirroring Memgraph tenant profiles and Neo4j “dedicated DB for hard isolation” guidance.

### Cited Findings
- Relate: one graph per store; no CREATE/DROP DATABASE; no multi-tenant server features; practical isolation = separate directory/`.rl` per tenant — [Relate limitations](https://relatedb.ai/docs/reference/limitations/); [relate_graph_databases.md](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/docs/research/notes/relate_graph_databases.md)
- RippleOps already implements distributive multi-tenant: `RIPPLEOPS_STORE_PATH/{org_id}` via `TenantStores`; optional `RIPPLEOPS_TENANT_MAX_OPEN` LRU; seats/users in Postgres; `orgs.store_key` binding — [TENANCY.md](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/docs/TENANCY.md); [tenant_stores.go](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/services/graph/internal/graph/tenant_stores.go); [ADR-010](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/docs/adr/ADR-010-architecture-lock-2026-11-28.md)
- Memgraph Enterprise best practice for in-memory multi-tenancy: isolated DB per tenant under `databases/`; **tenant profiles** with `memory_limit` (e.g. gold 4096 MB, silver 2048 MB); any query (including reads) that would allocate past the cap is rejected; no data loss; idle tenants can `SUSPEND`/`RESUME` (HOT→COLD) to reclaim RAM — [Memgraph tenant profiles](https://memgraph.com/docs/database-management/tenant-profiles); [Memgraph multi-tenancy](https://memgraph.com/docs/database-management/multi-tenancy); [Memgraph 3.10 release](https://memgraph.com/blog/memgraph-3-10-release-multitenancy-graphrag-stability)
- Memgraph instance `--memory-limit` is a global ceiling (default ~90–100% of system RAM depending on swap); per-DB limits are additive discipline under that ceiling — [Memgraph storage memory usage](https://github.com/memgraph/documentation/blob/main/pages/fundamentals/storage-memory-usage.mdx)
- Neo4j modeling guidance: dedicated database per tenant = hard isolation but “does not scale past a few dozen tenants” ops-wise on one instance; logical `tenantId` + composite NODE KEY scales further but is application-enforced — [Multi-tenant graph schema isolation](https://www.graph-data-modeling.org/neo4j-graph-schema-design-architecture/graph-partitioning-strategies/best-practices-for-multi-tenant-graph-schema-isolation/)
- FalkorDB markets thousands / 10,000+ isolated graphs per instance as the multi-tenant scale path; cluster scale distributes **graphs**, not shards inside one graph — [FalkorDB product](https://www.falkordb.com/graph-database/); [FalkorDB multigraph topology](https://www.falkordb.com/news-updates/multigraph-topology-isolation-linear-scale/)
- Go circuit-breaker practice for cgo services: observe **RSS** (and report CGO separately); throttle admission when utilization → 1; `GOMEMLIMIT` alone does **not** account for Relate’s native heap — [memlimiter](https://github.com/newcloudtechnologies/memlimiter); [Datadog Go memory metrics](https://www.datadoghq.com/blog/go-memory-metrics/)
- RippleOps capacity model already lists soft max graph size, RSS per 1M nodes/rels, peak ingest RSS, backup size + restore/rebuild time — [ARCHITECTURE_REVIEW_V2.md](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/docs/ARCHITECTURE_REVIEW_V2.md)

### Inferences — Concrete P8 recommendations for RippleOps

| Knob | P8 recommendation | Rationale |
|---|---|---|
| Store layout | Keep **one Relate directory per org** (`store_key`); never shared writable dir across processes | Relate + ADR-010 |
| Per-tenant logical cap | Set `RELATE_LOGICAL_GRAPH_SIZE_LIMIT` (or FFI equivalent) per open: **default 512 MiB logical** for MVP orgs; **2–4 GiB** for enterprise tiers | Memgraph silver/gold pattern; Relate cap converts OOM→`capacity` |
| Per-tenant RSS budget | Budget **1.5× logical cap** steady + **+256 MiB** expression + **+20%** ingest peak → e.g. 512 MiB logical ≈ **~1.1 GiB RSS** reserved | Relate 1.22–1.54× ratio |
| Process RSS hard gate | Container/cgroup limit = Σ(open-tenant RSS budgets) + Go/runtime baseline (measure); reject new opens & ingest when `RSS ≥ 0.85 × limit` | memlimiter / Vitess-style load shed |
| Open limit | Set `RIPPLEOPS_TENANT_MAX_OPEN` **finite** in prod (start **8–16** on a 16–32 GiB graph node); expose open count + eviction metrics on healthz | Avoid unbounded ΣRSS; Memgraph SUSPEND analogue |
| Circuit breakers | (1) logical `capacity` → HTTP 507/429 on ingest; (2) process RSS ≥ soft → refuse new `ForOrg` opens & batch ingest; (3) single-flight writes per org; (4) batch size so WAL record ≪ 64 MiB | Relate fixed limits |
| Soft product gate | Keep T0/T1 out of Relate; enforce relevance T2 + max chunks before graph write | TENANCY relevance tiers |
| Seat vs graph | Seats limit humans; **graph budgets limit knowledge**—orthogonal knobs in Postgres (`seat_limit` + new `graph_logical_limit_bytes` / tier) | TENANCY already separates concerns |

- Prefer **directory stores** (not single `.rl`) so online `relate clone` backup works beside the writer — [Relate backup/restore](https://relatedb.ai/docs/guides/storage/backup-and-restore/)
- Map capacity errors (`kind=capacity`, `retryable=false`) to non-retryable ingest failures / DLQ; do not spin-retry growth writes.

### Gaps
- RippleOps `TenantStores` today has **no** RSS or logical-size enforcement—only optional LRU open count; concrete default numbers above need calibration on RippleOps Claim/Evidence fixtures.
- No published Relate guidance for multi-tenant process pools / sticky routing of orgs to graph replicas.


## Partitioning locality for ownership/dependency queries?

### Takeaway
Partition **by tenant first** (hard isolation). Split **within a tenant by domain** (site/line/product/system) only when one org’s graph approaches its RSS/logical budget **and** hot queries (ownership, depends-on, blast-radius) stay mostly inside that domain; put rare cross-domain edges behind explicit typed relationships and application fan-in—because neither Relate nor FalkorDB shards a single graph.

### Cited Findings
- Graph partitioning guidance: prefer **database/store boundary for hard isolation**; prefer **label/domain boundary for soft routing**; encode partition keys as labels/node keys the planner can see; reserve **distinct relationship types** for cross-partition edges; bound variable-length depth (`*..3`) — [Graph partitioning strategies](https://www.graph-data-modeling.org/neo4j-graph-schema-design-architecture/graph-partitioning-strategies/)
- Multi-tenant Neo4j pattern: mandatory `tenantId` + composite NODE KEY; re-assert tenant on every hop; avoid per-tenant labels for plan reuse when logically co-located — [Multi-tenant schema isolation](https://www.graph-data-modeling.org/neo4j-graph-schema-design-architecture/graph-partitioning-strategies/best-practices-for-multi-tenant-graph-schema-isolation/)
- Neo4j Multi-Clustering (historical product direction): physical partition by geography, customer, product line, or division when graphs are logically distinct — [Neo4j 3.4 multi-clustering](https://neo4j.com/blog/news/neo4j-graph-database-3-4-ga-release/)
- FalkorDB cluster: horizontal scale distributes **many graphs**; **one graph cannot be split across shards**; cross-graph join is application-layer; deep/high-fan-out traversals are not fixed by sharding — [FalkorDB multigraph topology](https://www.falkordb.com/news-updates/multigraph-topology-isolation-linear-scale/); [FalkorDB K8s scaling](https://docs.falkordb.com/enterprise/operations/scaling)
- Relate cannot federate stores; multi-store = app routing — [Relate limitations](https://relatedb.ai/docs/reference/limitations/)
- RippleOps growth path already names “partition by site/line or migrate engine” before OOM; ADR scale tiers: ≤100k objects/org prototype → 100k–10M production → 10M+ large enterprise with budgets/partition/migrate — [TENANCY.md](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/docs/TENANCY.md); [ADR-010](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/docs/adr/ADR-010-architecture-lock-2026-11-28.md)
- Relate traversal depth flag defaults to **500** hops for explicit bounds; unbounded `*` / `shortestPath` are **not** checked by that limit — [Relate limits and sizing](https://relatedb.ai/docs/reference/storage/limits-and-sizing/)

### Inferences — When to partition tenant vs domain (RippleOps)

| Signal | Action |
|---|---|
| Many orgs, each graph ≪ budget | **Tenant-only** stores (current design); LRU open set |
| One org approaches logical/RSS cap; queries are site/line-local (ownership of assets, depends-on within plant) | **Domain partition**: `store_key` → `{org}/{domain}` or multiple `store_key`s bound in Postgres; retrieval planner picks store(s); cross-domain impact = 2-store fan-out |
| Ownership/dependency queries routinely cross domains (org-wide blast radius) | Prefer **single store longer** + relevance pruning + depth caps; domain-split only after measuring cut size (edge cut vs intra edges) |
| Tenant count × process overhead dominates (tiny graphs, thousands of orgs) | Migration candidate to **multi-graph server** (FalkorDB-style), not domain split |
| Single org graph > one node’s RAM even after domain split | Migrate that tenant to **server/page-cache or distributed** engine (Neo4j/Memgraph/FalkorDB/Neptune) |

- For ownership/dependency locality: put `OWNS`, `DEPENDS_ON`, `PART_OF`, `RUNS_ON` edges **inside** the domain store; model cross-domain as typed `CROSS_DOMAIN_*` edges stored in a thin **org catalog** store or Postgres edge table—not as unbounded `*`.
- Always enforce app-level `LIMIT` / max hops on expansion (RippleOps retrieval already says “bounded graph expansion”) — [PRODUCTION_ARCHITECTURE.md](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/docs/PRODUCTION_ARCHITECTURE.md)

### Gaps
- No RippleOps-measured cut analysis (fraction of ownership/dependency edges that cross plant/site) to pick a default domain key.
- Relate has no planner-visible “partition label” story beyond application routing across directories.


## Minimum automated tests/runbooks for backup restore and capacity rejection?

### Takeaway
Minimum P8 bar: (1) capacity rejection tests that prove writes fail cleanly under logical/RSS gates without process death; (2) backup/restore runbook + CI that uses `relate clone`, verifies counts/read-only open, restores to a fresh path, and proves rebuild-from-T0 as the disaster path; (3) explicit migration gates before engine change.

### Cited Findings
- Official Relate backup: `relate clone <src> <dst>`; directory stores can be cloned **while a writer is open** (clone opens read-only); `.rl` files cannot—stop writer first; clone never overwrites an existing destination — [Relate backup and restore](https://relatedb.ai/docs/guides/storage/backup-and-restore/)
- Verify backup: read-only Cypher count + `relate info` node/rel counts; “a backup is only as good as the last time it opened” — [Relate backup and restore](https://relatedb.ai/docs/guides/storage/backup-and-restore/)
- Restore: stop all openers; `mv` damaged aside; `relate clone` backup → original path; never `cp` mid-write; a directory copy missing `wal/` loses post-checkpoint commits and fails read-only open — [Relate backup and restore](https://relatedb.ai/docs/guides/storage/backup-and-restore/); [WAL and checkpoints](https://relatedb.ai/docs/reference/storage/wal-and-checkpoints/)
- Checkpoint triggers (defaults): 64 MiB WAL, 10,000 commits, 300 s timer, clean writable exit — [WAL and checkpoints](https://relatedb.ai/docs/reference/storage/wal-and-checkpoints/)
- Capacity refusal semantics: growing write fails before WAL; DELETE still works; open always succeeds even over limit — [Relate sizing guide](https://relatedb.ai/docs/guides/operate/sizing-and-memory/)
- Ladybug/Kuzu migration analogue: `EXPORT DATABASE` / `IMPORT DATABASE` into empty DB; import failure may require delete+reload (no auto rollback) — [Ladybug migrate](https://docs.ladybugdb.com/migrate/)
- Memgraph: hitting tenant memory limit rejects query, rolls back that txn, leaves DB intact — [Memgraph tenant profiles](https://memgraph.com/docs/database-management/tenant-profiles)
- RippleOps recovery doctrine: rebuild from immutable T0 corpus + Postgres metadata if store lost — [TENANCY.md](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/docs/TENANCY.md)
- Existing isolation tests: `TestTenantStoresIsolatesOrgs`, `TestTenantStoresLRUEviction` — [tenant_stores_test.go](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/services/graph/internal/graph/tenant_stores_test.go)

### Inferences — Minimum automated tests (P8)

1. **Capacity rejection (engine)**  
   - Open store with tiny logical limit; assert `CREATE` returns capacity error; assert `MATCH` still works; assert process still alive.  
   - Assert HTTP ingest maps capacity → non-2xx (507/413/429) and **does not** retry forever.

2. **Capacity rejection (process/admission)**  
   - With fake/high RSS gauge or low soft limit, assert `ForOrg` open of N+1 tenant or ingest batch is refused; assert LRU eviction under `MaxOpen`.

3. **Tenant isolation (already started)**  
   - Cross-org read/write must fail; `store_key` path traversal cannot escape root.

4. **Backup clone (directory store)**  
   - Seed graph → concurrent write → `relate clone` → read-only count ≥ checkpoint-consistent snapshot; destination must not mutate source.

5. **Restore round-trip**  
   - Clone → move aside → clone back → query equality on node/rel counts + one ownership/dependency fixture query.

6. **Corrupt/partial copy negative test**  
   - Copy snapshot without `wal/` → expect open failure (documents why runbook forbids naive `cp`).

7. **Rebuild-from-T0 gate**  
   - Delete store dir → re-ingest fixture corpus → assert key entities/claims restored (RippleOps SoR path).

8. **WAL batch limit**  
   - Oversized single commit → expect 64 MiB refusal; assert smaller batches succeed.

### Inferences — Minimum runbooks (P8)

**Backup (scheduled)**  
1. Prefer directory layout for live orgs.  
2. Hourly/daily: `relate clone $STORE/$org $BACKUP/$org-$(date).rl` (new path each time).  
3. Weekly: open latest backup `--read-only`, run count + one app query; alert on failure.  
4. Before Relate version upgrade: clone first (writable open may migrate format) — [Relate backup and restore](https://relatedb.ai/docs/guides/storage/backup-and-restore/)

**Restore**  
1. Drain traffic for org / stop graph writers for that store.  
2. `mv` live dir to `*.damaged`.  
3. `relate clone` backup → live path.  
4. Start graph; smoke query; if clone insufficient, rebuild from T0 + Postgres.

**Capacity incident**  
1. On `capacity exceeded` or RSS soft-limit: freeze ingest for org; allow DELETE/relevance GC.  
2. Raise tier budget **only** if host headroom exists.  
3. Else trigger domain partition or engine migration playbook.

### Inferences — Migration gates to server/distributed engines (2025–2026)

Migrate a tenant (or the fleet) off embedded Relate when **any** sustained gate trips:

| Gate | Threshold (starting proposal) | Target class |
|---|---|---|
| Per-org logical size | > **4 GiB** logical (~6 GiB RSS) after relevance GC | Memgraph / Neo4j / FalkorDB single graph |
| Open tenants × avg RSS | Cannot fit hot set under host RAM even with LRU | Multi-graph server (FalkorDB) or sharded graph processes |
| Write concurrency | Sustained write-write conflicts / queue lag beyond SLO | Server with multi-client writers + HA |
| Reopen p99 | LRU reopen > voice/tool latency budget (hundreds of ms) | Keep-hot server or sticky tenant routing |
| HA / RBAC / audit | Customer requires engine RBAC, clustering, managed backups | Neo4j Enterprise / Memgraph Enterprise / Neptune |
| Vector scale | Exact NN + huge embedding props dominate RAM | Engine with HNSW/approx + separate vector store |

- FalkorDB docs: if one graph exceeds node memory, **split into smaller graphs** or raise pod memory—cluster will not shard one graph — [FalkorDB scaling](https://docs.falkordb.com/enterprise/operations/scaling)
- Neo4j memory ops: plan OS + heap + page cache explicitly; use `neo4j-admin server memory-recommendation` as starting split when migrating — [Neo4j memory configuration](https://neo4j.com/docs/operations-manual/current/performance/memory-configuration/); [neo4j-admin memrec](https://neo4j.com/docs/operations-manual/current/configuration/neo4j-admin-memrec/)
- Keep RippleOps graph **API** stable (`/v1/ingest/batch`, retrieval contracts) so engine swap is behind `Store` interface—already implied by OpenStore backends — [open.go](file:///Users/subbukethineni/Desk/Hackthons/Rippleops/services/graph/internal/graph/open.go)

### Gaps
- No RippleOps CI currently automating `relate clone` / capacity fixtures (tests stop at TenantStores isolation/LRU).
- Exact HTTP status mapping and Go FFI for logical limits are implementation decisions not yet documented in TENANCY.md.
- Migration cutover (dual-write Relate→FalkorDB/Neo4j) has vendor CSV/export guides but no RippleOps-specific dual-write recipe verified in this pass — [FalkorDB migrate](https://docs.falkordb.com/operations/migration)
