# RippleOps — Production architecture blueprint

**Locked decisions:** [ADR-010](./adr/ADR-010-architecture-lock-2026-11-28.md)  
**Diagram:** [diagrams/rippleops-production-architecture.html](./diagrams/rippleops-production-architecture.html)  
**Thesis:** Enterprise knowledge platform with a voice/conversational interface—not a chatbot glued to a graph.

## Six capabilities (target)

| # | Capability | Owns | Current RippleOps | Target gap |
|---|---|---|---|---|
| 1 | **Connect** | Registry, adapters, sync cursors, ACL capture | Catalog + filesystem/MCP pull + inbound push | Connector SDK, OAuth, delta/webhook/CDC |
| 2 | **Ingest** | Extract → stage → durable jobs | Python staged pipeline + Temporal hook | Stage queues, DLQ, immutable object store |
| 3 | **Understand** | Parse, chunk, embed, extract, resolve | Chunk → embed → LLM extract → ontology → relevance | Claim/evidence lifecycle, reversible merges |
| 4 | **Store & index** | Graph, vectors, metadata, provenance | Per-org Relate + Postgres auth/jobs | DocumentVersion, policy_id, content_hash |
| 5 | **Retrieve & reason** | Hybrid search, evidence bundle, citations | Hybrid vector+graph + Trace | Intent plans, ACL filter, conflict disclosure |
| 6 | **Act & govern** | Propose/confirm, adapters, audit | Actions propose→confirm + Safe gates | Action state machine, UNKNOWN_OUTCOME |

**Hard rule:** Connectors, ETL, graph construction, retrieval, and action execution are **separate, independently observable** subsystems.

```mermaid
flowchart LR
  subgraph ingestFlow [Knowledge ingestion]
    Conn[Connect]
    ETL[Ingest ETL]
    Und[Understand]
    Store[Store index]
    Conn --> ETL --> Und --> Store
  end
  subgraph userFlow [User interaction]
    UI[Web Voice]
    Ret[Retrieve reason]
    Act[Act govern]
    UI --> Ret --> Act
  end
  Store -.->|evidence| Ret
  Act -.->|never adapters| Conn
```

## Planes (stack)

| Plane | Tech | Responsibility |
|---|---|---|
| Interface | React + Gemini Live | Chat/voice, evidence UI, connectors admin |
| Control | Go gateway + auth | Identity, tenant, Safe/Trace, tool gateway |
| Processing | Python ingest workers | Parse, chunk, embed, extract, MCP outbound |
| Knowledge | Relate (Go graph owner) | Entities, chunks, vectors, lineage |
| Durable | Postgres + object/corpus files | Users, jobs, cursors, audit, raw versions |

## Universal knowledge model (explicit)

Logical **Document** ≠ **DocumentVersion**. Claims are first-class; conflicting claims stay separate with supporting evidence.

| Node | Role |
|---|---|
| Tenant / Source | Org boundary; connected system |
| Document / DocumentVersion | Logical item + immutable revision |
| Chunk | Retrievable evidence with coordinates |
| Entity | Canonical business concept |
| Claim | Proposition with verification_state |
| Event / Workflow / Step | Observed or documented process |
| Action / Result | Proposed or executed operation |

**Minimum metadata** on knowledge objects: `tenant_id`, `source_id`, `source_version`, `external_id`, `content_hash`, `observed_at`, `ingested_at`, `valid_from`/`valid_to`, `confidence`, `verification_state`, `permission_policy_id`, `extraction_model_version`, `schema_version`.

Plant labels (Machine, Part, …) remain a **demo ontology instance**, not product law ([PRD_ALIGNMENT.md](./PRD_ALIGNMENT.md)).

## Connector contract (target)

Every adapter implements capability-flagged operations conceptually:

- `Validate`, `Discover`, `Fetch`, `ListChanges`, `GetPermissions`, `HealthCheck`
- Plus optional: webhook register, CDC, binary download

**Sync modes:** full → durable cursor → delta/webhook/CDC + periodic reconcile.  
**Never** advance the durable cursor before changes are safely recorded.  
**Deletion / ACL revoke** are first-class events with fast policy invalidation (do not wait for re-embed).

### First connector set (D2)

Drive/SharePoint · Slack/Teams · Jira/ServiceNow · GitHub/GitLab · Postgres/MySQL · Custom MCP/REST · Filesystem

## ETL hybrid

1. Extract → immutable raw (object store / versioned corpus)  
2. Manifest + content hash in Postgres  
3. Parse → canonical document → structure-aware chunks  
4. Embed + extract + entity resolve (Python)  
5. Validate ACL/provenance/schema → **Go graph writer** only  
6. Reconcile counts (discovered vs written vs DLQ)

