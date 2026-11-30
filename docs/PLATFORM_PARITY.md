# RippleOps against the Glean platform diagrams

The target is the layered platform in the two reference diagrams: assistants and agents on top, an agent layer, a knowledge graph, search, a protection layer, and connectors and actions underneath. This is what RippleOps does for each block today, checked against this repository.

Status: **Built** (works and is tested), **Partial** (a real piece exists, the block does not work like the reference), **Missing**.

| Glean block | What it does there | RippleOps today | Status |
|---|---|---|---|
| Assistant: search and chat | Ask questions, get cited answers | Ask page, typed and spoken (Gemini Live), citations, evidence panel, history | Built |
| Assistant: personal agents | A user makes their own agent | Not built. Personal memory (below) covers preferences only; users still cannot build their own agents | Missing |
| Business agents | Ready-made agents per team (engineering, support, finance...) | Four ready-made maintenance agents in the library (maintenance advisor, stores and inventory, shift handover, knowledge capture). Other teams: none yet | Partial |
| Agents in other tools | The agent lives in Slack, Teams, Zoom, GitHub, Jira | Slack slash command and @mentions, and a Teams outgoing webhook, answer with the same cited read-only answers (see `docs/API.md`). One workspace per deployment, no mapping of chat users to RippleOps users, no Zoom, GitHub or Jira agents. Tested with signed fake requests, never with a real Slack or Teams | Partial |
| 3rd-party agents, MCP, APIs | Other agents call search, chat and agents over APIs; MCP server | Per-client API keys (admin page, shown once, hashed, revocable, scoped to a graph and optionally an agent) for `search`, `chat` and an MCP server (`search_knowledge`, `check_inventory`, `ask`). Read-only by design. See `docs/API.md`. Missing: calling agents directly by id, writes, streaming, an OpenAPI file, per-key quotas and usage reports, agents on non-default graphs; `services/mcp` (documents in) is separate | Partial |
| Agent builder | Define an agent: instructions, tools, data, model | Builder in the console: name, instructions, tool allow list, graph, text and voice model; draft then publish; admin only | Built |
| Agent orchestration | Run agents, plan, hand off between them | A selected agent is enforced on typed and Live turns: tools it lacks are not shown to the model and are refused if called; instructions shape Gemini replies. No planning or hand-off between agents | Partial |
| Agent observability and evals | Run history, traces, test sets, regressions | Every turn is recorded per agent and admins can read it, with a summary strip (runs, refused and error rates, median and slowest 5% time, tools used) over the 200 most recent runs, and a per-turn trace. Per-agent eval sets in `services/voice/internal/agent/testdata/evals` run in CI and fail when an agent gains or loses a permission it should not (checked by granting a tool and watching two cases fail). They test permissions and guardrails with fake backends, not answer quality or the model. No trends over time, no alerting, no collector for traces | Partial |
| Agent library | Browse and enable shared agents | Library tab with ready-made agents to copy into your organisation | Built |
| Model hub, universal model key | Choose among many models with one key | Per-agent text and voice model, limited to ids an operator lists in the environment. Gemini only | Partial |
| Knowledge graph (enterprise graph) | People, teams, projects, processes and data, connected | Relate graph: machines, faults, tickets, fixes, parts, people, documents, claims; multiple graphs per organisation | Built (smaller ontology) |
| Personal graphs | Each person's working style, habits, memory | Personal memory: a person turns it on (consent is recorded), saves up to 50 short preferences and working-style notes, and deletes one or all. Used by typed and Live answers to shape tone, length, language and units; never as facts, and it cannot widen an agent's tools. Only that person can read it (not admins); emails, cards, ID numbers, phone numbers and keys are refused. Stored in Postgres as a list, not as nodes in Relate, so it is not a graph and learns nothing on its own: no automatic capture, no "remember that" by voice, no habits inferred from use | Partial |
| Search | Hybrid search, learns from use | Vector plus full-text plus graph path, cited. No learning from feedback (thumbs are stored in the browser only) | Partial |
| Protect: sensitive content | Find and protect sensitive data | `packages/go/redact` finds emails, card numbers (Luhn), Aadhaar, PAN, SSN, phone numbers and API keys, and run history is redacted before it is stored (voice service and again in auth). Not done: scanning documents at ingest, redacting answers shown to users, names and free-text secrets | Partial |
| Protect: AI security | Defend against prompt injection and misuse | Prompt rule that documents are data; evidence ACL; an injection suite (6 hostile passages, with and without full tool access) proves retrieved text cannot reach a write path, and a test pins the prompt rules. It cannot prove what a language model does with hostile text; no real-model red team | Partial |
| Protect: agent guardrails | Limit what agents may do | Confirm-first, exactly-once actions, conflict gate, graph roles, per-agent tool allow list enforced twice, and eval sets that fail when a permission changes | Built |
| Protect: compliance | Retention, audit, regulation | Agent run history: admin CSV export (spreadsheet-safe, scoped to the organisation) and a retention period (90 days default, `RIPPLEOPS_RUN_RETENTION_DAYS`, 0 keeps forever; the same for every organisation, purge SQL not run against a real Postgres). `audit_events` still has no export or retention | Partial |
| Connectors (100+) | Index company data | Drive, SharePoint, Slack, Jira, Confluence, GitHub, folders, MCP: 8. Confluence is new and tested against a fake API only | Partial |
| Actions (100+) | Do things in other systems | Create work order, check inventory: 2 | Partial |
| Indexing API | Push data in | `connectors/documents` and MCP push | Partial |
| Your cloud | Run in your own cloud | Docker Compose; server setup script (not yet run on a real server) | Partial |

