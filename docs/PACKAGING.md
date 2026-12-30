# Packaging & distribution — owner steps

**English** | [မြန်မာ](PACKAGING.my.md)

Manifests for package managers live in [`packaging/`](../packaging/).
They currently carry the latest release's real version + sha256
values (v1.1.5, updated after the v1.1.5 release on 2026-12-28;
version strings re-checked across all manifests on 2026-12-30 — see
"Known manifest defects" below for the earlier v1.1.0 audit) and are
updated in place after every release:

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

**Package identifiers are unchanged** (`db-quick-browser`,
`db-quick-browser-bin`, the `dbqb` Homebrew formula,
`hidecard.DBQuickBrowser`, `io.github.hidecard.DBQuickBrowser`):
whether to rename them permanently is Smith's decision (defect 3
below), not something a manifest edit should pre-empt. What did
change on 2026-12-17: every manifest now downloads the `dbes_*`
CLI release asset (not the deprecated `dbqb_*` alias asset) and
installs `dbes` as the primary command, keeping `dbqb` as an
alias (symlink/shim) during the transition.

**Submission state (2026-12-30): Scoop is live; the Winget PR
(microsoft/winget-pkgs #517777) is open — validation passed, waiting
on Smith's CLA agreement and a moderator.** Everything else in
`packaging/` (Homebrew tap, AUR, Flatpak) has not been submitted.
Creating accounts/repos, opening further PRs and applying for signing
are owner-only actions — they are listed below and marked
**[Smith only]**. No agent should do them without Smith's explicit
go-ahead for that specific submission.

Current state of the artifacts (asset names are
`database-engineering-studio_<version>_*` for the app, per
`.github/workflows/build.yml`): Windows NSIS installer + portable
`.exe`, Linux `.tar.gz` + `.deb`, macOS universal `.dmg` + app
`.zip`, the `dbes` CLI binary per OS plus the deprecated `dbqb`
alias binary (kept one release cycle), an SPDX SBOM and
`SHA256SUMS` — all **unsigned** (SmartScreen / Gatekeeper warn on
first run). Note the SBOM asset embeds the tag (`..._v1.1.5_sbom...`)
while every other asset uses the bare version (`..._1.1.5_...`);
harmless, but worth normalising in the workflow someday.

## Known manifest defects — fix BEFORE submitting anywhere

Current manifests carry v1.1.5 (2026-12-28 packaging update); Scoop
is live and the Winget PR is open (see submission state above). The
audit below is the historical 2026-12-17 check that cleared defects
1, 2, 4 and 5 before those submissions.

Verified 2026-12-17 against the v1.1.0 asset names in
`.github/workflows/build.yml`. All eight manifests carry version
`1.1.0`, `database-engineering-studio_*` download URLs and
well-formed 64-hex sha256 values, and hashes agree across manifests
that share an asset (Linux tarball + `dbes` Linux identical in AUR
and Flatpak). All hashes were re-verified 2026-12-17 against the
live v1.1.0 `SHA256SUMS` release asset.
Defects 1, 2, 4 and 5 below were fixed 2026-12-17 (binary/app names
now `database-engineering-studio`, placeholder comments reworded,
Scoop description/shortcut updated, CLI asset migrated
`dbqb_*` → `dbes_*`); 3 and 6 remain open
decisions/work before any submission:

1. **[FIXED 2026-12-17] AUR + Flatpak install a binary that is not in the tarball.**
   The Linux tarball contains `database-engineering-studio`
   (workflow: `tar -czf ... -C build/bin database-engineering-studio`),
   but `packaging/aur/PKGBUILD` installs `${srcdir}/db-quick-browser`
   and the Flatpak manifest installs `db-quick-browser` as
   `/app/bin/db-quick-browser` (also its `command:`). Both would
   fail or ship nothing. The desktop entry/icon names in both are
   likewise pre-rename (`build/linux/` now contains
   `database-engineering-studio.desktop`).
2. **[FIXED 2026-12-17] Homebrew cask points at the old app bundle name.**
   `app "db-quick-browser.app"` — the macOS zip now contains
   `database-engineering-studio.app` (`wails.json` name/outputfilename
   and the workflow's `ditto` step). The `zap` paths and caveat text
   are also pre-rename and need re-checking against the real
   bundle/data paths.
3. **Branding is pre-rename everywhere** (cask/formula `desc`,
   Scoop description/shortcut, Winget `PackageName`/description,
   AUR `pkgdesc`/desktop `Name`, Flatpak app-id
   `io.github.hidecard.DBQuickBrowser`). Package *identifiers* may
   legitimately stay (`db-quick-browser`, `hidecard.DBQuickBrowser`)
   for continuity, but display names/descriptions should say
   Database Engineering Studio (formerly DB Quick-Browser) before
   first submission — renaming after submission is much harder
   (Winget/AUR/Flathub identifiers are effectively permanent).
4. **[FIXED 2026-12-17] Manifests still ship `dbqb`, not `dbes`.**
   All manifests (AUR, Flatpak, Homebrew formula, Scoop; cask and
   Winget never carried a CLI asset) now download the `dbes_*`
   v1.0.0 assets with hashes from the live `SHA256SUMS`, install
   `dbes` as the primary command and keep `dbqb` as an alias
   symlink/shim during the transition.
   `scripts/update-packaging.sh`'s asset map is `dbes_*` (and it
   rewrites any remaining `dbqb_*` asset names, filled or
   templated, to `dbes_*`), so dropping the alias asset in a
   later release will not break it. Package identifiers were
   deliberately left unchanged — see the note above.
5. **[FIXED 2026-12-17] Stale "PLACEHOLDER" comments/notes.** Manifest headers now
   read e.g. "PLACEHOLDERS: 1.0.0 and <real hash> are filled by..."
   and the Scoop notes tell end users hashes are placeholders.
   Cosmetic, but the Scoop note is user-visible — remove it when
   the bucket is created.
6. **Flatpak draft cannot build as-is**: it references local
   `db-quick-browser.desktop` / `db-quick-browser.png` files that
   do not exist in `packaging/flatpak/`, has no AppStream metainfo,
   and pins GNOME runtime `47`, which is end-of-life — Flathub
   rejects EOL runtimes (see section 5).

---

## 1. Homebrew tap (macOS) — `packaging/homebrew/`

`Casks/db-quick-browser.rb` (desktop app) and `Formula/dbqb.rb`
(CLI; formula name unchanged, downloads the `dbes_*` asset and
installs `dbes` + a `dbqb` alias symlink).

1. **[Smith only]** Create a public GitHub repo named exactly
   `hidecard/homebrew-tap` (the `homebrew-` prefix is what makes
   `brew tap hidecard/tap` work).
2. Copy `packaging/homebrew/Casks/` and `packaging/homebrew/Formula/`
   into that repo (same paths), after running
   `scripts/update-packaging.sh` for the released version.
3. First fix defect 2 above (app bundle name) and test locally:
   `brew install --cask ./packaging/homebrew/Casks/db-quick-browser.rb`
   (and `brew audit --cask` / `brew style` if available).
4. Commit + push to `homebrew-tap`. Users then run:
   `brew tap hidecard/tap && brew install --cask db-quick-browser`
   (and/or `brew install dbqb`, which installs the `dbes` command).
5. On every release: re-run the update script, copy the two files
   over, commit. (Optional later: a GitHub Action in the tap repo
   that bumps version/sha256 automatically.)
6. Note: until the app is signed + notarized (section 7), the cask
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
4. Scoop uses the portable `.exe` + `dbes.exe` (no installer; a
   `dbqb` shim alias is declared in `bin`), which matches Scoop's
   portable-app model. The `#/database-engineering-studio.exe` /
   `#/dbes.exe` rename fragments in the URLs are intentional and
   work. `checkver`/`autoupdate` already name the `dbes_*` asset,
   so autoupdate bumps version + hash without a rename step.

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
4. Decide the display name before the first PR (defect 3):
   `PackageIdentifier: hidecard.DBQuickBrowser` can stay, but
   `PackageName`/description should already say Database
   Engineering Studio — identifiers are permanent, display text is
   per-version. Also confirm the NSIS installer really is per-user
   (`Scope: user` in the installer manifest) by installing it once
   on Windows; a mismatch fails their sandbox validation.
5. Unsigned installers are accepted by winget but SmartScreen still
   warns users; signing (section 6) removes that.
6. Every new version = a new PR (or `wingetcreate update`).

## 4. AUR (Arch Linux) — `packaging/aur/PKGBUILD`

Binary package `db-quick-browser-bin` (prebuilt tarball + `dbes`
with a `dbqb` alias symlink,
depends on `gtk3` + `webkit2gtk-4.1`).

1. **[Smith only]** Create an AUR account at
   <https://aur.archlinux.org> and add your SSH public key.
2. Before submitting: fix defect 1 (tarball binary is
   `database-engineering-studio`, not `db-quick-browser`), add the
   icon install (the PKGBUILD has a TODO — icon + desktop file come
   from `build/appicon.png` / `build/linux/` in this repo; add the
   tagged source tarball as an extra source), decide the package
   name (`db-quick-browser-bin` vs a `database-engineering-studio-bin`
   rename — AUR names are permanent once submitted), and test on
   Arch: `makepkg -si` and `namcap PKGBUILD`.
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

1. Finish the draft first: fix defects 1 and 6 (binary name,
   missing desktop/icon files), add AppStream metainfo (renamed to
   the app-id; metadata should live in this repo, upstream), move
   to a currently supported (non-EOL) GNOME runtime, then verify
   locally:
   `flatpak-builder --user --install --force-clean build-dir packaging/flatpak/io.github.hidecard.DBQuickBrowser.yml`
   and run the result. The current `--filesystem=home` permission
   should be tightened (portal file chooser) before review;
   broad filesystem access for a database tool will draw reviewer
   questions, so be ready to justify or narrow it.
2. **[Smith only]** Flathub submission: fork `flathub/flathub`,
   branch from **`new-pr`** (not master), add the manifest, open a
   PR titled "Add io.github.hidecard.DBQuickBrowser" and go through
   review (GitHub account needs 2FA; accept the app-repo invite
   promptly after merge). This is stronger than a preference:
   Flathub's requirements say source-available apps must build
   **entirely from source**, offline, with no prebuilt binaries in
   the submission — the current draft repacks the release tarball
   and would be rejected as-is. A source build needs Go + Node +
   Wails inside the sandbox with every dependency vendored as a
   pinned source, which is real work; decide if it is worth it
   before starting. Re-read
   <https://docs.flathub.org/docs/for-app-authors/requirements>
   at submission time — the policy moves.
3. Alternative without Flathub: host a self-signed Flatpak repo /
   `.flatpak` bundle from GitHub releases. Simpler, but users must
   add the remote manually.

## 6. Windows code signing

Options, cheapest first:

- **SignPath (free for open source)** — SignPath Foundation offers
  free code signing for qualifying OSS projects. **[Smith only]**
  Apply at <https://signpath.org> / the SignPath Foundation OSS
  program. Eligibility (their terms,
  <https://signpath.org/terms.html>, re-check at application time):
  OSI-approved licence **without commercial dual-licensing** for
  all components and **no proprietary/non-OSS component** in the
  signed project. That was true at v1.0.0; since then the first
  Professional module (Audit Export & Compliance) lives in-tree
  under `pro/` (source-available, commercial licence), so a
  combined binary would contain proprietary code and SignPath
  eligibility for a module-free Community build must be confirmed
  with SignPath before relying on it — see `docs/EDITIONS.md` §5.
  actively maintained, already released in the form to be signed
  (v1.0.0 ), functionality documented on the download page, MFA
  for all team members on GitHub + SignPath, named
  author/reviewer/approver roles, and a published code-signing
  policy crediting SignPath on the project home/release page.
  They also require a verifiable reputation — a brand-new project
  with no downloads may be declined until it has some traction, so
  an early "no" is not final. After approval, signing is wired
  into CI (SignPath GitHub Action, artifacts built by GitHub-hosted
  jobs) and artifacts get signed with their certificate (publisher
  shown is SignPath Foundation); SmartScreen reputation still
  builds over downloads, but the "unknown publisher" warning goes
  away. Each release needs a human approver in their flow.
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
6. Release notes: today CI uses `generate_release_notes: true`
   plus a fixed Downloads table, so the GitHub release page is an
   auto-generated commit/PR list — accurate but not a summary, and
   it does not surface highlights, upgrade notes or known issues
   even though `CHANGELOG.md` has all three. Recommended: paste
   (or script) the changelog section for the version into the
   release body above the Downloads table, keeping the
   unsigned-build warning and `SHA256SUMS` verification line.
   Quality note for v1.0.0 specifically: the changelog entry is
   thorough; the release page is the weak copy of it.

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

## Appendix: GitHub About description + topics (suggestion)

**[Smith only]** Repo → About (gear icon). Nothing here is applied
automatically. Suggested description (under GitHub's 350-character
limit, names the engines people search for, keeps the former name
for anyone searching the old one):

> Database Engineering Studio (formerly DB Quick-Browser) —
> safe-by-default local database IDE for SQLite, MySQL, PostgreSQL,
> SQL Server and Oracle, with Redis/MongoDB browsers, schema
> designer, migration studio, pipelines, testing studio and the
> `dbes` CLI. Go + Wails, MIT Community core, offline-first.

Suggested topics (GitHub allows 20; these are 20):

`database` · `database-client` · `sql` · `sqlite` · `mysql` ·
`postgresql` · `sql-server` · `oracle` · `redis` · `mongodb` ·
`wails` · `golang` · `react` · `typescript` · `migration` ·
`schema-designer` · `data-engineering` · `developer-tools` ·
`desktop-app` · `offline-first`

Also in the same About panel: set Website to the Pages URL once
section 8 is enabled (until then, leave it empty rather than
linking a 404), and keep "Releases" / "Packages" visibility on.
If the repository is ever renamed (see `docs/STUDIO_SPEC.md`
§10.1 depth C), update every manifest URL in `packaging/` in the
same change — GitHub redirects cover browsers, but package-manager
hashes/URLs should point at the canonical name.
