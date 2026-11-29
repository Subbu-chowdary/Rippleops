#!/usr/bin/env bash
# Read-only Cypher over a Relate directory store (no server, no Relate CLI needed).
#   ./scripts/inspect.sh                       # counts by label / relationship type
#   ./scripts/inspect.sh "MATCH (m:Machine) RETURN m.code LIMIT 5"
#   STORE=data/rippleops-store/<org> ./scripts/inspect.sh "..."
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
FFI_DIR="$ROOT/third_party/relate-ffi"
STORE="${STORE:-$ROOT/data/rippleops-store/demo}"

[[ -f "$FFI_DIR/librelate_ffi.dylib" || -f "$FFI_DIR/librelate_ffi.so" ]] || "$SCRIPT_DIR/fetch-relate-ffi.sh" >&2

BIN="$ROOT/.run/bin/inspect"
mkdir -p "$ROOT/.run/bin"
export CGO_ENABLED=1
export CGO_CFLAGS="-I$FFI_DIR/include"
export CGO_LDFLAGS="-L$FFI_DIR -lrelate_ffi -Wl,-rpath,$FFI_DIR"
export DYLD_LIBRARY_PATH="$FFI_DIR:${DYLD_LIBRARY_PATH:-}"
export LD_LIBRARY_PATH="$FFI_DIR:${LD_LIBRARY_PATH:-}"
( cd "$ROOT/services/graph" && go build -tags relate -o "$BIN" ./cmd/inspect ) 2>/dev/null

# A running graph service holds the writer lock; inspect a throwaway copy so this never blocks or mutates it.
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
cp -R "$STORE/." "$TMP/"

exec "$BIN" "$TMP" "$@"
