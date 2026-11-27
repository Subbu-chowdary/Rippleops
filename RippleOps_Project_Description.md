# RippleOps — Voice-first Knowledge & Action Agent for the Shop Floor

**Submitted to:** Relate by Neo4j Hackathon ("Context, connected.") and Build with Google Gemini — PS 01: Voice-Powered Enterprise Knowledge & Decision Agent
**Team name:** [Team name] · **Team leader:** [Leader name]

## Tagline
Ask in the language you speak. Get an answer grounded in your company's own records. Act on it — hands-free.

## Inspiration
In an Indian plant, the people who fix things are rarely the people who wrote the manuals. SOPs, OEM manuals, past maintenance tickets and spare-parts records are in English and spread across five systems. The technician standing next to a stalled machine thinks in Telugu, Hindi or Tamil, has greasy gloves on, and is working beside a running compressor. Today they phone a supervisor, walk to a terminal, or guess. Every one of those minutes is downtime.

## What it does
RippleOps is a real-time, voice-to-voice agent built on the **Gemini Live API**. A maintenance technician speaks naturally — in Hinglish, Telugu-English, Tamil-English or English — and RippleOps:

1. **Understands** the request, even with background noise, a regional accent and mid-sentence language switches.
2. **Retrieves** the relevant SOP steps, past fault tickets and spare-part records — even when they are written in English — using multilingual embeddings plus a knowledge graph that links machines → faults → fixes → parts → owners.
3. **Answers out loud in the user's language**, with citations shown on screen (document, page, ticket ID).
4. **Acts**: checks spare stock and raises a work order in the maintenance system — but only after a spoken read-back and an explicit "yes".
5. **Learns (bonus)**: the technician can dictate what actually fixed the problem; RippleOps structures it into a new, source-tagged knowledge record for the next person.

The user can interrupt at any time ("ruko — seal ka part number batao") and the agent stops, keeps context and answers the new question.

### Demo scenario
> **Technician (Telugu-English, compressor noise in background):** "Line 3 compressor lo pressure drop vastundi, last time em chesaru?"
> **RippleOps (Telugu):** "Gata nela ide fault ki discharge valve seal maarcharu — ticket MT-1042. SOP step 4 prakaram, mundu…"
> **Technician (interrupts):** "Wait — seal stock unda?"
> **RippleOps:** "Stores lo 3 seals unnayi, bin B-14."
> **Technician:** "Work order create cheyyi, Ravi ki assign cheyyi, today."
> **RippleOps:** "Confirm chestunnanu: Line 3 compressor, discharge valve seal replacement, assigned to Ravi, due today. Create cheyyana?"
> **Technician:** "Haan."
> **RippleOps:** "Work order WO-2291 create ayyindi."

The screen shows the transcript, the detected language, the cited sources, the graph path used, the tool calls, the action record and the measured latency of every turn.

## Target user & setting
- **Primary:** maintenance technicians and shift supervisors in discrete and process manufacturing plants (auto components, pharma, FMCG, textiles) in India.
- **Setting:** noisy plant floor, hands busy, often wearing PPE, using a phone or rugged tablet with a headset.
- **Expansion:** field-service engineers (telecom towers, HVAC, solar), warehouse and site staff. The product uses a **universal core ontology** (Entity, Chunk, Claim, Action, … per ADR-004); plant labels such as Machine/Fault/Fix are the **demo-domain instance**, not a hard-coded industry product schema.

## Operational friction we remove
- Time to find the right fix: technicians search across SOP PDFs, OEM manuals, CMMS tickets and WhatsApp groups.
- Language barrier: most of this knowledge is in English; most of the workforce is more comfortable in a regional language.
- System switching: after finding the answer, the user still has to walk to a terminal to check stock or raise a work order.
- Tribal knowledge loss: what fixed the problem last time lives in one senior technician's head.

## Action execution path
Spoken intent → Gemini Live (native audio, function calling) → tool gateway (Go) → hybrid retrieval over the knowledge store (vector search + keyword + graph traversal, permission-filtered) → evidence bundle with citations → spoken answer → `propose_action` (preview only, no side effect) → spoken read-back → explicit confirmation → `confirm_and_execute` → work-order / inventory adapter (mock CMMS for the demo) with idempotency key → audit record + action event written back to the graph → spoken confirmation.

## What connects to what (Relate graph)
Everything lives in one persistent Relate store (directory mode, `data/rippleops-store/`), owned by a single Go process:

- **Plant structure:** Plant ← Line ← Machine ← Component
- **Incident history:** Ticket → REPORTED_ON → Machine, Ticket → OF_TYPE → Fault, Ticket → RESOLVED_BY → Fix
- **Fix knowledge:** Fix → USES_PART → Part → STOCKED_IN {qty} → Bin; Fix → FOLLOWS → SOP Step
- **People:** Machine → OWNED_BY → Person; Ticket → HANDLED_BY → Person
- **Evidence:** Chunk (text + multilingual embedding + language + page) → FROM → Document; Chunk → MENTIONS → Machine / Fault / Part
- **Actions:** WorkOrder → FOR → Machine, → ASSIGNED_TO → Person, → CREATED_FROM → Ticket / Chunk

