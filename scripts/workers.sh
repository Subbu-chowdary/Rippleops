#!/usr/bin/env bash
# Ingest worker helpers.
# Usage:
#   ./scripts/workers.sh run          # one-shot ingest against local graph
#   ./scripts/workers.sh run-prod     # one-shot via docker compose
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/lib.sh"
load_env

CMD="${1:-run}"

case "$CMD" in
  run)
    if [[ ! -d "$ROOT/services/ingest/.venv" ]]; then
      "$SCRIPT_DIR/build.sh" --ingest-venv
    fi
    # shellcheck disable=SC1091
    source "$ROOT/services/ingest/.venv/bin/activate"
    cd "$ROOT/services/ingest"
    PYTHONPATH=. INGEST_MODE=once GRAPH_SERVICE_URL="$GRAPH_SERVICE_URL" python -m rippleops_ingest.app
    ;;
  run-prod)
    "$ROOT/prod.sh" worker
    ;;
  *)
    echo "Usage: $0 {run|run-prod}"
    exit 1
    ;;
esac
