# DB Quick-Browser

[![Build](https://github.com/hidecard/db-quick-browser/actions/workflows/build.yml/badge.svg)](https://github.com/hidecard/db-quick-browser/actions/workflows/build.yml)
![Go](https://img.shields.io/badge/Go-%E2%89%A51.26-00ADD8?logo=go&logoColor=white)
![Wails](https://img.shields.io/badge/Wails-v2-red)
![License](https://img.shields.io/badge/license-TBD-lightgrey)

A fast, safe-by-default **local database quick-browser** for SQLite,
MySQL and PostgreSQL — built with **Go + Wails v2** and a
**React + TypeScript** UI. Made for daily quick use: open a database,
browse tables, run a query, get out. Not a DBeaver clone.

> **Status: Phase 1 (SQLite) + Phase 2 (MySQL + PostgreSQL) +
> Phase 3 (safe editing) are done.** Daily-driver polish is Phase 4.
> Full design: [SPEC.md](SPEC.md) · Roadmap: [TODO.md](TODO.md) ·
> Interactive UI preview: [ui-preview.html](ui-preview.html)

<img src="build/appicon.png" alt="DB Quick-Browser icon" width="128">

## Features

### ✅ Phase 1 + 2 + 3 — done (SQLite, MySQL, PostgreSQL)

- **Connection profiles** — SQLite files (native file picker, or drag &
  drop a `.db` onto the window), MySQL and PostgreSQL (host/port/
  database/user, PG schema, TLS disable/preferred/required + custom CA).
  **Connection URL paste**: `postgres://…` / `mysql://…` auto-fills the
  form; the password is extracted server-side behind a one-time draft
  token and never sent back to the UI. A `prod` hostname suggests
  read-only + red label automatically. Profiles live in the app's own
  `app.db`; recent connections sort first and the last session
  (profile/table/tab) is restored on startup — remote databases never
  auto-connect, local SQLite does. Test Connection reports server
  version, duration and read-only state.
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
- **Safe editing (Phase 3)** — double-click a cell to edit it (typed
  editors, NULL toggle, long text/JSON in a drawer); edits collect as
  **pending changes** (amber cells, `Ctrl+Z` undoes pending edits) and
  nothing touches the database until you review the **generated SQL
  preview** (bound parameters, password-like values masked) and confirm.
  Insert (form drawer from column metadata), duplicate and delete
  selected rows go through the same preview. The backend re-derives the
  plan from structured changes — it never executes SQL text from the UI —
  and applies it in **one transaction**, verifying every statement
  affected exactly the expected rows or rolling everything back.
  Tables without a primary key (or a NOT-NULL unique key) and views stay
  read-only in the grid, with the reason shown. Every applied change is
  written to a local **audit log** (Connections tab).
- **Filter builder** — column + operator (`=`, `!=`, `>`, `LIKE`,
  `IS NULL`, `IN`, `BETWEEN`, …) rows combined with AND, as structured
  filters with bound parameters (never raw WHERE text).
- **FK navigation** — foreign-key cells jump to the parent row;
  "Referenced by" lists child tables with live counts and jumps to the
  filtered children. A back stack returns you to where you were.
- **Row detail drawer** — key-value view with JSON pretty-printing,
  copy value / copy row as JSON / copy as INSERT (dialect-correct
  literal escaping).
- **Destructive-statement guard** — the SQL runner classifies before
  running: `UPDATE`/`DELETE` without a top-level `WHERE` gets a red
  warning confirmation; `DROP`/`TRUNCATE`/`ALTER` requires typing the
  table name. (This is a UI gate against accidents; read-only profiles
  are still enforced in the backend and at the DB session.)
- **Browser mock** — outside Wails (`npm run dev`) the UI runs against
  in-memory sample data, so the design can be previewed in a browser.

### 🛣️ Roadmap

| Phase | What's coming |
|---|---|
| **4 — Daily-driver polish** | Ctrl+K command palette, multi-tab SQL scratchpad + restore, saved queries, CodeMirror 6 editor + schema autocomplete, query cancellation, streaming CSV/JSON/SQL export, **code generation** (Laravel Model / Go struct / TypeScript type from a table), **column stats** popover, **backup/dump** (no restore — deliberate), **query result chart**, settings + keyboard shortcuts |
| **v1.5** | SSH tunnel, CSV import, read-only ERD view, schema compare |

## Safety: read-only means read-only

A read-only profile is locked at **three layers**, so a production
database cannot be modified even if one layer has a bug:

1. **UI** — red banner, mutation buttons disabled.
2. **Backend** — the query service rejects non-SELECT statements.
3. **Database session** — SQLite files open with `mode=ro` +
   `PRAGMA query_only=ON`; PostgreSQL sessions start with
   `default_transaction_read_only=on`; every pooled MySQL connection
   runs `SET SESSION TRANSACTION READ ONLY` before it can be used.

Passwords live in the OS keyring — Windows Credential Manager / macOS
Keychain / Linux Secret Service — never in `app.db` or plaintext. If no
keyring is available (some Linux setups), the app falls back to an
AES-256-GCM encrypted file with a `0600` key file and shows a warning
in the Connections tab; that fallback is weaker than an OS keyring.
There is no cloud account and no telemetry; everything is local.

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
go test ./...                       # Go unit tests
DBQB_LIVE_PG=1 DBQB_LIVE_MYSQL=1 go test ./internal/... -run Live -v
                                    # live-server tests (throwaway dbqb_test DB)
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
   ├── internal/drivers   Dialect interface + SQLite/MySQL/PostgreSQL
   ├── internal/secrets   OS keyring passwords (+ encrypted-file fallback)
   ├── internal/schema    Lazy introspection + per-session cache
   ├── internal/query     Grid query builder, SQL runner, typed cells
   ├── internal/mutate    Structured changes -> preview/apply (transaction)
   ├── internal/storage   app.db: profiles, history, audit log, settings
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
- `go test ./...` — 51 unit tests pass (33 Phase 1+2 + 18 Phase 3:
  mutation plan goldens per dialect, masked previews, PK-less/read-only
  rejection, affected-row mismatch rollback, copy-as-INSERT escaping,
  statement analysis incl. WHERE-in-string/subquery, incoming FKs,
  BETWEEN filters, audit log + app.db v2→v3 migration)
- **Live servers**: integration tests (env-gated) pass against local
  **PostgreSQL 16.16** and **MariaDB 10.11** (MySQL-compatible; Oracle
  MySQL not yet exercised) — connect, introspection, grid, SQL runner,
  layer-3 read-only refusal, and Phase 3 mutations (insert + grouped
  update incl. no-op update + delete in one transaction, mismatch
  rollback, read-only rejection, incoming FKs)
- `npm run build` — TypeScript clean, Vite production build succeeds
- `go build` — the full app (including embedded frontend) links into a
  Linux binary; the `.deb` packaging script is exercised locally
  against that binary

**Not verified yet:** launching the actual Wails desktop window (no
display in the build VM), the Wails JS bridge at runtime
(`window.go.app.App` calls are typed against the Go method set and the
frontend falls back to a mock in a browser, but they have not run in a
live shell), the native file picker / drag-&-drop, a real OS keyring
(the build VM has no Secret Service, so the encrypted-file fallback is
what ran there), TLS handshakes against a TLS-enabled server, and
Windows/macOS packaged builds — those are produced by CI and need a
first real-machine check (WebView2 on Windows, Gatekeeper on macOS).
First `wails dev` run on a real machine is the check for all of these.

## License

No license yet — license TBD. All rights reserved until a license file
is added.
