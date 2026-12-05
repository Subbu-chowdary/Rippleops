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

## Multiple graphs per organisation

An organisation owns its **default graph** (the original store at `{org store key}`) and any number of further graphs.

```
RIPPLEOPS_STORE_PATH/
  {org}/                  <- default graph
  {org}--g0123456789ab/   <- another graph (a sibling directory, never a child: Relate cannot open a store inside a store)
```

| Piece | Where |
|---|---|
| `graphs`, `graph_members` tables | PostgreSQL, `services/auth/migrations/005_graphs.sql` |
| Access decision (pure function, tested as a matrix) | `authz.GraphAccess`, `packages/go/authz/graphs.go` |
| Store key for a graph | `authz.GraphStoreKey` (strict id pattern, length limit, no `--` in the org key) |
| Graph API | `GET/POST /api/graphs`, `GET/DELETE /api/graphs/{id}`, `GET/PUT/DELETE /api/graphs/{id}/members[/{user}]` |
| Enforcement | gateway `graphscope.go`: asks the auth service with the user's own token, then replaces the store key |
| Selection | the browser sends `X-RippleOps-Graph` (or `?graph=` for WebSockets); nothing is sent for the default graph |

Rules: only organisation admins create graphs; the default graph is readable by everyone in the organisation and writable by operators and admins; any other graph is open only to its members (viewer reads, editor also writes, admin also manages members); organisation admins administer every graph of their own organisation and nothing of another. A graph you may not open answers **404, not 403**, so ids cannot be probed. Viewers get 403 on any write. Searching and asking are POST requests but only read, so a viewer can use them: the gateway lets those routes through (`/api/search`, `/api/search/prefetch`, `/api/turn`, `/api/llm/*` and their `/v1` forms) and marks every request from a read-only member with `X-RippleOps-Read-Only`, which the voice service honours for typed turns and for Live voice by removing every tool that changes data. The default graph follows the organisation role at the gateway too (admins and operators write, any other role reads). A client's own copy of that header is dropped. If the auth service cannot be reached the request fails (502) and the failure is not cached.

Every service behind the gateway already stores data under the store key, so they needed no graph logic: Ask, Explore, Relationships, work orders and Live voice follow the selected graph. Ingest keeps the store key per request, so syncing a source or pushing a document writes into the selected graph.

Limits and caveats:

- At most `RIPPLEOPS_MAX_GRAPHS_PER_ORG` (default 10) graphs per organisation, because each is a separate embedded store held in memory.
- Deleting a graph hides it and its memberships; its directory is kept so an operator can restore it.
- Connectors and work-order proposals belong to the organisation, not to a graph. A connector syncs into whichever graph is selected when you sync.
- A queued stage run writes to `payload.store_key`. `stage_queue.enqueue` records it from the request's store key (a key inside the caller's payload is ignored), the worker checks it belongs to the run's own organisation before doing anything, binds it for that run only, and the graph is part of the queue key. Runs queued before this was recorded have no key and write to the default graph.
- Access answers are cached for 15 seconds, so a revoked member can keep access for up to that long.

## Roles and capabilities

What a person may do is a set of capabilities, not a role name (`packages/go/authz/capabilities.go`). Each organisation has roles as data (migration `009_roles_capabilities.sql`): the built-in Admin (everything; cannot be weakened), Manager (everything except people, API keys and the audit trail) and Worker (ask, raise work orders, see their own history), plus any role its admin creates. A person has one role and may have overrides that grant or remove one capability everywhere or in one graph. Someone with no console capability uses the voice-only app.

Enforcement: the auth service reads capabilities live for its own routes; the gateway's capability gate checks every request against one route table, asking the auth service per person and graph (cached 10 seconds; refused if the auth service cannot answer). Graph membership still decides which graphs exist for a person (`authz.GraphAccess`, given a role derived from capabilities). Nobody can remove their own right to manage people, and no change may leave an organisation without someone who has it. Accounts created before migration 009 fall back to their old role: admin to Admin, operator to Worker, viewer to Worker without work orders.
