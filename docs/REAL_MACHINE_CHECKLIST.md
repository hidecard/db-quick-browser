# Real-machine checklist — Database Engineering Studio

**English** | [မြန်မာ](REAL_MACHINE_CHECKLIST.my.md)

Design. Query. Compare. Engineer. (Formerly DB Quick-Browser;
the data directory and repository still use the old name.)
Current release: **v1.1.0** — Studio Phases 1–13 done; Phase 14
(Team Collaboration) skipped for now. Phase 15 (Licensing &
Distribution) is decided (open-core): the Community edition is
free MIT and the first Professional feature, Audit Export &
Compliance, is source-available in `pro/` — check its screens
(Activity History > Compliance Export, Settings > Edition &
Licence) in the Studio screens section below, with and without a
licence. A full Myanmar version is in
[REAL_MACHINE_CHECKLIST.my.md](REAL_MACHINE_CHECKLIST.my.md).

Everything in CI runs headless: it cannot prove the packaged app
behaves on a real desktop (native dialogs, OS keyring, drag-and-drop,
the JS↔Go bridge in a real WebView, installers). This checklist is
the manual pass for a release candidate. Run it on each OS you have,
tick what passes, and report failures with the template at the end.

> **အကျဉ်းချုပ် (Myanmar summary):** CI က headless ဖြစ်လို့ installer,
> OS keyring, native dialog, drag-and-drop, တကယ့် WebView ထဲက
> JS↔Go bridge တို့ကို သက်သေမပြနိုင်ပါ။ Release မထုတ်ခင် ဒီ checklist
> ကို Windows / Ubuntu / macOS တကယ့်စက်တွေမှာ လက်တွေ့စမ်းပြီး
> အောင်မြင်တာကို အမှတ်ခြစ်၊ မအောင်မြင်တာကို အောက်ဆုံးက template
> နဲ့ report လုပ်ပါ။ Password/passphrase အစစ်တွေကို report ထဲ
> ဘယ်တော့မှ မထည့်ပါနဲ့။ v1.0.0 မှာ Studio Phase 1–13 ပြီးပါပြီ;
> Phase 14 ကို လောလောဆယ် ကျော်ထားပြီး Phase 15 ကို
> open-core အဖြစ် ဆုံးဖြတ်ပြီးပါပြီ (Community MIT အခမဲ့၊
> Audit Export & Compliance က `pro/` ထဲမှာ Professional)။ IDE shell / dashboard / explorer / SQL Studio /
> designer / diff+migration / backup verify / projects / `dbes`
> CLI (`dbqb` alias) တို့ကို အောက်က Studio screens အပိုင်းမှာ
> စစ်ပါ။

## Before you start

- [ ] Download the exact release assets to test (note version +
      file names). Verify `SHA256SUMS` if the release provides it:
      `sha256sum -c SHA256SUMS` (Linux), `shasum -a 256 -c
      SHA256SUMS` (macOS), `Get-FileHash` (Windows PowerShell).
- [ ] Have a throwaway SQLite file and, if possible, a local
      PostgreSQL/MySQL you may write to. Never test writes against
      production.
- [ ] Note OS version, CPU architecture, and display scaling.

## Windows — installer and portable

- [ ] `*_windows_amd64_installer.exe` installs without admin errors
      (or with the expected UAC prompt); SmartScreen warning is the
      known unsigned-build one ("More info" → "Run anyway"), not a
      corruption error.
- [ ] Installed app launches from Start menu; window renders (no
      blank WebView2), text is crisp at 100% and 125%/150% scaling.
- [ ] Portable `*_windows_amd64.exe` launches from a folder with
      spaces in its path, without installing.
- [ ] `dbes_<version>_windows_amd64.exe version` and `dbes help`
      work in PowerShell and cmd; the deprecated
      `dbqb_<version>_windows_amd64.exe version` alias also runs
      and reports the same version.
- [ ] Uninstall removes the app; user data under
      `%AppData%\db-quick-browser` is left or removed as documented
      (record which).
- Expected: app opens to the IDE shell (menu bar, 13-studio
  sidebar, workspace tabs, inspector, bottom panel) with the
  Overview dashboard — or first-run onboarding on a fresh profile
  — within a few seconds; no missing-DLL or WebView2 errors.

## Ubuntu — .deb

- [ ] `sudo apt install ./database-engineering-studio_<version>_amd64.deb`
      resolves GTK 3 / WebKitGTK 4.1 dependencies cleanly.
- [ ] App launches from the desktop entry and from a terminal;
      window renders under Wayland and/or X11 (record which).
- [ ] `dbes_<version>_linux_amd64 version` runs (and the
      deprecated `dbqb_<version>_linux_amd64` alias).
- [ ] `sudo apt remove database-engineering-studio` uninstalls
      cleanly.
- Expected: no blank window; if the window is blank, record
  `ldd`/WebKitGTK versions in the report.

