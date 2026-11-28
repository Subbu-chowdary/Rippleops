#!/usr/bin/env bash
# Start the RippleOps DEV stack (few workers / light resources).
# Env: .env.dev  — testing & local development
# Usage:
#   ./dev.sh
#   ./dev.sh --no-web
#   ./dev.sh --rebuild
#
# Auth requires Postgres. Start it first if needed:
#   docker compose up -d postgres
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$ROOT/scripts/lib.sh"
load_env dev
export RIPPLEOPS_ENV="${RIPPLEOPS_ENV:-development}"
export RIPPLEOPS_WORKER_CONCURRENCY="${RIPPLEOPS_WORKER_CONCURRENCY:-1}"
export RIPPLEOPS_EMBED_BATCH="${RIPPLEOPS_EMBED_BATCH:-4}"
export GOMAXPROCS="${GOMAXPROCS:-2}"

NO_WEB=0
REBUILD=0
for arg in "$@"; do
  case "$arg" in
    --no-web) NO_WEB=1 ;;
    --rebuild) REBUILD=1 ;;
  esac
done

if [[ "$REBUILD" -eq 1 || ! -x "$BIN_DIR/graph" || ! -x "$BIN_DIR/gateway" || ! -x "$BIN_DIR/auth" ]]; then
  "$ROOT/scripts/build.sh" --ingest-venv
fi
if [[ ! -d "$ROOT/services/ingest/.venv" ]]; then
  "$ROOT/scripts/build.sh" --ingest-venv
fi

log dev_start "RippleOps local microservices"

start_bg graph "$BIN_DIR/graph"
start_bg actions "$BIN_DIR/actions"
start_bg voice "$BIN_DIR/voice"
start_bg auth "$BIN_DIR/auth"
start_bg ingest bash -lc "cd '$ROOT/services/ingest' && source .venv/bin/activate && PYTHONPATH=. INGEST_MODE=serve python -m rippleops_ingest.app"
start_bg gateway "$BIN_DIR/gateway"

wait_http "http://127.0.0.1:8081/healthz"
wait_http "http://127.0.0.1:8082/healthz"
wait_http "http://127.0.0.1:8083/healthz"
wait_http "http://127.0.0.1:8084/healthz"
wait_http "http://127.0.0.1:8085/healthz" || log warn "auth not healthy — is Postgres up? (docker compose up -d postgres)"
wait_http "http://127.0.0.1:8080/healthz"

curl -sf -X POST -H "X-RippleOps-Service-Token: ${RIPPLEOPS_SERVICE_TOKEN}" \
  "http://127.0.0.1:8081/v1/seed" >/dev/null || true

if [[ "$NO_WEB" -eq 0 ]]; then
  if [[ ! -d "$ROOT/apps/web/node_modules" ]]; then
    ( cd "$ROOT/apps/web" && npm install )
  fi
  start_bg web bash -lc "cd '$ROOT/apps/web' && VITE_API_BASE='$VITE_API_BASE' VITE_API_KEY='$VITE_API_KEY' npm run dev -- --host 127.0.0.1 --port 5173"
fi

cat <<EOF

RippleOps DEV is up  (profile=development · env=${RIPPLEOPS_ENV_FILE:-.env.dev})
  Workers   concurrency=${RIPPLEOPS_WORKER_CONCURRENCY}  GOMAXPROCS=${GOMAXPROCS}
  Gateway   http://127.0.0.1:8080/healthz
  Graph     http://127.0.0.1:8081/healthz
  Actions   http://127.0.0.1:8082/healthz
  Voice     http://127.0.0.1:8083/healthz
  Ingest    http://127.0.0.1:8084/healthz
  Auth      http://127.0.0.1:8085/healthz
  Web UI    http://127.0.0.1:5173

Register:  http://127.0.0.1:5173/register  (referral: ${RIPPLEOPS_REFERRAL_CODE:-LETMEIN})
After admin register you receive an invite code to share with teammates.
Pipeline:  data → llm → ontology → semantics → graph (Temporal when TEMPORAL_HOST set)

Logs:    ./logs/
Stop:    ./scripts/stop.sh
Status:  ./scripts/status.sh
Prod:    ./prod.sh up   # uses .env.production + more workers

EOF
