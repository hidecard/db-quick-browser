# DB Quick-Browser

[![Build](https://github.com/hidecard/db-quick-browser/actions/workflows/build.yml/badge.svg)](https://github.com/hidecard/db-quick-browser/actions/workflows/build.yml)
![Go](https://img.shields.io/badge/Go-%E2%89%A51.26-00ADD8?logo=go&logoColor=white)
![Wails](https://img.shields.io/badge/Wails-v2-red)
![License](https://img.shields.io/badge/license-TBD-lightgrey)

A fast, safe-by-default **local database quick-browser** for SQLite,
MySQL and PostgreSQL — built with **Go + Wails v2** and a
**React + TypeScript** UI (English interface). Made for daily quick use: open a database,
browse tables, run a query, get out. Not a DBeaver clone.

> **Status: Phases 1–4 + v1.5 + Phase 6 + Phase 7 (Top 5) are done**
> (SQLite/MySQL/PostgreSQL, safe editing, daily-driver polish, SSH
> tunnel, CSV/Excel/JSON import, ERD, schema compare, EXPLAIN plans,
> JSON editor, fake-data generator, BYOK AI SQL assistant, table
> designer/DDL, restore from backup, index advisor, update check).
> Full design: [SPEC.md](SPEC.md) · Roadmap: [TODO.md](TODO.md) ·
> Interactive UI preview: [ui-preview.html](ui-preview.html)

<img src="build/appicon.png" alt="DB Quick-Browser icon" width="128">

## Features

### ✅ Phases 1–4 + v1.5 + Phase 6 + Phase 7 — done (SQLite, MySQL, PostgreSQL)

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
- **SQL runner** — CodeMirror 6 editor (per-driver SQL dialect,
  schema-aware table/column autocomplete), `Ctrl+Enter` to run all /
  selected / statement-under-cursor, dialect-safe multi-statement
  splitting (strings, comments, PG dollar-quoting), per-statement
  results with stop-on-error, **query cancellation**, telemetry
  (ms, rows returned/affected, statement kind), a configurable result
  cap with a truncated flag, and searchable history.
- **Multi-tab scratchpad** — query tabs bound to a connection profile,
  restored after restart (unsaved SQL is never lost), saved queries
  with search/pin, and a **Ctrl+K command palette** (fuzzy tables,
  columns, saved queries, recent tables, actions). Pin favorite tables
  in the sidebar; recent tables are one click away.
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
- **Export** — streaming CSV / JSON / SQL-INSERT to a file (current
  page, filtered-all, or a SELECT result) with progress + cancel;
  CSV formula-injection escaping, typed JSON, batched INSERTs with
  dialect literal escaping. Partial files are removed on cancel.
- **Code generation** — from any table: **Laravel Model** (fillable,
  casts, `belongsTo`/`hasMany` relations), **Go struct** (db/json
  tags, nullable pointers), **TypeScript interface**, with per-dialect
  type mapping. Copy-ready.
- **Column stats** — NULL %, distinct count, min/max, max length from
  the grid header (on-demand, cached, full-scan hint on huge tables).
- **Backup / dump** — one click: SQLite consistent copy
  (`VACUUM INTO`), MySQL `SHOW CREATE TABLE` + data, PostgreSQL
  reconstructed DDL + data + FKs; streaming with progress + cancel,
  timestamped filename. **No restore** (deliberate — run a dump through
  the SQL runner yourself if you must). PG dump fidelity limits are
  noted in the dump header.
- **Query result chart** — Grid/Chart toggle on numeric results,
  bar/line with X/Y pickers, hand-rolled SVG, PNG/SVG download.
- **Settings** — dark/light/system theme, default page size, query
  timeout, result cap, grid font size, confirm-before-delete
  (cannot be disabled for prod profiles).
- **SSH tunnel** — MySQL/PostgreSQL through a bastion host (key file or
  password auth, password in the OS keyring), host-key verification
  against `~/.ssh/known_hosts` (strict, or accept-new TOFU; a changed
  key is always rejected), tunnel lifecycle tied to the session.
  TLS-required MySQL still verifies against the real hostname.
  Passphrase-protected keys are not supported yet (clear error).
- **Import wizard (CSV / Excel / JSON)** — file pick, delimiter/BOM
  sniffing, header detection, type inference, preview, column mapping
  into an existing table or a newly created one, skip/abort conflict
  modes, progress + cancel, per-row error report; transactional
  (cancel/abort rolls back). Excel `.xlsx` import supports sheet
  selection; JSON import accepts an array of objects or JSON Lines
  (nested values become JSON text, `null` stays NULL).
- **Export** — CSV, Excel `.xlsx` (typed cells, bold frozen header),
  JSON array, JSON Lines (`.ndjson`) and SQL INSERT, streamed with
  progress + cancel and spreadsheet formula-injection escaping.
- **ERD view** — read-only foreign-key graph (SVG, layered layout,
  pan/zoom, search highlight, click a table to open its grid).
- **Schema compare** — diff two connections (tables/columns/indexes/
  FKs) with a migration-SQL **preview only** — it is never auto-applied.
- **EXPLAIN plan view** — 🔍 Explain in the SQL runner renders the
  plan as a tree with relative cost bars, row estimates, actual times
  (ANALYZE) and amber highlights on sequential/full table scans, plus
  a raw-output toggle. Per dialect: SQLite `EXPLAIN QUERY PLAN`,
  MySQL `EXPLAIN FORMAT=JSON` (tabular fallback), PostgreSQL
  `EXPLAIN (FORMAT JSON)`. The **Analyze toggle actually executes**
  the query, so it is SELECT-only; plain EXPLAIN never executes.
- **JSON column editor** — JSON/JSONB cells open a tree editor
  (expand/collapse, type badges, edit leaves, add/remove keys and
  array items) with a raw mode (format/minify, validation error +
  position) and a changed-paths diff summary. Applying goes through
  the same pending-changes → SQL-preview → transaction path as every
  other edit; nothing is written directly.
- **Fake data generator** — 🎲 Generate test rows for a table
  (1–100,000, seeded for reproducibility): per-column generators
  inferred from name/type (Myanmar names/cities, `09…` phones, email,
  money, dates, UUID, enum from existing values…), FK columns sample
  real parent keys, PK/auto-increment columns are skipped, preview
  first 10 rows, then one transaction with progress + cancel.
  Read-only profiles are rejected.
- **AI SQL assistant (BYOK, opt-in)** — ✨ Ask AI turns a question
  into one SQL statement + explanation via any OpenAI-compatible
  endpoint (OpenAI, or a local Ollama/LM Studio base URL). The API
  key lives only in the OS keyring/secret store. **Privacy: only
  schema metadata (table/column names + types) and your question are
  sent — never row data.** Generated SQL is shown in a preview card
  and is never auto-run; Run goes through the same
  destructive-statement guard as hand-written SQL.
- **Table designer / DDL editor** — 🛠 Designer creates tables
  (per-dialect column types, length/precision, nullable, literal
  defaults, PK/autoincrement, unique, foreign keys) and alters existing
  ones (add/drop/rename column, rename table, add/drop index, add FK).
  Structured backend generation only — the frontend never supplies raw
  DDL. Generated SQL is previewed before apply, destructive drops
  require typing the column/index name, read-only connections are
  rejected, everything is audit-logged, and unsupported alters (e.g.
  adding an FK to an existing SQLite table) are refused with a reason
  instead of silently rebuilding.
- **Restore from backup** — ↩ Restore previews a dump before anything
  runs (statement count, tables affected, destructive statements
  highlighted), then requires typing the target profile name (extra
  confirmation for production-labelled targets; read-only targets are
  refused). Supports app backups, generic mysqldump (incl. `DELIMITER`
  blocks), pg_dump plain format (incl. `COPY … FROM stdin`) and SQLite
  `.dump` / database-file backups. Progress + cancel, stop-on-error
  with an executed-count report, audit-logged. MySQL DDL implicitly
  commits, so a failed MySQL restore can be partially applied — the
  report says exactly how far it got.
- **Index advisor** — EXPLAIN results flag sequential/full scans and
  suggest an index from the filter/join/order columns, with an honest
  qualitative benefit (planner row estimate, no invented speedup).
  One click previews the `CREATE INDEX` through the designer path
  before applying. ⚡ Indexes per table lists existing indexes with
  usage stats where available (PostgreSQL `pg_stat_user_indexes`,
  MySQL performance_schema best-effort, SQLite honestly n/a),
  duplicate/redundant-prefix detection, and unindexed-FK suggestions.
- **Update check** — on startup at most once a day (can be disabled in
  Settings) plus a manual **Check for updates** in Settings → About.
  One unauthenticated request to the GitHub Releases API, no telemetry;
  shows a dismissible banner with a release/download link and never
  downloads or installs anything automatically. Offline/rate-limit
  failures are silent for automatic checks.
- **Accessibility** — focus-visible outlines, modal focus trap, grid
  arrow-key navigation, aria labels, reduced-motion support, toasts.
- **Browser mock** — outside Wails (`npm run dev`) the UI runs against
  in-memory sample data, so the design can be previewed in a browser.

### 🛣️ Roadmap

| Phase | What's coming |
|---|---|
| **Next candidates** | Passphrase SSH keys, Oracle MySQL + TLS live check, desktop-window verification |

## Keyboard shortcuts

| Keys | Action |
|---|---|
| `Ctrl+K` | Command palette (tables, columns, saved queries, actions) |
| `Ctrl+T` / `Ctrl+W` | New / close query tab |
| `Ctrl+Enter` | Run SQL (all / selected / statement under cursor) |
| `Ctrl+S` | Save current query |
| `Ctrl+Z` | Undo pending (unapplied) cell edits |
| `F5` | Refresh schema |
| `Esc` | Close top modal / drawer / palette |
| `?` | Shortcuts help |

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
./scripts/package-deb.sh build/bin/db-quick-browser 0.4.2 dist-artifacts
./scripts/package-dmg.sh build/bin/db-quick-browser.app 0.4.2 dist-artifacts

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
   ├── internal/export    Streaming CSV/JSON/SQL writers + literal escaping
   ├── internal/codegen   Laravel Model / Go struct / TypeScript generation
   ├── internal/backup    SQLite copy, MySQL/PG streaming SQL dump
   ├── internal/sshtunnel SSH tunnel + host-key verification
   ├── internal/csvimport CSV preview/inference/transactional import
   ├── internal/compare   ERD data + schema diff + migration preview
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
- `go test ./...` — all packages pass, 197 test runs incl. subtests (Phase 7 adds DDL generation per dialect + SQLite live apply, XLSX round-trip, JSON/NDJSON import/export, restore preview/destructive detection + SQLite restore round-trip, index-advisor suggestions, semver + mocked GitHub release API; Phase 6 adds EXPLAIN parsing, JSON validation, fake-data determinism/FK sampling, AI mock-provider privacy assertions) (v1.5 adds in-process SSH server tests, CSV import, ERD/compare; Phase 4 added: dialect-safe
  statement splitting, deterministic query/export cancellation, 10k-row
  streaming export in 3 formats + formula escaping + SQL round-trip,
  codegen goldens, column stats, SQLite backup round-trip incl.
  read-only, saved queries/history search/settings/tab persistence)
- **Live servers**: integration tests (env-gated) pass against local
  **PostgreSQL 16.16** and **MariaDB 10.11** (MySQL-compatible; Oracle
  MySQL not yet exercised) — connect, introspection, grid, SQL runner,
  layer-3 read-only refusal, and Phase 3 mutations (insert + grouped
  update incl. no-op update + delete in one transaction, mismatch
  rollback, read-only rejection, incoming FKs; Phase 4: live PG/MariaDB
  dumps content-checked, tab runner/export/stats/codegen on both)
- `npm run build` — TypeScript clean, Vite production build succeeds
- `go build` — the full app (including embedded frontend) links into a
  Linux binary; the `.deb` packaging script is exercised locally
  against that binary

**Not verified yet:** launching the actual Wails desktop window (no
display in the build VM), the Wails JS bridge at runtime
(`window.go.app.App` calls are typed against the Go method set and the
frontend falls back to a mock in a browser, but they have not run in a
live shell), the native file picker / drag-&-drop, native save dialogs and
progress-event delivery, editor rendering in WebView, a real OS keyring
(the build VM has no Secret Service, so the encrypted-file fallback is
what ran there), TLS handshakes against a TLS-enabled server, and
Windows/macOS packaged builds — those are produced by CI and need a
first real-machine check (WebView2 on Windows, Gatekeeper on macOS).
First `wails dev` run on a real machine is the check for all of these.

## License

No license yet — license TBD. All rights reserved until a license file
is added.