**Idempotency key:** `tenant + source + external_id + source_version + transform_version + stage`  
At-least-once delivery + idempotent stages (not fantasy exactly-once across SaaS + queue + Relate).

### Stage queues (target)

`connector-discovery` → `connector-fetch` → `document-parse` → `document-chunk` → `embedding-generate` → `knowledge-extract` → `entity-resolve` → `knowledge-validate` → `graph-write` → `reconciliation`

Today’s `services/ingest` staged pipeline is the **monolith precursor**; Temporal + Postgres `ingestion_stage_runs` are the productionization path ([SPRINTS.md](./SPRINTS.md) S12).

## Retrieval

Parallel: vector · full-text · exact entity → fusion → **bounded** graph expansion → permission recheck → temporal/authority rerank → evidence sufficiency → citation validation → answer / clarify / conflict.

Evidence bundle is the contract to the model—not raw Cypher, not unrestricted storage access.

## Actions

`PROPOSED → AWAITING_APPROVAL → APPROVED → EXECUTING → SUCCEEDED`  
(+ REJECTED / EXPIRED / FAILED / **UNKNOWN_OUTCOME** / COMPENSATION_REQUIRED / CANCELLED)

Voice barge-in ≠ cancel an already-accepted external write.

## Relate capacity (unchanged constraint)

- Single process, in-memory indexes, **one writer per store**  
- Horizontal scale of APIs/workers ≠ multi-writer Relate  
- Growth path: per-org stores → RSS budgets → domain partition or engine migrate **before** OOM  
See [TENANCY.md](./TENANCY.md).

## Postgres control plane (target tables)

Extend beyond current auth/jobs toward: `connectors`, `connector_cursors`, `connector_sync_runs`, `source_objects`, `ingestion_jobs`, `ingestion_stage_runs`, `document_versions`, `permission_policies`, `action_proposals`, `action_executions`, `audit_events`, `outbox_events`.

## Implementation roadmap (mapped)

| Phase | Deliverable | Exit | Status vs repo |
|---|---|---|---|
| P0 | Go API, auth, Postgres, Relate owner | Safe graph API, multi-tenant stores | **Largely done** |
| P1 | Connector SDK + sync | Repeatable ingest w/ provenance | **Done** — Go connector SDK, contracts, FS adapter, `003_control_plane` |
| P2 | Durable ETL stages | Retry/resume/reconcile | **Done foundations** — queue/DLQ + Jira/Slack/Drive delta + stage handlers |
| P3 | Ontology + claim/evidence writes | Evidence-backed graph | **Done foundations** — Claim + DocumentVersion + SUPPORTS |
| P4 | Hybrid retrieval + ACL | Grounded cited answers | **Done foundations** — principal filter before model context |
| P5 | Voice multilingual | EN/HI/TE workflows | **Done foundations** — `scripts/eval_multilingual_intent.py` 20/20 |
| P6 | Workflow discovery | Evidence-backed workflows | **Done foundations** — candidate workflow mining (not executable) |
| P7 | Action execution harden | Idempotency + UNKNOWN_OUTCOME | **Done foundations** — uncertain outcome + reconcile API |
| P8 | Enterprise harden | Isolation, recovery, benches | **Done foundations** — OAuth vault, conflicts resolve/gate, webhooks/ACL, capacity ([CAPACITY.md](./CAPACITY.md)) |

## Current → target mapping (no rewrite)

| Today | Evolves into |
|---|---|
| `services/ingest` + MCP outbound | Ingestion & ETL platform + connector adapters |
| File connector registry | Postgres connector registry + cursors |
| `POST /v1/ingest/batch` | Sole graph-write path (keep) |
| Gateway Safe/Trace | Policy + audit expansion |
| Actions propose/confirm | Full action state machine |
| `/home` + Connectors UI | Admin Connect + Sync status (Glean-lite) |

## Evaluation gates (acceptance, not claims)

- Retrieval: Recall@10 ≥ 0.85, citation precision ≥ 95% (measured dataset)  
- Actions: zero duplicate writes under retry tests  
- Permissions: automated cross-tenant leakage tests  
- Ingest: reconciliation gap → 0 silent loss  

## What we will not do

- Merge ingestion into the voice agent loop  
- Expose unrestricted Cypher to browser/LLM  
- Let Python open writable Relate  
- Advance sync cursors before durable record  
- Treat confidence scores as verified truth  
