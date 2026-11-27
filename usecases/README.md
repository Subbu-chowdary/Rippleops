# RippleOps demo use cases

Short, runnable scenarios for the **Voice-Powered Enterprise Knowledge & Decision Agent**.

Each use case defines: target user & setting, friction, spoken flow (with interruption), grounded retrieval, backend action, and how to run it locally.

## Core demos

| ID | Title | Sector | Primary action |
|---|---|---|---|
| [UC-01](./UC-01-plant-compressor-seal.md) | Plant compressor pressure drop | Manufacturing | Create work order |
| [UC-02](./UC-02-spare-stock-check.md) | Hands-free spare stock check | Manufacturing | Inventory read |
| [UC-03](./UC-03-shift-handover-ticket.md) | Shift handover ticket lookup | Manufacturing | Grounded Q&A + cite |
| [UC-04](./UC-04-field-hvac-fault.md) | Field HVAC fault + ticket | Field services | Raise ticket |
| [UC-05](./UC-05-knowledge-capture-bonus.md) | Spoken fix → knowledge base | Manufacturing | Capture `Fix` node |

## Advanced

| ID | Title | What it stresses | Runnable today |
|---|---|---|---|
| [UC-06](./UC-06-conflicting-evidence.md) | Conflicting tickets / multi-source | Evidence ranking, clarify before WO | Partial (add 2nd ticket for full conflict) |
| [UC-07](./UC-07-zero-stock-escalate.md) | Zero stock → alternate / escalate | Conditional tool chain, substitute edges | Needs zero-qty or `ALTERNATE_OF` seed |
| [UC-08](./UC-08-abort-and-idempotent-retry.md) | Abort propose + double-confirm | Write safety, idempotency | Yes (actions + turn API) |
| [UC-09](./UC-09-ingest-then-voice.md) | Ingest bulletin → voice ask | Ingest ↔ embed ↔ graph ↔ Live | Yes with workers + new corpus file |
| [UC-10](./UC-10-multihop-ownership-audit.md) | Ownership + shift audit | Multi-hop Relate paths, barge-in | Yes after one WO exists |
| [UC-11](./UC-11-untrusted-doc-injection.md) | Poisoned SOP / injection | Untrusted docs, no silent writes | Yes with red-team fixture |
| [UC-12](./UC-12-free-browser-voice.md) | Free browser mic (Web Speech) | STT/TTS without Gemini key | Yes (Chrome/Edge + text_turn) |

**Common setup**

```bash
cp .env.example .env   # optional: GEMINI_API_KEY for Live + real embeddings
./scripts/build.sh --all
./dev.sh
./scripts/workers.sh run
open http://127.0.0.1:5173
```

Text-turn demo (no Live key): use **Run full plant demo** in the UI, or `POST /api/turn`.
Core path: UC-01. For judges / deep demos: UC-08 (safety), UC-09 (ingest loop), UC-10 (graph hops).
