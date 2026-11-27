#!/usr/bin/env bash
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/lib.sh"

printf "%-10s %-8s %s\n" "SERVICE" "STATE" "DETAIL"
for name in graph actions voice auth ingest gateway web; do
  if is_running "$name"; then
    printf "%-10s %-8s pid=%s log=%s\n" "$name" "up" "$(cat "$(pid_file "$name")")" "$LOG_DIR/$name.log"
  else
    printf "%-10s %-8s\n" "$name" "down"
  fi
done

echo
for url in \
  http://127.0.0.1:8080/healthz \
  http://127.0.0.1:8081/healthz \
  http://127.0.0.1:8082/healthz \
  http://127.0.0.1:8083/healthz \
  http://127.0.0.1:8084/healthz
do
  if curl -sf "$url" >/dev/null; then
    echo "OK  $url"
  else
    echo "ERR $url"
  fi
done
