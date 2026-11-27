# Monorepo map

Canonical code lives under `apps/`, `services/`, and `packages/`.

| Path | Role |
|---|---|
| `services/gateway` | Public API entry (:8080) |
| `services/graph` | Knowledge graph owner (:8081) |
| `services/actions` | Work-order propose/confirm (:8082) |
| `services/voice` | Agent turns (:8083) |
| `services/ingest` | Corpus workers (:8084) |
| `apps/web` | Operator UI (:5173) |
| `packages/go` | Shared logging / OTel |

Legacy folders `server/` and `workers/` (if present) are superseded by `services/*` and can be deleted locally.
