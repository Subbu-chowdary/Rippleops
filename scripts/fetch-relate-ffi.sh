#!/usr/bin/env bash
# Download Relate FFI matching this host so the Go client can link (CGO).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
VERSION="${RELATE_FFI_VERSION:-v1.4.0}"
OUT="$ROOT/third_party/relate-ffi"
mkdir -p "$OUT"

OS="$(uname -s)"
ARCH="$(uname -m)"
case "$OS-$ARCH" in
  Darwin-arm64) ASSET="relate-ffi-aarch64-apple-darwin.tar.gz" ;;
  Darwin-x86_64) ASSET="relate-ffi-x86_64-apple-darwin.tar.gz" ;;
  Linux-aarch64|Linux-arm64) ASSET="relate-ffi-aarch64-unknown-linux-gnu.tar.gz" ;;
  Linux-x86_64) ASSET="relate-ffi-x86_64-unknown-linux-gnu.tar.gz" ;;
  *) echo "unsupported platform: $OS $ARCH"; exit 1 ;;
esac

URL="https://github.com/relatedb/relate/releases/download/${VERSION}/${ASSET}"
echo "{\"event\":\"fetch_relate_ffi\",\"url\":\"$URL\",\"out\":\"$OUT\"}"
TMP="$(mktemp -d)"
curl -fsSL -o "$TMP/$ASSET" "$URL"
tar -xzf "$TMP/$ASSET" -C "$OUT"
rm -rf "$TMP"
if [[ -f "$OUT/librelate_ffi.dylib" ]] && command -v install_name_tool >/dev/null; then
  install_name_tool -id "$OUT/librelate_ffi.dylib" "$OUT/librelate_ffi.dylib" 2>/dev/null || true
fi
echo "{\"event\":\"fetch_relate_ffi_done\",\"files\":$(ls "$OUT" | python3 -c 'import sys,json; print(json.dumps(sys.stdin.read().split()))')}"
