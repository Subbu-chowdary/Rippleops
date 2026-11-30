# AGENTS.md (services)

Read the root [`AGENTS.md`](../AGENTS.md) first.

- Each Go service is its own module (`go.mod`, Go 1.22). Shared rules live in `packages/go`; change a shared package and run every service's tests.
- **Auth** (`services/auth`): handlers take small interfaces (`graphStore`, `agentStore`) so tests use in-memory fakes; the real store is `internal/store` (pgx). Migrations are SQL files plus an embedded copy in a Go constant; keep both in sync. New tables go in a new numbered migration.
- **Gateway** (`services/gateway`): the only place that decides tenant and graph. `graphscope.go` swaps the store key after asking Auth; `injectOrgHeader` is called from every proxy and forward. Add routes there, and decide whether each needs `mut` (signed-in or service token).
- **Voice** (`services/voice`): `agent.Runner.Handle` is the typed pipeline, `CallTool` the Live tool executor, `livebridge` the WebSocket bridge, `agentclient` talks to Auth. `fakelive` simulates Gemini Live for tests; its numbers are not Gemini's.
- **Graph** (`services/graph`): implements `graph.Store` for a memory backend and Relate. Any new store method needs both, plus a test on both (`-tags relate` for the real one). Endpoints that return graph data must strip chunk text, embeddings and principals unless they are the search path.
- **Actions** (`services/actions`): proposals are files per organisation; confirm reserves atomically before any network call. Keep it that way.
- **Ingest** (Python): the target graph travels as a context variable set per request (`STORE_KEY`); queued runs read it from their payload.
- Tests set `OTEL_SDK_DISABLED=true`. A test that needs a network service starts an `httptest` server; do not depend on a running stack.
