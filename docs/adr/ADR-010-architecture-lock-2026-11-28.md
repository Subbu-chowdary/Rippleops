# ADR-010 — Architecture lock (production knowledge platform)

**Status:** Accepted  
**Date:** 2026-11-28  
**Context:** Enterprise knowledge platform design (Connect → Ingest → Understand → Store → Retrieve → Act). Apply without greenfield rewrite.

## Decisions

### D1 — Deployment & data isolation

**Multi-tenant SaaS from day one**, with **one Relate store per organisation** (`orgs.store_key` → `RIPPLEOPS_STORE_PATH/{store_key}`).

| Layer | Isolation |
|---|---|
| Control plane | Postgres: tenants, users, seats, invites, jobs, audit |
| Knowledge plane | One embedded Relate directory per org; single writer = `services/graph` |
| Raw / corpus | `data/corpus/{org_id}/…` (T0/T1); connectors under `{org}/connectors/` |
| Secrets | Credential *references* only in Postgres; never plaintext in graph |

**Rejected for MVP:** single shared Relate database; multi-writer Relate; dedicated single-tenant deploy as the only mode (dedicated deploy remains a packaging option later).

### D2 — First connector set (MVP)

Build toward this set (catalog + sync contract first; OAuth/delta deep integrations incremental):

1. Google Drive / SharePoint (document knowledge)  
2. Slack / Teams (conversations)  
3. Jira / ServiceNow (issues & workflows)  
4. GitHub / GitLab (code ownership)  
5. PostgreSQL / MySQL (structured records)  
6. Custom MCP / REST (escape hatch) — **already partially shipped**  
7. Filesystem / manual push — **shipped** for local grounding  

### D3 — Initial scale target

| Horizon | Target |
|---|---|
| **Now (prototype)** | ≤ ~100k documents / objects per org; memory Relate + relevance gating |
| **Next (production)** | 100k–10M objects; durable stage jobs, object store, queue backpressure |
| **Later (large enterprise)** | 10M+; store-per-tenant capacity budgets → domain partition or engine migration **before** OOM |

Scaling **gateway / ingest / voice workers horizontally is allowed**. Scaling **writable Relate by sharing one store across processes is forbidden**.

### D4 — Next engineering deliverable

**Complete technical architecture + implementation blueprint** (this ADR + [PRODUCTION_ARCHITECTURE.md](../PRODUCTION_ARCHITECTURE.md)). **P1 done.** **P2 underway:** Postgres `004_stage_queue` (lease/claim/DLQ), Go Jira + OAuth stubs, Python `jira_sync` + `stage_worker`. Remaining: provider OAuth browser flows, Drive/Slack delta, full stage handlers beyond fetch/parse ack.

## Non-negotiables (product law)

1. Every fact has provenance (source, version, evidence).  
2. Every ingestion stage is recoverable (checkpoint / resume).  
3. Every retrieval is permission-aware before model context.  
4. Every write is propose → authorize → confirm → audit.  
5. Every scale claim is benchmarked (workers ≠ graph DB).  

## Two workflows stay separate

- **Knowledge ingestion** continues without any user session.  
- **User interaction** (voice/chat/actions) never launches a full re-ingest to answer a question.

## Consequences

- Prefer extending `services/ingest`, connector registry, Temporal/job tables, and graph writer APIs over merging agent + ETL loops.  
- Introduce `DocumentVersion`, Claim lifecycle, ACL metadata, and stage queues as additive schema—not plant-demo hard-coding.  
- Diagrams and sprints must show **Connect / Ingest** as independent from **Retrieve / Act**.

## Related

- [TENANCY.md](../TENANCY.md)  
- [ARCHITECTURE_REVIEW_V2.md](../ARCHITECTURE_REVIEW_V2.md)  
- [PRODUCTION_ARCHITECTURE.md](../PRODUCTION_ARCHITECTURE.md)  
- ADR-001 (Go owns Relate) — preserved  
