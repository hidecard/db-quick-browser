# Packaging & distribution — owner steps

Manifests for package managers live in [`packaging/`](../packaging/).
They currently carry the latest release's real version + sha256
values (v0.11.0, verified against the release `SHA256SUMS` on
2026-12-16) and are updated in place after every release:

```bash
# After tagging/releasing vX.Y.Z (CI attaches the assets):
scripts/update-packaging.sh --version X.Y.Z --dry-run   # preview
scripts/update-packaging.sh --version X.Y.Z             # update in place
```

The script downloads the release's `SHA256SUMS` asset (no GitHub API,
so no rate limit) and rewrites version strings, download URLs and
hashes in every manifest — whether they still contain `__VERSION__` /
`__SHA256_…__` placeholders or already-filled values from the previous
release. It is idempotent: re-running for the same version changes
nothing. Offline alternatives: `--sha256sums FILE` (local SHA256SUMS)
or `--assets-dir DIR` (hash local asset files).

**Nothing in `packaging/` has been submitted anywhere.** Creating
accounts/repos, opening PRs and applying for signing are owner-only
actions — they are listed below and marked **[Smith only]**. No agent
should do them without Smith's explicit go-ahead for that specific
submission.

Current state of the artifacts: Windows NSIS installer + portable
`.exe`, Linux `.tar.gz` + `.deb`, macOS universal `.dmg` + app `.zip`,
and the `dbqb` CLI binary per OS — all **unsigned** (SmartScreen /
Gatekeeper warn on first run).

---

## 1. Homebrew tap (macOS) — `packaging/homebrew/`

`Casks/db-quick-browser.rb` (desktop app) and `Formula/dbqb.rb` (CLI).

1. **[Smith only]** Create a public GitHub repo named exactly
   `hidecard/homebrew-tap` (the `homebrew-` prefix is what makes
   `brew tap hidecard/tap` work).
2. Copy `packaging/homebrew/Casks/` and `packaging/homebrew/Formula/`
   into that repo (same paths), after running
   `scripts/update-packaging.sh` for the released version.
3. Commit + push to `homebrew-tap`. Users then run:
   `brew tap hidecard/tap && brew install --cask db-quick-browser`
   (and/or `brew install dbqb`).
4. On every release: re-run the update script, copy the two files
   over, commit. (Optional later: a GitHub Action in the tap repo
   that bumps version/sha256 automatically.)
5. Note: until the app is signed + notarized (section 7), the cask
   caveat about right-click → Open stays. Homebrew core
   (`homebrew-cask`) submission is a separate, stricter process and
   generally expects signed/notarized apps — the personal tap first.

## 2. Scoop bucket (Windows) — `packaging/scoop/db-quick-browser.json`

1. **[Smith only]** Create a public GitHub repo for the bucket, e.g.
   `hidecard/scoop-bucket`, with a `bucket/` folder.
2. Copy the filled manifest to `bucket/db-quick-browser.json` in that
   repo. Users run:
   `scoop bucket add hidecard https://github.com/hidecard/scoop-bucket`
   then `scoop install db-quick-browser`.
