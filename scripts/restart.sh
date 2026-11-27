#!/usr/bin/env bash
# Restart one or all local DEV services.
# Usage: ./scripts/restart.sh           # full stack
#        ./scripts/restart.sh graph     # one service
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/lib.sh"
load_env

NAME="${1:-}"

if [[ -z "$NAME" ]]; then
  "$SCRIPT_DIR/stop.sh"
  "$ROOT/dev.sh"
  exit 0
fi

stop_one "$NAME"

case "$NAME" in
  graph) start_bg graph "$BIN_DIR/graph" ;;
  actions) start_bg actions "$BIN_DIR/actions" ;;
  voice) start_bg voice "$BIN_DIR/voice" ;;
  auth) start_bg auth "$BIN_DIR/auth" ;;
  ingest)
    start_bg ingest bash -lc "cd '$ROOT/services/ingest' && source .venv/bin/activate && PYTHONPATH=. INGEST_MODE=serve python -m rippleops_ingest.app"
    ;;
  gateway) start_bg gateway "$BIN_DIR/gateway" ;;
  web)
    start_bg web bash -lc "cd '$ROOT/apps/web' && VITE_API_BASE='$VITE_API_BASE' VITE_API_KEY='$VITE_API_KEY' npm run dev -- --host 127.0.0.1 --port 5173"
    ;;
  *)
    echo "Unknown service: $NAME (graph|actions|voice|auth|ingest|gateway|web)"
    exit 1
    ;;
esac

log restarted "$NAME"
