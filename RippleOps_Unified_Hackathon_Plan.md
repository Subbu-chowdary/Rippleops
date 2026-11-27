# RippleOps — One Project, Two Hackathons

One codebase, one demo dataset, one demo video and one README, submitted to both:

| | **Relate by Neo4j Hackathon** | **Build with Google Gemini — PS 01** |
|---|---|---|
| Must use | Relate (embedded graph DB), with a real running integration | Gemini native audio (Gemini Live API on Google Cloud) |
| What judges reward | Relate & connected context 30 · Functionality 25 · Usefulness 20 · Documentation & reproducibility 15 · Creativity 10 | Live voice with interruption, Indic / code-switched speech with noise, grounded answer, a real backend action, visible latency, ROI |
| Deliverables | Project description, public GitHub repo + README, topic tag `relate`, an inspectable persistent store, 1–2 min demo video | Idea-submission deck, working prototype, demo |
| Deadline | 11 Dec 2026, 6:00 pm PST (**12 Dec, 7:30 am IST**) | [add PS 01 deadline] |

**The single story:** a plant technician asks in Telugu-English or Hinglish → Gemini Live understands → **Relate** finds the answer by combining vector search with graph traversal (machine → fault → past fix → part → stock → owner) → the agent answers out loud with citations → it reads back and creates a work order → the action is written back into the Relate graph.

Relate is the *memory and reasoning layer*; Gemini is the *voice and action layer*. Each hackathon sees its own technology at the centre of the same demo.

---

## 1. What changes from the PRD

| PRD item | Unified decision | Why |
|---|---|---|
| Universal, no target industry | Demo dataset = **plant maintenance** (one factory, 2 lines, ~8 machines); platform stays universal | Gemini PS asks for a named user & setting; Relate judges reward a clear "what connects to what" |
| Go owns the Relate store | **Keep.** Relate lists an official Go client (`github.com/relatedb/relate/clients/go`) with vector search, persistent store and transactions | Matches ADR-001 |
| Storage mode not fixed for submission | **Directory store** committed to the repo at `data/rippleops-store/`, plus a `.rl` single-file snapshot in Releases | Relate requires a persistent store judges can open; in-memory data vanishes |
| Workflow discovery in MVP (P4) | **Stretch only.** Show *one* documented-vs-observed fix sequence if time allows | Protects the core demo |
| Latency target p50 1.5 s | **< 1 s to first audio** (target), shown live | Gemini PS asks for sub-second |
| Single action: create task | **Check stock (read) + create work order (write)** | Both are graph-backed; maps to PS examples |
| "Learn" step | **Voice knowledge capture** = a `Fix` node linked to the fault, machine and technician | Bonus for Gemini; adds a visible graph write for Relate |
| PRD §16 DoD: workflow discovery with documented/inferred/validated labels | **Carve-out.** Out of hackathon DoD; stretch / post-MVP only. State this in README | Protects core demo; see [docs/PRD_ALIGNMENT.md](docs/PRD_ALIGNMENT.md) |

Full deviation log: [docs/PRD_ALIGNMENT.md](docs/PRD_ALIGNMENT.md). PRD PDF: [docs/RippleOps_Product_Requirements_Document_v1.0.pdf](docs/RippleOps_Product_Requirements_Document_v1.0.pdf).

### MVP tool freeze

| Tool | In hackathon MVP | Notes |
|---|---|---|
| `search_knowledge` | Yes | Hybrid vector + graph evidence bundle |
| `check_inventory` | Yes | Graph read: `Part → STOCKED_IN → Bin` |
| `propose_action` | Yes | Preview only; no side effect |
| `confirm_and_execute` | Yes | Write after spoken confirmation |
| `get_relationships` | Optional | Graph-path UI |
| `find_entities`, `investigate_entity`, `analyze_impact`, `get_workflow` | Post-hackathon | |

---

## 2. Graph model (what connects to what)

This is the heart of the Relate submission — put it at the top of the README with a diagram.

**Nodes**
- `Plant`, `Line`, `Machine`, `Component`
- `Fault` (a fault type, e.g. "pressure drop"), `Ticket` (a past incident)
- `Fix` (what resolved it), `Procedure` / `Step` (SOP steps)
- `Part`, `Bin` (stock location, with quantity)
- `Person` (technician, supervisor, owner)
- `Document` → `Chunk` (text + embedding vector + language + page)
- `WorkOrder`, `ActionEvent` (actions the agent took)

**Relationships**
- `(Line)-[:PART_OF]->(Plant)`, `(Machine)-[:ON_LINE]->(Line)`, `(Component)-[:PART_OF]->(Machine)`
- `(Ticket)-[:REPORTED_ON]->(Machine)`, `(Ticket)-[:OF_TYPE]->(Fault)`
- `(Ticket)-[:RESOLVED_BY]->(Fix)`, `(Fix)-[:USES_PART]->(Part)`, `(Fix)-[:FOLLOWS]->(Step)`
- `(Part)-[:STOCKED_IN {qty}]->(Bin)`
- `(Machine)-[:OWNED_BY]->(Person)`, `(Ticket)-[:HANDLED_BY]->(Person)`
- `(Chunk)-[:FROM]->(Document)`, `(Chunk)-[:MENTIONS]->(Machine|Fault|Part)`
- `(WorkOrder)-[:FOR]->(Machine)`, `(WorkOrder)-[:ASSIGNED_TO]->(Person)`, `(WorkOrder)-[:CREATED_FROM]->(Ticket|Chunk)`

**Indexes:** vector index on `Chunk.embedding` (Gemini Embedding 2), full-text index on `Chunk.text`, `Part.code`, `Machine.code`.

