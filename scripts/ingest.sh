#!/usr/bin/env bash
# One-shot staged ingest against the graph service.
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/lib.sh"
load_env

if [[ ! -d "$ROOT/services/ingest/.venv" ]]; then
  "$SCRIPT_DIR/build.sh" --ingest-venv
fi
# shellcheck disable=SC1091
source "$ROOT/services/ingest/.venv/bin/activate"
cd "$ROOT/services/ingest"
PYTHONPATH=. INGEST_MODE=once \
  GRAPH_SERVICE_URL="$GRAPH_SERVICE_URL" \
  RIPPLEOPS_SERVICE_TOKEN="$RIPPLEOPS_SERVICE_TOKEN" \
  python -m rippleops_ingest.app
