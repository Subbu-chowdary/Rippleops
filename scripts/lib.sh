#!/usr/bin/env bash
# Shared helpers for RippleOps developer scripts.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

export RIPPLEOPS_ROOT="$ROOT"
export RIPPLEOPS_LOG_FORMAT="${RIPPLEOPS_LOG_FORMAT:-json}"
export RIPPLEOPS_LOG_LEVEL="${RIPPLEOPS_LOG_LEVEL:-info}"
# Default memory for local demos (Relate store corruption / FFI issues shouldn't block e2e).
export RIPPLEOPS_GRAPH_BACKEND="${RIPPLEOPS_GRAPH_BACKEND:-memory}"
export RIPPLEOPS_STORE_PATH="${RIPPLEOPS_STORE_PATH:-$ROOT/data/rippleops-store}"
export RIPPLEOPS_DEFAULT_ORG="${RIPPLEOPS_DEFAULT_ORG:-demo}"
export RIPPLEOPS_CORPUS_PATH="${RIPPLEOPS_CORPUS_PATH:-$ROOT/data/corpus}"
export RIPPLEOPS_METADATA_DSN="${RIPPLEOPS_METADATA_DSN:-sqlite://$ROOT/data/metadata.db}"
export GRAPH_HTTP_ADDR="${GRAPH_HTTP_ADDR:-:8081}"
export ACTIONS_HTTP_ADDR="${ACTIONS_HTTP_ADDR:-:8082}"
export VOICE_HTTP_ADDR="${VOICE_HTTP_ADDR:-:8083}"
export INGEST_HTTP_ADDR="${INGEST_HTTP_ADDR:-:8084}"
export GATEWAY_HTTP_ADDR="${GATEWAY_HTTP_ADDR:-:8080}"
export GRAPH_SERVICE_URL="${GRAPH_SERVICE_URL:-http://127.0.0.1:8081}"
export ACTIONS_SERVICE_URL="${ACTIONS_SERVICE_URL:-http://127.0.0.1:8082}"
export VOICE_SERVICE_URL="${VOICE_SERVICE_URL:-http://127.0.0.1:8083}"
export INGEST_SERVICE_URL="${INGEST_SERVICE_URL:-http://127.0.0.1:8084}"
export VITE_API_BASE="${VITE_API_BASE:-}"
export VITE_API_KEY="${VITE_API_KEY:-${RIPPLEOPS_API_KEY:-rippleops-dev-key}}"
export RIPPLEOPS_API_KEY="${RIPPLEOPS_API_KEY:-rippleops-dev-key}"
export RIPPLEOPS_SERVICE_TOKEN="${RIPPLEOPS_SERVICE_TOKEN:-rippleops-svc-dev}"
export RIPPLEOPS_JWT_SECRET="${RIPPLEOPS_JWT_SECRET:-rippleops-jwt-dev-change-me}"
export RIPPLEOPS_PROPOSALS_PATH="${RIPPLEOPS_PROPOSALS_PATH:-$ROOT/data/proposals}"
mkdir -p "$RIPPLEOPS_PROPOSALS_PATH"
export RIPPLEOPS_BOOTSTRAP_INVITE="${RIPPLEOPS_BOOTSTRAP_INVITE:-RIPPLE-DEMO}"
export RIPPLEOPS_REFERRAL_CODE="${RIPPLEOPS_REFERRAL_CODE:-LETMEIN}"
export DATABASE_URL="${DATABASE_URL:-postgres://rippleops:rippleops@127.0.0.1:5432/rippleops?sslmode=disable}"
export RIPPLEOPS_METADATA_DSN="${RIPPLEOPS_METADATA_DSN:-$DATABASE_URL}"
export AUTH_HTTP_ADDR="${AUTH_HTTP_ADDR:-:8085}"
export AUTH_SERVICE_URL="${AUTH_SERVICE_URL:-http://127.0.0.1:8085}"
export GATEWAY_CORS_ORIGINS="${GATEWAY_CORS_ORIGINS:-http://127.0.0.1:5173,http://localhost:5173,http://127.0.0.1:8080,http://localhost:8080}"
export INGEST_MODE="${INGEST_MODE:-serve}"
export TEMPORAL_HOST="${TEMPORAL_HOST:-}"
export TEMPORAL_TASK_QUEUE="${TEMPORAL_TASK_QUEUE:-rippleops-ingest}"
export COMPOSE_PROJECT_NAME="${COMPOSE_PROJECT_NAME:-rippleops}"

RUN_DIR="$ROOT/.run"
LOG_DIR="$ROOT/logs"
BIN_DIR="$ROOT/.run/bin"
FFI_DIR="$ROOT/third_party/relate-ffi"
mkdir -p "$RUN_DIR" "$LOG_DIR" "$BIN_DIR" "$ROOT/data/rippleops-store"

