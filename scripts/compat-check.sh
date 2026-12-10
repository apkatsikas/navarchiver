#!/usr/bin/env bash
set -euo pipefail

# Check navarchiver's required schema against a navidrome version.
# Usage: ./scripts/compat-check.sh [navidrome-version]
# If no version is specified, uses the latest release.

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
trap 'rm -rf "$TMP_DIR"' EXIT

ASSET="navidrome_${VERSION}_linux_amd64.tar.gz"
URL="https://github.com/navidrome/navidrome/releases/download/v${VERSION}/${ASSET}"

echo "==> Downloading navidrome ${VERSION}"
curl -fSL -o "$TMP_DIR/$ASSET" "$URL"
tar -xzf "$TMP_DIR/$ASSET" -C "$TMP_DIR"

MUSIC_DIR="$TMP_DIR/music"
DATA_DIR="$TMP_DIR/data"
mkdir -p "$MUSIC_DIR" "$DATA_DIR"

echo "==> Starting navidrome to init DB"
"$TMP_DIR/navidrome" \
  --datafolder "$DATA_DIR" \
  --musicfolder "$MUSIC_DIR" &
NAV_PID=$!

# Wait for navidrome to be fully ready (migrations complete)
DB_PATH="$DATA_DIR/navidrome.db"
echo "==> Waiting for navidrome to be ready"
for i in $(seq 1 60); do
  if curl -sf http://localhost:4533/ping >/dev/null 2>&1; then
    echo "    Ready (${i}s)"
    break
  fi
  if ! kill -0 "$NAV_PID" 2>/dev/null; then
    echo "FAIL: navidrome exited before becoming ready"
    exit 1
  fi
  if [ "$i" -eq 60 ]; then
    kill "$NAV_PID" 2>/dev/null || true
    echo "FAIL: timed out waiting for navidrome to be ready"
    exit 1
  fi
  sleep 1
done

kill "$NAV_PID" 2>/dev/null || true
wait "$NAV_PID" 2>/dev/null || true

echo "==> Checking schema compatibility"
FAILED=0

# Check that it's SQLite
FILE_TYPE=$(file "$DB_PATH")
if [[ "$FILE_TYPE" != *"SQLite"* ]]; then
  echo "FAIL: database is not SQLite: $FILE_TYPE"
  exit 1
fi
echo "PASS: database is SQLite"

# Check media_file table and required columns
if sqlite3 "$DB_PATH" "SELECT id, path, created_at, updated_at, library_id FROM media_file LIMIT 0;" 2>/dev/null; then
  echo "PASS: media_file table has all required columns (id, path, created_at, updated_at, library_id)"
else
  echo "FAIL: media_file table missing or required columns changed"
  FAILED=1
fi

# Check library table and required columns
if sqlite3 "$DB_PATH" "SELECT id, path FROM library LIMIT 0;" 2>/dev/null; then
  echo "PASS: library table has all required columns (id, path)"
else
  echo "FAIL: library table missing or required columns changed"
  FAILED=1
fi

# Check VACUUM INTO works
BACKUP_PATH="$TMP_DIR/backup.db"
if sqlite3 "$DB_PATH" "VACUUM main INTO '$BACKUP_PATH';" 2>/dev/null; then
  echo "PASS: VACUUM INTO works"
else
  echo "FAIL: VACUUM INTO not supported"
  FAILED=1
fi

if [ "$FAILED" -eq 0 ]; then
  echo ""
  echo "All checks passed for navidrome ${VERSION}"
else
  echo ""
  echo "Compatibility checks FAILED for navidrome ${VERSION}"
  exit 1
fi
