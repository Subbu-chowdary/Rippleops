#!/usr/bin/env bash
# Run RippleOps tests. Usage: ./scripts/test.sh [--relate]
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/lib.sh"
load_env

WITH_RELATE=0
for arg in "$@"; do
  case "$arg" in
    --relate) WITH_RELATE=1 ;;
  esac
done

log test_start "unit tests (memory + API)"
(
  cd "$ROOT/services/graph"
  go test ./... -count=1
)

if [[ "$WITH_RELATE" -eq 1 ]]; then
  FFI_DIR="$ROOT/third_party/relate-ffi"
  if [[ ! -f "$FFI_DIR/librelate_ffi.dylib" && ! -f "$FFI_DIR/librelate_ffi.so" ]]; then
    "$ROOT/scripts/fetch-relate-ffi.sh"
  fi
  export CGO_ENABLED=1
  export CGO_CFLAGS="-I$FFI_DIR/include"
  export CGO_LDFLAGS="-L$FFI_DIR -lrelate_ffi"
  export DYLD_LIBRARY_PATH="$FFI_DIR:${DYLD_LIBRARY_PATH:-}"
  export LD_LIBRARY_PATH="$FFI_DIR:${LD_LIBRARY_PATH:-}"
  log test_relate "integration tests (-tags relate)"
  (
    cd "$ROOT/services/graph"
    go test -tags relate ./... -count=1 -timeout 120s
  )
fi

log test_voice "voice agent unit tests"
(
  cd "$ROOT/services/voice"
  go test ./... -count=1
)

log test_ingest "ingest pipeline pytest"
if [[ ! -d "$ROOT/services/ingest/.venv" ]]; then
  "$ROOT/scripts/build.sh" --ingest-venv
fi
(
  # shellcheck disable=SC1091
  source "$ROOT/services/ingest/.venv/bin/activate"
  cd "$ROOT/services/ingest"
  pip install -q -r requirements.txt
  RIPPLEOPS_EMBEDDING_MODE=mock pytest
)

log test_done "ok"
