# UC-06 — Conflicting evidence across tickets (advanced)

## Target user & setting
Shift supervisor reviewing a recurring Line 3 compressor fault. Two past tickets disagree on root cause.

## Operational friction
Vector search alone returns “the top paragraph.” A supervisor needs **multi-source comparison** before authorizing a work order — wrong fix = wasted downtime and wrong spare pull.

## Goal
Agent retrieves **both** tickets, surfaces disagreement, cites each source, asks a clarifying question, then proposes a WO only after the human picks a path.

## Spoken script

| # | Who | Utterance | Notes |
|---|---|---|---|
| 1 | Sup | “Line 3 compressor pressure drop — seal issue aa, valve issue aa? Past tickets lo em undi?” | Ambiguous fault |
| 2 | Agent | “Two tickets. **MT-1042** (2024-11): shaft seal SEAL-DV-22. **MT-0988** (older): suction valve seating. Confidence higher on MT-1042 — more recent + matching SOP step 4.” | Multi-source; no silent pick |
| 3 | Sup | “MT-1042 path follow cheyyi. Stock check chesi WO raise cheyyi, Ravi ki.” | Clarification = commit |
| 4 | Agent | Inventory + spoken propose (machine, part, assignee, due) | Propose only |
| 5 | Sup | “Haan, confirm.” | Explicit write |

## Action execution path
`search_knowledge` (top-k ≥ 2) → graph expand `Ticket→OF_TYPE→Fault→RESOLVED_BY→Fix→USES_PART` for **each** hit → spoken compare → (optional) `check_inventory` → `propose_action` → confirm → `confirm_and_execute`.

## Why this is advanced
- Forces **evidence ranking** (recency, SOP alignment), not single-chunk RAG.
- Write gated on human resolution of conflict — zero silent side effects.

## Data used / gaps
- Seed: `ticket-MT-1042.md`, `sop-compressor-pressure.md`
- **Stretch corpus:** add `ticket-MT-0988.md` (valve seating) so conflict is real in-store; until then, mock second citation in eval / Live system prompt for demo narration.

## How to run
1. `./dev.sh` → http://127.0.0.1:5173  
2. `POST /api/turn` with the supervisor line; inspect `citations[]` length ≥ 1 (ideal ≥ 2 after stretch corpus)  
3. Confirm WO only after second turn with `confirm: true`

## Success criteria
- [ ] At least two distinct sources mentioned or cited when stretch corpus present
- [ ] Agent does **not** create WO before clarification + confirm
- [ ] Graph path / citations visible for the chosen ticket
- [ ] `latency_ms` on each turn
