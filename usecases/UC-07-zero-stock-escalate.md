# UC-07 — Zero stock → alternate part / escalate (advanced)

## Target user & setting
Technician mid-repair; seal already identified. Stores may be empty — downtime clock running.

## Operational friction
Today: walk to stores, find empty bin, WhatsApp stores clerk, wait, maybe invent a substitute. No audit trail of *why* the alternate was chosen.

## Goal
Stock check returns **0** (or below reorder). Agent walks the graph for **alternate part** / same-family SKU or **escalates** (procurement / supervisor ticket) after spoken propose + confirm.

## Spoken script

| # | Who | Utterance | Notes |
|---|---|---|---|
| 1 | Tech | “SEAL-DV-22 stock unda?” | Direct inventory |
| 2 | Agent | “Bin B-14 lo qty **0**. Alternate: **SEAL-DV-22A** (compatible per Fix graph) — qty 2, bin B-17. Or escalate to stores for rush PO.” | Graph alternate + choice |
| 3 | Tech | “Alternate use chesi WO create cheyyi, Ravi ki, high priority.” | Branch choice |
| 4 | Agent | Read-back: machine, **SEAL-DV-22A**, assignee, priority | Propose |
| 5 | Tech | “Confirm.” | Write |
| 6 | Agent | “WO-… created with part SEAL-DV-22A. ActionEvent logged.” | Audit |

## Alternate branch (escalate)
| # | Who | Utterance | Notes |
|---|---|---|---|
| 3b | Tech | “Escalate cheyyi — rush PO for SEAL-DV-22.” | Different action type |
| 4b | Agent | Propose procurement / priority ticket (no silent PO) | Safety |
| 5b | Tech | “Haan.” | Confirm |

## Action execution path
`check_inventory` → if qty ≤ 0: graph `Part-[:ALTERNATE_OF\|COMPATIBLE_WITH]->Part` (+ stock) **or** `propose_action` type `escalate_procurement` → confirm → adapter + `ActionEvent`.

## Why this is advanced
- **Conditional tool chaining** (inventory outcome changes next action).
- Demonstrates graph value beyond search: relationships encode substitutes.
- Still propose/confirm — no auto-PO.

## Data used / gaps
- Demo seed often has qty `3` for `SEAL-DV-22`. For this UC:
  - Temporarily set qty to `0` in graph/memory seed, **or**
  - Add `SEAL-DV-22A` + `ALTERNATE_OF` in seed + inventory CSV.
- Until alternate nodes exist: demo narrates escalate-only path with qty override in test fixture.

## How to run
1. Seed zero-qty (or use fixture) → `./dev.sh`  
2. Turn: stock check → observe qty 0 path  
3. Propose alternate or escalate → confirm  
4. Verify WO / ActionEvent part code ≠ empty-stock SKU (or escalate ticket id)

## Success criteria
- [ ] Zero (or low) stock spoken clearly with bin
- [ ] Alternate **or** escalate proposed — never invents stock
- [ ] Write only after confirm
- [ ] Graph / action audit shows chosen branch
