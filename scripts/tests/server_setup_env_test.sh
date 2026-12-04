#!/usr/bin/env bash
# Tests the part of scripts/server-setup.sh that writes a server's environment file, the way a FRESH CLONE sees it:
# only the files git tracks are copied into a clean folder. The real profiles (.env.dev, .env.production) are ignored by
# git and exist only on a developer's machine, and reading them from the script once made it stop on every fresh clone
# while every local test passed. Does not install anything, needs no root and no Docker.
#
#   bash scripts/tests/server_setup_env_test.sh
set -uo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

fails=0
pass() { printf '  ok    %s\n' "$1"; }
fail() { printf '  FAIL  %s\n' "$1"; fails=$((fails + 1)); }
check() { if eval "$2"; then pass "$1"; else fail "$1"; fi; }

# A copy of the repository with ONLY tracked files.
clone() {
  local dest="$1"
  mkdir -p "$dest"
  git -C "$ROOT" ls-files -z | python3 -c '
import os, shutil, sys
root, dest = sys.argv[1], sys.argv[2]
for rel in sys.stdin.buffer.read().split(b"\0"):
    if not rel:
        continue
    rel = rel.decode()
    src = os.path.join(root, rel)
    if not os.path.isfile(src):
        continue
    out = os.path.join(dest, rel)
    os.makedirs(os.path.dirname(out), exist_ok=True)
    shutil.copy2(src, out)
' "$ROOT" "$dest"
}

value() { grep -E "^$2=" "$1" | head -1 | cut -d= -f2-; }
mode() { python3 -c 'import os,sys;print(format(os.stat(sys.argv[1]).st_mode & 0o777, "o"))' "$1"; }

echo "== production, from a fresh clone"
A="$WORK/a"
clone "$A"
check "the clone has the templates and none of the ignored real profiles" '[[ -f "$A/.env.production.example" && -f "$A/.env.dev.example" && ! -e "$A/.env.production" && ! -e "$A/.env.dev" && ! -e "$A/.env" ]]'
OUT="$WORK/a.out"
bash "$A/scripts/server-setup.sh" --env production --env-only --dir "$A" >"$OUT" 2>&1
rc=$?
check "the script succeeds" '[[ $rc -eq 0 ]]'
ENVF="$A/.env.production.local"
check "it wrote the server's environment file" '[[ -f "$ENVF" ]]'
check "the file is private to its owner (mode 600)" '[[ "$(mode "$ENVF")" == "600" ]]'
check "no placeholder is left" '! grep -q "CHANGE_ME" "$ENVF"'
check "production mode is on" '[[ "$(value "$ENVF" RIPPLEOPS_ENV)" == "production" ]]'
check "the signing value is 64 hex characters" '[[ "$(value "$ENVF" RIPPLEOPS_JWT_SECRET)" =~ ^[0-9a-f]{64}$ ]]'
check "the service token is 48 hex characters" '[[ "$(value "$ENVF" RIPPLEOPS_SERVICE_TOKEN)" =~ ^[0-9a-f]{48}$ ]]'
check "the API key is generated and the web build gets the same one" '[[ "$(value "$ENVF" RIPPLEOPS_API_KEY)" =~ ^[0-9a-f]{32}$ && "$(value "$ENVF" RIPPLEOPS_API_KEY)" == "$(value "$ENVF" VITE_API_KEY)" ]]'
INVITE="$(value "$ENVF" RIPPLEOPS_BOOTSTRAP_INVITE)"
check "the first-admin invite is random, 64 bits and not the published default" '[[ "$INVITE" =~ ^RIPPLE-[0-9A-F]{16}$ && "$INVITE" != "RIPPLE-DEMO" ]]'
check "the script tells the person the invite it generated" 'grep -q "first-admin invite code: $INVITE" "$OUT"'
check "the open referral code is switched off" '[[ "$(value "$ENVF" RIPPLEOPS_REFERRAL_CODE)" == "off" ]]'
check "two proxies are trusted for the real client address" '[[ "$(value "$ENVF" RIPPLEOPS_TRUSTED_PROXIES)" == "2" ]]'
PW="$(value "$ENVF" POSTGRES_PASSWORD)"
check "the database password is generated" '[[ "$PW" =~ ^[0-9a-f]{32}$ ]]'
check "and it is the one the connection strings use" '[[ "$(value "$ENVF" DATABASE_URL)" == *":$PW@"* && "$(value "$ENVF" RIPPLEOPS_METADATA_DSN)" == *":$PW@"* ]]'
check "none of the generated values is a default the services refuse in production" '! grep -qiE "rippleops-jwt-dev-change-me|rippleops-svc-dev|rippleops-dev-key|RIPPLE-DEMO|=LETMEIN" "$ENVF"'