## macOS — .dmg

- [ ] `*_macos.dmg` mounts; app drags to Applications.
- [ ] First launch: Gatekeeper right-click → Open works (unsigned
      build); later launches open normally.
- [ ] Universal binary runs on Apple Silicon and/or Intel (record
      which); `dbes_<version>_macos_universal version` runs
      (and the deprecated `dbqb_<version>_macos_universal` alias).
- [ ] Retina rendering is crisp; window resize/minimise/full-screen
      behave.
- Expected: no "app is damaged" error (that would mean quarantine/
  signing breakage, not the normal Gatekeeper prompt).

## OS keyring (per OS)

For each OS, with a profile that has a password (and an SSH
passphrase if you use passphrase keys):

- [ ] Windows: secret appears in Credential Manager after saving a
      profile; reconnecting after an app restart needs no password
      re-entry; deleting the profile removes/orphans nothing
      surprising (record behaviour).
- [ ] macOS: secret appears in Keychain Access; no repeated
      Keychain permission prompts on every connect.
- [ ] Linux: with GNOME Keyring/KWallet running, the secret is in
      the Secret Service; without one, the app shows the
      encrypted-file fallback warning and still connects after
      restart.
- [ ] The password/passphrase is never shown back in the form
      (only "saved"/Clear), and never appears in `app.db` (search
      the file for a canary password you invented for this test).
- Expected: canary string absent from `app.db`, logs and exports.

## Native dialogs

- [ ] Open-file dialog (SQLite/data file) shows the OS picker,
      filters sensibly, and Cancel returns without error.
- [ ] Save dialogs (export, backup, ERD PNG/SVG, schema doc) default
      to a sensible name/location; overwriting asks first.
- [ ] Directory picker (sync folder, restore) works; cancelling a
      long export/backup leaves no partial file looking complete.
- Expected: dialogs are native, modal to the app window, and
  keyboard-navigable.

## Drag-and-drop

- [ ] Dragging a `.db`/`.sqlite` file onto the window opens it
      (read-only state as chosen).
- [ ] Dragging a CSV/JSON/Parquet data file offers/opens the
      data-file flow.
- [ ] Dragging an unsupported file (e.g. `.png`) is refused with a
      clear message, not a crash or silent ignore.
- Expected: drop highlight appears; no duplicate profiles on
  repeated drops of the same file (record actual behaviour).

## JS↔Go bridge (real WebView)

- [ ] Connect a profile; tables/columns load; grid paging, sorting,
      filtering and search return correct rows.
- [ ] Run a SELECT in SQL Studio; results, duration and row count
      render; a syntax error shows a readable message.
- [ ] Edit a cell on a writable copy: preview shows the SQL with
      masked sensitive params; confirm applies; audit log entry
      appears.
- [ ] Read-only profile: banner shows, mutation buttons disabled,
      and a hand-typed `UPDATE` in SQL Studio is rejected.
- [ ] Large result (10k+ rows) truncates with the truncation notice
      instead of freezing the window.
- Expected: no bridge errors in the UI; numbers/dates/NULL/empty
  string render distinctly.

## Progress, cancel, long operations

- [ ] Export/import/backup of a non-trivial table shows progress
      (rows/bytes) and a working Cancel; cancelling stops promptly.
- [ ] Query cancel stops a long-running SELECT; the session stays
      usable afterwards.
- [ ] Progress bars are announced (screen reader if available) and
      do not jump backwards.
- Expected: UI stays responsive during long work; no orphaned
      partial files after cancel.

## Shortcuts and Vim

- [ ] `Ctrl/Cmd+K` palette opens, filters, arrow keys + Enter work,
      `Esc` closes and returns focus.
- [ ] `Ctrl/Cmd+Enter` runs SQL (all / selection / statement under
      cursor); `Ctrl/Cmd+S` saves the query; `?` opens shortcut
      help; `F5` refreshes schema.
- [ ] Grid: arrows, Home/End, PgUp/PgDn, Enter-to-edit, `Ctrl+Z`
      undoes a pending edit.
- [ ] Vim mode (Settings → Editor): `i`/`Esc` switch modes, motions
      and yank/paste work, and disabling Vim restores normal keys.
- Expected: shortcuts do not fire while typing in form fields
  (except the documented global ones).

## ERD export

- [ ] ERD renders for a schema with foreign keys; pan/zoom works.
- [ ] Export PNG: file opens, is legible at 100%, includes all
      tables (not clipped); SVG export and Copy SVG work.
- Expected: PNG is not blank/transparent-black in dark mode.

## Restart and session restore

- [ ] Quit and relaunch: profiles, settings, saved queries, query
      tabs and history survive; a remote profile does **not**
      auto-connect; a local SQLite session restores as documented.
- [ ] Kill the app mid-edit (pending unapplied changes): relaunch
      does not apply them silently; notebook/tab drafts restore or
      warn as documented.
