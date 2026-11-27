#!/usr/bin/env bash
# Build all Go microservices (+ optional web).
# Usage: ./scripts/build.sh [--web] [--ingest-venv] [--all] [--memory]
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/lib.sh"
load_env

BUILD_WEB=0
BUILD_INGEST=0
FORCE_MEMORY=0
for arg in "$@"; do
  case "$arg" in
    --web) BUILD_WEB=1 ;;
    --ingest-venv) BUILD_INGEST=1 ;;
    --all) BUILD_WEB=1; BUILD_INGEST=1 ;;
    --memory) FORCE_MEMORY=1 ;;
  esac
done

FFI_DIR="$ROOT/third_party/relate-ffi"
USE_RELATE=0
if [[ "$FORCE_MEMORY" -eq 0 && -f "$FFI_DIR/librelate_ffi.dylib" || -f "$FFI_DIR/librelate_ffi.so" ]]; then
  USE_RELATE=1
fi
# fix operator precedence
USE_RELATE=0
if [[ "$FORCE_MEMORY" -eq 0 ]]; then
  if [[ -f "$FFI_DIR/librelate_ffi.dylib" || -f "$FFI_DIR/librelate_ffi.so" ]]; then
    USE_RELATE=1
  fi
fi

log build_start "compiling Go services into .run/bin (relate=$USE_RELATE)"

( cd "$ROOT/packages/go" && go mod tidy )

GRAPH_BUILD=(go build -o "$BIN_DIR/graph" "./cmd/graph")
if [[ "$USE_RELATE" -eq 1 ]]; then
  # macOS: rewrite dylib id so the graph binary can load it outside CI paths
  if [[ -f "$FFI_DIR/librelate_ffi.dylib" ]] && command -v install_name_tool >/dev/null; then
    install_name_tool -id "$FFI_DIR/librelate_ffi.dylib" "$FFI_DIR/librelate_ffi.dylib" 2>/dev/null || true
  fi
  export CGO_ENABLED=1
  export CGO_CFLAGS="-I$FFI_DIR/include"
  export CGO_LDFLAGS="-L$FFI_DIR -lrelate_ffi -Wl,-rpath,$FFI_DIR"
  export DYLD_LIBRARY_PATH="$FFI_DIR:${DYLD_LIBRARY_PATH:-}"
  export LD_LIBRARY_PATH="$FFI_DIR:${LD_LIBRARY_PATH:-}"
  GRAPH_BUILD=(go build -tags relate -o "$BIN_DIR/graph" "./cmd/graph")
  export RIPPLEOPS_GRAPH_BACKEND="${RIPPLEOPS_GRAPH_BACKEND:-relate}"
fi

for svc in graph gateway actions voice auth; do
  log build_service "$svc"
  (
    cd "$ROOT/services/$svc"
    go mod tidy
    if [[ "$svc" == "graph" ]]; then
      "${GRAPH_BUILD[@]}"
    else
      go build -o "$BIN_DIR/$svc" "./cmd/$svc"
    fi
  )
done

if [[ "$BUILD_INGEST" -eq 1 ]]; then
  log build_ingest "python venv"
  python3 -m venv "$ROOT/services/ingest/.venv"
  # shellcheck disable=SC1091
  source "$ROOT/services/ingest/.venv/bin/activate"
  pip install -q -r "$ROOT/services/ingest/requirements.txt"
fi

if [[ "$BUILD_WEB" -eq 1 ]]; then
  log build_web "npm install"
  ( cd "$ROOT/apps/web" && npm install )
fi

log build_done "binaries in $BIN_DIR"
ls -la "$BIN_DIR"
