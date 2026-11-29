#!/usr/bin/env bash
# Add two sources that disagree about LINE3-COMP (SOP says torque 45 Nm, an OEM bulletin says 52 Nm).
# Afterwards a work order proposal for LINE3-COMP is blocked until the conflict is resolved.
# Not part of the committed store: it would block the default search -> propose -> confirm demo.
#
#   make demo-conflict
#   make inspect Q='"MATCH (s:Chunk)-[:SUPPORTS]->(c:Claim)-[r:CONTRADICTS]->(o:Claim)<-[:SUPPORTS]-(t:Chunk) RETURN c.object, s.doc_id, o.object, t.doc_id"'
# Reset: make demo-down && git checkout data/rippleops-store/demo
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
TOKEN="${RIPPLEOPS_SERVICE_TOKEN:-rippleops-svc-dev}"
ORG="${DEMO_ORG:-demo}"
BODY="$ROOT/scripts/demo-conflict.json"

call() { # $1 = method, $2 = path, optional stdin body
  local args=(-s -X "$1" "http://127.0.0.1:8081$2" -H "X-RippleOps-Service-Token: $TOKEN" -H "X-RippleOps-Org: $ORG")
  if [[ "$1" == "POST" ]]; then args+=(-H "Content-Type: application/json" --data-binary @-); fi
  if curl -sf http://127.0.0.1:8081/healthz >/dev/null 2>&1; then
    curl "${args[@]}"                                   # local ./dev.sh stack
  elif docker compose ps --status running graph 2>/dev/null | grep -q graph; then
    docker compose exec -T graph curl "${args[@]}"      # docker compose stack (graph port is private)
  else
    echo "No running graph service. Start the stack first (make demo or ./dev.sh)." >&2
    return 1
  fi
}

echo "Adding the disagreeing sources..."
call POST /v1/ingest/batch <"$BODY"
echo
echo "Unresolved conflicts for LINE3-COMP:"
call GET "/v1/claims/contradictions?subject=LINE3-COMP" </dev/null | python3 -c '
import sys, json
for c in json.load(sys.stdin).get("conflicts", []):
    print(" ", c["conflict_id"], "->", " vs ".join(str(v) for v in c["values"]))'
echo
echo "Now ask for a work order in the console: the agent warns, and Confirm stays blocked until you resolve it in Conflicts."
