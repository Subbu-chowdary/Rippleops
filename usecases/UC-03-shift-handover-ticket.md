# UC-03 — Shift handover: what fixed it last time?

## Target user & setting
Incoming night-shift technician; brief verbal handover at the machine.

## Operational friction
Day shift fixed something; knowledge is buried in English ticket text and WhatsApp. Night shift repeats trial-and-error.

## Goal
Ask what resolved a past fault; get a grounded synthesis from ticket + SOP with citations.

## Spoken script

| # | Who | Utterance |
|---|---|---|
| 1 | Tech | “MT-1042 lo em chesaru? Seal change na?” |
| 2 | Agent | Summarizes resolution: discharge valve seal replacement, part SEAL-DV-22, SOP step 4; cites sources |

Hinglish variant: “Last time pressure drop kaise fix kiya Line 3 pe?”

## Action execution path
Voice → `search_knowledge` → hybrid retrieval over chunks mentioning `MT-1042` / pressure drop → graph expand Ticket → Fix → Part → spoken grounded answer (no write).

## How to run
```bash
curl -s -X POST http://127.0.0.1:8080/api/turn \
  -H 'content-type: application/json' \
  -d '{"text":"MT-1042 lo em chesaru? last time pressure drop","language":"te-IN"}' | jq \
  '{intent, spoken_text, latency_ms, graph_path, citations}'
```

## Success criteria
- [ ] Cross-language: spoken Indic/mixed → English corpus hit
- [ ] Citations include ticket and/or SOP chunk
- [ ] Graph path includes Ticket / Fix / Part when available
