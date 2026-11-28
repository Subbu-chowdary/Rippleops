# RippleOps — PRD Alignment

Source of truth for how the hackathon submission differs from PRD v1.0, and how **Architecture Review v2** steers the build.

**Central product thesis (v2):** RippleOps is an **evidence-grounded enterprise intelligence system** whose primary interface happens to be conversational — not a chatbot with a graph database behind it.

**Overall:** Architecture and story remain aligned with the PRD. Go owns Relate (ADR-001), single-node / per-org directory stores, Gemini Live + Embedding, hybrid vector→graph retrieval, propose/confirm actions, P0 languages EN/HI/TE, plant demo specialization.

**Architecture lock (2026-11-28):** [ADR-010](./adr/ADR-010-architecture-lock-2026-11-28.md) — multi-tenant SaaS + per-org Relate; first connectors Drive/Slack/Jira/GitHub/Postgres/MCP; prototype→100k–10M scale path; next build = connector SDK + durable ETL after blueprint. Blueprint: [PRODUCTION_ARCHITECTURE.md](./PRODUCTION_ARCHITECTURE.md) · Diagram: [diagrams/rippleops-production-architecture.html](./diagrams/rippleops-production-architecture.html).

**Deep dive:** [ARCHITECTURE_REVIEW_V2.md](./ARCHITECTURE_REVIEW_V2.md) · Delivery: [SPRINTS.md](./SPRINTS.md) · Tenancy: [TENANCY.md](./TENANCY.md)

**Product pillars (repo):** (1) **Graph DB — Relate** persistent directory store + hybrid retrieval; (2) **Voice agent — Gemini Live** with tool calls into the Go gateway. Logging/tracing correlates every voice turn to graph queries and actions via `trace_id`.

## Intentional PRD deviations

| PRD | Unified / Project | Status |
|---|---|---|
| Universal, no fixed industry | Plant demo corpus; platform stays universal | Documented |
| Create one task/ticket | Check stock + create work order | Documented |
| Voice first response p50 ≤ 1.5 s | Target `&lt; 1 s` first audio; retrieve p50 &lt; 80 ms | Documented tightening |
| Workflow discovery in MVP (P4 / DoD §16) | Stretch / cut-first | Documented; see DoD carve-out |
| Learn step | Voice → new `Fix` node | Documented |
| Entity-first graph updates | Move to **claim/evidence-first** (S10) | Review v2 |

## Hackathon DoD carve-out

PRD §16 requires: *“Workflow discovery presents documented/inferred/validated distinctions.”*

For the dual-hackathon submission that bullet is **out of scope**. Workflow discovery remains a stretch / post-MVP item. README and demo must state this honestly rather than claiming PRD §16 workflow DoD.

All other PRD §16 bullets remain in scope for the hackathon build.

## Schema clarification (ADR-004)

Universal core primitives stay stable: `Entity`, `Document`/`Source`, `Chunk`/`Evidence`, `Event`, `Claim`, `Action`/`Result`, plus base relations such as `MENTIONS`, `PART_OF`, `ASSIGNED_TO`.

**v2 refinement:** `Claim` + support/contradiction + temporal validity become the intelligence foundation; plant labels (`Plant`, `Line`, `Machine`, `Fault`, `Fix`, `Part`, `Bin`, …) remain the **demo-domain instance** — not a hard-coded product industry schema.

## MVP tool freeze

| Tool | Hackathon MVP | Notes |
|---|---|---|
| `search_knowledge` | Yes | Hybrid vector + graph evidence bundle; policy filter before model |
| `check_inventory` | Yes | Graph read: `Part → STOCKED_IN → Bin` |
| `propose_action` | Yes | Preview only; no side effect |
| `confirm_and_execute` | Yes | Write after spoken confirmation; re-check authz |
| `get_relationships` | Optional | Useful for graph-path UI |
| `find_entities` | Post-hackathon | |
| `investigate_entity` | Post-hackathon | |
| `analyze_impact` | Post-hackathon | |
| `get_workflow` | Post-hackathon | Tied to workflow stretch |

## Demo sequence vs PRD

PRD hackathon demo starts with upload/connect + ingestion progress. The 2-minute dual-hackathon video stays graph-first for Relate scoring, and includes a short ingest/graph-open beat (or README screenshot / longer cut) so FR-01 is covered without crowding the voice demo.

**Frozen demo shape:** end-to-end plant ops (search → stock → WO), multi-org capable, progressive evidence UI — not a generic chat toy.

## Review v2 — top changes tracked in sprints

| Priority | Change | Sprint |
|---|---|---|
| 1 | Claim/evidence/provenance | S10 |
| 2 | Permission-aware retrieval | S11 |
| 3 | Relate capacity + migration | S9 |
| 4 | Durable ingest checkpoints | S12 |
| 5 | Evidence sufficiency + citations | S6–S8 |
| 6 | Action policy + idempotency | Verify S9 |
| 7 | Voice recovery / interrupt | S9 |
| 8 | Multilingual retrieval benchmark | S8 |
| 9 | Human knowledge review UI | Post |
| 10 | Eval + observability | S0 + S9 |

## Placeholders still open

- Team name / leader name
- Public GitHub link
- Gemini PS 01 deadline
