#!/usr/bin/env bash
set -euo pipefail

ROOT="${XDG_DATA_HOME:-$HOME/.local/share}/labkit"
BIN_DIR="$ROOT/bin"
BIN="$BIN_DIR/labkit"
URL="https://github.com/r2415/setting/releases/latest/download/labkit-linux-amd64"

mkdir -p "$BIN_DIR"

USED_CACHE=0
if [ -n "${LABKIT_CACHE_DIR:-}" ] && [ -f "$LABKIT_CACHE_DIR/labkit-linux-amd64" ]; then
  cp -f "$LABKIT_CACHE_DIR/labkit-linux-amd64" "$BIN"
  USED_CACHE=1
fi

if [ "$USED_CACHE" -eq 0 ]; then
  echo "Downloading labkit from $URL ..."
  curl -fsSL "$URL" -o "$BIN"
  if [ -n "${LABKIT_CACHE_DIR:-}" ] && [ -d "$LABKIT_CACHE_DIR" ]; then
    cp -f "$BIN" "$LABKIT_CACHE_DIR/labkit-linux-amd64"
  fi
fi

chmod +x "$BIN"

EXTRA_ARGS=()
if [ -n "${LABKIT_ARGS:-}" ]; then
  # shellcheck disable=SC2206
  EXTRA_ARGS=($LABKIT_ARGS)
fi

set +e
if [ ! -t 0 ] && [ -r /dev/tty ]; then
  LABKIT_BOOTSTRAP=1 "$BIN" "${EXTRA_ARGS[@]}" "$@" < /dev/tty
else
  LABKIT_BOOTSTRAP=1 "$BIN" "${EXTRA_ARGS[@]}" "$@"
fi
RC=$?
set -e

if [ -f "$ROOT/env.sh" ]; then
  echo ""
  echo "Run the following to load PATH in this shell:"
  echo "  source \"$ROOT/env.sh\""
fi

exit "$RC"
