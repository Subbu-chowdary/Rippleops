# Per-organisation ontology: design note (step 1, research)

Status: proposal. Nothing here is built. Written after reading the Neo4j Ontology Graph Specification and its Go library, and after testing that today's plant ontology can be written in the spec's format.

## Where we are

- One fixed ontology for every organisation: `services/ingest/rippleops_ingest/ontology.py` (`ONTOLOGY`, version `enterprise-v1`, 16 types). Ingest tags each extracted item with a primitive (Entity, Event, Claim, Source, Evidence, Workflow) and a domain. An unknown label becomes an Entity with domain `unknown`. Nothing is rejected.
- The graph store creates a fixed set of constraints and indexes in Go: `services/graph/internal/graph/relate_store.go` (`ensureSchema`: unique `Machine.code`, `Part.code`, `Ticket.id`, `Chunk.id`, `WorkOrder.id`, a full-text index and a vector index on `Chunk`). It already logs that some constraint forms may not be supported by every Relate version.
- No admin can change either, and the Semantics page does not show an ontology.

## What the specification is

Sources: the spec docs (`neo4j.com/docs/ontology-graph-spec/`), the Go library pages and repository, and the announcement post dated 2026-11-05. The JSON Schema I fetched and used myself; the rest was read for me by a research agent and I have not re-read it.

- **A model document** (JSON or YAML) with keys `schema`, `version`, `id`, optional `name` and `description`, `nodes`, `relationships` and `extensions`. No other top-level keys are allowed.
- **Node types** have a `label`, optional `aliases` (synonyms), `description`, `properties`, `constraints`, and `labels.implied` for "every Actor is a Person" style hierarchy (there is no `extends`).
- **Properties** have a `type` from a fixed list (STRING, INTEGER, BOOLEAN, DATE, VECTOR and others), shorthands `must_exist`, `unique`, `key`, and domain rules `one_of` or `pattern`.
- **Relationship types** have `type`, `from`, `to` and optional properties. Each end can carry cardinality: `count`, `min_count`, `max_count`.
- **Constraints** are `EXISTS`, `KEY`, `PROPERTY_TYPE`, `UNIQUE`. Indexes (range, text, full-text, vector, point) sit under `extensions`.
- **Versions:** spec 1.0.0 and 1.1.0 (1.1.0 added `aliases` on properties). Versioned schemas are published at `.../<version>/schema.json` and the post says they never change. Apache-2.0 (per the post).
- **Validation means validating the ontology document itself**, not graph data. The docs say cardinality and `one_of` "are part of the model but not yet enforced in the database". So checking data against an ontology is our job.
- Relate is not mentioned on any page that was read.

## What I tested

`docs/ontology/plant-maintenance.ontology.json` writes today's demo graph (14 node types, 11 relationship types, taken from `demo.go` and the store's constraints) in the spec's format.

- It passes the real JSON Schema (`https://neo4j.com/docs/ontology-graph-spec/current/schema.json`, schema 1.1.0, draft 2020-12). Three deliberately broken copies (a bad type, an unknown top-level key, a missing `id`) are rejected, so the pass is meaningful.
- It also passes the rules the schema cannot express: every relationship end names an existing node, no end sets `count` together with `min_count` or `max_count`, `min_count` does not exceed `max_count`, descriptions stay within 1,024 characters, labels are unique. That check took about 15 lines of Python.

So the format fits what we have today. The `primitive` idea (Entity, Event, Claim...) has no direct field; it would go in `extensions.custom`.

## Do not depend on the Go library (yet)

From the Go library pages and `go.mod`:

- It requires **Go 1.25.6**. The repository now builds with Go 1.26 (AGENTS.md rule 5), so this no longer blocks adopting it.
- It is pre-1.0: the newest tags are `v0.13` to `v0.14`, while the docs say to install `v1.0.0`. That mismatch is unresolved.
- It loads an embedded **Kotlin/Native shared library at run time** (through `purego`), for glibc Linux on amd64 or arm64 and macOS arm64 only (no Alpine). That is a new native dependency beside Relate's.
- In Go it reads JSON only, and no data-validation or diff function was found.

Instead: validate documents with the published JSON Schema plus our own short rules check. That works on Go 1.22 with a normal JSON-Schema package (to be chosen and checked for Go 1.22 in the next step), or in Python with the `jsonschema` package that ingest already has. We can adopt the official library later without changing documents, since the format is the contract.

## Proposed design

1. **Documents.** An ontology is one spec document (JSON, schema 1.1.0), stored in Postgres, versioned, in state `draft` or `active`. One active ontology per **graph** (so an organisation with several graphs can differ), with templates at organisation level. A new graph starts from a template: `plant-maintenance` (the file above), `enterprise-core`, or `blank`.
2. **Editing.** Organisation admins only, with the same cross-organisation tests as the rest of the tenant code. Documents are size-limited (for example 256 KB, 200 node types, 500 relationship types). Saving validates against the schema and the rules; errors come back as a list with paths. The Semantics page shows the active ontology, and admins get an editor (a JSON editor with the error list first; a form later).
3. **Enforcement at ingest, in Python,** because that is where extraction happens. Per graph, a mode of `off`, `warn` (default) or `enforce`. It checks each extracted item against the active ontology: known label, known relationship between the right types, required and unique properties, `one_of` and `pattern`, cardinality. Results are recorded on the ingest run: counts and a few examples. `warn` never blocks a document, so nobody loses data to a bad ontology. Aliases map extracted wording onto the organisation's own types.
4. **Extraction prompts** list the organisation's types and aliases, so extraction produces the right labels. Ontology text is untrusted input: it goes into prompts as data and is length-limited, like documents.
5. **Store schema generated from the ontology.** Replace the hard-coded `ensureSchema` with constraints and indexes derived from the active ontology, keeping today's list as the default. Relate may not support every constraint form, so statements that fail are logged and the ingest check stays the real guard.
6. **Existing data is not rewritten.** Changing an ontology affects new ingests. Removing a type is allowed and shows up as "unknown" in the next health report. No automatic migration in the first version.

## Open questions for you

1. **Per graph or per organisation?** I propose per graph with organisation templates. Per organisation is simpler but cannot express "engineering graph" next to "plant graph".
2. **Default enforcement:** `warn` (my proposal) or `enforce`?
3. **Editing:** is a JSON editor with validation acceptable for the first version?
4. **Primitives:** keep Entity, Event, Claim, Source and Evidence as a required tag on every type (in `extensions.custom`), or drop them?

## Risks and unknowns

- The spec is young (v0.x libraries, two spec versions). Documents carry their `schema` URL, so we can follow its changes deliberately.
- I have not checked which constraint forms Relate supports beyond what the store already logs.
- Extraction quality with per-organisation types is untested; it needs a real model and labelled examples.
- Whether the Semantics page's current view can host an editor has not been looked at.

## Work plan (each a branch and pull request)

1. **Validator and templates:** schema and rules check as a small package with tests, the three templates, negative tests. No behaviour change.
2. **Storage and API:** the table, admin endpoints, per-graph active document, cross-organisation tests.
3. **Ingest enforcement:** read the active ontology (cached, service-token call), `warn` and `enforce`, results on the ingest run.
4. **Store schema from the ontology.**
5. **Semantics page and editor.**
