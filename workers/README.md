# Workers (legacy path retired)

The old `workers/rippleops_workers` stub is **not** the live ingest path.

Use:

- `services/ingest` — staged pipeline **data → LLM → ontology → semantics → graph**
- `INGEST_MODE=temporal_worker` + `TEMPORAL_HOST` — Temporal activity worker
- Compose services: `ingest`, `ingest-worker`, `temporal`

HTTP trigger: `POST /v1/workers/run` with optional `{ "job_id": "...", "temporal": true }`.
