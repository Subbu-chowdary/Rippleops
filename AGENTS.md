# AGENTS.md

Guidance for any coding agent (and any new person) working in this repository. Read this first, then [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md). What is known to be missing is in [`docs/AUDIT.md`](docs/AUDIT.md).

## What this is

RippleOps: a voice-first knowledge and decision platform for plant maintenance. Go services behind a gateway, a Python ingest service, an embedded Relate graph database (one store per organisation and graph), Postgres for the control plane, Gemini for voice and text, and a React console. Anything that writes to a system is proposed, read back and confirmed by a person first.

## Layout

| Path | What |
|---|---|
| `apps/web` | React console, Playwright tests, mock API (`e2e/mock-api.mjs`) |
| `services/gateway` `graph` `actions` `voice` `auth` | Go services (each its own module) |
| `services/ingest`, `services/mcp` | Python services |
| `packages/go/*` | Shared Go: `authz`, `safe`, `agentpolicy`, `connector`, `trace`, `otelx` |
| `packages/rust/rippleops-fast` | Optional fast path |
| `data/rippleops-store/demo` | Committed demo Relate store (rebuild: `make seed`) |
| `scripts/` | `accept.sh`, `server-setup.sh`, `inspect.sh`, `live-check.sh`, `live-e2e/` |
| `docs/` | Architecture, audit, parity, tenancy, branching, ADRs |

## Commands (none need Docker)

```bash
make accept                 # one command: PASS / FAIL / NOT RUN for every check. FULL=1 adds the browser suite (about 8 minutes)
# Web
cd apps/web && npm run typecheck && npm test && npm run build && npm run check:bundle
cd apps/web && npx playwright test e2e/<file>.spec.ts --project=laptop --project=phone   # one spec, two sizes
# Go (per module; Go 1.26, set in go.mod; the first build downloads the toolchain)
cd services/<name> && OTEL_SDK_DISABLED=true go vet ./... && OTEL_SDK_DISABLED=true go test ./... -count=1
cd services/graph && ../../scripts/test.sh --relate      # tests that need the native Relate library (-tags relate)
# Control plane end to end: real gateway + auth service + a Postgres you point DATABASE_URL at (CI runs it; no Docker)
DATABASE_URL=postgres://... python3 scripts/smoke_control_plane.py   # add a check here when you add a console route
# Static checks CI runs (job `quality`): gofmt -l packages services must print nothing; go vet; staticcheck -checks 'SA*,S1*,ST1005'; govulncheck ./...; ruff check services/ingest services/mcp scripts
# Python
cd services/ingest && RIPPLEOPS_EMBEDDING_MODE=mock python3 -m pytest -q
make inspect Q='"MATCH (n) RETURN labels(n), count(*)"'   # read the Relate store
make live-check             # real Gemini Live check; needs GEMINI_API_KEY in .env
```

Postgres-backed tests are skipped unless `DATABASE_URL` is set. CI sets it (a Postgres service in the `go-and-python` job) and fails if a test named `*AgainstPostgres` is skipped, so name new database tests that way. Do not start Docker, `docker compose` or database containers unless the user asks; this machine cannot run them heavily. Say plainly in your summary which checks you therefore did not run.

## Rules that must not be broken

