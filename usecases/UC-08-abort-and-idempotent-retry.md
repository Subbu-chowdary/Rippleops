# UC-08 — Abort after propose + idempotent double-confirm (advanced)

## Target user & setting
Technician on noisy floor; often mis-hears assignee or due date. Also: flaky network → accidental double “haan”.

## Operational friction
Unsafe agents execute on first intent or create **duplicate work orders** on retry. Plants need **zero writes without confirmation** and **zero duplicates**.

## Goal
1. Propose → user **rejects** → no CMMS write, proposal discarded/expired.  
2. Re-propose with corrected fields → confirm once → one WO.  
3. Repeat confirm / retry with same idempotency key → **same** WO id, no second create.

## Spoken script

| # | Who | Utterance | Notes |
|---|---|---|---|
| 1 | Tech | “Work order create cheyyi, Ravi ki assign cheyyi, today.” | Propose |
| 2 | Agent | Read-back: LINE3-COMP, Ravi, due today, part SEAL-DV-22 | Preview only |
| 3 | Tech | “Ledhu — cancel. Assignee Suresh ki pettu, tomorrow.” | **Abort** |
| 4 | Agent | “Cancelled. New proposal: Suresh, due tomorrow. Confirm?” | No side effect from #1 |
| 5 | Tech | “Haan.” | First real confirm |
| 6 | Agent | “WO-1001 created.” | Single write |
| 7 | Tech | “Haan confirm!” (or UI double-submit / network retry) | Idempotent |
| 8 | Agent | “Already created — WO-1001.” | Same id |

## Action execution path
`propose_action` → (reject: drop proposal / no adapter call) → new `propose_action` → `confirm_and_execute` with **idempotency key** → second confirm returns prior result.

## Why this is advanced
- Exercises **write separation** (preview vs execute) end-to-end.
- Hits product DoD: *Writes without confirmation = 0*, *Duplicate actions on retry = 0*.

## Data used
- Same plant seed as UC-01 (`LINE3-COMP`, parts, people).
- Actions service proposal store + idempotency map.

## How to run
```bash
# 1) Propose
curl -s http://127.0.0.1:8080/api/turn -H 'content-type: application/json' \
  -d '{"text":"Work order create cheyyi, Ravi ki assign cheyyi, today."}'

# 2) Abort (new propose with different assignee — do not send confirm:true on cancel)
curl -s http://127.0.0.1:8080/api/turn -H 'content-type: application/json' \
  -d '{"text":"Cancel. Assign to Suresh, due tomorrow."}'

# 3) Confirm twice with same proposal_id
curl -s http://127.0.0.1:8080/api/turn -H 'content-type: application/json' \
  -d '{"text":"Haan","confirm":true,"proposal_id":"<id>"}'
# repeat → expect same work_order id
```

## Success criteria
- [ ] After abort: no new WorkOrder / ActionEvent for first proposal
- [ ] After confirm: exactly one WO
- [ ] Second confirm: identical WO id (idempotent)
- [ ] UI/API never marks write complete on propose-only turn
