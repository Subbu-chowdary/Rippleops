# Distributive multi-tenant Relate

Embedded Relate is **not** one shared DB. RippleOps runs **one graph directory per org**, with seats and users in Postgres.

## Control plane (Postgres)

| Concern | Where |
|---|---|
| Orgs, users, invites, roles | `services/auth` + Postgres |
| Seat caps | `orgs.seat_limit` (default 25); register rejects when full |
| Graph binding | `orgs.store_key` (defaults to `org.id`) |

`GET /v1/auth/me` and `GET /v1/admin/users` return `seats: { used, limit, store_key }`.

## Data plane (embedded Relate)

```
RIPPLEOPS_STORE_PATH/
  {org_id}/          ← one Relate (or memory) store
  {org_id}/
```

- Graph service opens stores via `TenantStores` (no open limit by default; optional LRU via `RIPPLEOPS_TENANT_MAX_OPEN`).
- Every request carries `X-RippleOps-Org` (gateway injects from JWT `oid`).
- Voice / actions / ingest forward the same header to graph.

## Multi-seat

Many users share one org → one Relate dir. Seats limit **how many humans**; roles limit **what they can do**. Knowledge is not duplicated per seat.

## Relevance tiers (keep Relate lean)

| Tier | Content | Storage |
|---|---|---|
| T0 | Raw uploads / exports | `data/corpus/{org_id}/…` files |
| T1 | Parsed / staged text | same corpus tree |
| T2 | Relevance-gated chunks + entities | **per-org Relate only** |

Ingest runs `relevance.filter_batch` before `POST /v1/ingest/batch` so wide org dumps do not flood the graph.

## Env

| Variable | Role |
|---|---|
| `RIPPLEOPS_STORE_PATH` | Root for `{org_id}` dirs |
| `RIPPLEOPS_DEFAULT_ORG` | Fallback org when header missing (dev) |
| `RIPPLEOPS_TENANT_MAX_OPEN` | Optional LRU cap; `0` / unset = unlimited |
| `RIPPLEOPS_ORG_ID` | Default org for ingest workers |
| `RIPPLEOPS_RELEVANCE_MIN_CHARS` / `_MAX_CHUNKS` | T2 gate knobs |

## Capacity and migration (Relate constraint)

Relate keeps graph + indexes **in process memory**, with **one writer per store**. Treat that as an architectural limit, not a temporary bug.

| Stage | What we do |
|---|---|
| MVP | One Go graph process; `TenantStores` LRU; Postgres for seats/users |
| Growth | Scale gateway / voice / ingest horizontally; **never** share a writable Relate dir across processes |
| Multi-tenant harden | Isolation tests; soft RSS budget per org; `store_key` binding |
| Beyond one-store RAM | Partition by site/line or migrate engine — decide **before** OOM |

**Operational rules**

- Only `services/graph` opens Relate for write; Python workers POST `/v1/ingest/batch`.
- Rebuild from immutable T0 corpus + Postgres metadata if a store is lost.
- Measure: RSS per open tenant, peak RSS during ingest, reopen time, backup size.
- Soft cap: prefer relevance-gated T2 graphs over dumping whole org dumps into Relate.

Full review: [ARCHITECTURE_REVIEW_V2.md](./ARCHITECTURE_REVIEW_V2.md).  
Architecture lock: [ADR-010](./adr/ADR-010-architecture-lock-2026-11-28.md) · [PRODUCTION_ARCHITECTURE.md](./PRODUCTION_ARCHITECTURE.md).
