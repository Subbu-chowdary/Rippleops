# UC-09 — Ingest new bulletin → immediate voice query (advanced)

## Target user & setting
Reliability engineer drops an OEM bulletin mid-shift. Floor tech asks about the **new** torque / procedure minutes later — without waiting for a nightly ETL.

## Operational friction
Docs land in email/SharePoint; CMMS and chatbots stay stale for days. Voice agents that only search a frozen demo graph fail the “connect your own documents” story.

## Goal
Upload / place file → ingest workers parse → chunk → **Gemini embeddings** → batch upsert into Relate → voice turn retrieves the **new** chunks with citations → optional WO if procedure requires parts.

## Spoken script

| # | Who | Utterance | Notes |
|---|---|---|---|
| — | Eng | Drops `oem-bulletin-seal-torque.md` into ingest drop / `POST` workers pipeline | Offline of voice |
| 1 | Tech | “Line 3 seal replace chestunnappudu torque value entha? Latest bulletin unda?” | Should hit **new** doc |
| 2 | Agent | Cites bulletin page/chunk + torque figure; graph path Chunk→Document→mentions Machine/Part | Fresh retrieval |
| 3 | Tech | “OK — WO create cheyyi per bulletin, Ravi ki.” | Optional action |
| 4–5 | … | Propose → confirm | Same safety path |

## Action execution path
Ingest: parse → chunk → embed (`mock`/`auto`/`gemini`) → `POST` graph batch upsert →  
Voice: `search_knowledge` (vector hit on new embedding) → expand → answer → optional propose/confirm.

## Why this is advanced
- Closes the loop **ingest ↔ graph ↔ voice** (FR-01 + Live), not voice-only over seed.
- Surfaces embedding version / document id in evidence for trust.

## Data used
- Add under `data/corpus/` e.g. `oem-bulletin-seal-torque.md` (torque Nm, SEAL-DV-22, LINE3-COMP).
- Run workers against that file; confirm chunks exist before voice turn.

## How to run
```bash
./dev.sh
./scripts/workers.sh run   # or pipeline API for the new file
# then voice / turn API:
curl -s http://127.0.0.1:8080/api/turn -H 'content-type: application/json' \
  -d '{"text":"Line 3 seal replace torque value entha? Latest bulletin?"}'
```
With `GEMINI_API_KEY` + embedding mode `gemini`, citations should resolve to the bulletin; `mock` still proves pipeline wiring.

## Success criteria
- [ ] New document appears as citation / chunk source after ingest
- [ ] Answer includes bulletin-specific fact (e.g. torque) not only MT-1042
- [ ] Trace links ingest batch → later voice `trace_id` (logs/OTel)
- [ ] Optional WO still requires confirm
