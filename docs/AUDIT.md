# Audit: what is missing or weak

Written 2026-11-30 from the repository at `main`. Each finding says how to check it yourself. "Verified" means I read the code or ran the command; "not verified" means I could not run it here. Severity: **P0** fix before real users, **P1** fix before calling it production, **P2** worth doing.

For features compared to the reference platform, see [`PLATFORM_PARITY.md`](PLATFORM_PARITY.md). For architecture, [`ARCHITECTURE.md`](ARCHITECTURE.md).

## What is solid

Tenant isolation and graph access rules have table-driven tests and cross-organisation tests on both stores. Work orders are created exactly once under concurrency (a race was found and fixed). Conflicts block confirmation. The real Gemini Live model passes `make live-check` and ran through the browser. CI is green for Go (1.22), Python, Rust, the web build and 700-odd browser tests, Relate integration, Docker builds, and secret and code scanning.

## P0: fix before real users

| # | Finding | Evidence (verified) | Why it matters | Fix |
|---|---|---|---|---|
| 1 | ~~The shared API key is public and reaches read and model routes.~~ **Closed in production mode (not yet verified on a running stack).** | With `RIPPLEOPS_ENV=production` or `RIPPLEOPS_REQUIRE_LOGIN=1` the gateway uses `authz.RequireLogin`: a signed-in user's token (or the service token) is needed everywhere except sign-in, register, health and webhooks; the API key alone opens nothing, and no request falls back to the demo org. Tests: `packages/go/authz/production_test.go`, `services/gateway/cmd/gateway/edge_test.go`. | Development keeps the old key-or-token edge so demos still work | Run the real stack in production mode and confirm the console still works end to end |
| 2 | ~~Insecure defaults are accepted in production.~~ **Closed for gateway, auth, graph, actions, voice.** | `authz.CheckSecrets` refuses to start when the JWT secret or service token is empty, a placeholder, a published default, or shorter than 24 (JWT: 32) characters. Ingest (Python) does not check yet; compose still defaults the keys for local use. | | Add the same check to ingest and mcp |
| 3 | ~~No inbound rate limiting.~~ **Closed at the gateway (per client address, in memory, one instance).** | `packages/go/ratelimit` token buckets: sign-in 10/min, model routes 30/min, everything else 600/min, tunable with `RIPPLEOPS_RATE_*`; `RIPPLEOPS_TRUSTED_PROXIES` makes it read the real client from `X-Forwarded-For` without trusting spoofed values. 429 with `Retry-After`; the console shows a plain message. | Limits are per gateway instance and per address, not per user or shared across replicas | Per-user budgets and a shared store when running more than one gateway |
| 4 | **Brute-force and password rules closed; revocation still open.** | Passwords need 10+ characters, two kinds of characters, not common, not the email name (`cmd/auth/security.go`). Five wrong passwords in 15 minutes lock that account for 15 minutes (429 + `Retry-After`). Tokens now last 8 hours (`RIPPLEOPS_JWT_TTL`). Lockout is in memory per auth instance and can lock a real user out on purpose. Existing weak passwords are not forced to change. | A removed user keeps access until the token expires | A revocation list or refresh tokens; persistent lockout counters |

## P1: fix before calling it production

