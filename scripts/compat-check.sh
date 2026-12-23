#!/usr/bin/env bash
set -euo pipefail

# Run navarchiver's DB code against a DB populated by a real navidrome version.
# Usage: ./scripts/compat-check.sh [navidrome-version]
# If no version is specified, uses the latest release.
# Set COMPAT_PORT to change the port navidrome listens on.

REPO_DIR=$(cd "$(dirname "$0")/.." && pwd)
PORT="${COMPAT_PORT:-45330}"

if [ -n "${1:-}" ]; then
  VERSION="$1"
else
  echo "==> Fetching latest navidrome version"
  AUTH_HEADER=()
  if [ -n "${GITHUB_TOKEN:-}" ]; then
    AUTH_HEADER=(-H "Authorization: token ${GITHUB_TOKEN}")
  fi
  VERSION=$(curl -fsSL "${AUTH_HEADER[@]}" "https://api.github.com/repos/navidrome/navidrome/releases/latest" | jq -r '.tag_name | ltrimstr("v")')
  echo "    Latest: ${VERSION}"
fi
TMP_DIR=$(mktemp -d)
NAV_PID=""
cleanup() {
  if [ -n "$NAV_PID" ]; then
    kill "$NAV_PID" 2>/dev/null || true
    wait "$NAV_PID" 2>/dev/null || true
  fi
  rm -rf "$TMP_DIR"
}
trap cleanup EXIT

ASSET="navidrome_${VERSION}_linux_amd64.tar.gz"
URL="https://github.com/navidrome/navidrome/releases/download/v${VERSION}/${ASSET}"

echo "==> Downloading navidrome ${VERSION}"
curl -fSL -o "$TMP_DIR/$ASSET" "$URL"
tar -xzf "$TMP_DIR/$ASSET" -C "$TMP_DIR"

MUSIC_DIR="$TMP_DIR/music"
DATA_DIR="$TMP_DIR/data"
mkdir -p "$MUSIC_DIR" "$DATA_DIR"
cp -r "$REPO_DIR/tests/fixtures/huey lewis - sports" "$REPO_DIR/tests/fixtures/mc5 - back in the usa" "$MUSIC_DIR"

# A non-UTC zone catches timestamps that lose their offset
export TZ="America/New_York"

echo "==> Starting navidrome to init DB"
ND_PORT="$PORT" "$TMP_DIR/navidrome" \
  --datafolder "$DATA_DIR" \
  --musicfolder "$MUSIC_DIR" &
NAV_PID=$!

# Wait for navidrome to be fully ready (migrations complete)
DB_PATH="$DATA_DIR/navidrome.db"
echo "==> Waiting for navidrome to be ready"
for i in $(seq 1 60); do
  if curl -sf "http://localhost:${PORT}/ping" >/dev/null 2>&1; then
    echo "    Ready (${i}s)"
    break
  fi
  if ! kill -0 "$NAV_PID" 2>/dev/null; then
    echo "FAIL: navidrome exited before becoming ready"
    exit 1
  fi
  if [ "$i" -eq 60 ]; then
    echo "FAIL: timed out waiting for navidrome to be ready"
    exit 1
  fi
  sleep 1
done

kill "$NAV_PID" 2>/dev/null || true
wait "$NAV_PID" 2>/dev/null || true
NAV_PID=""

scan() {
  "$TMP_DIR/navidrome" scan --full --nobanner --datafolder "$DATA_DIR" --musicfolder "$MUSIC_DIR"
}

echo "==> Scanning music"
scan

echo "==> Modifying a file and scanning again"
# Timestamps are compared in whole seconds
sleep 2
touch "$MUSIC_DIR/huey lewis - sports/hue lou.mp3"
scan

echo "==> Running navarchiver against the navidrome DB"
cd "$REPO_DIR"
if NAVIDROME_COMPAT_DB="$DB_PATH" go test -count=1 ./db -ginkgo.focus "Navidrome compatibility" -ginkgo.v; then
  echo ""
  echo "All checks passed for navidrome ${VERSION}"
else
  echo ""
  echo "Compatibility checks FAILED for navidrome ${VERSION}"
  exit 1
fi
