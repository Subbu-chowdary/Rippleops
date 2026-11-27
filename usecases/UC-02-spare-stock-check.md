# UC-02 — Hands-free spare stock check

## Target user & setting
Shift supervisor near stores / line side, gloves on, noisy compressor room.

## Operational friction
Checking stock means leaving the line, opening ERP/CMMS, searching part numbers that are easy to mis-hear.

## Goal
Interrupt any ongoing answer with a stock question; return qty + bin from the knowledge graph without a write.

## Spoken script

| # | Who | Utterance |
|---|---|---|
| 1 | User | “SEAL-DV-22 stock unda? Bin ekkada?” |
| 2 | Agent | “Stores lo 3 seals unnayi, bin B-14.” |

Optional follow-up: “FILTER-A1 kuda cheppu” (extend corpus / inventory CSV).

## Action execution path
Voice → `check_inventory` → Relate/memory `Part-[:STOCKED_IN {qty}]->Bin` → spoken reply (read-only; no confirm needed).

## How to run
```bash
curl -s -X POST http://127.0.0.1:8080/api/turn \
  -H 'content-type: application/json' \
  -d '{"text":"Wait — seal stock unda?","language":"te-IN","interrupted":true}' | jq
# or
curl -s http://127.0.0.1:8080/api/inventory/SEAL-DV-22 | jq
```

## Success criteria
- [ ] Intent classified as inventory check
- [ ] Qty and bin match corpus/graph (`3`, `B-14`)
- [ ] No write tools invoked
