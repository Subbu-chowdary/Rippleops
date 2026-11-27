#!/usr/bin/env bash
# Compatibility wrapper — prefer ./prod.sh from repo root.
exec "$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/prod.sh" "$@"
