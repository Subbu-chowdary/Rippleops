# RippleOps contracts

Shared schemas between Go control plane, Python ETL workers, and admin APIs.

| Path | Purpose |
|------|---------|
| `connectors/change_event.schema.json` | Incremental sync change instructions |
| `ingestion/stage_run.schema.json` | Durable ETL stage execution records |
| `ingestion/idempotency.md` | At-least-once + idempotent key format |

Go mirror: `packages/go/connector` (capability flags, `Connector` interface, stage constants).
