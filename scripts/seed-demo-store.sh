#!/usr/bin/env bash
# Rebuild the committed Relate demo store (data/rippleops-store/demo) from the built-in demo plant graph.
# Requires the Relate FFI (make fetch-ffi). Output is a directory store judges can open with the relate CLI.
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/lib.sh"

FFI_DIR="$ROOT/third_party/relate-ffi"
[[ -f "$FFI_DIR/librelate_ffi.dylib" || -f "$FFI_DIR/librelate_ffi.so" ]] || {
  echo "Relate FFI missing — run: make fetch-ffi" >&2
  exit 1
}

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
BIN="$TMP/graph"

export CGO_ENABLED=1
export CGO_CFLAGS="-I$FFI_DIR/include"
export CGO_LDFLAGS="-L$FFI_DIR -lrelate_ffi -Wl,-rpath,$FFI_DIR"
export DYLD_LIBRARY_PATH="$FFI_DIR:${DYLD_LIBRARY_PATH:-}"
export LD_LIBRARY_PATH="$FFI_DIR:${LD_LIBRARY_PATH:-}"
( cd "$ROOT/services/graph" && go build -tags relate -o "$BIN" ./cmd/graph )

PORT=18081
RIPPLEOPS_GRAPH_BACKEND=relate RIPPLEOPS_RELATE_REQUIRED=1 RIPPLEOPS_AUTO_SEED=true \
  RIPPLEOPS_STORE_PATH="$TMP/store" GRAPH_HTTP_ADDR="127.0.0.1:$PORT" RIPPLEOPS_FAST_URL="" \
  RIPPLEOPS_SERVICE_TOKEN=seed "$BIN" >"$TMP/graph.log" 2>&1 &
PID=$!

for _ in $(seq 1 40); do
  curl -sf "http://127.0.0.1:$PORT/healthz" >/dev/null && break
  sleep 0.25
done
SCHEMA="$(curl -sf "http://127.0.0.1:$PORT/v1/schema")" || { cat "$TMP/graph.log" >&2; kill "$PID" 2>/dev/null; exit 1; }
echo "schema: $SCHEMA"

kill -TERM "$PID"
wait "$PID" 2>/dev/null || true

DEST="$ROOT/data/rippleops-store/demo"
rm -rf "$DEST"
mkdir -p "$DEST"
cp -R "$TMP/store/demo/." "$DEST/"
du -sh "$DEST"
echo "Demo store written to data/rippleops-store/demo"