**The query that wins both hackathons**
1. Vector search over `Chunk` with the Telugu/Hindi question embedding → top English SOP and ticket chunks.
2. Expand from those chunks: `MENTIONS → Machine/Fault → Ticket → RESOLVED_BY → Fix → USES_PART → Part → STOCKED_IN → Bin`, plus `OWNED_BY → Person`.
3. Return the evidence bundle (chunk IDs, page, ticket IDs) and the graph path.

One Cypher query, one store, vector plus graph together — show this query in the README and on screen in the video.

---

## 3. Repo layout (single public GitHub repo)

```
rippleops/
  README.md                  # written for Relate judges first, then Gemini
  docs/architecture.png
  docs/graph-model.png
  server/        (Go)        # Relate owner, session/tool gateway, action adapters
  workers/       (Python)    # extraction, embeddings, evaluation
  web/           (React)     # voice console, evidence cards, graph path, latency meter
  data/
    corpus/                  # sample SOPs, manuals, tickets, inventory CSV (synthetic)
    rippleops-store/         # persistent Relate directory store (committed)
  scripts/ingest.sh          # rebuilds the store from data/corpus
  scripts/demo-queries.cypher
  eval/                      # latency, retrieval, citation and action results
  docker-compose.yml
```

GitHub topics: `relate`, `relate-neo4j-hackathon`, `gemini`, `gemini-live-api`, `voice-agent`.

---

## 4. README checklist (Relate requires each item)

- [ ] **How we use Relate and why** — vector + graph in one embedded store, no separate vector DB
- [ ] **Storage mode** — directory store (`data/rippleops-store/`), single writer = Go service
- [ ] **What the graph models** — section 2 above, with diagram
- [ ] **Setup steps** — `docker compose up` or `make run`; `.env` with Gemini key; `scripts/ingest.sh` to rebuild
- [ ] **Where the data lives** — paths for the store, corpus, metadata DB
- [ ] Example Cypher queries judges can run with the `relate` CLI against the committed store
- [ ] How Gemini Live is used (tools, confirmation flow)
- [ ] Measured results table (latency p50/p95, Recall@10, citation accuracy, action correctness)
- [ ] Known limitations (single node, single writer, synthetic data)

---

## 5. One 2-minute demo video (covers both checklists)

| Time | What happens | Relate box ticked | Gemini box ticked |
|---|---|---|---|
| 0:00–0:08 | Problem: technician, noisy plant, English-only manuals | Usefulness | Target user & setting |
| 0:08–0:18 | Short ingest beat: corpus → parse/chunk progress → store open on disk (`data/rippleops-store/`); or README screenshot if cut for time | Persistent store, reproducibility | — |
| 0:18–0:32 | Graph view: machine → ticket → fix → part → bin | Connected context | — |
| 0:32–0:55 | Telugu-English question with compressor noise; agent answers in Telugu; source cards + graph path; latency meter `< 1 s` | Vector + graph query | Code-switching, noise, grounded answer, latency |
| 0:55–1:10 | User **interrupts**: "Wait — seal stock unda?" → stock from `Part-STOCKED_IN->Bin` | Graph traversal | Interruption |
| 1:10–1:30 | "Create a work order for Ravi" → spoken read-back → "Haan" → WO created in mock CMMS | — | Real backend action, safety |
| 1:30–1:45 | Graph view refreshes: new `WorkOrder` and `ActionEvent` nodes linked to machine and person | Live graph write | Action recorded |
| 1:45–2:00 | Bonus: technician dictates the fix → new `Fix` node; closing metrics slide | Knowledge grows | Knowledge capture, ROI |

If the 2-min cut is tight, keep the ingest beat as a README screenshot / longer Gemini PS cut. Record the Gemini PS demo from the same take, or a slightly longer cut if PS 01 allows more time.

### Observability (production-grade, e2e)

Every voice turn carries a `trace_id` from Gemini Live tool call → Go gateway → Relate query → evidence bundle → action adapter → graph write. Structured JSON logs (Go `slog`, Python `structlog`), OpenTelemetry traces/metrics, and `eval/` result tables are required for the README measured-results section — not optional polish.

---

## 6. Build plan to 11 Dec (≈ 15 days)

| Dates | Milestone |
|---|---|
| 26–28 Nov | Repo, Go service opens persistent Relate store, graph schema, synthetic plant corpus |
| 29 Nov–2 Dec | Ingestion: parse → chunk → Gemini Embedding 2 → extract entities → batched writes; vector + full-text indexes |
| 3–5 Dec | Hybrid retrieval query (vector → graph expansion) + evidence bundle; React graph and evidence view |
| 5–7 Dec | Gemini Live session, tools, interruption, Telugu / Hindi / English tests, latency meter |
| 7–8 Dec | `check_inventory`, `propose_action`, `confirm_and_execute` → mock CMMS + graph write; knowledge capture |
| 9 Dec | Evaluation numbers, README, diagrams, commit store snapshot |
| 10 Dec | Record and edit video; fresh-clone reproducibility test |
| 11 Dec (by noon IST) | Submit to Relate Devpost (deadline 12 Dec, 7:30 am IST); submit PS 01 per its deadline |

**Cut first if late:** workflow discovery → knowledge capture → Tamil. **Never cut:** persistent store, vector + graph query, interruption, read-back + action.

---

## 7. Risk to watch

- Neither judge panel should feel their technology is secondary. Relate judges score "Relate and connected context" at 30%, so the graph path must be visible on screen, not just used in the background.
- Relate rejects entries that are only prompts or AI-generated text with no running Relate integration — the committed store and runnable queries are the proof.
- Keep the Go single-writer rule; do not let Python workers open the same store for writing.
