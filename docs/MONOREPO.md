# Monorepo map

Canonical code lives under `apps/`, `services/`, and `packages/`.

| Path | Role |
|---|---|
| `services/gateway` | Public API entry (:8080); injects `X-RippleOps-Org` from JWT |
| `services/graph` | Per-org embedded Relate/memory (:8081); see [TENANCY.md](./TENANCY.md) |
| `services/actions` | Work-order propose/confirm (:8082); forwards org header |
| `services/voice` | Agent turns (:8083); propagates org to graph/actions |
| `services/ingest` | Corpus workers (:8084); org-scoped corpus + relevance gate |
| `services/auth` | Users / seats / invites (Postgres) |
| `apps/web` | Operator UI (:5173) |
| `packages/go` | Shared logging / OTel / authz |

Legacy folders `server/` and `workers/` (if present) are superseded by `services/*` and can be deleted locally.

**Product docs:** [ARCHITECTURE_REVIEW_V2.md](./ARCHITECTURE_REVIEW_V2.md) · [SPRINTS.md](./SPRINTS.md) · [PRD_ALIGNMENT.md](./PRD_ALIGNMENT.md) · [TENANCY.md](./TENANCY.md)