| # | Finding | Evidence | Fix |
|---|---|---|---|
| 5 | ~~CI skips every Postgres-backed test.~~ **CI now runs them; the first real CI run is on the pull request that adds it.** The `go-and-python` job has a Postgres 16 service and a step that runs the six `*AgainstPostgres` tests of the auth store (registration, graphs, agents, API keys, personal memory, run export and retention). Those tests skip themselves when no database answers, so the step fails unless every test with that name ran and passed and none was skipped (checked locally with a real throwaway Postgres: passes; fails with the database unreachable and with `DATABASE_URL` unset). Only the auth store has database tests. Not covered: the other services have no Postgres-backed tests, the ingest queue's Go SQL beyond what these touch, a Postgres version other than 16, and the full migrations from an old database | `git grep -n DATABASE_URL -- '*_test.go'` | Give new database tests a name ending `AgainstPostgres` so the step picks them up; add queue and audit SQL tests as those features change |
| 6 | **The audit trail is almost empty.** `audit_events` has one writer, `user.register` (verified). Creating or deleting graphs, changing members, publishing agents, confirming work orders and resolving conflicts are not recorded there. There is no export | `git grep -n audit_events -- services` | Write an event for every state change; add an admin export |
| 7 | **No backup, restore or retention.** No scripts, no mention in code. Agent run history stores raw questions and answers forever | `git grep -il "backup\|retention" -- services scripts Makefile` | Backup and restore for Postgres and the Relate directories, with a tested restore; retention rules and a delete-my-data path; redact sensitive content (parity step 3) |
| 8 | ~~A compiled 18 MB binary is tracked in git~~ **Removed from the tree and ignored.** It is still in older commits, so the repository stays larger until history is rewritten. | `git ls-files \| xargs file \| grep Mach-O` now finds nothing | Rewrite history only if clone size matters |
| 9 | **Traces are emitted but not collected.** OpenTelemetry is wired in the services, but compose has no collector or trace store, and there are no dashboards or alerts, only `/healthz` | `grep -i jaeger docker-compose.yml` finds nothing; `docs/otel-collector-config.yaml` is unused | Add a collector and a trace viewer to the compose file; basic service dashboards and alerts |
| 10 | ~~Queued ingest writes to the default graph.~~ **Fixed for the queue path; not yet run on a real stack.** A queued job now records the graph its request selected (`stage_queue.enqueue`, from the gateway's store key), the worker binds it per run and releases it afterwards, and the graph is part of the queue key (otherwise a second sync of the same document into another graph of the organisation replaced the first job's payload). The worker refuses a job whose store key is not one of its own organisation's stores. Jobs queued before this change have no graph and still go to the default one. Tested with fakes for the queue and graph service (`tests/test_queued_graph.py`, every safeguard checked by breaking it). Still open: connectors and proposals belong to the organisation, not a graph; the Temporal path was not touched; the worker and the queue each chain the next stage under different keys, so stages can run twice (separate, not changed here) | Run a queued sync for a non-default graph against the real stack; decide whether connectors should belong to a graph |
| 11 | **The outbox is written but never read.** `outbox_events` has one insert and no consumer | `git grep -n outbox_events -- services` | Build the consumer or drop the table |
| 12 | **Relate is one node with one writer.** No replication or failover; capacity limits are in `CAPACITY.md` | Design (documented) | Decide the scaling path; at minimum document recovery time |
| 13 | **Real-stack checks are missing for new work.** Multi-graph and the agent platform have been tested in layers (rules, fakes, mock browser, real Postgres once) but never run together on a running stack. **That gap hid a real bug:** the gateway rewrote `/api/graphs`, `/api/agents`, `/api/agent-runs` and `/api/api-clients` to a path with a trailing slash that the auth service answers with 404, so the console's graph, agent, run history and API key lists could not have loaded on a real stack, while the mock-API browser tests passed. Fixed with a test that goes through the real proxy; it was found by a unit test, not by running the stack, so other mismatches between the mock and the real routes may remain. The server setup script's Docker, firewall and Caddy steps have never run on a real server. Safari, real phones and real Telugu or Hindi speech are untested | Session notes; no Docker was used by request | Run the stack once, end to end; run the setup script on a throwaway server |
| 14 | **The eval harness holds targets, not measurements.** `eval/*.json` are targets; only the multilingual intent test runs in CI. No per-agent evals | `eval/README.md`, `docs/LATENCY_BASELINE.md` | Measure and gate in CI (parity step 2) |
| 15 | **Temporal is not proven.** A worker entry point exists (`serve_temporal_worker`) and Temporal runs in compose, but I did not verify a workflow runs through it; the Postgres stage queue does the real work (not verified) | `services/ingest/rippleops_ingest/app.py` | Either wire and test it, or remove it from compose |

## P2: worth doing

- Agent instructions only change replies written by Gemini; the template answer ignores them.
- Agents belong to one graph; no sharing across graphs.
- Conversation history is browser-only; no server copy, no search across devices.
- Thumbs up and down are stored in the browser and used for nothing.
- The graph view is capped at 120 to 200 nodes by the server and drawn in SVG; very large graphs need a different renderer and cursor pagination.
- Several older audit and review documents in `docs/` overlap; fold them into this one.
- No internationalisation of the console itself (voice supports three languages; the interface is English).

## Suggested order

1. Items 1 to 4 together (one "secure by default" change set), with tests.
2. Item 5 (CI Postgres) so the rest is protected, then item 6 (audit events) and 8.
3. Item 13: one real end-to-end run of the stack, and the setup script on a throwaway server.
4. Items 7 and 9 (backup, restore, tracing), then 10, 11, 15.
5. Then the platform steps: evals and observability, Protect, personal graph, open APIs, Slack and Teams.