echo "== running it again keeps the existing values"
cp "$ENVF" "$WORK/first.env"
bash "$A/scripts/server-setup.sh" --env production --env-only --dir "$A" >"$WORK/a2.out" 2>&1
check "the file is unchanged" 'cmp -s "$ENVF" "$WORK/first.env"'
check "and it says why" 'grep -q "already exists" "$WORK/a2.out"'

echo "== another server gets different values"
B="$WORK/b"
clone "$B"
bash "$B/scripts/server-setup.sh" --env production --env-only --dir "$B" >/dev/null 2>&1
check "signing value, token and invite all differ" '[[ "$(value "$B/.env.production.local" RIPPLEOPS_JWT_SECRET)" != "$(value "$ENVF" RIPPLEOPS_JWT_SECRET)" && "$(value "$B/.env.production.local" RIPPLEOPS_SERVICE_TOKEN)" != "$(value "$ENVF" RIPPLEOPS_SERVICE_TOKEN)" && "$(value "$B/.env.production.local" RIPPLEOPS_BOOTSTRAP_INVITE)" != "$INVITE" ]]'

echo "== the dev environment, from a fresh clone"
C="$WORK/c"
clone "$C"
bash "$C/scripts/server-setup.sh" --env dev --env-only --dir "$C" >"$WORK/c.out" 2>&1
rc=$?
check "the script succeeds" '[[ $rc -eq 0 ]]'
check "it wrote the dev server's environment file with generated values" '[[ -f "$C/.env" && ! -e "$C/.env.dev" ]] && ! grep -q CHANGE_ME "$C/.env" && [[ "$(value "$C/.env" RIPPLEOPS_JWT_SECRET)" =~ ^[0-9a-f]{64}$ ]]'
check "it uses the server overlay for compose" '[[ "$(value "$C/.env" COMPOSE_FILE)" == "docker-compose.yml:docker-compose.server.yml" ]]'

echo "== a missing template stops the script with a clear message"
D="$WORK/d"
clone "$D"
rm -f "$D/.env.production.example"
bash "$D/scripts/server-setup.sh" --env production --env-only --dir "$D" >"$WORK/d.out" 2>&1
code=$?
check "non-zero exit" '[[ $code -ne 0 ]]'
check "and it names the missing file" 'grep -q "not found" "$WORK/d.out"'

echo "== the Gemini key goes into the file and not onto the screen"
E="$WORK/e"
clone "$E"
GEMINI_API_KEY="test-only-gemini-value-123" bash "$E/scripts/server-setup.sh" --env production --env-only --dir "$E" >"$WORK/e.out" 2>&1
check "it is stored for the voice service" '[[ "$(value "$E/.env.production.local" GEMINI_API_KEY)" == "test-only-gemini-value-123" && "$(value "$E/.env.production.local" RIPPLEOPS_VOICE_MODE)" == "live_audio" ]]'
check "it is never printed" '! grep -q "test-only-gemini-value-123" "$WORK/e.out"'

echo
if [[ $fails -eq 0 ]]; then
  echo "all checks passed"
else
  echo "$fails check(s) failed"
  exit 1
fi
