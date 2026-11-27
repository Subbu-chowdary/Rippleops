#!/usr/bin/env bash
# Stop all locally started RippleOps processes (from dev.sh).
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/lib.sh"

for name in web gateway ingest auth voice actions graph; do
  stop_one "$name"
done
log stopped "all local services"
