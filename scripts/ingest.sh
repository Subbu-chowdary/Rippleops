#!/usr/bin/env bash
# Rebuild Relate store from data/corpus via Python workers → Go write API.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

export RIPPLEOPS_LOG_FORMAT="${RIPPLEOPS_LOG_FORMAT:-json}"
export RIPPLEOPS_CORPUS_PATH="${RIPPLEOPS_CORPUS_PATH:-$ROOT/data/corpus}"
export RIPPLEOPS_API_BASE="${RIPPLEOPS_API_BASE:-http://localhost:8080}"

echo "{\"event\":\"ingest_script_start\",\"corpus\":\"$RIPPLEOPS_CORPUS_PATH\",\"api\":\"$RIPPLEOPS_API_BASE\"}"

if [[ -d "$ROOT/workers/.venv" ]]; then
  # shellcheck disable=SC1091
  source "$ROOT/workers/.venv/bin/activate"
fi

PYTHONPATH="$ROOT/workers" python -m rippleops_workers.ingest.pipeline
echo "{\"event\":\"ingest_script_done\"}"
