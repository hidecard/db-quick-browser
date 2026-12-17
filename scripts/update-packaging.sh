#!/usr/bin/env bash
# Update packaging/ manifests to a released version: version strings,
# download URLs and sha256 hashes, whether the manifests still contain
# __VERSION__ / __SHA256_<ASSET>__ placeholders OR already-filled values
# from a previous release (filled-value replacement). Idempotent:
# running it again for the same version changes nothing.
#
# Usage:
#   scripts/update-packaging.sh --version 0.11.0 [--dry-run]
#   scripts/update-packaging.sh --version 0.11.0 --sha256sums FILE
#   scripts/update-packaging.sh --version 0.11.0 --assets-dir DIR
#
# CLI assets are dbes_* (the deprecated dbqb_* alias assets are no
# longer used; a checkout still naming dbqb_* assets is migrated to
# dbes_* by the substitutions below, installed dbqb alias names are
# left alone).
#
# Default mode downloads the release's SHA256SUMS asset (no GitHub API,
# so no rate limit). --sha256sums reads a local SHA256SUMS file;
# --assets-dir hashes local asset files. --root DIR overrides the repo
# root (used by tests). --dry-run prints changes and writes nothing.
set -euo pipefail
DBQB_SCRIPT_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
export DBQB_SCRIPT_ROOT
exec python3 - "$@" <<'PYEOF'
import argparse, hashlib, json, os, pathlib, re, sys, urllib.request

REPO = "hidecard/db-quick-browser"
# token -> asset filename template
ASSETS = {
    "MACOS_APP_ZIP": "database-engineering-studio_{v}_macos_app.zip",
    "DBES_MACOS_UNIVERSAL": "dbes_{v}_macos_universal",
    "WINDOWS_PORTABLE_EXE": "database-engineering-studio_{v}_windows_amd64.exe",
    "WINDOWS_INSTALLER_EXE": "database-engineering-studio_{v}_windows_amd64_installer.exe",
    "DBES_WINDOWS_EXE": "dbes_{v}_windows_amd64.exe",
    "LINUX_TAR_GZ": "database-engineering-studio_{v}_linux_amd64.tar.gz",
    "DBES_LINUX": "dbes_{v}_linux_amd64",
}
HEX = r"[0-9a-f]{64}"

def hashes_from_sums(text, version):
    found = {}
    for line in text.splitlines():
        m = re.match(rf"^({HEX})\s+\*?(\S+)$", line.strip())
        if m:
            found[pathlib.Path(m.group(2)).name] = m.group(1)
    return {tok: found.get(name.format(v=version)) for tok, name in ASSETS.items()}

