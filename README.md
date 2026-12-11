# DB Quick-Browser

[![Build](https://github.com/hidecard/db-quick-browser/actions/workflows/build.yml/badge.svg)](https://github.com/hidecard/db-quick-browser/actions/workflows/build.yml)
![Go](https://img.shields.io/badge/Go-%E2%89%A51.26-00ADD8?logo=go&logoColor=white)
![Wails](https://img.shields.io/badge/Wails-v2-red)
![License](https://img.shields.io/badge/license-TBD-lightgrey)

A fast, safe-by-default **local database quick-browser** for SQLite,
MySQL and PostgreSQL — built with **Go + Wails v2** and a
**React + TypeScript** UI. Made for daily quick use: open a database,
browse tables, run a query, get out. Not a DBeaver clone.

> **Status: Phase 1 (SQLite vertical slice) is done.** MySQL and
> PostgreSQL land in Phase 2 behind the same `Dialect` interface.
> Full design: [SPEC.md](SPEC.md) · Roadmap: [TODO.md](TODO.md) ·
> Interactive UI preview: [ui-preview.html](ui-preview.html)

<img src="build/appicon.png" alt="DB Quick-Browser icon" width="128">

## Features

### ✅ Phase 1 — done (SQLite)

- **Connection profiles** — create/edit/delete SQLite profiles, stored
  in the app's own `app.db` (`<config dir>/db-quick-browser/app.db`,
  override with `DBQB_DATA_DIR`). Test Connection reports the SQLite
  version, duration and read-only state. Environment colour labels
  (LOCAL green / PROD·RO red) so you always know where you are.
- **Schema explorer** — tables/views list with row estimates (via
  `dbstat` when available, never an exact `COUNT(*)` while listing),
  lazy column / index / foreign-key metadata with a per-session cache.
- **Data grid** — structured pagination (`LIMIT pageSize+1` → hasMore,
  no exact total unless you ask), stable sort with a PK tie-breaker,
  quick search over text columns, typed cells (NULL ≠ empty string,
  DECIMAL kept as string, BLOB preview-only, JSON detected, long text
  truncated). Identifiers are whitelisted against the schema and
  quoted; values are always bound parameters.
- **SQL runner** — single-statement execution, `Ctrl+Enter` to run,
  telemetry (ms, rows returned/affected, statement kind), a
  10,000-row result cap with a truncated flag, per-profile query
  timeout, and history recorded for successes and failures
  (click a history row to reload it).
- **Browser mock** — outside Wails (`npm run dev`) the UI runs against
  in-memory sample data, so the design can be previewed in a browser.

### 🛣️ Roadmap

| Phase | What's coming |
|---|---|
| **2 — MySQL + PostgreSQL** | Both dialects (TLS, session-level read-only), passwords in the OS keyring (never in `app.db`), **connection URL paste** (`postgres://…` / `mysql://…` → profile auto-filled), file picker + drag & drop `.db`, recent connections / session restore |
| **3 — Safe editing** | Inline cell edit with pending changes + SQL preview + transaction, insert/delete/duplicate row (PK-less tables stay read-only), filter builder UI, FK quick jump + referenced-by, row detail drawer (copy as JSON/INSERT), destructive-statement confirmations |
| **4 — Daily-driver polish** | Ctrl+K command palette, multi-tab SQL scratchpad + restore, saved queries, CodeMirror 6 editor + schema autocomplete, query cancellation, streaming CSV/JSON/SQL export, **code generation** (Laravel Model / Go struct / TypeScript type from a table), **column stats** popover, **backup/dump** (no restore — deliberate), **query result chart**, settings + keyboard shortcuts |
| **v1.5** | SSH tunnel, CSV import, read-only ERD view, schema compare |

## Safety: read-only means read-only

A read-only profile is locked at **three layers**, so a production
database cannot be modified even if one layer has a bug:

1. **UI** — red banner, mutation buttons disabled.
2. **Backend** — the query service rejects non-SELECT statements.
3. **Database session** — SQLite files are opened with `mode=ro` +
   `PRAGMA query_only=ON` (Phase 2 adds
   `default_transaction_read_only=on` for PostgreSQL and
   `SET SESSION TRANSACTION READ ONLY` for MySQL).

Passwords (Phase 2) will live in the OS keyring — Windows Credential
Manager / macOS Keychain / Linux Secret Service — never in plaintext
files. There is no cloud account and no telemetry; everything is local.

## Download

Prebuilt binaries are produced by GitHub Actions for every push to
`main`, and attached to a GitHub Release for every `v*` tag.

- **Releases** (tagged versions):
  https://github.com/hidecard/db-quick-browser/releases
- **Latest build artifacts** (any push): open the
  [Build workflow](https://github.com/hidecard/db-quick-browser/actions/workflows/build.yml),
  pick a successful run, download the artifact for your OS.

| Platform | Files |
|---|---|
| Windows (amd64) | `db-quick-browser_<version>_windows_amd64_installer.exe` (NSIS installer), `db-quick-browser_<version>_windows_amd64.exe` (portable) |
| Linux (amd64) | `db-quick-browser_<version>_amd64.deb` (Debian/Ubuntu), `db-quick-browser_<version>_linux_amd64.tar.gz` |
| macOS (universal) | `db-quick-browser_<version>_macos.dmg` (Apple Silicon + Intel), `db-quick-browser_<version>_macos_app.zip` |

Linux `.deb` install:

```bash
sudo apt install ./db-quick-browser_<version>_amd64.deb
```

> ⚠️ **Builds are unsigned.** Windows SmartScreen may warn on first
> run ("More info" → "Run anyway"), and macOS Gatekeeper requires
> **right-click → Open** the first time. Windows also needs the
> [WebView2 runtime](https://developer.microsoft.com/en-us/microsoft-edge/webview2/)
> (preinstalled on Windows 11 and most Windows 10 machines). The Linux
> build needs GTK 3 + WebKitGTK 4.1 (`libgtk-3-0`,
> `libwebkit2gtk-4.1-0` — the `.deb` declares these dependencies).

## Build from source

Prerequisites on every platform: **Go ≥ 1.26**, **Node ≥ 20**, and the
[Wails v2 CLI](https://wails.io/docs/gettingstarted/installation):

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2
wails doctor   # checks platform dependencies
```

Platform extras:

- **Windows** — WebView2 runtime; NSIS (`choco install nsis`) only if
  you want the installer (`-nsis` flag).
- **Linux** — `sudo apt install libgtk-3-dev libwebkit2gtk-4.1-dev`
  (Debian/Ubuntu; distro equivalents elsewhere) and build with the
  `webkit2_41` tag.
- **macOS** — Xcode command line tools (`xcode-select --install`).

```bash
# Desktop app, dev mode with hot reload
wails dev

# Production builds (output in build/bin/)
wails build -platform windows/amd64 -nsis          # Windows .exe + installer
wails build -platform linux/amd64 -tags webkit2_41 # Linux binary
wails build -platform darwin/universal             # macOS .app (universal)

# Packaging helpers (same scripts CI uses)
./scripts/package-deb.sh build/bin/db-quick-browser 0.1.0 dist-artifacts
./scripts/package-dmg.sh build/bin/db-quick-browser.app 0.1.0 dist-artifacts

# Frontend only, in a browser with mock data
cd frontend && npm ci && npm run dev
```

## Development

```bash
go vet ./...
go test ./...                       # Go unit/integration tests
cd frontend && npm ci && npm run build   # tsc --noEmit && vite build
```

CI ([.github/workflows/build.yml](.github/workflows/build.yml)) runs
the test suite on every push/PR, then builds Windows, Linux and macOS
packages. Pushing a `v*` tag additionally publishes a GitHub Release
with all installers attached.

## Architecture

```text
Frontend (React + TypeScript)
   │  Wails JS bindings (typed DTOs only)
   ▼
internal/app        Wails bound methods, session registry, error mapping
   ├── internal/drivers   Dialect interface + SQLite (MySQL/PG in Phase 2)
   ├── internal/schema    Lazy introspection + per-session cache
   ├── internal/query     Grid query builder, SQL runner, typed cells
   ├── internal/storage   app.db: profiles, history, saved queries, settings
   └── internal/model     DTOs + AppError (the binding contract)
```

```text
main.go                  Wails entry, embeds frontend/dist
wails.json               Wails project config
build/appicon.png        App icon (1024×1024)
build/linux/             .desktop entry for the .deb package
scripts/                 package-deb.sh / package-dmg.sh
frontend/src/            React UI (App.tsx, lib/api.ts binding+mock, styles.css)
SPEC.md                  Full design spec (features, flow, build order)
TODO.md                  Phase checklist
ui-preview.html          Standalone interactive UI preview (sample data)
```

## Verification status

Verified in the build environment (Go 1.27.5, Node 24) on 2026-12-11:

- `go vet ./...` — clean
- `go test ./...` — 12 tests pass (dialect quoting/classify,
  introspection, `mode=ro` + `query_only` write rejection,
  query-builder golden SQL, identifier-injection rejection,
  pagination/sort/filter/search, typed cells, read-only runner
  rejection, 10k result cap, profile CRUD + history)
- `npm run build` — TypeScript clean, Vite production build succeeds
- `go build` — the full app (including embedded frontend) links into a
  Linux binary; the `.deb` packaging script is exercised locally
  against that binary

**Not verified yet:** launching the actual Wails desktop window (no
display in the build VM), the Wails JS bridge at runtime
(`window.go.app.App` calls are typed against the Go method set and the
frontend falls back to a mock in a browser, but they have not run in a
live shell), and Windows/macOS packaged builds — those are produced by
CI and need a first real-machine check (WebView2 on Windows,
Gatekeeper on macOS). First `wails dev` run on a real machine is the
check for all of these.

## License

No license yet — license TBD. All rights reserved until a license file
is added.
