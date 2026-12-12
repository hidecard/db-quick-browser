#!/usr/bin/env bash
# Fill version + sha256 placeholders in packaging/ from a GitHub release.
#
# Usage:
#   scripts/update-packaging.sh --version 0.7.2 [--dry-run]
#   scripts/update-packaging.sh --version 0.7.2 --assets-dir DIR [--dry-run]
#
# Default mode queries the GitHub Releases API for tag v<version>
# (via `gh api` when available, else curl; set GITHUB_TOKEN to raise
# the unauthenticated rate limit), downloads each asset to a temp dir
# and computes its sha256. With --assets-dir, assets are read from a
# local directory instead (offline / fixture testing) — file names
# must match the release asset names below.
#
# --dry-run prints the substitutions it would make and writes nothing.
# Placeholders replaced: __VERSION__ and __SHA256_<ASSET>__ tokens in
# packaging/. Running it twice is safe: already-filled values for the
# same version are left as-is and reported.
set -euo pipefail

REPO="hidecard/db-quick-browser"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VERSION=""
ASSETS_DIR=""
DRY_RUN=0

usage() {
  sed -n '2,20p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
}

while [ $# -gt 0 ]; do
  case "$1" in
    --version) VERSION="${2:-}"; shift 2 ;;
    --assets-dir) ASSETS_DIR="${2:-}"; shift 2 ;;
    --dry-run) DRY_RUN=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "unknown argument: $1" >&2; usage >&2; exit 2 ;;
  esac
done

if [ -z "$VERSION" ]; then
  echo "error: --version X.Y.Z is required" >&2
  exit 2
fi
VERSION="${VERSION#v}"

# asset file name -> placeholder token (without __SHA256_ prefix/suffix)
declare -A ASSETS=(
  ["db-quick-browser_${VERSION}_macos_app.zip"]="MACOS_APP_ZIP"
  ["dbqb_${VERSION}_macos_universal"]="DBQB_MACOS_UNIVERSAL"
  ["db-quick-browser_${VERSION}_windows_amd64.exe"]="WINDOWS_PORTABLE_EXE"
  ["db-quick-browser_${VERSION}_windows_amd64_installer.exe"]="WINDOWS_INSTALLER_EXE"
  ["dbqb_${VERSION}_windows_amd64.exe"]="DBQB_WINDOWS_EXE"
  ["db-quick-browser_${VERSION}_linux_amd64.tar.gz"]="LINUX_TAR_GZ"
  ["dbqb_${VERSION}_linux_amd64"]="DBQB_LINUX"
)

sha256_of() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  else
    shasum -a 256 "$1" | awk '{print $1}'
  fi
}

TMPDIR_WORK=""
cleanup() { if [ -n "$TMPDIR_WORK" ]; then rm -rf "$TMPDIR_WORK"; fi; return 0; }
trap cleanup EXIT

# Resolve a local path for every asset, downloading when needed.
declare -A PATHS=()
if [ -n "$ASSETS_DIR" ]; then
  for name in "${!ASSETS[@]}"; do
    if [ ! -f "$ASSETS_DIR/$name" ]; then
      echo "error: asset not found: $ASSETS_DIR/$name" >&2
      exit 1
    fi
    PATHS["$name"]="$ASSETS_DIR/$name"
  done
else
  TMPDIR_WORK="$(mktemp -d)"
  API_URL="https://api.github.com/repos/${REPO}/releases/tags/v${VERSION}"
  RELEASE_JSON="$TMPDIR_WORK/release.json"
  echo "Fetching release v${VERSION} from ${API_URL}" >&2
  GH_OK=0
  if command -v gh >/dev/null 2>&1; then
    if gh api "repos/${REPO}/releases/tags/v${VERSION}" >"$RELEASE_JSON" 2>"$TMPDIR_WORK/gh.err"; then
      GH_OK=1
    else
      echo "note: gh api failed (not authenticated?); falling back to curl" >&2
      sed 's/^/  gh: /' "$TMPDIR_WORK/gh.err" >&2 || true
    fi
  fi
  if [ "$GH_OK" != "1" ]; then
    CURL_ARGS=(-fsSL -H "Accept: application/vnd.github+json")
    [ -n "${GITHUB_TOKEN:-}" ] && CURL_ARGS+=(-H "Authorization: Bearer ${GITHUB_TOKEN}")
    HTTP_CODE="$(curl -sSL -o "$RELEASE_JSON" -w '%{http_code}' "${CURL_ARGS[@]}" "$API_URL" || echo 000)"
    if [ "$HTTP_CODE" = "403" ] || [ "$HTTP_CODE" = "429" ]; then
      echo "error: GitHub API rate limit hit (HTTP $HTTP_CODE)." >&2
      echo "hint: set GITHUB_TOKEN, install gh, wait for the limit to reset, or use --assets-dir with downloaded assets." >&2
      exit 1
    elif [ "$HTTP_CODE" != "200" ]; then
      echo "error: GitHub API returned HTTP $HTTP_CODE for v${VERSION} (release missing?)" >&2
      exit 1
    fi
  fi
  # name<TAB>browser_download_url for each asset (python3 stdlib only).
  while IFS=$'\t' read -r name url; do
    [ -n "$name" ] || continue
    if [ -n "${ASSETS[$name]:-}" ]; then
      echo "Downloading $name" >&2
      curl -fsSL -o "$TMPDIR_WORK/$name" "$url"
      PATHS["$name"]="$TMPDIR_WORK/$name"
    fi
  done <<EOF
$(python3 - "$RELEASE_JSON" <<'PY'
import json, sys
with open(sys.argv[1]) as f:
    rel = json.load(f)
for a in rel.get("assets", []):
    print(f"{a['name']}\t{a['browser_download_url']}")
PY
)
EOF
  for name in "${!ASSETS[@]}"; do
    if [ -z "${PATHS[$name]:-}" ]; then
      echo "error: release v${VERSION} has no asset named $name" >&2
      exit 1
    fi
  done
fi

# Compute hashes and build the substitution list.
declare -A SUBS=( ["__VERSION__"]="$VERSION" )
for name in "${!ASSETS[@]}"; do
  hash="$(sha256_of "${PATHS[$name]}")"
  SUBS["__SHA256_${ASSETS[$name]}__"]="$hash"
  echo "$name  sha256=$hash"
done

# Apply to every file under packaging/ (text files only).
CHANGED=0
while IFS= read -r -d '' file; do
  grep -Iq . "$file" 2>/dev/null || continue
  for token in "${!SUBS[@]}"; do
    if grep -q -- "$token" "$file"; then
      if [ "$DRY_RUN" = "1" ]; then
        echo "[dry-run] ${file#"$ROOT"/}: $token -> ${SUBS[$token]}"
      else
        # Tokens/values contain no sed-special chars except none at all
        # (hex, dots, underscores), so a plain s||| is safe.
        sed -i.bak "s|${token}|${SUBS[$token]}|g" "$file" && rm -f "$file.bak"
        echo "${file#"$ROOT"/}: $token -> ${SUBS[$token]}"
      fi
      CHANGED=1
    fi
  done
done < <(find "$ROOT/packaging" -type f -print0)

if [ "$CHANGED" = "0" ]; then
  echo "No placeholders found under packaging/ — already filled for v${VERSION}?"
fi
if [ "$DRY_RUN" = "1" ]; then
  echo "[dry-run] nothing written."
fi
