#!/usr/bin/env bash
# Verify the real Gemini Live setup (key, model, audio reply, function calling) using values from .env.
#   make live-check
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/lib.sh"
load_env
export RIPPLEOPS_VOICE_MODE="${RIPPLEOPS_VOICE_MODE:-live_audio}"
# The check always runs in live mode regardless of the stack's current mode.
cd "$ROOT/services/voice" && RIPPLEOPS_VOICE_MODE=live_audio exec go run ./cmd/livecheck
