# Stage queue (P2)

Durable, independently claimable ETL stages. At-least-once + idempotent keys.

## API (auth service)

| Method | Path | Purpose |
|--------|------|---------|
| POST | `/v1/internal/stage-queue/enqueue` | Insert/refresh queued work |
| POST | `/v1/internal/stage-queue/claim` | Lease work (`FOR UPDATE SKIP LOCKED`) |
| POST | `/v1/internal/stage-queue/{id}/complete` | Mark done; enqueue `next_stage` |
| POST | `/v1/internal/stage-queue/{id}/fail` | Backoff retry or dead-letter |
| GET | `/v1/admin/dead-letters` | List unresolved DLQ |
| POST | `/v1/admin/dead-letters/{id}/requeue` | Reset to queued |

## Worker

```bash
python -m rippleops_ingest.stage_worker --stage connector-fetch --once
```

## Pipeline order

`connector-discovery` → `connector-fetch` → `document-parse` → `document-chunk` → `embedding-generate` → `knowledge-extract` → `entity-resolve` → `knowledge-validate` → `graph-write` → `reconciliation`
