# Evaluation harness

Production-minded measurement for the dual-hackathon README table.

| File | Purpose |
|---|---|
| `latency.json` | Voice first-response p50/p95 by turn `trace_id` |
| `retrieval.json` | Recall@10 / nDCG@10 on labelled questions |
| `citations.json` | Citation resolve accuracy |
| `actions.json` | Confirmation required, idempotency / no duplicates |

All rows should include `trace_id` so Jaeger spans and JSON logs can be correlated end-to-end (voice → tool → Relate → action).