def main():
    ap = argparse.ArgumentParser(description="Update packaging manifests to a release version")
    ap.add_argument("--version", required=True)
    ap.add_argument("--sha256sums")
    ap.add_argument("--assets-dir")
    ap.add_argument("--root")
    ap.add_argument("--dry-run", action="store_true")
    a = ap.parse_args()
    version = a.version.lstrip("v")
    if not re.fullmatch(r"\d+\.\d+\.\d+", version):
        sys.exit(f"error: bad version {a.version!r} (want X.Y.Z)")
    root = pathlib.Path(a.root or os.environ.get("DBQB_SCRIPT_ROOT") or ".").resolve()
    pkg = root / "packaging"
    if not pkg.is_dir():
        sys.exit(f"error: {pkg} not found")

    if a.sha256sums:
        new = hashes_from_sums(pathlib.Path(a.sha256sums).read_text(), version)
    elif a.assets_dir:
        new = {}
        for tok, name in ASSETS.items():
            p = pathlib.Path(a.assets_dir) / name.format(v=version)
            new[tok] = hashlib.sha256(p.read_bytes()).hexdigest() if p.is_file() else None
    else:
        url = f"https://github.com/{REPO}/releases/download/v{version}/SHA256SUMS"
        print(f"Fetching {url}", file=sys.stderr)
        try:
            with urllib.request.urlopen(url, timeout=60) as r:
                text = r.read().decode()
        except Exception as e:
            sys.exit(f"error: cannot download SHA256SUMS for v{version}: {e}\n"
                     "hint: use --sha256sums FILE or --assets-dir DIR")
        new = hashes_from_sums(text, version)
    missing = [ASSETS[t].format(v=version) for t, h in new.items() if not h]
    if missing:
        sys.exit("error: no sha256 found for: " + ", ".join(missing))
    for tok, h in new.items():
        print(f"{ASSETS[tok].format(v=version)}  sha256={h}")

    files = sorted(p for p in pkg.rglob("*") if p.is_file())
    texts = {p: p.read_text() for p in files}
    def find(rel, pattern, group=1):
        m = re.search(pattern, texts.get(pkg / rel, ""), re.M)
        return m.group(group) if m else None
    old_version = (find("homebrew/Casks/db-quick-browser.rb", r'^\s*version "([\d.]+)"')
                   or find("aur/PKGBUILD", r"^pkgver=([\d.]+)"))
    scoop = json.loads(texts[pkg / "scoop/db-quick-browser.json"])
    scoop_hashes = scoop["architecture"]["64bit"]["hash"]
    aur = re.findall(rf"'({HEX})'", texts[pkg / "aur/PKGBUILD"].split("sha256sums=(")[-1])
    old = {
        "MACOS_APP_ZIP": find("homebrew/Casks/db-quick-browser.rb", rf'^\s*sha256 "({HEX})"'),
        "DBES_MACOS_UNIVERSAL": find("homebrew/Formula/dbqb.rb", rf'^\s*sha256 "({HEX})"'),
        "WINDOWS_PORTABLE_EXE": scoop_hashes[0] if len(scoop_hashes) > 0 else None,
        "DBES_WINDOWS_EXE": scoop_hashes[1] if len(scoop_hashes) > 1 else None,
        "WINDOWS_INSTALLER_EXE": find("winget/hidecard.DBQuickBrowser.installer.yaml", rf"InstallerSha256:\s*({HEX})"),
        "LINUX_TAR_GZ": aur[0] if len(aur) > 0 else None,
        "DBES_LINUX": aur[1] if len(aur) > 1 else None,
    }
    # old filled value / placeholder -> new value
    subs = {"__VERSION__": version}
    if old_version and old_version != version:
        subs[old_version] = version
    for tok, h in new.items():
        subs[f"__SHA256_{tok}__"] = h
        if tok.startswith("DBES_"):
            # Pre-migration placeholder spelling still resolves.
            subs[f"__SHA256_DBQB_{tok[5:]}__"] = h
        if old.get(tok) and old[tok] != h:
            subs[old[tok]] = h
    # Migrate deprecated dbqb CLI asset names to dbes (filled-version
    # and templated forms). Installed alias names (dbqb, dbqb.exe,
    # #/dbqb.exe fragments, bin entries) are deliberately untouched:
    # packages keep shipping the dbqb alias during the transition.
    for suffix in ("linux_amd64", "macos_universal", "windows_amd64.exe"):
        if old_version:
            subs[f"dbqb_{old_version}_{suffix}"] = f"dbes_{version}_{suffix}"
        for tmpl in ("#{version}", "${pkgver}", "$version"):
            subs[f"dbqb_{tmpl}_{suffix}"] = f"dbes_{tmpl}_{suffix}"
    # Longest first so hashes/version never partially overlap.
    subs = {k: v for k, v in subs.items() if k != v}
    changed = 0
    for p in files:
        before = texts[p]; after = before
        for k in sorted(subs, key=len, reverse=True):
            after = after.replace(k, subs[k])
        if after != before:
            changed += 1
            rel = p.relative_to(root)
            if a.dry_run:
                for k in sorted(subs, key=len, reverse=True):
                    if k in before:
                        print(f"[dry-run] {rel}: {k} -> {subs[k]}")
            else:
                p.write_text(after)
                print(f"updated {rel}")
    if changed == 0:
        print(f"packaging/ already up to date for v{version} (no changes)")
    elif a.dry_run:
        print("[dry-run] nothing written.")

main()
PYEOF