One query does the work: vector search finds the right English SOP and ticket chunks for a Telugu or Hindi question, then graph traversal walks from those chunks to the machine, its past fixes, the parts used, their stock and the owner. Vector retrieval alone would find a paragraph; the graph turns it into an answer you can act on. Every action the agent takes is written back as new nodes, so the graph grows with each shift.

## How we built it
- **Voice:** Gemini Live API on Google Cloud (Gemini Enterprise Agent Platform) — native audio in/out, voice activity detection, barge-in, function calling.
- **Retrieval:** Gemini Embedding 2 (multilingual) for cross-language search; Relate embedded graph database (Go client, persistent directory store) holding entities, relationships, evidence chunks, vector and full-text indexes in one store — no separate vector database.
- **Backend:** Go service owns the graph store, session gateway, tool routing and action adapters; Python workers handle extraction, entity resolution and evaluation.
- **Frontend:** TypeScript + React — voice console, transcript, evidence cards, graph path view and live latency meter.
- **Safety:** read and write tools separated; writes require read-back + confirmation; documents are treated as untrusted data (prompt-injection safe); every turn has a `trace_id`.
- **Observability:** structured JSON logs end-to-end (Go `slog`, Python `structlog`), OpenTelemetry traces linking voice turn → tool → Relate query → action, and latency/retrieval metrics for the eval table.

## Measurable value
| Metric | Target for the prototype |
|---|---|
| Time to first spoken response | < 1 s target (p50), shown live on screen |
| Grounded claims backed by cited evidence | ≥ 90% |
| Citations resolving to the right source | ≥ 95% |
| Writes executed without confirmation | 0 |
| Duplicate actions on retry | 0 |
| Languages in demo | English, Hindi, Telugu (+ Tamil code-switching) |

These are engineering targets we will measure and report, not claimed results.

## Commercial viability (indicative)
- **Cost per resolved query:** a typical exchange is ~20 s of user audio and ~20 s of agent audio. At published Gemini Live audio rates (about half a US cent per minute of input audio and under 2 cents per minute of output audio), plus retrieval context and infrastructure, we estimate **₹1–3 per resolved query**.
- **Value per query:** if a lookup that takes 10 minutes today takes 1 minute, a technician with a loaded cost of ~₹400/hour saves ~₹60 per query — before counting avoided machine downtime, which is usually worth far more.
- **Pricing model:** per-seat SaaS for plant staff (e.g., ₹1,000–1,500 per user per month) or per-plant licence, with usage-based pricing for large deployments.
- **Why it scales:** no industry-specific rebuild — new sites connect their own documents and systems; the agent discovers the domain structure from the data.

*Assumptions are illustrative and will be replaced with pilot measurements.*

## Try it
Public repo: [GitHub link] (topics: `relate`, `relate-neo4j-hackathon`). The README covers setup, the storage mode, the graph model, where the data lives, and example Cypher queries you can run against the committed store with the `relate` CLI.

## Challenges
- Keeping voice latency low while doing grounded retrieval — solved by keeping retrieval bounded (top-k, capped graph depth) and letting Gemini Live start speaking while longer evidence renders on screen.
- Code-switched speech plus English-only sources — cross-language retrieval with multilingual embeddings, while preserving machine IDs and part numbers exactly.
- Making actions safe — separate preview and execute tools, explicit confirmation and idempotency keys.

## What's next
- Pilot with one plant line and real CMMS (SAP PM / Maximo) and inventory connectors.
- More Indic languages (Marathi, Kannada, Bengali, Gujarati) with per-language evaluation.
- **Workflow discovery (post-MVP / PRD P4 stretch):** compare documented SOPs with observed technician sequences; label documented vs inferred vs validated — explicitly out of hackathon DoD (see [docs/PRD_ALIGNMENT.md](docs/PRD_ALIGNMENT.md)).
- Offline-tolerant mode for low-connectivity sites.

## Dual-hackathon submission
One public repo, one demo dataset, one README (Relate-first checklist, then Gemini Live tools/latency/ROI), one demo video. Relate is the memory and reasoning layer; Gemini is the voice and action layer. GitHub topics include `relate`, `relate-neo4j-hackathon`, `gemini`, `gemini-live-api`, `voice-agent`.

## Built with
Gemini Live API · Gemini Embedding 2 · Google Cloud (Gemini Enterprise Agent Platform) · Relate graph database · Go · Python · TypeScript · React · OpenTelemetry · slog / structlog · SQLite/PostgreSQL · Docker
