#!/usr/bin/env bash
# End-to-end product smoke against a running local stack (./dev.sh or compose).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
# shellcheck disable=SC1091
source "$ROOT/scripts/lib.sh" 2>/dev/null || true

API="${GATEWAY_URL:-http://127.0.0.1:8080}"
KEY="${RIPPLEOPS_API_KEY:-rippleops-dev-key}"
HDR=(-H "Content-Type: application/json" -H "X-API-Key: $KEY")

echo "== health =="
curl -sf "$API/healthz" >/dev/null || curl -sf "$API/v1/schema" >/dev/null || {
  echo "gateway not up at $API — start with ./dev.sh" >&2
  exit 1
}

echo "== register/login (or reuse) =="
EMAIL="e2e-$(date +%s)@rippleops.local"
INVITE="${RIPPLEOPS_REFERRAL_CODE:-${RIPPLEOPS_BOOTSTRAP_INVITE:-${BOOTSTRAP_INVITE:-LETMEIN}}}"
AUTH_UP=0
curl -sf "${AUTH_URL:-http://127.0.0.1:8085}/healthz" >/dev/null 2>&1 && AUTH_UP=1 || true
REG=$(curl -sf "$API/api/auth/register" "${HDR[@]}" -d "{\"email\":\"$EMAIL\",\"password\":\"e2e-pass-12\",\"name\":\"E2E\",\"invite_code\":\"$INVITE\"}" || true)
TOKEN=$(echo "$REG" | python3 -c "import sys,json; print(json.load(sys.stdin).get('token',''))" 2>/dev/null || true)
if [[ -z "$TOKEN" ]]; then
  if [[ "$AUTH_UP" -eq 1 || "${E2E_REQUIRE_JWT:-0}" == "1" ]]; then
    echo "register failed but auth is up (invite=$INVITE) — JWT e2e required" >&2
    echo "$REG" >&2
    exit 1
  fi
  echo "register without token (invite=$INVITE) — continuing with API key + default org" >&2
else
  echo "JWT ok (email=$EMAIL)"
fi
AUTH=(-H "Content-Type: application/json" -H "X-API-Key: $KEY")
if [[ -n "$TOKEN" ]]; then
  AUTH+=(-H "Authorization: Bearer $TOKEN")
fi

turn() {
  local text="$1" extra="${2:-}"
  curl -sf "$API/api/turn" "${AUTH[@]}" -d "{\"text\":$(python3 -c "import json,sys; print(json.dumps(sys.argv[1]))" "$text"),\"language\":\"te-IN\"$extra}"
}

echo "== search =="
S=$(turn "Line 3 compressor lo pressure drop vastundi")
echo "$S" | python3 -c "import sys,json; d=json.load(sys.stdin); assert d.get('spoken_text'); assert 'latency_ms' in d; print('search ok', d['latency_ms'], 'ms', d.get('intent'))"

echo "== inventory =="
I=$(turn "seal stock unda?")
echo "$I" | python3 -c "import sys,json; d=json.load(sys.stdin); assert d.get('intent')=='check_inventory'; print('inventory ok')"

echo "== propose =="
P=$(turn "work order create cheyyi Ravi ki assign")
PID=$(echo "$P" | python3 -c "import sys,json; d=json.load(sys.stdin); print((d.get('action') or {}).get('proposal',{}).get('id',''))")
echo "$P" | python3 -c "import sys,json; d=json.load(sys.stdin); assert d.get('needs_confirm'); print('propose ok')"
[[ -n "$PID" ]] || { echo "missing proposal id" >&2; exit 1; }

echo "== confirm =="
C=$(curl -sf "$API/api/turn" "${AUTH[@]}" -d "{\"text\":\"Haan\",\"language\":\"te-IN\",\"confirm\":true,\"proposal_id\":\"$PID\"}")
echo "$C" | python3 -c "import sys,json; d=json.load(sys.stdin); assert d.get('intent')=='confirm_action'; print('confirm ok', d.get('spoken_text','')[:80])"

echo "== interrupt =="
X=$(curl -sf "$API/api/turn" "${AUTH[@]}" -d '{"text":"Wait — seal stock unda?","language":"te-IN","interrupted":true}')
echo "$X" | python3 -c "import sys,json; d=json.load(sys.stdin); assert d.get('interrupted') is True; print('interrupt ok')"

echo "E2E product smoke passed."