## Progress

Step 1 (agent platform core) is built: definitions, library, builder, per-agent permissions, enforcement for typed and spoken turns, per-agent model, and stored run history. What it does not do yet: instructions only change replies generated by Gemini (spoken Live replies, and typed answers when the model is reachable; otherwise the grounded template answer is used), run history stores the question and answer text with no retention rule yet (step 3), and agents are per graph, not shared across graphs.

Step 2 (observability and evals) is partly built: the run summary and the guardrail eval sets. Still missing: quality evals against a real model with a labelled set, a time series of runs, alerts, and a trace collector (OpenTelemetry is emitted but nothing stores it).

## What to build, in order

1. **Agent platform core.** Agent definitions (name, instructions, allowed tools, graph, model), an agent library with ready-made maintenance agents, the runtime that applies a definition to voice and chat turns, per-agent permissions, and a stored run history. This is the middle of the reference diagram; everything else hangs off it.
2. **Observability and evals.** Run dashboard and trace viewer over the stored runs; eval sets per agent run in CI, so changing an agent's instructions can be tested.
3. **Protect.** Sensitive-content detection at ingest and redaction in answers, per-agent guardrail policy, a prompt-injection test suite, audit export and retention.
4. **Personal graph.** Per-user memory (preferences, working style) with consent and a delete button.
5. **Open APIs and MCP host.** Public search, chat and agent endpoints with per-client keys; agents callable as MCP tools.
6. **Agents in other tools and breadth.** A Slack and Teams agent; more connectors and actions.

Each step ships with tests, and with an honest note in this file on what still does not match the reference.

Step 3 (Protect) is partly built: redaction of run history, an injection suite, run export and retention. Still missing: document scanning at ingest, redaction of answers, per-organisation retention, `audit_events` export and retention, a real-model red team.

Step 4 (personal graph) is built as personal memory: opt-in, listed, deletable, and used in answers. Not built: capturing memory from conversation, inferring habits, a real per-person graph, memory that follows a person across organisations, and personal agents. The SQL (consent time, duplicates, per-user delete) has a Postgres test that is skipped without `DATABASE_URL`, so it has not been run against a real database. The model-side effect was tested with a fake Gemini endpoint, not the real one.

Step 5 (open APIs and MCP) is built for reading: keys, a public search and chat API and an MCP server, with tests at the gateway, auth and voice. Not verified: any real MCP client (Claude Desktop, Cursor) against it, the key SQL against Postgres, and a running stack. Unscoped to people: a key sees its whole graph.

Step 6 (agents in other tools and breadth) is partly built: Slack and Teams agents and a Confluence connector. Not built: new actions (still only create work order and check inventory; a new write action needs the whole propose, read back, confirm path), more connectors, Slack or Teams in more than one workspace, and any test against the real Slack, Teams or Confluence services.