- [ ] Drop the network/server mid-session (if testable): reconnect
      banner appears, reconnect re-applies read-only, and an
      in-flight write is reported as unknown-outcome, never
      silently retried.
- Expected: no data loss beyond the documented draft behaviour.

## Studio screens (v1.1.0, Phases 1–13)

Run these in the real Wails window on each OS, light and dark,
at a narrow (~390px) and a normal window width. Use throwaway
databases only; never test writes, migrations or restores
against production.

- [ ] **IDE shell + dashboard (Phase 1)** — menu bar, 13-studio
      sidebar (Overview / Connections / Projects / SQL Studio /
      Schema Designer / Query Builder / Migration Studio / Data
      Studio / Performance / Data Engineering / Testing / Backup
      & Restore / Activity History), workspace tabs, inspector
      and bottom panel all render; no placeholder screens remain;
      sidebar collapse, tab close/reorder and panel resize work;
      Overview dashboard shows real counts or an honest empty
      state, never invented numbers.
- [ ] **Connections + Database Explorer (Phase 2)** — create,
      group, search and favourite a profile; explorer tree
      (connection → database/schema → table/view → columns,
      indexes, FKs) expands without freezing; read-only profile
      shows its banner everywhere, including the explorer.
- [ ] **SQL Studio (Phase 3)** — query tabs, per-driver
      highlighting, `Ctrl/Cmd+Enter` (all / selection / statement),
      parameters, result grid + chart, history and saved queries;
      a destructive statement without confirm is refused; query
      cancel leaves the session usable.
- [ ] **Schema Designer (Phase 4)** — open a throwaway schema,
      add/rename a column and a FK visually; the generated DDL
      preview matches what apply executes; read-only profile
      cannot apply; ERD pan/zoom + PNG/SVG export legible in
      dark mode (see ERD export above).
- [ ] **Schema diff + Migration Studio (Phases 5–6)** — diff two
      throwaway schemas; generated up/down migration files carry
      checksums and honest TODO comments where reversal is
      unsafe; apply requires the typed confirm and is refused on
      a read-only target; a tampered migration file fails
      validation instead of running.
- [ ] **Data Studio / Performance / Data Engineering / Testing
      (Phases 7–10)** — import/export round-trip on a copy,
      performance panel renders real metrics or an honest
      unavailable state, a pipeline dry-run shows sample + counts
      before any write, and a Testing Studio suite reports
      pass/fail/skip/error with an exportable report; a non-SELECT
      test assertion is refused, never executed.
- [ ] **Backup & Restore + verify (Phase 11)** — create a backup
      (compressed, and encrypted with a passphrase) of a
      throwaway database; catalogue/history lists it with its
      manifest; **verify** passes checksum/integrity and the
      optional restore test; corrupting a copy of the backup
      makes verify fail; restore into a scratch target only,
      never over the original without the typed confirm.
- [ ] **Projects (Phase 12)** — create/open a project folder;
      `project.json` holds connection *references* only (no
      passwords — grep the folder for your canary password);
      dev/staging/prod environment switch re-points studios
      without leaking credentials; pipelines/tests export and
      re-import cleanly.
- [ ] **`dbes` CLI (Phase 13)** — in a real terminal:
      `dbes version`, `dbes connection list --json`,
      `dbes schema diff --profile-a A --profile-b B --fail-on-diff`
      (exit 1 on drift), `dbes migration validate --dir …`,
      `dbes backup create` + `dbes backup verify --restore-test`
      (passphrase via `--passphrase-env`, never argv), and
      `dbes test run --suite tests/suite.json` (exit 1 on
      failure); an overwrite without `--yes` refuses with exit 3;
      the deprecated `dbqb` alias binary runs the same commands.
- [ ] **Edition & Audit Export (Phase 15, open-core)** — without a
      licence: Settings > Edition & Licence shows Community, the
      audit log is fully readable, Compliance Export shows counts
      and an upsell, and `dbes audit verify` exits 3 without
      touching the log. With a trial licence (docs/EDITIONS.md §9):
      import it, verify the hash chain, export a bundle, enable a
      daily/weekly schedule, then remove the licence and confirm
      the app returns to Community with no feature or data locked.
- Expected: every studio opens without a blank/black screen in
  light and dark, no text is white-on-white or overlapped at
  narrow width, and every write path shows its preview/confirm
  before touching a database.

## How to report

File one issue/report per failure with:

```text
Version / asset file:
OS + version + arch (+ display scaling, Wayland/X11 on Linux):
Checklist section + item:
Steps to reproduce:
Expected:
Actual:
Screenshot/video (no real passwords, hostnames or customer data):
app.db canary check done? (yes/no)
```

Passes matter too: report "vX.Y.Z checklist: Windows 11 + Ubuntu
24.04 all pass, macOS untested" so coverage is explicit rather
than assumed.
