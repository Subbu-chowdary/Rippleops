#!/usr/bin/env bash
# Production-style bring-up via Docker Compose.
# Env: .env.production — more workers / higher resource limits
# Usage:
#   ./prod.sh up
#   ./prod.sh down
#   ./prod.sh restart [service]
#   ./prod.sh logs [service]
#   ./prod.sh status
#   ./prod.sh build
#   ./prod.sh worker
#   ./prod.sh scale   # re-apply ingest-worker replicas from env
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$ROOT/scripts/lib.sh"
load_env production
export RIPPLEOPS_ENV="${RIPPLEOPS_ENV:-production}"

CMD="${1:-up}"
shift || true

export COMPOSE_PROJECT_NAME="${COMPOSE_PROJECT_NAME:-rippleops}"
ENV_FILE="${RIPPLEOPS_ENV_FILE:-$ROOT/.env.production}"
# A server-local file (see scripts/server-setup.sh) wins over the committed profile.
[[ -z "${RIPPLEOPS_ENV_FILE:-}" && -f "$ROOT/.env.production.local" ]] && ENV_FILE="$ROOT/.env.production.local"
WORKER_REPLICAS="${INGEST_WORKER_REPLICAS:-3}"

COMPOSE=(
  docker compose
  --env-file "$ENV_FILE"
  -f "$ROOT/docker-compose.yml"
  -f "$ROOT/docker-compose.prod.yml"
)
# On a server, keep every service port off the public interface (Docker bypasses ufw for published ports).
if [[ "${RIPPLEOPS_SERVER:-}" == "1" || "$(grep -s '^RIPPLEOPS_SERVER=' "$ENV_FILE" | tail -1 | cut -d= -f2)" == "1" ]]; then
  COMPOSE+=(-f "$ROOT/docker-compose.server.yml")
fi

case "$CMD" in
  up|start)
    log prod_up "building and starting compose stack (workers=${WORKER_REPLICAS}, concurrency=${RIPPLEOPS_WORKER_CONCURRENCY:-8})"
    "${COMPOSE[@]}" up -d --build --scale "ingest-worker=${WORKER_REPLICAS}" "$@"
    "${COMPOSE[@]}" ps
    cat <<EOF

RippleOps PROD is up  (profile=production · env=${ENV_FILE})
  Ingest workers  replicas=${WORKER_REPLICAS}  concurrency=${RIPPLEOPS_WORKER_CONCURRENCY:-8}
  Graph backend   ${RIPPLEOPS_GRAPH_BACKEND:-relate}  cache_ttl=${RIPPLEOPS_CACHE_TTL_SEC:-300}s
  Gateway         http://127.0.0.1:8080/healthz

EOF
    ;;
  down|stop)
    log prod_down "stopping compose stack"
    "${COMPOSE[@]}" down "$@"
    ;;
  restart)
    log prod_restart "$*"
    if [[ $# -eq 0 ]]; then
      "${COMPOSE[@]}" restart
    else
      "${COMPOSE[@]}" restart "$@"
    fi
    ;;
  logs)
    "${COMPOSE[@]}" logs -f --tail=200 "$@"
    ;;
  status|ps)
    "${COMPOSE[@]}" ps
    ;;
  build)
    "${COMPOSE[@]}" build "$@"
    ;;
  scale)
    log prod_scale "ingest-worker=${WORKER_REPLICAS}"
    "${COMPOSE[@]}" up -d --scale "ingest-worker=${WORKER_REPLICAS}" --no-recreate
    "${COMPOSE[@]}" ps
    ;;
  worker|workers)
    "${COMPOSE[@]}" run --rm ingest python -c "import os; os.environ['INGEST_MODE']='once'; from rippleops_ingest.app import run_ingest; print(run_ingest())"
    ;;
  *)
    echo "Usage: $0 {up|down|restart|logs|status|build|scale|worker} [args]"
    echo "  Env file: $ENV_FILE"
    echo "  Workers:  INGEST_WORKER_REPLICAS=${WORKER_REPLICAS}  RIPPLEOPS_WORKER_CONCURRENCY=${RIPPLEOPS_WORKER_CONCURRENCY:-8}"
    exit 1
    ;;
esac
