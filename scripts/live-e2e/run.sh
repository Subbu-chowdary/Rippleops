#!/usr/bin/env bash
# Drives REAL Chrome through the web image to the REAL Gemini Live model, with real speech as the microphone.
# macOS only (uses `say` for speech). Needs: the stack running with RIPPLEOPS_VOICE_MODE=live_audio and a real
# GEMINI_API_KEY, the demo user registered, and Chrome installed.
#   APP_BASE=http://127.0.0.1:5173 ./scripts/live-e2e/run.sh
# It creates one real work order per run in the stack's graph. Do not point it at data you care about.
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
OUT="${OUT:-$(mktemp -d)}"
mkdir -p "$HERE/speech"
mk() { say -v Samantha -o "$HERE/speech/$1.aiff" "$2" && afconvert -f WAVE -d LEI16@16000 -c 1 "$HERE/speech/$1.aiff" "$HERE/speech/$1.wav"; }
mk q1 "Line 3 compressor pressure drop. What did we do last time?"
mk q2 "Create a work order for Ravi to replace the discharge valve seal on line 3 compressor, due today."
mk q4 "Wait, is the seal in stock?"
pkill -f "remote-debugging-port=9333" 2>/dev/null || true   # a stale Chrome would reuse its old profile
APP_BASE="${APP_BASE:-http://127.0.0.1:5173}" node "$HERE/cdp.mjs" "$OUT" "$HERE/steps.mjs"
echo "screenshots: $OUT"
