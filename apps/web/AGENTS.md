# AGENTS.md (apps/web)

Read the root [`AGENTS.md`](../../AGENTS.md) first. This adds what is specific to the console.

- **Layout contract:** size classes compact (under 640), medium, expanded, large (1440), xl (1920). `useSizeClass` mirrors the Tailwind screens. Ask is three panes at large and above, sheets below. `AppShell` owns the rail, sidebar, top bar and tab bar; full-bleed pages are listed in `fullBleed`.
- **State:** `AuthProvider`, `GraphProvider` (changing graph remounts the page via a key), conversations in localStorage keyed per graph (`lib/conversations.ts`), selected agent per graph (`lib/agents.ts`). `lib/api.ts` `authHeaders()` adds the token and the graph header to every request; do not hand-build headers.
- **Never send** a graph id that fails `isGraphId`; never trust ids from URLs without validating.
- **API calls** go through `lib/*.ts` modules, one function per endpoint, throwing `Error` with the server's text. Pages show errors with `ErrorNotice`.
- **New page:** lazy route in `App.tsx`, entry in `components/shell/nav.ts`, add the path to `e2e/helpers.ts` `PAGES` so the overflow and accessibility sweeps cover it.
- **Tests:** vitest for logic in `src/lib` (pure functions first). Playwright specs in `e2e/` run against `e2e/mock-api.mjs`; extend the mock when you add an endpoint. Run one spec at two projects while developing, the whole suite before finishing (`npx playwright test --workers=2`).
- **Accessibility:** buttons need accessible names that match visible text; give `role="menu"` lists `role="none"` on `ul` and `li`; check axe in light and dark.
- **Budget:** `npm run check:bundle` keeps first-load JavaScript under 150 KB gzipped. Lazy-load anything heavy.
