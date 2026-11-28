# S0 latency baseline

Instrument fields on `TurnResponse`: `intent_ms`, `retrieve_ms`, `speak_ms`, `latency_ms`, `cache_hit`.

## Expected profiles (demo org, template speak)

| Path | Rough target |
|---|---|
| Keyword-only search (pre-S6) | retrieve often tens–hundreds of ms over HTTP |
| Hot hybrid + Rust rank (S6, cold) | retrieve p50 &lt; 80 ms when fast+graph co-located |
| Cache hit (S7 warm) | retrieve wall often dominated by HTTP; bundle `cache_hit=true`, ranker=`cache` |
| Template speak | speak_ms usually &lt; 5 |
| Flash speak (`RIPPLEOPS_VOICE_LLM_SPEAK=on`) | speak_ms up to ~2 s — avoid for demo SLO |

## How to sample

1. Run graph (+ optional `rippleops-fast`), voice, gateway.
2. `POST /api/turn` with plant queries; read breakdown in UI Ask meta chips.
3. Repeat same query twice — second should show `cache_hit` when graph cache is warm.

Measured benches (ingest + retrieve QPS): [PERFORMANCE.md](./PERFORMANCE.md).

See [SPRINTS.md](./SPRINTS.md) S0–S7.
