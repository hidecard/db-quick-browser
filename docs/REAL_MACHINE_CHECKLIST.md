# Real-machine checklist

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
> ဘယ်တော့မှ မထည့်ပါနဲ့။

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
- [ ] `dbqb_<version>_windows_amd64.exe version` and `dbqb help`
      work in PowerShell and cmd.
- [ ] Uninstall removes the app; user data under
      `%AppData%\db-quick-browser` is left or removed as documented
      (record which).
- Expected: app opens to the Connections/onboarding screen within a
  few seconds; no missing-DLL or WebView2 errors.

## Ubuntu — .deb

- [ ] `sudo apt install ./db-quick-browser_<version>_amd64.deb`
      resolves GTK 3 / WebKitGTK 4.1 dependencies cleanly.
- [ ] App launches from the desktop entry and from a terminal;
      window renders under Wayland and/or X11 (record which).
- [ ] `dbqb_<version>_linux_amd64 version` runs.
- [ ] `sudo apt remove db-quick-browser` uninstalls cleanly.
- Expected: no blank window; if the window is blank, record
  `ldd`/WebKitGTK versions in the report.

## macOS — .dmg

- [ ] `*_macos.dmg` mounts; app drags to Applications.
- [ ] First launch: Gatekeeper right-click → Open works (unsigned
      build); later launches open normally.
- [ ] Universal binary runs on Apple Silicon and/or Intel (record
      which); `dbqb_<version>_macos_universal version` runs.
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
- [ ] Run a SELECT in the SQL tab; results, duration and row count
      render; a syntax error shows a readable message.
- [ ] Edit a cell on a writable copy: preview shows the SQL with
      masked sensitive params; confirm applies; audit log entry
      appears.
- [ ] Read-only profile: banner shows, mutation buttons disabled,
      and a hand-typed `UPDATE` in the SQL tab is rejected.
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