1. **Writes are propose, read back, confirm.** Never add a path that changes a system without that. Confirming needs the same permission as proposing. Confirm is exactly-once and blocked while claims conflict.
2. **The tenant comes from the verified token, never from the client.** The gateway sets `X-RippleOps-Org`, `-Store-Key` and `-User`. Every new endpoint needs a cross-organisation test. A graph or agent the caller may not see answers 404, not 403.
3. **Access is decided in one place.** What a person may do is a set of capabilities (`packages/go/authz/capabilities.go`): roles are data per organisation, with per-person and per-graph overrides, read live. Which graphs exist for a person is `authz.GraphAccess`. Every gateway route must be in `authz.RouteRequirement` (an unknown route is refused, and a gateway test reads `main.go` to check); give a new route the capability it needs, and never check a role name. The web app builds screens from `/me` capabilities, but the gateway is what refuses.
4. **No secrets in git.** `.env` is ignored. Never print, log or echo keys. Never put a key in a command line you will leave in shell history.
5. **Go version.** Every module needs Go 1.26 (`go.mod`, CI, Dockerfiles). It is not negotiable downward: the fixed versions of pgx, x/net, OpenTelemetry and the standard library need it. Run `govulncheck ./...` in a module after you change its dependencies; CI fails on a known vulnerability.
6. **Relate rules.** One writer per store. Keep `.cypherlite.lock` and `.writer` files. A store cannot be inside another store's directory (graphs are sibling directories). Do not delete store files to "fix" an open error.
7. **Be honest about verification.** Say what you ran and what you did not. Never quote latency or quality numbers measured against the simulator (`fakelive`) as Gemini's. A feature is not "done" because it compiles.
8. **Secure by default in production.** `RIPPLEOPS_ENV=production` means every route needs a signed-in user, weak secrets stop the service from starting, and nothing defaults to the `demo` org. Do not add a public route without adding it to `authz.RequireLogin`'s allow list and a test. New expensive endpoints go in a class in `services/gateway/cmd/gateway/edge.go`.
9. **Agents (configured assistants) are enforced in the voice service**, twice for tools. If you add a tool, add it to `agentpolicy` and write a refusal test that proves a refused call touches no service.
10. **Workflows can only propose.** `packages/go/workflow` runs a fixed plan through the agent tools: search, stock and propose, never confirm. Keep confirming out of the step set, the runner's tool list and the voice tool box (each refuses it, and tests count calls to prove it). A new step type needs a refusal test, and a definition is validated when saved and again when run.

## Conventions

- Go: standard layout, `gofmt`, errors wrapped with context, handlers tested with fakes behind small interfaces (see `services/auth/cmd/auth/graphs_test.go`), table-driven tests for rules, `-race` for anything concurrent.
- Web: semantic colour tokens only (`styles/tokens.css`), the six-step type scale (no `text-[Npx]`), three radii, lucide icons, no new fonts. A test bans the old patterns. Touch targets are 44px or more on phones. Every page works at the seven test viewports in light and dark and has zero serious axe violations. Use the shared primitives in `components/ui`.
- Commits: imperative subject, a body that says why, no AI attribution trailers. One logical change each. Every change goes on a branch and lands through a pull request: branch, push, open a PR into `main`, merge when the checks pass, then PR `main` into `dev`, then `dev` into `prod` (`dev` and `prod` deploy). Never push to `main`, `dev` or `prod` directly. Do not merge a PR the user has not asked you to merge.
- Docs: update `docs/AUDIT.md` or `docs/PLATFORM_PARITY.md` when you close or open a gap. Do not leave stale claims.

## Definition of done

Typecheck, vet and unit tests pass; tests for the new behaviour exist and fail without the change; cross-tenant test for any new endpoint; browser spec for any new UI at all viewports with axe in both themes; no secrets, no generated binaries committed; docs updated; summary lists what was not verified.

## Traps already hit (save yourself the time)

- macOS `sed -i` needs `-i ''`. In zsh, quote globs like `--include='*_test.go'` or the command fails.
- A heredoc that contains its own `EOF` ends early; use a different delimiter for the outer one.
- Playwright: match accessible names with `exact: true` when another item shares the prefix ("Graph" and "Graphs"); wait for the page to settle before the first `Tab`; the phone layout renders a list where desktop renders a table, so locate "table or list". Browser launch timeouts under load are not test failures, so re-run that test alone.
- The mock API keeps state per test through the `x-test-id` header. Tests that change data must not share state.
- `go build` with no `-o` in a directory with a `main` package can leave a binary behind. Do not commit it.
- A first request can fail while services start; do not mistake it for a bug.
