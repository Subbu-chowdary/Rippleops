#!/usr/bin/env bash
# Edge-case probes against a running gateway (companion to e2e-smoke.sh).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
# shellcheck disable=SC1091
source "$ROOT/scripts/lib.sh" 2>/dev/null || true

API="${GATEWAY_URL:-http://127.0.0.1:8080}"
KEY="${RIPPLEOPS_API_KEY:-rippleops-dev-key}"
HDR=(-H "Content-Type: application/json" -H "X-API-Key: $KEY")

curl -sf "$API/healthz" >/dev/null || {
  echo "gateway not up at $API — start with ./dev.sh" >&2
  exit 1
}

echo "== mutation rejects API-key-only =="
CODE=$(curl -s -o /tmp/ro-mut.txt -w '%{http_code}' -X POST "$API/api/actions/propose" "${HDR[@]}" -d '{"machine_code":"LINE3-COMP"}')
[[ "$CODE" == "401" ]] || { echo "want 401 got $CODE $(cat /tmp/ro-mut.txt)" >&2; exit 1; }
echo "mutation gate ok"

echo "== org spoof stripped to default =="
ORG=$(curl -sf -X POST "$API/api/search" "${HDR[@]}" -H "X-RippleOps-Org: spoof-org" -d '{"query":"pressure drop","top_k":3}' \
  | python3 -c "import sys,json; print(json.load(sys.stdin).get('org_id',''))")
[[ "$ORG" == "demo" || "$ORG" == "${RIPPLEOPS_DEFAULT_ORG:-demo}" ]] || { echo "spoof leaked org=$ORG" >&2; exit 1; }
echo "spoof strip ok org=$ORG"

echo "== haan without proposal clarifies =="
curl -sf -X POST "$API/api/turn" "${HDR[@]}" -d '{"text":"Haan","language":"te-IN"}' \
  | python3 -c "import sys,json; d=json.load(sys.stdin); assert d.get('intent')=='confirm_action'; assert d.get('needs_confirm'); assert d.get('spoken_text'); print('clarify ok')"

echo "== empty-ish text =="
curl -sf -X POST "$API/api/turn" "${HDR[@]}" -d '{"text":"  ","language":"en-IN"}' \
  | python3 -c "import sys,json; d=json.load(sys.stdin); assert d.get('intent')=='search_knowledge'; print('empty ok')"

echo "== false-positive assign =="
curl -sf -X POST "$API/api/turn" "${HDR[@]}" -d '{"text":"who is assigned to line 3","language":"en-IN"}' \
  | python3 -c "import sys,json; d=json.load(sys.stdin); assert d.get('intent')=='search_knowledge', d; print('assign false-positive ok')"

echo "E2E edge probes passed."
