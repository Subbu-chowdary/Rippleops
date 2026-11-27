# UC-05 — Bonus: spoken fix → knowledge base

## Target user & setting
Senior technician after resolving a live fault; wants the next person to benefit.

## Operational friction
Tribal knowledge dies in one person’s head / WhatsApp. Official SOP stays stale.

## Goal
Dictate what actually fixed the machine; RippleOps structures a new **source-tagged `Fix` node** linked to machine/fault.

## Spoken script

| # | Who | Utterance |
|---|---|---|
| 1 | Tech | “Fix chesanu: discharge valve seal maarchamu, torque check chesi pressure recover ayyindi.” |
| 2 | Agent | Confirms capture; new Fix linked for LINE3-COMP / pressure drop |

## Action execution path
Voice → intent `capture_fix` → `POST /v1/fixes` on graph-service → `Fix` node + relationships (`APPLIED_ON`, `FOR_FAULT`).

## How to run
```bash
curl -s -X POST http://127.0.0.1:8080/api/turn \
  -H 'content-type: application/json' \
  -d '{"text":"Fix chesanu: seal replace chesi pressure recover ayyindi, learn this","language":"te-IN"}' | jq

# direct mutation
curl -s -X POST http://127.0.0.1:8081/v1/fixes \
  -H 'content-type: application/json' \
  -d '{"machine_code":"LINE3-COMP","fault_name":"pressure drop","description":"Replaced seal and verified pressure","technician":"Ravi"}' | jq
```

## Success criteria
- [ ] New Fix appears in schema / subsequent searches
- [ ] Marked as voice capture (not silent overwrite of source docs)
- [ ] Optional bonus path for the product narrative
