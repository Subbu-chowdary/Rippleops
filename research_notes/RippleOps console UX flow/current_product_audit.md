# Current RippleOps web UX audit (repo, 2026-11-29)

Internal code audit grounding external research. Paths under `apps/web/`.

## Dual homes (critical)

- `/home` → `Assistant.tsx` — light chrome, outside AppShell
- `/app` → dark Overview inside AppShell
- Login/register land on `/home`; mobile bottom nav labels invert Ask/Home vs desktop
- Two Ask surfaces: Assistant (TTS on) vs `VoiceConsole` (confirm buried under Advanced)

## Broken / theatrical flows

- Graph “Use in Ask” → `/app/ask?q=` but VoiceConsole ignores `q` (only Assistant reads it)
- DocsUpload stages filenames locally; does not upload content
- Workflows stage strip is timeout animation, not live telemetry
- Overview guided FLOW omits Conflicts though confirm is gated on unresolved CONTRADICTS

## Operator-hostile surfaces

- Actions shows raw JSON for stock/WO
- Errors often `String(err)` / `<pre>`
- Connectors: mega-form + opaque secret_ref placeholders; OAuth opens `_blank`

## Theme split

- Auth/Assistant: light `#f7f8fa` (`assistant.css`)
- Console: hardcoded dark `#070b12` (AppShell) + material/squircle tokens

## Intended product rule (architecture)

Voice is the interface; evidence before speak; propose→confirm writes; dual-live claims never silent-merge.
