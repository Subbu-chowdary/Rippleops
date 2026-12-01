#!/usr/bin/env bash
# Start the whole RippleOps stack inside a GitHub Codespace, with fresh random credentials for this session.
#
#   ./scripts/codespace-up.sh            build and start everything (a first build takes several minutes)
#   ./scripts/codespace-up.sh --down     stop it
#
# Optional: add GEMINI_API_KEY as a Codespaces user setting (GitHub > Settings > Codespaces) before you open the
# Codespace, and Gemini Live voice and model answers are switched on. Without it, typed answers still work.
#
# This is the development profile with random credentials. RIPPLEOPS_ENV=production ./scripts/codespace-up.sh turns on
# the strict profile (every route needs a sign-in), which has not been run in a Codespace. Do not load real data.
set -euo pipefail
cd "$(dirname "$0")/.."

if [[ "${1:-}" == "--down" ]]; then
  docker compose down
  exit 0
fi

command -v docker >/dev/null || { echo "Docker is not available here. Use a Codespace made from this repository (it installs Docker)." >&2; exit 1; }

mem_gb=$(awk '/MemTotal/ {printf "%d", $2 / 1024 / 1024}' /proc/meminfo 2>/dev/null || echo 0)
if [[ "$mem_gb" -lt 6 ]]; then
  echo "warning: this machine has about ${mem_gb} GB of memory. The stack needs roughly 8 GB; services may be killed." >&2
  echo "         Stop this Codespace and make one with a larger machine type (Code > Codespaces > New with options)." >&2
fi

rand() { head -c "$1" /dev/urandom | od -An -tx1 | tr -d ' \n'; }

# Compose reads this file for the credentials. It is ignored by git. Existing values are kept, so a restart reuses them.
touch .env
set_default() { grep -q "^$1=" .env || printf '%s=%s\n' "$1" "$2" >> .env; }
set_default RIPPLEOPS_JWT_SECRET "$(rand 32)"
set_default RIPPLEOPS_SERVICE_TOKEN "$(rand 24)"
set_default RIPPLEOPS_API_KEY "$(rand 16)"
set_default RIPPLEOPS_ENV "${RIPPLEOPS_ENV:-development}"
set_default RIPPLEOPS_TRUSTED_PROXIES 2

if [[ -n "${GEMINI_API_KEY:-}" ]]; then
  export RIPPLEOPS_VOICE_MODE="${RIPPLEOPS_VOICE_MODE:-live_audio}"
  echo "Gemini key found: voice mode is ${RIPPLEOPS_VOICE_MODE}."
else
  echo "No Gemini key set: typed questions work, spoken answers from Gemini Live do not."
fi

echo "Building and starting the stack. The first build takes several minutes."
docker compose up -d --build web

echo -n "Waiting for the gateway"
for _ in $(seq 1 90); do
  if curl -fsS http://localhost:8080/healthz >/dev/null 2>&1; then
    echo " ok"
    break
  fi
  echo -n "."
  sleep 4
done
curl -fsS http://localhost:8080/healthz >/dev/null 2>&1 || { echo; echo "The gateway did not come up. Check: docker compose ps  and  docker compose logs gateway" >&2; exit 1; }

url="http://localhost:5173"
if [[ -n "${CODESPACE_NAME:-}" && -n "${GITHUB_CODESPACES_PORT_FORWARDING_DOMAIN:-}" ]]; then
  url="https://${CODESPACE_NAME}-5173.${GITHUB_CODESPACES_PORT_FORWARDING_DOMAIN}"
fi
cat <<EOF

RippleOps is running.
  Console:  ${url}
  Sign up with the invite code RIPPLE-DEMO, then open Ask.
  Port 5173 is private to you. In the Ports tab you can set its visibility to Public to share the link; anyone with
  the link can then sign up, so turn it back to Private afterwards and stop the Codespace when you are done.
EOF
