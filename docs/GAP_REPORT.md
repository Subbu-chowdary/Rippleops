# Platform plan vs this repository: gap report

Written 2026-11-29 against commit `main` after the UI revamp. "Verified" means I ran or read it in this repo; anything I did not check says so.

## Already built (keep, do not rewrite)

| Plan area | What exists | Evidence |
|---|---|---|
| Tenant isolation, data plane | One graph directory per organisation (`TenantStores`), org resolved from the JWT by the gateway and sent as `X-RippleOps-Org` | `docs/TENANCY.md`; `TestTenantSearchIsolation` |
| Single Go graph writer | `services/graph` owns every store; Python and the browser call its HTTP API | `services/graph`, `docs/TENANCY.md` |
| Graph engine abstraction | `graph.Store` interface with in-memory and Relate backends (`Overview`, `Lineage`, `HybridSearch`, `UpsertBatch`...) | `services/graph/internal/graph/store.go`; tests run on both |
| Metadata in PostgreSQL | `orgs`, `users`, `invite_codes`, `audit_events`, `ingest_jobs`, `connectors`, `connector_credentials`, `connector_cursors`, `connector_sync_runs`, `source_objects`, `ingestion_stage_runs`, `outbox_events`, `permission_policies`, `ingestion_dead_letters`, `oauth_credential_refs` | `services/auth/internal/store` |
| Connector framework | Drive, SharePoint, Slack, Jira, GitHub, filesystem, MCP; catalog, test, sync, OAuth, cursors, per-org credentials | `services/ingest/rippleops_ingest/*_sync.py`, Sources page |
| ETL stages, retries | Staged pipeline with stage runs, outbox, dead letters, Temporal workflow file | `stage_worker.py`, `temporal_workflow.py` |
| Provenance | Chunk to Document, claims with `doc_id`, CONTRADICTS conflicts, explicit resolution | `claims.py`, `relate_claims.go` |
| Evidence ACL | Chunks carry `principals`; retrieval filters by caller principals | `acl_test.go` |
| Confirm-first actions | Propose then confirm, exactly once (fixed this session) | `services/actions` |
| Hybrid retrieval | Vector (768d cosine) plus full-text plus graph path, Gemini for voice and answers | `HybridSearch`, voice service |
| Observability | OpenTelemetry in every service | `otelx` |
| Visualization A (network) | Explorer with force layout, kind clustering, expand by re-center, details, filters; whole-organisation overview | `components/graph/` |

## Gaps against the plan

| Plan item | State | Size |
|---|---|---|
| Multiple graphs per organisation | **Built** (option 1 below; see `docs/TENANCY.md`). Workspaces as a separate level are not built | done |
| RBAC with resource permissions | Partial. JWT carries a role; checks are `HasRole("admin")`. No permission names such as `graph.read`, no Graph Administrator / Data Engineer / Analyst / Viewer roles | M |
| Graph-level ACL (user to graph) | **Built**: viewer, editor, admin per graph; 404 for graphs you cannot open | done |
| Graph-scoped API paths (`/graphs/{id}/...`) | Partly: graphs are selected with the `X-RippleOps-Graph` header rather than in the path. Same enforcement, different URL shape | S |
| Cross-tenant negative tests for every endpoint | Partial. Search is covered. The explorer endpoints and the proposals list had none; added in this change | S |
| Cursor pagination on graph reads | Not built. Reads are bounded by node caps instead | S |
| Path discovery, aggregation, relationship summary | Relationship summary added in this change. Path discovery not built | M |
| Visualization B (relationship flow, chord, Sankey) | Built in this change from graph data (flow and chord) | done here |
| Radial and hierarchical layouts, expand/collapse in place | Not built. Re-center replaces the view | M |
| WebGL for very large graphs | Not built. SVG, capped at 120 to 200 nodes by the server | L, only when needed |
| Entity resolution with human review | Not built. Claims are kept dual-live, never merged | L |
| Ontology management UI and validation | `ontology.py` exists server-side; no UI | M |
| Object storage (S3-compatible) for original files | Not built. Files live in `data/corpus` | M |
| Redis | Not used. The graph service has an in-process cache | S, only if needed |
| Sigma.js or WebGL evaluation | Not done | spike |
| Performance targets (P95s, 30 to 60 FPS) | Not measured. `docs/LATENCY_BASELINE.md` holds targets, not measurements | M |
| Penetration testing, backup and restore, runbooks | Not done | L |
| Kubernetes | Not built. Docker Compose only, which the plan also recommends initially | later |

## Decision needed before Phase 1 multi-graph work

The plan says an organisation owns several graphs. Today it owns exactly one directory. Three options:

1. **Graph = sub-directory of the organisation's store root** (`{org_id}/{graph_id}`). Smallest change, keeps one Go writer, matches `TenantStores`. Recommended.
2. A separate Relate store per graph in its own root. More isolation, more operations.
3. Keep one graph per organisation and use workspaces as labels inside it. Cheapest, weakest isolation, does not meet "graph owned by organisation with its own members".

Recommendation: option 1, with a `graphs(id, org_id, workspace_id, name, ontology_id)` table and `graph_memberships(graph_id, user_id, role)` in PostgreSQL, the graph id carried as a second tenant header, and every store lookup keyed by (org, graph). Nothing here is started until you confirm the option, because it changes URLs, storage paths and the auth schema.

## Prioritised tickets

1. (done) Overview, neighborhood, store stats, proposals list endpoints. Cross-tenant tests for them.
2. (done) Relationship summary and the relationship-flow view.
3. Permission names and role set; replace `HasRole("admin")` checks (M).
4. `graphs`, `workspaces`, `graph_memberships` migrations and CRUD (L, after the decision).
5. Graph-scoped routes with authorization middleware and negative tests for all of them (M).
6. Radial and hierarchical layouts; expand and collapse in place (M).
7. Path discovery API and UI (M).
8. Cursor pagination (S).
9. Ontology UI (M).
10. Object storage for originals (M).
11. Entity resolution with review (L).
12. Measured performance and security testing (L).
