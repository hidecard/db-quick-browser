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

cp -R "$APP" "$STAGE/DB Quick-Browser.app"
ln -s /Applications "$STAGE/Applications"

DMG="$OUTDIR/db-quick-browser_${VERSION}_macos.dmg"
rm -f "$DMG"
hdiutil create \
  -volname "DB Quick-Browser" \
  -srcfolder "$STAGE" \
  -ov -format UDZO \
  "$DMG"
echo "Built $DMG"
