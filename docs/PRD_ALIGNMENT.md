# RippleOps — PRD Alignment

Source of truth for how the hackathon submission differs from [RippleOps_Product_Requirements_Document_v1.0.pdf](./RippleOps_Product_Requirements_Document_v1.0.pdf).

**Overall:** Architecture and story are aligned. Go owns Relate (ADR-001), single-node directory store, Gemini Live + Embedding 2, hybrid vector→graph retrieval, propose/confirm actions, P0 languages EN/HI/TE, and the plant demo specialization are consistent across the PRD, the Unified Hackathon Plan, and the Project Description.

**Product pillars (repo scaffold):** (1) **Graph DB — Relate** persistent directory store + hybrid retrieval; (2) **Voice agent — Gemini Live** with tool calls into the Go gateway. Production-grade e2e logging/tracing (`slog` / `structlog` / OpenTelemetry) correlates every voice turn to graph queries and actions via `trace_id`.

## Intentional PRD deviations

| PRD | Unified / Project | Status |
|---|---|---|
| Universal, no fixed industry | Plant demo corpus; platform stays universal | Documented |
| Create one task/ticket | Check stock + create work order | Documented |
| Voice first response p50 ≤ 1.5 s | Target `< 1 s` first audio | Documented tightening |
| Workflow discovery in MVP (P4 / DoD §16) | Stretch / cut-first | Documented; see DoD carve-out below |
| Learn step | Voice → new `Fix` node | Documented |

## Hackathon DoD carve-out

PRD §16 requires: *“Workflow discovery presents documented/inferred/validated distinctions.”*

For the dual-hackathon submission that bullet is **out of scope**. Workflow discovery remains a stretch / post-MVP item. README and demo must state this honestly rather than claiming PRD §16 workflow DoD.

All other PRD §16 bullets remain in scope for the hackathon build.

## Schema clarification (ADR-004)

Universal core primitives stay stable: `Entity`, `Document`/`Source`, `Chunk`/`Evidence`, `Event`, `Claim`, `Action`/`Result`, plus base relations such as `MENTIONS`, `PART_OF`, `ASSIGNED_TO`.

Plant labels (`Plant`, `Line`, `Machine`, `Fault`, `Fix`, `Part`, `Bin`, …) are the **demo-domain instance** of those primitives for the factory corpus — not a hard-coded product industry schema.

## MVP tool freeze

| Tool | Hackathon MVP | Notes |
|---|---|---|
| `search_knowledge` | Yes | Hybrid vector + graph evidence bundle |
| `check_inventory` | Yes | Graph read: `Part → STOCKED_IN → Bin` |
| `propose_action` | Yes | Preview only; no side effect |
| `confirm_and_execute` | Yes | Write after spoken confirmation |
| `get_relationships` | Optional | Useful for graph-path UI |
| `find_entities` | Post-hackathon | |
| `investigate_entity` | Post-hackathon | |
| `analyze_impact` | Post-hackathon | |
| `get_workflow` | Post-hackathon | Tied to workflow stretch |

## Demo sequence vs PRD

PRD hackathon demo starts with upload/connect + ingestion progress. The 2-minute dual-hackathon video stays graph-first for Relate scoring, and includes a short ingest/graph-open beat (or README screenshot / longer cut) so FR-01 is covered without crowding the voice demo.

## Placeholders still open

- Team name / leader name
- Public GitHub link
- Gemini PS 01 deadline
