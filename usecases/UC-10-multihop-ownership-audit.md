# UC-10 — Multi-hop ownership + shift audit (advanced)

## Target user & setting
Plant manager / EHS lead after a near-miss: “Who owns this asset, who touched it today, what did the agent authorize?”

## Operational friction
Ownership in one spreadsheet, tickets in CMMS, WOs in another, tribal “Ravi handled it” in WhatsApp. Compliance needs a **single graph walk** and an **action audit**, not three logins.

## Goal
One vernacular question drives **multi-hop** traversal (Machine → owner, Ticket → handler, WO → assignee / ActionEvent) and returns a spoken timeline with citations — read-heavy; writes only if they explicitly ask to reassign.

## Spoken script

| # | Who | Utterance | Notes |
|---|---|---|---|
| 1 | Mgr | “Line 3 compressor evaridi? MT-1042 evaru handle chesaru? Ivvalla agent em create chesindi?” | Three hops, one turn |
| 2 | Agent | “Machine **LINE3-COMP** owned by **&lt;Person&gt;**. Ticket **MT-1042** handled by **&lt;Person&gt;**, fix used **SEAL-DV-22**. Today: ActionEvent / WO-… assigned to Ravi (cite ids).” | Graph path on screen |
| 3 | Mgr | “Wait — only Ravi aa? Stock move unda?” | Barge-in mid-answer |
| 4 | Agent | Inventory / ActionEvent subset without losing prior context | Session continuity |
| 5 | Mgr | *(optional)* “Reassign open WO to Suresh.” | Propose → confirm |

## Action execution path
`search_knowledge` + `get_relationships` (or equivalent expand):  
`Machine-[:OWNED_BY]->Person`, `Ticket-[:HANDLED_BY]->Person`, `Ticket-[:RESOLVED_BY]->Fix-[:USES_PART]->Part`, `WorkOrder-[:ASSIGNED_TO]->Person`, `ActionEvent` by machine/time → spoken bundle.  
Writes: only on explicit reassign → propose/confirm.

## Why this is advanced
- **Multi-hop** reasoning is the Relate differentiator vs flat RAG.
- Mixes **historical** (ticket) and **session** (today’s ActionEvent) knowledge.
- Interruption mid-audit without dropping entity focus.

## Data used
- Seeded: `LINE3-COMP`, `MT-1042`, `SEAL-DV-22`, people (`Ravi`, …)
- Prior UC-01/UC-08 run leaves WO + ActionEvent for “today” beat

## How to run
1. Run UC-01 once so a WO exists  
2. `./dev.sh` → ask the manager line via UI or `/api/turn`  
3. Inspect `graph_path` / relationships in response + UI  
4. Optional barge-in stock question; optional reassign with confirm

## Success criteria
- [ ] Answer names owner **and** ticket handler (or clearly says missing edge)
- [ ] Today’s WO / ActionEvent referenced if previously created
- [ ] Graph path depth ≥ 2 visible in UI
- [ ] Interruption does not invent unrelated machine context
- [ ] Reassign (if used) writes only after confirm
