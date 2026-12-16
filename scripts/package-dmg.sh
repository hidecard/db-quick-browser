#!/usr/bin/env bash
# Build a .dmg from a built macOS .app bundle. macOS only (hdiutil).
# Usage: scripts/package-dmg.sh <app-path> <version> [output-dir]
set -euo pipefail

APP="${1:?usage: package-dmg.sh <app-path> <version> [output-dir]}"
VERSION="${2:?usage: package-dmg.sh <app-path> <version> [output-dir]}"
OUTDIR="${3:-.}"
VERSION="${VERSION#v}"

if [ ! -d "$APP" ]; then
  echo "error: app bundle not found: $APP" >&2
  exit 1
fi
if ! command -v hdiutil >/dev/null 2>&1; then
  echo "error: hdiutil not found — .dmg packaging requires macOS" >&2
  exit 1
fi

mkdir -p "$OUTDIR"
STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT

cp -R "$APP" "$STAGE/Database Engineering Studio.app"
ln -s /Applications "$STAGE/Applications"

DMG="$OUTDIR/database-engineering-studio_${VERSION}_macos.dmg"
rm -f "$DMG"
# hdiutil intermittently fails on CI runners ("Resource busy" /
# "hdiutil: create failed - Resource temporarily unavailable")
# even with identical inputs; retry a few times before giving up.
attempt=1
until hdiutil create \
  -volname "Database Engineering Studio" \
  -srcfolder "$STAGE" \
  -ov -format UDZO \
  "$DMG"; do
  if [ "$attempt" -ge 3 ]; then
    echo "error: hdiutil create failed after $attempt attempts" >&2
    exit 1
  fi
  echo "hdiutil create failed (attempt $attempt), retrying..." >&2
  attempt=$((attempt + 1))
  rm -f "$DMG"
  sleep 5
done
echo "Built $DMG"
