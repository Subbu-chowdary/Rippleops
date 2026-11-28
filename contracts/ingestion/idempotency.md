# Ingestion idempotency

At-least-once delivery + idempotent processing (ADR-010).

## Key format

```
tenant_id | source_id | external_id | source_version | transformation_version | stage
```

Example:

```
org_acme|sharepoint-prod|document-8391|v12|ontology-1.0|document-chunk
```

## Rules

1. Never advance `connector_cursors` until change events are durably recorded.
2. Retrying a stage with the same idempotency key must not create duplicate graph entities.
3. Graph writes go only through the Go graph-owner with bounded, validated batches.
4. Use the transactional outbox for cross-system events (Postgres commit → queue publish).
