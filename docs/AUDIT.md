# Audit: what is missing or weak

Written 2026-11-30 from the repository at `main`. Each finding says how to check it yourself. "Verified" means I read the code or ran the command; "not verified" means I could not run it here. Severity: **P0** fix before real users, **P1** fix before calling it production, **P2** worth doing.

For features compared to the reference platform, see [`PLATFORM_PARITY.md`](PLATFORM_PARITY.md). For architecture, [`ARCHITECTURE.md`](ARCHITECTURE.md).

## What is solid

Tenant isolation and graph access rules have table-driven tests and cross-organisation tests on both stores. Work orders are created exactly once under concurrency (a race was found and fixed). Conflicts block confirmation. The real Gemini Live model passes `make live-check` and ran through the browser. CI is green for Go (1.22), Python, Rust, the web build and 700-odd browser tests, Relate integration, Docker builds, and secret and code scanning.

## P0: fix before real users

| # | Finding | Evidence (verified) | Why it matters | Fix |
|---|---|---|---|---|
| 1 | **The shared API key is public, and it reaches read and model routes.** | The key is baked into the web bundle (`apps/web/Dockerfile`, `VITE_API_KEY`). `authz.RequireAPIKeyOrJWT` lets a request with only that key through. `/api/turn`, `/v1/llm/*`, `/api/search`, `/api/graph/overview`, `/api/schema` are not behind the `mut` gate, and a key-only caller is placed in the default organisation (`RIPPLEOPS_DEFAULT_ORG`, "demo") | Anyone who loads the site can query the default organisation's graph and spend Gemini quota without signing in | In production require a signed-in token on every route except login, register and health; remove the default-organisation fallback; keep the key only as a bot filter |
| 2 | **Insecure defaults are accepted in production.** | `services/gateway` and `services/auth` fall back to `rippleops-jwt-dev-change-me` when `RIPPLEOPS_JWT_SECRET` is unset; compose and the web Dockerfile default the API key to `rippleops-dev-key` and the service token to `rippleops-svc-dev`. Nothing refuses to start in production with these (`git grep -n "change-me"`) | A deployment that forgets one variable runs with a public signing key: anyone can mint admin tokens | Refuse to start when `RIPPLEOPS_ENV=production` and a secret is empty or a known default. `scripts/server-setup.sh` generates real secrets, but the code should enforce it |
| 3 | **No inbound rate limiting.** | The only rate-limit code is an outbound GitHub adapter (`git grep -il ratelimit`). Live voice is capped by session counts only | Login guessing, model-cost abuse and scraping are unbounded | Per-IP and per-user limits at the gateway; separate tight limits for login and for model-backed routes |
| 4 | **Login has no brute-force protection and no password rules; tokens cannot be revoked.** | Registration only checks the password is non-empty (`store.go`); no lockout or attempt counting; JWTs live 24 hours with no refresh or revocation (`auth/cmd/auth/main.go`) | Weak passwords and unlimited guessing; a removed user keeps access until the token expires | Minimum length and a breach-list check, lockout or backoff, shorter tokens with refresh, a revocation list |

## P1: fix before calling it production

| # | Finding | Evidence | Fix |
|---|---|---|---|
| 5 | **CI skips every Postgres-backed test.** The auth store, graphs and agents tests need `DATABASE_URL`; `ci.yml` has no Postgres service, so they only ever ran on a laptop (verified: no match for `postgres` or `DATABASE_URL` in `ci.yml`) | `git grep -n DATABASE_URL -- '*_test.go'` | Add a Postgres service container to the CI job |
| 6 | **The audit trail is almost empty.** `audit_events` has one writer, `user.register` (verified). Creating or deleting graphs, changing members, publishing agents, confirming work orders and resolving conflicts are not recorded there. There is no export | `git grep -n audit_events -- services` | Write an event for every state change; add an admin export |
| 7 | **No backup, restore or retention.** No scripts, no mention in code. Agent run history stores raw questions and answers forever | `git grep -il "backup\|retention" -- services scripts Makefile` | Backup and restore for Postgres and the Relate directories, with a tested restore; retention rules and a delete-my-data path; redact sensitive content (parity step 3) |
| 8 | **A compiled 18 MB binary is tracked in git** (`services/gateway/gateway`) | `git ls-files \| xargs file \| grep Mach-O` | Remove it and add it to `.gitignore` (history keeps it unless rewritten) |
| 9 | **Traces are emitted but not collected.** OpenTelemetry is wired in the services, but compose has no collector or trace store, and there are no dashboards or alerts, only `/healthz` | `grep -i jaeger docker-compose.yml` finds nothing; `docs/otel-collector-config.yaml` is unused | Add a collector and a trace viewer to the compose file; basic service dashboards and alerts |
| 10 | **Queued ingest writes to the default graph.** Only direct syncs and pushes carry the selected graph. Connectors and proposals belong to the organisation, not a graph | `services/ingest/.../stage_worker.py` reads `payload.store_key`; nothing sets it on the queue path | Set `store_key` when enqueuing |
| 11 | **The outbox is written but never read.** `outbox_events` has one insert and no consumer | `git grep -n outbox_events -- services` | Build the consumer or drop the table |
| 12 | **Relate is one node with one writer.** No replication or failover; capacity limits are in `CAPACITY.md` | Design (documented) | Decide the scaling path; at minimum document recovery time |
| 13 | **Real-stack checks are missing for new work.** Multi-graph and the agent platform have been tested in layers (rules, fakes, mock browser, real Postgres once) but never run together on a running stack. The server setup script's Docker, firewall and Caddy steps have never run on a real server. Safari, real phones and real Telugu or Hindi speech are untested | Session notes; no Docker was used by request | Run the stack once, end to end; run the setup script on a throwaway server |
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
