#!/usr/bin/env bash
# Production-style bring-up via Docker Compose.
# Usage:
#   ./prod.sh up
#   ./prod.sh down
#   ./prod.sh restart [service]
#   ./prod.sh logs [service]
#   ./prod.sh status
#   ./prod.sh build
#   ./prod.sh worker
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$ROOT/scripts/lib.sh"
load_env

CMD="${1:-up}"
shift || true

export COMPOSE_PROJECT_NAME="${COMPOSE_PROJECT_NAME:-rippleops}"
COMPOSE=(docker compose -f "$ROOT/docker-compose.yml")

case "$CMD" in
  up|start)
    log prod_up "building and starting compose stack"
    "${COMPOSE[@]}" up -d --build "$@"
    "${COMPOSE[@]}" ps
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
  worker|workers)
    "${COMPOSE[@]}" run --rm ingest python -c "import os; os.environ['INGEST_MODE']='once'; from rippleops_ingest.app import run_ingest; print(run_ingest())"
    ;;
  *)
    echo "Usage: $0 {up|down|restart|logs|status|build|worker} [args]"
    exit 1
    ;;
esac
