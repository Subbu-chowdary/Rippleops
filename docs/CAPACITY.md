# Graph capacity gates

Reject growth before OOM. Env knobs (graph service):

| Variable | Default | Meaning |
|---|---|---|
| `RIPPLEOPS_GRAPH_MAX_CHUNKS` | `250000` | Logical chunk cap per memory store (`0` = off) |
| `RIPPLEOPS_GRAPH_MAX_ENTITIES` | `500000` | Entities + claims + docs cap |
| `RIPPLEOPS_TENANT_MAX_OPEN` | `16` | LRU open tenant stores |
| `RIPPLEOPS_GRAPH_MAX_RSS_MB` | `0` (off) | Process `MemStats.Sys` admission; set e.g. `4096` in prod |

Writes that exceed a gate return `capacity exceeded: kind=…` (non-retryable). Clone/restore of Relate dirs remains operator-run (`RIPPLEOPS_STORE_PATH/{org_id}`); automate in CI when HA migrate is scheduled.

Migrate a tenant off embedded Relate when sustained gates trip (logical size, RSS under LRU, write lag, reopen p99) — see P8 research report.