# Relate native library on PATH for CGO-linked graph binary
if [[ -d "$FFI_DIR" ]]; then
  export DYLD_LIBRARY_PATH="$FFI_DIR:${DYLD_LIBRARY_PATH:-}"
  export LD_LIBRARY_PATH="$FFI_DIR:${LD_LIBRARY_PATH:-}"
fi

log() { echo "{\"event\":\"$1\",\"msg\":\"${2:-}\",\"ts\":\"$(date -u +%Y-%m-%dT%H:%M:%SZ)\"}"; }

# load_env [dev|production|path]
#   ./dev.sh  → load_env dev          (.env.dev)
#   ./prod.sh → load_env production   (.env.production)
# Only the *.example templates are committed. Falls back to .env, then .env.dev, then creates .env.dev from a template.
load_env() {
  local profile="${1:-}"
  local file=""
  case "$profile" in
    dev|development) file="$ROOT/.env.dev" ;;
    prod|production) file="$ROOT/.env.production" ;;
    "")
      if [[ -n "${RIPPLEOPS_ENV_FILE:-}" && -f "${RIPPLEOPS_ENV_FILE}" ]]; then
        file="$RIPPLEOPS_ENV_FILE"
      elif [[ -f "$ROOT/.env.dev" && "${RIPPLEOPS_ENV:-}" == "development" ]]; then
        file="$ROOT/.env.dev"
      elif [[ -f "$ROOT/.env.production" && "${RIPPLEOPS_ENV:-}" == "production" ]]; then
        file="$ROOT/.env.production"
      elif [[ -f "$ROOT/.env" ]]; then
        file="$ROOT/.env"
      elif [[ -f "$ROOT/.env.dev" ]]; then
        file="$ROOT/.env.dev"
      fi
      ;;
    *)
      if [[ -f "$profile" ]]; then
        file="$profile"
      elif [[ -f "$ROOT/$profile" ]]; then
        file="$ROOT/$profile"
      fi
      ;;
  esac

  # A server keeps its real secrets in an untracked "<profile>.local" file (.env.production.local, ignored by git),
  # so deploying never fights local edits to the committed profile.
  if [[ -n "$file" && -f "$file.local" ]]; then
    file="$file.local"
  fi

  if [[ -z "$file" || ! -f "$file" ]]; then
    if [[ ! -f "$ROOT/.env.dev" && ( -f "$ROOT/.env.dev.example" || -f "$ROOT/.env.example" ) ]]; then
      cp "$(ls "$ROOT/.env.dev.example" "$ROOT/.env.example" 2>/dev/null | head -1)" "$ROOT/.env.dev"
      log env_bootstrapped "created .env.dev from its template (never committed)"
      file="$ROOT/.env.dev"
    elif [[ -f "$ROOT/.env" ]]; then
      file="$ROOT/.env"
    else
      log env_missing "no .env.dev / .env.production / .env found"
      return 0
    fi
  fi

  set -a
  # shellcheck disable=SC1090
  source "$file"
  set +a
  export RIPPLEOPS_ENV_FILE="$file"
  log env_loaded "$file (RIPPLEOPS_ENV=${RIPPLEOPS_ENV:-})"
}

pid_file() { echo "$RUN_DIR/$1.pid"; }

is_running() {
  local name="$1"
  local pf
  pf="$(pid_file "$name")"
  [[ -f "$pf" ]] || return 1
  local pid
  pid="$(cat "$pf")"
  kill -0 "$pid" 2>/dev/null
}

start_bg() {
  local name="$1"; shift
  local pf
  pf="$(pid_file "$name")"
  if is_running "$name"; then
    log already_running "$name pid=$(cat "$pf")"
    return 0
  fi
  log starting "$name"
  # disown so Cursor/agent shell teardown does not SIGTERM the stack
  nohup "$@" >"$LOG_DIR/$name.log" 2>&1 &
  echo $! >"$pf"
  disown $! 2>/dev/null || true
  log started "$name pid=$(cat "$pf") log=$LOG_DIR/$name.log"
}

stop_one() {
  local name="$1"
  local pf
  pf="$(pid_file "$name")"
  if [[ -f "$pf" ]]; then
    local pid
    pid="$(cat "$pf")"
    if kill -0 "$pid" 2>/dev/null; then
      log stopping "$name pid=$pid"
      kill "$pid" 2>/dev/null || true
      sleep 0.4
      kill -9 "$pid" 2>/dev/null || true
    fi
    rm -f "$pf"
  fi
}

wait_http() {
  local url="$1"
  local tries="${2:-40}"
  for ((i=1; i<=tries; i++)); do
    if curl -sf "$url" >/dev/null 2>&1; then
      log healthy "$url"
      return 0
    fi
    sleep 0.25
  done
  log unhealthy "$url"
  return 1
}
