# RippleOps — ingestion & retrieval speed

Measured **2026-11-28** on this MacBook (in-process benches). Not a multi-node load test.  
Mock embed path unless noted. HTTP/gateway hops add typically **1–5 ms** locally when co-located.

## Knowledge retrieval

| Path | Corpus | Avg latency | Throughput | Notes |
|---|---|---|---|---|
| Memory `HybridSearch` (Go) | ~203 chunks | **~0.51 ms** | **~1.95k QPS** | keyword/hybrid in-process |
| Org semantic cache hit | warm | **~0.4 µs** | **~2.7M gets/s** | `TenantCaches` |
| Rust `hash_embed` 768d | 1 query | **~60 µs** | **~17k/s** | debug build |
| Rust `hybrid_rank` | 256 docs → top10 | **~2.6 ms** | **~390/s** | debug build; release faster |
| Voice retrieve SLO (design) | demo | **p50 &lt; 80 ms** | — | includes HTTP + optional Rust rank |
| Template speak | — | **&lt; 5 ms** | — | default |
| Flash speak | — | up to **~2 s** | — | `RIPPLEOPS_VOICE_LLM_SPEAK=on` — avoid for demo |

**Hot path shape:** voice → graph search → (optional) Rust rank → template speak.  
Warm second query should show `cache_hit=true`, `ranker=cache`.

## Ingestion

| Path | What | Avg / doc | Throughput | Notes |
|---|---|---|---|---|
| CPU pipeline (parse→chunk→mock embed→extract→ontology→T2) | short plant notes | **~0.10 ms** | **~10k docs/s** | no graph write |
| Mock embed 768d alone | 1 text | **~0.15 ms** | **~6.8k/s** | |
| Document ingest e2e (stage + pipeline + mock graph POST) | connector docs | **~2.4 ms** | **~425 docs/s** | includes disk stage |
| Gemini embed (live) | per chunk | **hundreds of ms–1s+** | network-bound | not measured this pass |
| Temporal worker | batch corpus | queue + stage times | horizontal workers | optional |

T2 relevance drops low-signal chunks before Relate write — keeps retrieval corpus lean (good for QPS).

## E2E: question → graph → agent with context

Flow measured: `POST /v1/turn` → intent rules → `POST graph /v1/search` → evidence bundle → template `spoken_text` (grounded citations/path).

**Local HTTP (graph + voice co-located, memory store, seeded demo, template speak, 2026-11-28):**

| Step | p50 | p95 | Notes |
|---|---|---|---|
| Graph `/v1/search` only | **~0.3 ms** | **~0.3 ms** | client wall |
| Full turn `/v1/turn` (ask→retrieve→agent+context) | **~0.8 ms** | **~1.2 ms** | client wall; evidence + spoken present |
| Design SLO (with gateway + Rust rank + cold) | — | **&lt; 80 ms** | comfortable headroom |

In-process agent loop (httptest graph): wall **~0.7 ms/turn** (~1.3k turns/s).

```
User question
  → voice intent_ms          ~0–1 ms
  → graph hybrid retrieve    ~0.3–3 ms local (HTTP)
  → optional Rust rank       ~0–3 ms
  → template speak+context   <1 ms
  → agent response JSON      (spoken_text + evidence + citations + graph_path)
= e2e turn wall              ~1 ms local  |  budget <80 ms demo
```

With **gateway** in front, add ~0.2–2 ms. With **Gemini embed/Live/Flash speak**, add hundreds of ms–seconds (optional paths).

## Reproduce

```bash
# Retrieval
cd services/graph && go test ./internal/graph/ -run TestBenchRetrievalThroughput -v

# Rust hot path
cd packages/rust/rippleops-fast && cargo test throughput_hash_and_rank -- --nocapture
# faster: cargo test --release throughput_hash_and_rank -- --nocapture

# Live stack sampling
./dev.sh
# POST /api/turn twice; read intent_ms / retrieve_ms / cache_hit in Ask UI
```

See also [LATENCY_BASELINE.md](./LATENCY_BASELINE.md).
