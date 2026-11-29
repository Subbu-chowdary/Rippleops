#!/usr/bin/env bash
# One command that says what is done. Every check prints PASS, FAIL or NOT RUN (with the reason).
#   make accept            fast checks (no browser)
#   make accept FULL=1     also the Playwright suite (7 viewports, axe, keyboard), about 6 minutes
# Exit code is 1 if anything FAILED. NOT RUN is never counted as a pass.
set -uo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
pass=0; fail=0; skip=0
run() { # name, command...
  local name="$1"; shift
  if out=$("$@" 2>&1); then printf "PASS     %s\n" "$name"; pass=$((pass+1))
  else printf "FAIL     %s\n%s\n" "$name" "$(echo "$out" | tail -8 | sed 's/^/           /')"; fail=$((fail+1)); fi
}
skip() { printf "NOT RUN  %s  (%s)\n" "$1" "$2"; skip=$((skip+1)); }

echo "== Web =="
run "typecheck + production build"      bash -c "cd apps/web && npm run build"
run "unit tests"                         bash -c "cd apps/web && npm test"
run "first-load JS budget"               bash -c "cd apps/web && npm run check:bundle"
if [ "${FULL:-}" = "1" ]; then
  run "browser tests: 7 viewports, axe light+dark, keyboard, reduced motion" bash -c "cd apps/web && npx playwright test --workers=2 --reporter=line"
else
  skip "browser tests (7 viewports, axe, keyboard)" "run: make accept FULL=1"
fi

echo "== Services =="
for s in graph gateway actions voice auth; do
  run "go test services/$s" bash -c "cd services/$s && OTEL_SDK_DISABLED=true go test ./... -count=1 $([ $s = actions ] && echo -race)"
done

echo "== Relate (real store) =="
FFI="$ROOT/third_party/relate-ffi"
if [ -f "$FFI/librelate_ffi.dylib" ] || [ -f "$FFI/librelate_ffi.so" ]; then
  run "go test -tags relate (store, claims, explorer endpoints)" bash -c "cd services/graph && CGO_ENABLED=1 CGO_CFLAGS=-I$FFI/include CGO_LDFLAGS='-L$FFI -lrelate_ffi' DYLD_LIBRARY_PATH=$FFI LD_LIBRARY_PATH=$FFI go test -tags relate ./... -count=1 -timeout 180s"
else
  skip "Relate integration tests" "native library missing: ./scripts/fetch-relate-ffi.sh"
fi

echo "== Gemini Live against real Google =="
# Read the key without exporting .env: live-check.sh loads the right profile itself.
KEY="${GEMINI_API_KEY:-$(grep -s "^GEMINI_API_KEY=" .env | head -1 | cut -d= -f2-)}"
if [ -z "$KEY" ]; then
  skip "make live-check (model id, audio format, audio reply, tool calls)" "GEMINI_API_KEY is empty in .env; create a free key in Google AI Studio"
else
  run "make live-check against the real model" ./scripts/live-check.sh
fi

echo
echo "passed=$pass failed=$fail not_run=$skip"
[ "$fail" -eq 0 ] || exit 1
[ "$skip" -eq 0 ] && echo "ALL DONE" || echo "NOT DONE: $skip check(s) did not run (see NOT RUN above)"