3. The manifest has `checkver` (GitHub) + `autoupdate` blocks, so
   `scoop`'s excavator-style autoupdate can bump it; hashes still
   need the update script (or Scoop's `checkver -u`) per release.
4. Scoop uses the portable `.exe` + `dbqb.exe` (no installer), which
   matches Scoop's portable-app model.

## 3. Winget (Windows) — `packaging/winget/`

Three-file manifest set (`hidecard.DBQuickBrowser` version /
installer / locale.en-US), NSIS installer, silent switch `/S`.

1. **[Smith only]** Fork `microsoft/winget-pkgs` on GitHub.
2. After filling placeholders, copy the three files to
   `manifests/h/hidecard/DBQuickBrowser/<version>/` in the fork.
3. Validate locally if possible (`winget validate --manifest <dir>`
   on Windows, or `wingetcreate`), then **[Smith only]** open the PR
   to `microsoft/winget-pkgs`. Their CI installs the package in a
   sandbox and checks the hash — the installer URL must be a stable
   GitHub release asset (it is).
4. Unsigned installers are accepted by winget but SmartScreen still
   warns users; signing (section 6) removes that.
5. Every new version = a new PR (or `wingetcreate update`).

## 4. AUR (Arch Linux) — `packaging/aur/PKGBUILD`

Binary package `db-quick-browser-bin` (prebuilt tarball + `dbqb`,
depends on `gtk3` + `webkit2gtk-4.1`).

1. **[Smith only]** Create an AUR account at
   <https://aur.archlinux.org> and add your SSH public key.
2. Before submitting: fill placeholders, add the icon install (the
   PKGBUILD has a TODO — icon + desktop file come from
   `build/appicon.png` / `build/linux/` in this repo; add the tagged
   source tarball as an extra source), and test on Arch:
   `makepkg -si` and `namcap PKGBUILD`.
3. **[Smith only]** Clone `ssh://aur@aur.archlinux.org/db-quick-browser-bin.git`,
   copy `PKGBUILD`, generate `.SRCINFO`
   (`makepkg --printsrcinfo > .SRCINFO`), commit + push.
4. Per release: bump `pkgver`, refresh sha256sums (update script),
   regenerate `.SRCINFO`, push. AUR packages with `-bin` suffix are
   the norm for prebuilt binaries; a from-source `db-quick-browser`
   PKGBUILD is a possible later addition.

## 5. Flatpak / Flathub — `packaging/flatpak/`

Draft manifest `io.github.hidecard.DBQuickBrowser.yml` (GNOME
runtime, repacks the Linux tarball).

1. Finish the draft first: add the desktop file, icon and AppStream
   metainfo (renamed to the app-id), then verify locally:
   `flatpak-builder --user --install --force-clean build-dir packaging/flatpak/io.github.hidecard.DBQuickBrowser.yml`
   and run the result. The current `--filesystem=home` permission
   should be tightened (portal file chooser) before review.
2. **[Smith only]** Flathub submission: fork `flathub/flathub`,
   add the manifest on a new branch, open a PR and go through review.
   Expect feedback that Flathub prefers building from source over
   repacking binaries — a source build needs Go + Node + Wails inside
   the sandbox, which is real work; decide if it is worth it.
3. Alternative without Flathub: host a self-signed Flatpak repo /
   `.flatpak` bundle from GitHub releases. Simpler, but users must
   add the remote manually.

## 6. Windows code signing

Options, cheapest first:

- **SignPath (free for open source)** — SignPath Foundation offers
  free code signing for qualifying OSS projects. **[Smith only]**
  Apply at <https://signpath.org> / the SignPath Foundation OSS
  program: the project must be public OSS with an OSI license (MIT
  ✓), releases built from public source/CI (GitHub Actions ✓).
  After approval, signing is wired into CI (SignPath GitHub Action)
  and artifacts get signed with their certificate; SmartScreen
  reputation still builds over downloads, but the "unknown publisher"
  warning goes away.
- **Azure Trusted Signing** (~US$10/month) — Microsoft's cloud
  signing; needs an Azure account + identity validation
  (**[Smith only]**, paid).
- **OV/EV certificate from a CA** (hundreds of US$/year, hardware
  token or cloud HSM) — most expensive, EV gives instant SmartScreen
  reputation. Probably overkill for this project.

Recommendation: apply to SignPath first (free, designed for exactly
this), fall back to staying unsigned with the documented
"More info → Run anyway" instructions.

## 7. macOS signing + notarization

- **[Smith only]** Join the Apple Developer Program
  (**US$99/year**) with Smith's own Apple ID — this cannot be done
  by anyone else and needs identity/payment details.
- Then: create a "Developer ID Application" certificate, sign the
  `.app` with hardened runtime (`codesign --options runtime`),
  notarize with `notarytool` (app-specific password or API key stored
  as CI secrets), and staple the ticket. Wails documents the flow;
  CI (`.github/workflows/build.yml`) would gain sign + notarize steps
  on the macOS job using secrets only Smith can create.
- Until then: unsigned universal build, right-click → Open on first
  launch, as the README and the Homebrew cask caveat already say.

## Release checklist (per version)

1. Bump version (`wails.json`, frontend About), update
   [CHANGELOG.md](../CHANGELOG.md) (move Unreleased → version + date).
2. Tag `vX.Y.Z`, let CI publish the GitHub release assets.
3. `scripts/update-packaging.sh --version X.Y.Z`
4. Copy filled manifests to the tap/bucket repos; PR winget; push
   AUR; (Flatpak: update manifest + Flathub PR) — each only where
   Smith has set the channel up.
5. Verify one install per channel that exists.

## 8. Product website + web demo (GitHub Pages)

The static product site and the WASM SQLite demo live in
[`website/`](../website/) (see `website/README.md`) and deploy via
`.github/workflows/pages.yml` on pushes to `main` touching
`website/**`, plus manual `workflow_dispatch`.

- **[Smith only, once]** Repo **Settings → Pages → Build and
  deployment → Source = "GitHub Actions"**. Until this is set, the
  workflow fails at the `deploy-pages` step and nothing is
  published — the README links are marked "pending Pages enable".
- Once enabled, the expected URL is
  <https://hidecard.github.io/db-quick-browser/> with the demo at
  `…/db-quick-browser/demo/`. Verify by opening both, checking the
  EN/မြန်မာ switcher, the download buttons (latest release / direct
  assets) and that the demo runs a query (sql.js loads from cdnjs,
  pinned + SRI).
- No custom domain is configured; adding one later is a Settings →
  Pages step plus a `CNAME` file in `website/`.
