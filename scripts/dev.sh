#!/usr/bin/env bash
# Compatibility wrapper — prefer ./dev.sh from repo root.
exec "$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/dev.sh" "$@"
