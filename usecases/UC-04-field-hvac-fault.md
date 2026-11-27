# UC-04 — Field HVAC fault → raise ticket (extension)

## Target user & setting
Field service engineer at a customer rooftop HVAC site (sun, wind noise), phone headset.

## Operational friction
Cannot open laptop on a ladder; needs fault guidance from OEM notes and must log a ticket before leaving site.

## Goal
Show the **same agent pattern** outside the plant: vernacular ask → grounded answer → **create ticket/work order** after read-back.

> Demo today reuses plant graph + mock CMMS. Extend corpus with HVAC docs for a dedicated dataset.

## Spoken script (Hinglish)

| # | Who | Utterance |
|---|---|---|
| 1 | Engineer | “Unit me high pressure trip aa raha hai, last ticket me kya fix tha?” |
| 2 | Agent | Grounded summary from connected docs/tickets (or honest “no record” if corpus lacks HVAC yet) |
| 3 | Engineer | “Ticket raise karo, priority high, aaj ke liye.” |
| 4 | Agent | Read-back → “Haan” → ticket/WO created |

## Action execution path
Same as UC-01: search → propose → confirm → mock ticketing adapter → `ActionEvent` in graph.

## How to extend data
1. Add `data/corpus/hvac-*.md` tickets/SOPs  
2. `./scripts/workers.sh run`  
3. Re-run spoken turns with HVAC wording  

## Success criteria
- [ ] Demonstrates sector portability (field services)
- [ ] Confirm-before-write preserved
- [ ] Latency visible
