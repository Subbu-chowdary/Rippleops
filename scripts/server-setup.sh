#!/usr/bin/env bash
# Prepare a fresh Ubuntu or Debian server so the GitHub "Deploy" workflow can deploy RippleOps to it.
#
#   sudo ./server-setup.sh --env production --deploy-key "ssh-ed25519 AAAA... rippleops-deploy-production" \
#                          --domain app.example.com
#
# What it does (safe to run again; it never overwrites existing secrets):
#   1. installs Docker Engine + Compose, git and ufw
#   2. creates an unprivileged deploy user and authorises the deploy key for it (nothing else)
#   3. clones the repository on the right branch
#   4. writes the server's environment file with freshly generated secrets (never committed)
#   5. turns on the firewall (SSH + web only) and, with --domain, installs Caddy for automatic HTTPS
#
# Why --domain matters: browsers only allow the microphone on HTTPS (or localhost), so Gemini Live voice needs it.
#
# Put the Gemini key in the environment, not on the command line, so it stays out of shell history:
#   sudo GEMINI_API_KEY=... ./server-setup.sh ...
set -euo pipefail

ENVIRONMENT=""
DEPLOY_KEY=""
DOMAIN=""
REPO="https://github.com/Subbu-chowdary/Rippleops.git"
DIR="/opt/rippleops"
DEPLOY_USER="deploy"
BRANCH=""
SSH_PORT="22"
ENV_ONLY=0
START=0

log() { printf '==> %s\n' "$*"; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

usage() {
  sed -n '2,19p' "$0" | sed 's/^# \{0,1\}//'
  cat <<'USAGE'

Options:
  --env dev|production     which environment this server is (required)
  --deploy-key "KEY"       the PUBLIC key GitHub will use to log in (required unless --env-only)
  --domain NAME            serve HTTPS for NAME with Caddy (DNS must already point at this server)
  --repo URL               default: the public RippleOps repository
  --dir PATH               default: /opt/rippleops
  --user NAME              default: deploy
  --branch NAME            default: dev for dev, prod for production
  --ssh-port N             default: 22
  --start                  build and start the stack when setup finishes
  --env-only               only write the environment file (no packages, user, firewall); used by the tests
USAGE
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --env) ENVIRONMENT="${2:-}"; shift 2 ;;
    --deploy-key) DEPLOY_KEY="${2:-}"; shift 2 ;;
    --domain) DOMAIN="${2:-}"; shift 2 ;;
    --repo) REPO="${2:-}"; shift 2 ;;
    --dir) DIR="${2:-}"; shift 2 ;;
    --user) DEPLOY_USER="${2:-}"; shift 2 ;;
    --branch) BRANCH="${2:-}"; shift 2 ;;
    --ssh-port) SSH_PORT="${2:-}"; shift 2 ;;
    --start) START=1; shift ;;
    --env-only) ENV_ONLY=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) usage >&2; die "unknown option: $1" ;;
  esac
done

