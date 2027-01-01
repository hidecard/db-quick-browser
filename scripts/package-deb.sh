#!/usr/bin/env bash
# Build a .deb from a built Linux binary.
# Usage: scripts/package-deb.sh <binary-path> <version> [output-dir]
set -euo pipefail

BIN="${1:?usage: package-deb.sh <binary-path> <version> [output-dir]}"
VERSION="${2:?usage: package-deb.sh <binary-path> <version> [output-dir]}"
OUTDIR="${3:-.}"
# Debian versions cannot contain '+' issues are fine, but strip a leading v.
VERSION="${VERSION#v}"

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT

mkdir -p "$STAGE/DEBIAN" \
         "$STAGE/usr/bin" \
         "$STAGE/usr/share/applications" \
         "$STAGE/usr/share/icons/hicolor/256x256/apps" \
         "$OUTDIR"

install -m 0755 "$BIN" "$STAGE/usr/bin/database-engineering-studio"
install -m 0644 "$ROOT/build/linux/database-engineering-studio.desktop" \
  "$STAGE/usr/share/applications/database-engineering-studio.desktop"

ICON="$STAGE/usr/share/icons/hicolor/256x256/apps/database-engineering-studio.png"
if python3 -c 'import PIL' >/dev/null 2>&1; then
  python3 - "$ROOT/build/appicon.png" "$ICON" <<'PY'
import sys
from PIL import Image
Image.open(sys.argv[1]).resize((256, 256), Image.LANCZOS).save(sys.argv[2])
PY
else
  cp "$ROOT/build/appicon.png" "$ICON"
fi

SIZE_KB="$(du -sk "$STAGE/usr" | cut -f1)"
cat > "$STAGE/DEBIAN/control" <<EOF
Package: database-engineering-studio
Version: $VERSION
Section: utils
Priority: optional
Architecture: amd64
Depends: libgtk-3-0, libwebkit2gtk-4.1-0
Installed-Size: $SIZE_KB
Maintainer: Arkar Yan <hidecard@users.noreply.github.com>
Homepage: https://github.com/hidecard/db-quick-browser
Description: Database Engineering Studio
 Design. Query. Compare. Engineer. Professional local database
 engineering desktop app (SQLite, MySQL, PostgreSQL, SQL Server,
 Oracle; Redis/MongoDB browsers), Go + Wails v2 + React/TypeScript.
 Formerly DB Quick-Browser; read-only profiles are enforced at the
 UI, backend and database-session levels.
EOF

# dpkg-deb rejects control dirs outside 0755-0775; normalize modes
# regardless of the caller's umask.
find "$STAGE" -type d -exec chmod 0755 {} +
chmod 0644 "$STAGE/DEBIAN/control" \
  "$STAGE/usr/share/applications/database-engineering-studio.desktop" \
  "$STAGE/usr/share/icons/hicolor/256x256/apps/database-engineering-studio.png"

DEB="$OUTDIR/database-engineering-studio_${VERSION}_amd64.deb"
dpkg-deb --build --root-owner-group "$STAGE" "$DEB"
echo "Built $DEB"
