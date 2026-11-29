#!/usr/bin/env bash
# One-command judge demo: Relate-backed stack in Docker, committed demo store, demo login.
#   make demo        # up
#   make demo-down   # down
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$ROOT"

command -v docker >/dev/null || { echo "Docker is required (https://docs.docker.com/get-docker/)" >&2; exit 1; }
[[ -f .env ]] || cp .env.example .env

API_KEY="${RIPPLEOPS_API_KEY:-rippleops-dev-key}"
DEMO_EMAIL="${DEMO_EMAIL:-demo@rippleops.dev}"
DEMO_PASSWORD="${DEMO_PASSWORD:-rippleops-demo}"
INVITE="${RIPPLEOPS_REFERRAL_CODE:-LETMEIN}"

if [[ "${1:-up}" == "down" ]]; then
  docker compose down
  exit 0
fi

echo "==> Building and starting Relate-backed stack (first build downloads the Relate native library)"
docker compose up -d --build postgres fast graph actions voice auth gateway web

echo "==> Waiting for gateway"
for _ in $(seq 1 90); do
  curl -sf -H "X-API-Key: $API_KEY" http://127.0.0.1:8080/healthz >/dev/null && break
  sleep 2
done
curl -sf -H "X-API-Key: $API_KEY" http://127.0.0.1:8080/healthz >/dev/null || {
  echo "gateway did not become healthy; run: docker compose logs gateway graph auth" >&2
  exit 1
}

echo "==> Creating demo user (idempotent)"
curl -s -o /dev/null -X POST http://127.0.0.1:8080/api/auth/register \
  -H "Content-Type: application/json" -H "X-API-Key: $API_KEY" \
  -d "{\"name\":\"Demo Judge\",\"email\":\"$DEMO_EMAIL\",\"password\":\"$DEMO_PASSWORD\",\"invite_code\":\"$INVITE\"}" || true

echo "==> Graph backend"
curl -s -H "X-API-Key: $API_KEY" http://127.0.0.1:8080/api/schema | python3 -c \
  'import sys,json; s=json.load(sys.stdin); print("  backend:", s["backend"], "| store:", s["store_path"], "| chunks:", s["chunk_count"], "| node types:", len(s["node_counts"]))' || true

cat <<EOF

RippleOps is running.
  UI:      http://127.0.0.1:5173
  Login:   $DEMO_EMAIL / $DEMO_PASSWORD
  Inspect: make inspect            (Cypher over data/rippleops-store/demo)
  Stop:    make demo-down
EOF