[[ "$ENVIRONMENT" == "dev" || "$ENVIRONMENT" == "production" ]] || { usage >&2; die "--env must be dev or production"; }
[[ -n "$BRANCH" ]] || { [[ "$ENVIRONMENT" == "production" ]] && BRANCH="prod" || BRANCH="dev"; }
[[ "$SSH_PORT" =~ ^[0-9]+$ ]] || die "--ssh-port must be a number"
[[ "$DEPLOY_USER" =~ ^[a-z_][a-z0-9_-]{0,30}$ ]] || die "--user must be a plain lowercase user name"
[[ "$DIR" == /* ]] || die "--dir must be an absolute path"
[[ -z "$DOMAIN" || "$DOMAIN" =~ ^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$ ]] || die "--domain does not look like a host name"

# A deploy key is one public key on one line. Anything that could carry options (command=, from=...) is refused.
validate_key() {
  local k="$1"
  [[ "$k" != *$'\n'* ]] || die "the deploy key must be a single line"
  [[ "$k" =~ ^(ssh-ed25519|ssh-rsa|ecdsa-sha2-nistp(256|384|521))\ [A-Za-z0-9+/=]+(\ [^[:space:]]+)?$ ]] \
    || die "the deploy key must be a public key like: ssh-ed25519 AAAA... comment"
}

rand_hex() { openssl rand -hex "$1"; }

# set_var FILE KEY VALUE: replace KEY=... or append it. The value goes through the environment, so any character is safe.
set_var() {
  local file="$1" key="$2" value="$3" tmp
  tmp="$(mktemp)"
  K="$key" V="$value" awk '
    BEGIN { k = ENVIRON["K"]; v = ENVIRON["V"]; done = 0 }
    index($0, k "=") == 1 { if (!done) { print k "=" v; done = 1 }; next }
    { print }
    END { if (!done) print k "=" v }
  ' "$file" > "$tmp"
  cat "$tmp" > "$file"
  rm -f "$tmp"
}

# make_env: build the server's environment file from the committed profile, replacing every secret.
make_env() {
  local src target web_bind
  # Only the *.example templates are committed (the real profiles are ignored by git), so a fresh clone has these and
  # nothing else. Reading the ignored names here made the script stop on every fresh clone.
  if [[ "$ENVIRONMENT" == "production" ]]; then
    src="$DIR/.env.production.example"; target="$DIR/.env.production.local"
  else
    src="$DIR/.env.dev.example"; target="$DIR/.env"
  fi
  [[ -f "$src" ]] || die "$src not found: is $DIR a RippleOps checkout?"
  if [[ -f "$target" ]]; then
    log "$target already exists: keeping its secrets (delete it to generate new ones)"
    return 0
  fi

  local db_password api_key invite
  db_password="$(rand_hex 16)"; api_key="$(rand_hex 16)"; invite="RIPPLE-$(rand_hex 8 | tr 'a-f' 'A-F')"
  ( umask 077; cp "$src" "$target" )
  # (not `sed -i`: its argument differs between GNU and BSD sed, and the value is hex so it is safe in the expression)
  sed "s/CHANGE_ME_DB_PASSWORD/$db_password/g" "$target" > "$target.tmp" && cat "$target.tmp" > "$target" && rm -f "$target.tmp"
  set_var "$target" POSTGRES_PASSWORD "$db_password"
  set_var "$target" RIPPLEOPS_ENV production
  set_var "$target" RIPPLEOPS_TRUSTED_PROXIES 2
  set_var "$target" RIPPLEOPS_JWT_SECRET "$(rand_hex 32)"
  set_var "$target" RIPPLEOPS_SERVICE_TOKEN "$(rand_hex 24)"
  set_var "$target" RIPPLEOPS_API_KEY "$api_key"
  set_var "$target" VITE_API_KEY "$api_key"
  set_var "$target" RIPPLEOPS_BOOTSTRAP_INVITE "$invite"
  set_var "$target" RIPPLEOPS_REFERRAL_CODE off # the published open admin invite stays off on a server
  set_var "$target" RIPPLEOPS_SERVER 1
  if [[ -n "$DOMAIN" ]]; then web_bind="127.0.0.1:5173"; else web_bind="0.0.0.0:80"; fi
  set_var "$target" RIPPLEOPS_WEB_BIND "$web_bind"
  # `docker compose` (used for dev) picks its file list up from .env; prod.sh adds the overlay itself.
  [[ "$ENVIRONMENT" == "dev" ]] && set_var "$target" COMPOSE_FILE "docker-compose.yml:docker-compose.server.yml"
  if [[ -n "${GEMINI_API_KEY:-}" ]]; then
    set_var "$target" GEMINI_API_KEY "$GEMINI_API_KEY"
    set_var "$target" RIPPLEOPS_VOICE_MODE live_audio
  fi
  chmod 600 "$target"
  if id "$DEPLOY_USER" >/dev/null 2>&1; then chown "$DEPLOY_USER":"$(id -gn "$DEPLOY_USER")" "$target"; fi
  if grep -q 'CHANGE_ME' "$target"; then die "placeholders are still left in $target"; fi
  log "wrote $target (mode 600) with generated secrets"
  FIRST_INVITE="$invite"
}

FIRST_INVITE=""

if [[ "$ENV_ONLY" == "1" ]]; then
  make_env
  [[ -z "$FIRST_INVITE" ]] || echo "first-admin invite code: $FIRST_INVITE"
  exit 0
fi

[[ "$(id -u)" == "0" ]] || die "run as root (sudo)"
[[ -r /etc/os-release ]] || die "cannot read /etc/os-release"
# shellcheck disable=SC1091
. /etc/os-release
[[ "${ID:-}" == "ubuntu" || "${ID:-}" == "debian" ]] || die "this script supports Ubuntu and Debian (found ${ID:-unknown})"
[[ -n "$DEPLOY_KEY" ]] || { usage >&2; die "--deploy-key is required"; }
validate_key "$DEPLOY_KEY"

export DEBIAN_FRONTEND=noninteractive

log "installing base packages"
apt-get update -y
apt-get install -y ca-certificates curl gnupg git ufw openssl

# --- Docker Engine and the Compose plugin (the server overlay needs Compose 2.24 or newer) ---
need_docker=1
if command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then
  ver="$(docker compose version --short 2>/dev/null | sed 's/^v//')"
  if [[ "$(printf '%s\n2.24.0\n' "$ver" | sort -V | head -1)" == "2.24.0" ]]; then need_docker=0; fi
fi
if [[ "$need_docker" == "1" ]]; then
  log "installing Docker Engine and Compose from Docker's apt repository"
  install -m 0755 -d /etc/apt/keyrings
  curl -fsSL "https://download.docker.com/linux/$ID/gpg" -o /etc/apt/keyrings/docker.asc
  chmod a+r /etc/apt/keyrings/docker.asc
  echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/$ID ${VERSION_CODENAME} stable" \
    > /etc/apt/sources.list.d/docker.list
  apt-get update -y
  apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
fi
systemctl enable --now docker

# --- the deploy user: can run Docker and log in with the deploy key, nothing more ---
if ! id "$DEPLOY_USER" >/dev/null 2>&1; then
  log "creating user $DEPLOY_USER"
  adduser --disabled-password --gecos "" "$DEPLOY_USER"
fi
usermod -aG docker "$DEPLOY_USER"
home="$(getent passwd "$DEPLOY_USER" | cut -d: -f6)"
install -d -m 700 -o "$DEPLOY_USER" -g "$(id -gn "$DEPLOY_USER")" "$home/.ssh"
touch "$home/.ssh/authorized_keys"
grep -qxF "$DEPLOY_KEY" "$home/.ssh/authorized_keys" || echo "$DEPLOY_KEY" >> "$home/.ssh/authorized_keys"
chmod 600 "$home/.ssh/authorized_keys"
chown "$DEPLOY_USER":"$(id -gn "$DEPLOY_USER")" "$home/.ssh/authorized_keys"

# --- the code ---
if [[ ! -d "$DIR/.git" ]]; then
  log "cloning $REPO ($BRANCH) into $DIR"
  install -d -o "$DEPLOY_USER" -g "$(id -gn "$DEPLOY_USER")" "$(dirname "$DIR")"
  sudo -u "$DEPLOY_USER" git clone --branch "$BRANCH" "$REPO" "$DIR"
else
  log "$DIR is already a checkout: leaving it as it is"
fi
# Git refuses to run in a directory owned by someone else; make sure root and the deploy user agree.
chown -R "$DEPLOY_USER":"$(id -gn "$DEPLOY_USER")" "$DIR"

make_env

# --- firewall: SSH and the web only. (Service ports are bound to localhost by docker-compose.server.yml,
# because Docker publishes ports around ufw.) ---
log "configuring the firewall"
ufw default deny incoming
ufw default allow outgoing
ufw allow "$SSH_PORT"/tcp
if [[ -n "$DOMAIN" ]]; then ufw allow 80/tcp; ufw allow 443/tcp; else ufw allow 80/tcp; fi
ufw --force enable

# --- HTTPS with Caddy (automatic certificates) ---
if [[ -n "$DOMAIN" ]]; then
  log "installing Caddy for https://$DOMAIN"
  apt-get install -y debian-keyring debian-archive-keyring apt-transport-https
  curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/gpg.key' | gpg --dearmor --yes -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
  curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt' > /etc/apt/sources.list.d/caddy-stable.list
  apt-get update -y
  apt-get install -y caddy
  printf '%s {\n\treverse_proxy 127.0.0.1:5173\n}\n' "$DOMAIN" > /etc/caddy/Caddyfile
  systemctl enable --now caddy
  systemctl reload caddy
fi

if [[ "$START" == "1" ]]; then
  log "building and starting the stack (the first build takes several minutes)"
  if [[ "$ENVIRONMENT" == "production" ]]; then cmd="./prod.sh up"; else cmd="docker compose up -d --build"; fi
  sudo -u "$DEPLOY_USER" -H sg docker -c "cd '$DIR' && $cmd"
fi

url="http://<this server's address>"
[[ -z "$DOMAIN" ]] || url="https://$DOMAIN"
cat <<EOF

Done. Server prepared for the "$ENVIRONMENT" environment.

  Checkout          $DIR  (branch $BRANCH)
  Secrets           $( [[ "$ENVIRONMENT" == "production" ]] && echo "$DIR/.env.production.local" || echo "$DIR/.env" )   (mode 600, not in git)
  App               $url
  First admin       register at $url/register with invite code: ${FIRST_INVITE:-<unchanged: see RIPPLEOPS_BOOTSTRAP_INVITE in the env file>}
$( [[ -n "${GEMINI_API_KEY:-}" ]] || echo "  Gemini Live       not enabled: add GEMINI_API_KEY to the env file and set RIPPLEOPS_VOICE_MODE=live_audio" )

Next: give GitHub the connection details (on your own computer):

  gh secret set DEPLOY_HOST --env $ENVIRONMENT --repo Subbu-chowdary/Rippleops --body "$(curl -4fsS https://ifconfig.me 2>/dev/null || echo '<server address>')"
  gh secret set DEPLOY_USER --env $ENVIRONMENT --repo Subbu-chowdary/Rippleops --body "$DEPLOY_USER"
  gh secret set DEPLOY_PATH --env $ENVIRONMENT --repo Subbu-chowdary/Rippleops --body "$DIR"
  gh secret set DEPLOY_HEALTH_URL --env $ENVIRONMENT --repo Subbu-chowdary/Rippleops --body "$url/healthz"

Then push to the $BRANCH branch (or run the Deploy workflow by hand) to deploy.
EOF
exit 0
