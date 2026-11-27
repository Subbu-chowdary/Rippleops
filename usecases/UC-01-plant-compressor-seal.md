# UC-01 — Plant compressor pressure drop → work order

## Target user & setting
Maintenance technician on a **noisy plant floor** (Line 3), headset on, hands on the machine. Speaks Telugu-English / Hinglish.

## Operational friction
SOPs and past tickets are in English across CMMS + PDF folders. Tech cannot stop to type. After finding the fix they still walk to a terminal to raise a work order.

## Goal
Voice question → grounded answer from English SOP/ticket → interrupt for stock → confirmed work order in mock CMMS + graph write-back.

## Spoken script

| # | Who | Utterance | Notes |
|---|---|---|---|
| 1 | Tech | “Line 3 compressor lo pressure drop vastundi, last time em chesaru?” | Code-switch; noise OK |
| 2 | Agent | Answers in Telugu/English mix citing ticket **MT-1042**, SOP step 4, part **SEAL-DV-22** | Cross-language retrieval |
| 3 | Tech | “Wait — seal stock unda?” | **Interruption / barge-in** |
| 4 | Agent | “Stores lo 3 seals unnayi, bin B-14.” | Graph: `Part-STOCKED_IN->Bin` |
| 5 | Tech | “Work order create cheyyi, Ravi ki assign cheyyi, today.” | Intent → propose |
| 6 | Agent | Spoken read-back of machine, assignee, due | Safety |
| 7 | Tech | “Haan.” | Explicit confirm |
| 8 | Agent | “Work order WO-… create ayyindi.” | Real backend action (mock CMMS) |

## Action execution path
Spoken intent → voice service → `search_knowledge` (vector + graph) → evidence bundle → `check_inventory` → `propose_action` → confirm → `confirm_and_execute` → graph `WorkOrder` + `ActionEvent`.

## Data used
- `data/corpus/sop-compressor-pressure.md`
- `data/corpus/ticket-MT-1042.md`
- `data/corpus/inventory-seals.csv`
- Seeded demo graph entities: `LINE3-COMP`, `SEAL-DV-22`, `B-14`, `Ravi`

## How to run
1. `./dev.sh` then open http://127.0.0.1:5173  
2. Click **Run full plant demo**, or send turns to `POST http://127.0.0.1:8080/api/turn`  
3. Confirm latency shown per turn; graph path + citations visible

## Success criteria
- [ ] Non-English / code-switched question understood (or transcribed into turn API)
- [ ] Answer cites ticket/SOP; graph path visible
- [ ] At least one interruption handled without losing context
- [ ] Work order created only after confirmation
- [ ] Visible `latency_ms`
