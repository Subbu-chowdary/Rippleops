# rippleops-fast (Rust)

Native hot-path for RippleOps:

| Endpoint | Purpose |
|---|---|
| `POST /v1/embed/hash` | Batch deterministic embeddings (same algo as Python mock) |
| `POST /v1/rank/hybrid` | Keyword + cosine top-k ranking |
| `POST /v1/voice/intent` | Ultra-fast voice intent (pre-filter before Flash) |
| `GET /healthz` | Liveness |

## Local

```bash
cd packages/rust/rippleops-fast
cargo run --release
# → :8087
```

```bash
curl -s localhost:8087/v1/embed/hash -H 'content-type: application/json' \
  -d '{"texts":["pressure drop seal"],"dims":32}' | head
```

Point ingest at it:

```bash
export RIPPLEOPS_FAST_URL=http://127.0.0.1:8087
export RIPPLEOPS_EMBEDDING_MODE=mock
```

Compose profile: `docker compose --profile fast up -d fast`
