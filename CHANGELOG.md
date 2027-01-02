# Changelog

All notable changes to Database Engineering Studio (formerly DB Quick-Browser) are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

Release dates below are the dates of the corresponding `v*` git tags
(verified with `git tag -l --format='%(refname:short) %(creatordate:iso)'`).
Summaries are taken from the tag messages and the commit history between
tags; nothing is listed that did not ship in that range.

## [Unreleased]

## [1.1.6] - 2027-01-02

### Security

- CI live-test database passwords are no longer hardcoded in
  the workflow, `docker-compose.test.yml` or the Go live tests
  (SonarCloud hardcoded-credential findings): they come from
  five repository secrets / environment variables
  (`DBQB_TEST_*_PASSWORD`, see SECURITY.md). The owner created
  the five secrets before this change reached `main`; without
  them the live-test jobs fail at container start.

### Changed

- Dependencies: parquet-go 0.34.2, Wails 2.17.8 (CI Wails CLI
  pin synced to the library version; it lagged at 2.17.2).
- Docs: website/demo marked live on GitHub Pages (since
  v1.1.1) instead of "pending Pages enable" (README EN/MY,
  packaging docs EN/MY, website README, `pages.yml` comment);
  Scoop-live / Winget PR #517777 state kept in README EN/MY;
  owner name updated to Arkar Yan in current docs and package
  metadata.

## [1.1.5] - 2026-12-27

### Changed

- Dependency updates: Go pgx 5.14.1, parquet-go 0.34.1, Wails 2.17.4,
  go-keyring 0.2.9, x/crypto 0.62.0; frontend in-range updates
  (CodeMirror view, Vite, TypeScript, React types, plugin-react).
- Accessibility: filter builder and cell editor controls now carry
  aria-labels for screen readers.
- Tests: added unit tests for schema cache/whitelist, SSH validation
  rules and version format (previously untested packages).

## [1.1.4] - 2026-12-27

### Changed

- Clear UI declutter: removed the 9-item top menu bar and long title
  (actions stay in Ctrl K, Tools and More), sidebar 10 items to 6
  (Compare / Migrations / Performance / Backup moved to Tools),
  removed Dashboard system/stats cards and quick-action row, bottom
  panel hidden until opened, trimmed connection-card and grid/SQL
  toolbar clutter, de-duplicated Tools cards. No feature removed.

## [1.1.3] - 2026-12-23

### Changed

- Workbench-style clarity: Navigator schema tree on the left, grouped SQL
  editor toolbar (Connection / Execute), labelled Result Grid, and
  connection cards with one primary Open action plus a More menu.

## [1.1.2] - 2026-12-22

### Changed

- UI clarity pass: shared loading (spinner/skeleton), empty (icon + next-step
  CTA) and error (alert + retry) states across screens; busy buttons show a
  spinner and block double-clicks; reduced-motion respected.

## [1.1.1] - 2026-12-17

### Changed

- Internal refactor: split the 3,611-line `App.tsx` monolith into
  domain components (`AppHeader`, `ConnectionSidebar`, `HomeConnections`,
  `StudioTabs`, `GridView`, `WorkspaceViews`, `ConnectionForm`,
  `AppOverlays`, …), hooks (`useKeyboardShortcuts`, `useConnectionForm`)
  and lib helpers (`profile`, `studioMenus`). `App.tsx` is now the
  1,252-line state/controller shell. UI and behaviour unchanged.

### Added

- Project website and in-browser SQLite demo are live on GitHub Pages
  (https://hidecard.github.io/db-quick-browser/ and `demo/`).
- Repository About description, website link and 20 topics updated for
  Database Engineering Studio.

## [1.1.0] - 2026-12-17

### Changed

- Simpler UI (fewer buttons): one blue primary action per screen, main
  actions carry words, secondary/advanced actions grouped under a
  **More** menu, destructive actions inside More (red, confirm intact).
  Sidebar is now 3 groups / 10 items (Work, Engineering, More);
  Connections, Projects, Query Builder, Data Engineering, Testing and
  Activity live in Tools and Ctrl K. Touch targets are at least 44px.
  No feature was removed.

### Fixed

- Dashboard connection cards no longer clip off-screen at 390px
  (grid `minmax(0,1fr)`); SQL Run kbd hint no longer truncates.
- Packaging manifests install the renamed
  `database-engineering-studio` binary/app (AUR, Flatpak,
  Homebrew cask, Scoop) instead of the pre-rename name.

### Added

- **Audit Export & Compliance — first Professional feature**
  (`audit-export`, source-available in `pro/` under `pro/LICENSE`,
  not MIT): audit entries are now hash-chained with the OS actor
  recorded (schema v17; older entries are honestly reported as
  pre-chain), and Activity History gains a Compliance Export panel.
  Community (free, no licence): audit log viewing plus export
  status/preview counts. Professional licence unlocks hash-chain
  verification, filtered compliance export (HTML + CSV + JSON +
  manifest with per-file hashes; secrets always redacted, SQL
  literals optionally), scheduled daily/weekly exports with
  retention, and `dbes audit export|verify`. Settings > Edition &
  Licence names the feature and points to Activity History. Price,
  production signing key and private-repo decisions are still open
  (`docs/EDITIONS.md` §8–§9, including self-generated-key trial
  steps) — nothing is on sale yet.

- Open-core foundation (Phase 15, Smith chose open-core
  2026-12-17): edition/feature registry (`internal/edition`),
  offline Ed25519 licence verification (`internal/license`),
  Settings > Edition & Licence status/import, and the offline
  `tools/licensegen` keygen/sign tool. Everything in v1.0.0 stays
  free MIT forever — no existing feature is gated; a licence only
  ever unlocks future Professional modules, and an invalid/expired
  licence falls back to Community. `docs/EDITIONS.md` records the
  decided direction, pricing/channel options and remaining
  decisions.

### Changed

- Documentation audit after v1.0.0: README / User Guide / CLI /
  website / real-machine checklist now consistently use the
  Database Engineering Studio name and the `dbes` CLI (`dbqb`
  deprecated alias), correct `database-engineering-studio_*` /
  `dbes_*` release-asset names, and state the phase status
  (Phases 1–13 done; Phase 14 skipped for now; Phase 15 pending
  an editions decision). No code or behaviour change.

## [1.0.0] - 2026-12-17

### Added

- **Database Engineering Studio — Phase 9 (Data Engineering) and
  Phase 10 (Testing Studio)** — the final in-scope phases; the two
  placeholder hubs are replaced by real studios and no placeholder
  screens remain. **Pipelines** (app.db v16): source = connection
  table or CSV/JSON/Parquet/SQL-dump file (dump INSERT rows parsed
  as data, never executed), target = connection table or CSV/JSON
  file; column mapping with Data Studio transform chains, target
  types + dialect type-mapping table, data cleaning (trim/collapse/
  NULL-fill/duplicate removal), validation rules (required/unique/
  regex/range/length/enum/type, skip-or-fail), dry-run preview
  (sample, counts, per-row errors, parameterised INSERT preview),
  confirm-gated batched runs (transaction per batch, progress,
  pause-between-batches, cancel), execution history with per-batch
  error reports and explicit failed-batch retry (writes are never
  auto-retried), read-only target refused, audit-logged, project
  `pipelines/*.json` export/import. **Testing Studio** (app.db v16):
  saved suites with schema, constraint/FK, duplicate, null and
  integrity checks, custom SQL assertions (single read-only SELECT
  enforced by the classifier — anything else refused, never
  executed), migration tests on scratch in-memory SQLite, seed
  profiles (deterministic fake data with Myanmar names, preview +
  confirm insert, read-only refused), pass/fail/skip/error reports
  with durations, HTML/JSON report export, project `tests/*.json`
  export/import, and CI wiring: `dbes test run --suite
  tests/suite.json [--report report.html] [--json]` (exit 1 on
  failure/error). Phase 14 (Team Collaboration) stays a later
  phase and Phase 15 (Licensing & Distribution) stays pending
  Smith's editions decision — both noted honestly, neither built.

- **Database Engineering Studio — Phase 13 (CLI & Automation).**
  The `dbes` command set (`dbqb` alias kept, identical commands):
  `connection list|test`, `schema inspect|diff` (with CI
  `--fail-on-diff`), `migration generate|status|validate`
  (generate writes checksummed up/down files; apply stays
  desktop-only behind typed confirm), `data export`,
  `backup create|verify` (gzip + AES-256-GCM encryption with the
  passphrase read from a named environment variable — never argv,
  never printed, never stored; manifest sidecar + shared
  catalogue; verify runs checksum/integrity and an optional
  restore test), and `test run` (read-only SQL assertions from a
  JSON file, or basic data-quality tests per table). Uniform
  `--json` on the Studio commands (plus `profiles list`/`ping`),
  non-interactive explicit `--yes` confirm guards (overwrites
  refuse with exit 3), and the documented exit-code contract
  0 success / 1 failure (incl. verify/test/validate failure) /
  2 usage / 3 guard refusal — tested, with CI examples in
  `docs/CLI.md` (English + Myanmar).

- **Database Engineering Studio — Phase 12 (Projects).**
  Git-friendly project folders: `project.json` (name, description,
  dev/staging/prod environment profiles mapped to connection
  *references* by profile name — secret-shaped fields are rejected
  on load and save, and a test proves a saved profile's password
  appears nowhere in the folder), `database/{schema,migrations,
  seeds}`, `queries/`, `diagrams/`, `pipelines/`, `tests/` layout
  with `.gitkeep`s and a README. Create/open, config editing,
  artifact export (connected schema snapshot, saved migrations as
  versioned up/down files with checksums, saved queries, ERD
  diagrams — metadata/SQL only, no row data), read-only git status
  (branch, dirty files, ahead/behind with honest unknown when no
  upstream, last commit; the app never commits without user
  action), recent projects (app.db v15) on the Dashboard and
  Projects screen, and the dashboard Open Project action wired to
  the real screen. Screenshots at 1280/390 light/dark and axe 0
  (browser mock).

- **Database Engineering Studio — Phase 11 (Backup & Restore).**
  Backup catalogue/history (app.db v14) with manifest sidecars
  (tables, row counts, SHA-256 of file and plain dump): full backup
  (SQLite consistent file copy; MySQL/PostgreSQL/Oracle SQL dumps
  with stated fidelity limits) and single-table SQL dumps, gzip
  compression, AES-256-GCM passphrase encryption (Argon2id key
  derivation, chunked streaming; the passphrase is never stored
  anywhere, so scheduled jobs compress but cannot encrypt — stated
  in the UI), checksum + integrity verification, restore test into
  a scratch SQLite database comparing tables/row counts to the
  manifest (server-driver dumps: checksum + parse only, restore
  test honestly reported not-run), manifest comparison, restore
  preview, typed-confirm restore into the session (read-only
  refused), restore to a new SQLite database file, scheduled
  backup jobs (app-open scheduler, no daemon claim) with retention
  policies (keep newest N or younger than D days, preview before
  typed-confirm apply), and audit entries for
  backup/verify/restore/delete/retention. A backup starts
  UNVERIFIED and is only labelled verified after verification
  passes. Screenshots at 1280/390 light/dark and axe 0 on the
  Backup studio (browser mock).

- **Database Engineering Studio — Phases 7+8 (Data Studio +
  Performance Analyzer).** Data Studio: multi-column sorting
  (Shift+click, asc/desc/remove, key numbers), column
  reorder/resize/pin persisted per table, bulk row editing staged
  as pending changes through the existing SQL preview → confirm →
  transaction → affected-row verification path, Parquet
  import-to-table and Parquet export (pure-Go parquet-go already
  vendored — no CGO, no new dependency; integer/double/boolean
  typed, decimal/date/JSON exact text, nested/repeated labelled
  as JSON text), per-column import transforms
  (trim/case/title/collapse-space/null-if/default/replace/
  prefix/suffix/date/round/abs), duplicate-row removal (first
  wins, optional key columns), and a dry-run import plan preview
  for CSV/XLSX/JSON/Parquet (valid counts, row errors,
  transformed sample, nothing written; SQL dumps keep the restore
  statement preview). Performance Analyzer: evidence-ranked
  bottlenecks (running/slow queries, cache, connection pressure,
  deadlocks, oversized/index-heavy tables, weak health
  categories), local query execution-time stats (count/avg/p95/
  slowest/errors), explain box with plan tree + relative cost
  bars + sequential/full-scan detection and plan bottlenecks,
  table/index sizes (index share per driver catalog), per-table
  index drill-down (usage scans incl. SQL Server
  dm_db_index_usage_stats, unused/duplicate flags), and an honest
  per-driver capability list (SQLite: no index usage/plan costs;
  SQL Server: plan XML not parsed; Oracle: cache/slow stats not
  collected, index monitoring not read; NoSQL: n/a).
  Recommendations only — suggested index SQL is copy-only and is
  never executed automatically. New `internal/datastudio`
  transforms/dedupe and `internal/perfstats` analysis with tests;
  screenshots at 1280/390 light/dark and axe 0 on Data +
  Performance (browser mock).

- **Database Engineering Studio — Phases 5+6 (Schema Comparison +
  Migration Studio).** Comparison studio in the Migration Studio
  tab: source (desired) vs target across two connections,
  connection vs snapshot, or snapshot vs snapshot, with Dev vs
  Prod / Local vs Remote / Snapshot A vs B presets and environment
  pills; visual diff tree (+/−/~) over tables, columns
  (type/null/default), indexes, foreign keys, primary keys, view
  definitions and routine inventory where introspectable (routine
  bodies and check constraints are not — stated in the UI);
  change-type filter, per-change ignore, saved comparisons, HTML
  report export (PDF via print). Migration Studio workflow:
  compare → review → generate → preview up/down → validate →
  checkpoint (schema snapshot; SQLite file backup where
  applicable) → typed confirm (target profile name, production
  included) → execute → verify by re-diff → history. Versioned
  migrations in app.db (storage schema v13) with SHA-256 checksum
  (tampered records refused), duplicate prevention (version and
  same-checksum-per-target), dependency ordering, destructive
  warnings (drops, type narrowing), honest manual/irreversible
  marking (SQLite column alters, routine bodies, FK names),
  export to versioned up/down files + checksum manifest, rollback
  where a down exists, driver DDL-transaction support matrix in
  the UI (PostgreSQL/SQLite transactional, MySQL/Oracle implicit
  commit, SQL Server partial), read-only targets refused by the
  backend, execution logs, failed-run recovery guidance/state,
  and audit entries for every step. New `internal/migrations`
  package reuses the compare engine; execute/verify/rollback and
  failure recovery are tested on real SQLite (live
  PostgreSQL/MySQL tests gated on `DBQB_LIVE_PG`/`DBQB_LIVE_MYSQL`).
- **Database Engineering Studio — Phase 4 (Schema Designer).** Visual
  canvas (React Flow `@xyflow/react`, lazy-loaded chunk ~220 kB /
  ~70 kB gzip, main bundle unchanged; 60-table spike evidence in
  `docs/STUDIO_SPEC.md` §7.2) replacing the read-only ERD view:
  reverse-engineer the connected schema into a draft diagram, drag
  tables, create/edit/delete tables and columns, 1-1 / 1-N / M-N
  (junction) relationships, PK/FK/unique/index visualization,
  zoom/fit/auto-layout/grid-snap/minimap/multi-select, undo/redo,
  search highlight, keyboard alternatives for drag actions, and
  PNG/SVG/PDF (via print) export. Draft-only editing: draft bar +
  change list, Preview SQL with validation (orphan FK, type
  mismatch, missing PK, unsupported existing-column alters refused
  with a reason), typed `DROP` confirm for destructive changes,
  apply in one transaction where the dialect supports transactional
  DDL (MySQL/Oracle sequential with honest partial reporting),
  read-only connections cannot apply, audit-logged, optional
  pre-apply schema snapshot checkpoint. Diagrams save/load per
  connection in app.db (storage schema v12); diagram → SQL generation
  per dialect; schema version history via existing snapshots. New
  `internal/designer` package reuses the structured `internal/ddl`
  path (plus a new `drop_table` action); the frontend never sends
  SQL text.
- **Database Engineering Studio — Phase 2 (Connection & Explorer).**
  Connection favourites (persisted in `app.db`, star on cards/dashboard,
  favourites-first sorting, group/favourites/search filters in
  Connections and the sidebar), duplicate connection (password copied
  inside the keyring under a fresh reference, never shown), last
  connection-test/connect outcome tracked per profile (dashboard failed
  count is real data now), live connection-pool status from
  `database/sql` stats with honest n/a when disconnected, explicit
  reconnect, and connect/query timeouts shown on cards/inspector.
  Database Explorer tree (connection → database/schema → Tables /
  Views / Functions / Procedures / Triggers → columns) with lazy
  routine/column loading, object filter, capped rendering for large
  schemas, pinned/recent sections, and context menus (open data, new
  query, ER diagram, compare, copy name, properties). Routine
  introspection is an honest per-driver subset (PostgreSQL/MySQL/SQL
  Server/Oracle catalogs; SQLite triggers only, stated in the UI).
  Inspector shows pool status, timeouts, reconnect, and object
  properties (columns/types/PK/FK/indexes, row estimate, size where
  the driver catalog reports it, else n/a). App storage schema v11
  (favourite + last-test columns; migration keeps existing profiles).
- **Database Engineering Studio — Phase 3 (SQL Studio).** Query tabs
  show their bound connection with READ-ONLY badge and environment;
  switching tabs never retargets a tab and execution uses the tab's
  bound connection only (rebinding is blocked while a transaction is
  open). Bound parameters: `:name` / `?` placeholders prompt for
  values (text/number/bool/date/NULL) and bind as driver arguments —
  never interpolated into SQL text, history or the audit log
  (parameterized presets included; escaped-literal rendering remains
  review/insert-only). Explicit per-tab transaction controls
  (Begin/Commit/Rollback pinned to the tab's connection, visible
  state, driver DDL honesty matrix, auto-rollback on tab close /
  disconnect / reconnect, read-only connections refused in UI and
  backend). Per-tab timeout override (capped by the profile timeout),
  editor folding + find/replace + comment toggle + function
  autocomplete, and a result grid with sort/filter/pagination/column
  visibility/copy cell+row (editing stays in Data Studio's structured
  preview flow). SQL-runner mutations and transaction begin/commit/
  rollback are audit-logged with placeholders only. Explain/plan
  visualisation, history/bookmarks/snippets/templates, formatter/
  linter and schema autocomplete carry over wired in the new shell.
  Version stays 0.11.0; no tag/release.

### Changed

- **Database Engineering Studio — Phase 1 (rename B + IDE shell +
  dashboard).** Product renamed from DB Quick-Browser (tagline:
  "Design. Query. Compare. Engineer."); app/binary name is now
  `database-engineering-studio`, CLI is `dbes` with `dbqb` kept as a
  deprecated alias for one release cycle; repository name and the
  `app.db` data directory are unchanged, so existing profiles/secrets
  keep working. New 5-area IDE shell: menu bar
  (File/Edit/View/Database/Query/Schema/Tools/Window/Help, all wired to
  existing actions), 13-studio sidebar (Overview, Connections,
  Projects, SQL Studio, Schema Designer, Query Builder, Migration
  Studio, Data Studio, Performance, Data Engineering, Testing, Backup
  & Restore, Activity History), VS Code-style workspace tabs
  (close/reorder/middle-click/Ctrl+Tab), right inspector, bottom panel
  (Results/Messages/Logs/History, Ctrl+J), status bar with environment
  pill and version. Overview is now a real-data dashboard (connection
  and database overviews, recent connections/activity, quick actions,
  system info, honest "—" for Phase 2 favourites/failed-test tracking).
  Studio Dark/Light design tokens (spec `docs/STUDIO_SPEC.md` §3); the
  other five themes and plugin themes are kept. Projects is an honest
  Phase 12 placeholder; Migration/Data Engineering/Testing/Backup hubs
  link today's working tools and label later-phase parts. No engine
  feature was removed or rewritten; the safety model (3-layer
  read-only, draft → preview → confirm, audit, keyring secrets,
  schema-only AI) is unchanged. Version stays 0.11.0 until the next
  release is cut.

- `scripts/update-packaging.sh` now replaces already-filled
  version/hash values (not just placeholders), reads the release
  `SHA256SUMS` asset instead of the GitHub API, and is idempotent;
  verified against the real v0.11.0 hashes (no diff) and simulated
  0.12.0 → 0.13.0 bumps.
- CI/toolchain updates: actions/setup-go, setup-node and
  upload-artifact/download-artifact v7,
  softprops/action-gh-release v3, TypeScript 7.

## [0.11.0] - 2026-12-16

### Changed

- **UX refresh** — grouped left rail (Start / Browse / Query / Design / Tools /
  Settings) replaces the eight top tabs; Home connection cards with
  LOCAL/STAGING/PROD read-only pills; prominent top search (Ctrl+K) and global
  search entry (Ctrl+Shift+F); Tools hub cards; Export is the grid primary
  action; pending changes use one clear "Preview SQL & save" action; SQL
  Run button shows the Ctrl+Enter hint; Settings theme segmented control.
  No feature was removed — every screen is reachable from the rail, Tools
  hub, or command palette.

## [0.10.0] - 2026-12-13

### Added

- **Declarative plugin system** — JSON-manifest plugins in
  `plugins/` next to `app.db`, managed in Settings → Plugins
  (install from folder/.zip, enable/disable persisted in
  `plugins/state.json`, remove, open folder; invalid manifests
  listed with their error). Three types, **no code execution, no
  network, no file access beyond the manifest**: **exporter**
  (header/row/footer templates with `{{col:name}}`/`{{#each}}`
  placeholders and per-format escaping — XML/HTML/Markdown/SQL/
  JSON variants, in the export dialog), **faker** (locale word
  lists + bounded pattern DSL instead of regex, in the fake-data
  locale picker; built-in stays Myanmar `my-MM`), **theme**
  (allowlisted colour tokens over the dark/light base, in the
  theme picker). Validation: unknown fields/placeholders/tokens
  rejected, size caps (manifest 256 KiB, templates 32 KiB), plain
  colours only, zip-slip/symlink/entry/size checks before install,
  only `manifest.json` copied, install-over-existing refused.
  Disabled plugins disappear from export/fake-data/themes.
  Samples in `examples/plugins/` (XML + Markdown exporters, Thai
  faker th-TH, Midnight Teal theme); format + security boundary in
  `docs/PLUGINS.md` / `docs/PLUGINS.my.md`.
- **Oracle driver** — fifth SQL dialect via pure-Go `go-ora`
  (no Oracle client, no CGO): `ALL_*` introspection (tables/views,
  columns, PKs, indexes, FKs), `"ident"` quoting, `:N` binds,
  OFFSET/FETCH paging, DDL designer (identity columns, honest
  refusals for `ON UPDATE`/`SET DEFAULT`), CSV import, SQL export
  (single-row INSERTs, `TIMESTAMP`/`HEXTORAW` literals), EXPLAIN
  PLAN + `DBMS_XPLAN`, reconstructed backup, performance/users
  viewers, `oracle://` URL paste (`?sid=`, `?schema=`, `?wallet=`),
  SSH tunnel. Service name in the Database field (`sid:<SID>` for
  SID), owner defaults to the login user. Read-only profiles pin
  one connection under `SET TRANSACTION READ ONLY`; TLS `required`
  is TCPS + wallet directory, `preferred` connects plain (no
  fallback in the driver — stated in the UI). CI live matrix gains
  Oracle Free 23ai (`gvenzl/oracle-free:23-slim-faststart`).
- **Read-replica routing** — a profile can link same-driver replica
  profiles (app.db schema v10). Grid/search/SELECT/EXPLAIN/global
  search/exports run on the first reachable replica (forced
  read-only, no chaining); writes/DDL/import/restore/backup stay on
  the primary. Header badge + per-result pills show where a query
  ran; an unreachable or dying replica falls back to the primary
  with a notice (SQL errors never retried; a mid-export failure
  removes the partial file). CLI stays primary-only.
- **Cross-database reads** (Explore) — attach extra SQLite files
  to a SQLite session (always read-only) for schema-qualified
  browsing and SELECT-only cross queries, plus a federated
  in-memory hash join between a table/SELECT from two profiles
  (inner/left, NULL keys never match, numeric keys compare by
  value, per-side cap default 10,000 / max 50,000 with an honest
  over-cap error, progress + cancel, CSV/JSON export).

- **Product website + WASM web demo** (`website/`, static
  HTML/CSS/JS, no build step) — landing hero, features by area,
  supported-databases table with honest limits, screenshots/GIFs
  reused from `docs/images`, per-OS downloads (latest-release
  fallback, upgraded to direct asset links via the GitHub API),
  security section (3-layer read-only model, honestly unsigned,
  SBOM + `SHA256SUMS`), docs links EN+MY, FAQ, and an EN/မြန်မာ
  switcher for the whole site; responsive dark theme matching the
  app, SVG icons. `website/demo/` is a clearly-labelled demo
  subset: SQLite via sql.js 1.10.3 (cdnjs, pinned + SRI, fallback
  message if the CDN is blocked) over an in-memory
  Myanmar-flavoured sample shop database, with a table browser,
  SQL runner (SELECT/WITH + safe INSERT/UPDATE/DELETE, DDL/PRAGMA/
  ATTACH refused) and reset; not part of the desktop bundle.
  `.github/workflows/pages.yml` deploys `website/` to GitHub Pages
  on pushes touching `website/**` + `workflow_dispatch` — pending
  the one-time owner step Settings → Pages → Source = GitHub
  Actions (docs/PACKAGING.md §8), so the site is not claimed live
  until that is enabled and a deploy run succeeds.

## [0.9.0] - 2026-12-13

### Added

- **Schema snapshot / versioning** (Compare tab) — capture a
  profile's schema as a named, timestamped snapshot in app.db with
  a SHA-256 hash of the canonical schema (metadata only, never row
  data; read-only sessions can capture; newest 100 per profile,
  "no schema change" captures marked in the history timeline).
  Diff any two snapshots (A = desired, B = target) with the same
  engine as live schema compare, or generate a migration preview
  between them (plain SQL / Laravel / Goose / golang-migrate,
  never auto-applied) — offline. Export/import snapshots as JSON
  (file or paste); the hash is recomputed on import.
- **Advanced query workspace** (SQL Runner) — each run keeps its
  own result tab (capped at 10 per query tab); presets with
  bookmarks, tags/filtering and templates (plus built-ins);
  parameterized presets (`:name` placeholders prompted, rendered
  as escaped literals, previewed before running through the
  normal guard; values never stored); plan comparison (two plain
  EXPLAINs side by side, only-in-A/B/changed highlights, root-cost
  delta); execution timeline chart from local history
  (avg/p95/max).

- **Database compatibility matrix (CI)** — the full live suite
  still runs on the primary versions (PostgreSQL 16, MariaDB
  10.11, Redis 7, MongoDB 8, SQL Server 2022), and a new parallel
  `live-matrix` job runs the core live subset (introspection /
  grid / runner / read-only, safe editing, EXPLAIN,
  monitoring/health catalog queries; Redis/MongoDB browser + CLI;
  SQL Server dialect + app) on PostgreSQL 14/15/16/17, real
  MySQL 8.0, MariaDB 10.11/11.4, Redis 7, MongoDB 7/8 and
  SQL Server 2019/2022. `docker-compose.test.yml` mirrors the
  matrix under the `matrix` profile.
- **Monitoring + health** (Explore → Performance) — currently
  running queries with a configurable long-query warning
  threshold (default 30s, Settings → Monitoring; read-only, never
  kills queries), this app's connection-pool status plus the
  server connection limit where exposed, a best-effort deadlock
  counter (honest n/a where unavailable), database/table **size
  history** snapshots in app.db (on dashboard view, throttled to
  10 minutes, and scheduled for connected sessions while the app
  is open) with growth charts, and a transparent **health score**
  (connection / index / data quality / slow queries / size
  growth) computed only from real measurements, with evidence and
  the exact formula shown in the UI.

### Fixed

- **CI govulncheck / staticcheck** (pre-existing failures on the
  Group A/B heads; both tools were clean locally). Root causes,
  reproduced locally: (1) setup-go with `go-version-file` installs
  exactly go.mod's `go 1.26.0`, whose stdlib has reachable
  vulnerabilities (GO-2026-7049/7051/7052, fixed in 1.26.12) —
  workflows now pin the 1.26 minor with `check-latest`, so CI and
  shipped binaries use the newest patched 1.26.x; (2)
  `frontend/dist` is gitignored build output but `main.go` embeds
  it, so staticcheck type-checking `./...` on a clean checkout
  failed with "pattern all:frontend/dist: no matching files
  found" — security/CodeQL jobs now create a placeholder
  `dist/.gitkeep` (root package still fully analysed; scans not
  weakened).

### Security

- Hardening batch (Group A): dependency upgrades from
  `govulncheck` findings, CodeQL/Dependabot/secret-scan/
  staticcheck/gosec CI, release SBOM + `SHA256SUMS`, and
  security regression tests (identifier quoting, classification
  and multi-statement bypasses, secret redaction, read-only
  attempts, reconnect-never-retries-writes). The single-statement
  runner now rejects multi-statement batches, and the classifier
  no longer treats PRAGMA writers, `EXPLAIN ANALYZE` mutations,
  CTE-wrapped MERGE or nested-comment-hidden mutations as SELECT.
- Docs: real-machine checklist and SELECT-only account guidance
  (EN + MY), especially for SQL Server.

## [0.8.0] - 2026-12-12

### Added

- **Passphrase-protected SSH keys** — choosing an encrypted private key
  in the connection form reveals an SSH key passphrase field. The
  passphrase is stored only in the OS keyring (or the encrypted-file
  fallback), is never returned to the UI, and can be removed with
  **Clear passphrase**. Unencrypted keys show no extra field.
- **Inline FK hover preview** — hovering or focusing a foreign-key cell
  in the data grid (or in the row-detail drawer) shows a parent-row
  popover from one cached single-row fetch; `Esc` closes it and the
  arrow still jumps to the parent table.
- **Visual Query Builder** — a Builder tab where tables are added to a
  canvas, columns ticked, joins suggested from foreign keys, and
  WHERE / GROUP BY / HAVING / ORDER BY / LIMIT built from controls.
  Generated SQL is shown live (dialect-correct quoting) and can be run
  read-only, opened in the SQL Runner, copied, or saved.
- **Query-result diff** — compare two SELECT results by key columns:
  added (source only), removed (target only) and changed cells
  (target → source), with CSV/JSON export. Entry points in Power,
  Explore and the SQL Runner (**Diff results**).
- **`dbqb` Redis/MongoDB read-only CLI** — `dbqb redis get|scan|export`
  and `dbqb mongo find|export` with `--limit`, `--pattern` (Redis) and
  `--filter` extended JSON (MongoDB). There is deliberately no
  set/delete/insert/update verb, so read-only profiles work and
  nothing mutates. Truncation is always reported.
- **Packaging drafts + changelog** — Homebrew tap (cask + `dbqb`
  formula), Scoop, Winget, AUR and Flatpak manifests under
  `packaging/`, an `scripts/update-packaging.sh` filler, owner steps in
  [docs/PACKAGING.md](docs/PACKAGING.md), and this changelog. Nothing
  has been submitted to any package registry yet.
- **Demo GIFs** — short SQL-preview → confirm and anonymize flows in
  `docs/images/` (sample data from the UI preview).

## [0.7.2] - 2026-12-12

### Added

- Complete bilingual documentation: README and user guide in English
  and Myanmar (`README.my.md`, `docs/USER_GUIDE.md`,
  `docs/USER_GUIDE.my.md`, `docs/README.md` index, preview
  screenshots).
- MIT License.

### Changed

- All emoji UI icons replaced with an inline SVG icon set.

## [0.7.1] - 2026-12-12

### Added

- Accessibility pass: keyboard-only path (skip link, arrow-key tabs /
  grid / menus, focus-trapped dialogs with focus return), ARIA roles
  and labels, contrast fixes in all themes,
  `prefers-reduced-motion` / `prefers-reduced-contrast` /
  forced-colors support.
- Error recovery: connection-loss classification with backoff,
  reconnect banner + auto-reconnect (session/SSH/read-only re-applied,
  30s heartbeat), writes never auto-retried, extended session restore,
  `app.db` integrity check with rotating backups and corruption
  restore.
- Live tests for Phase 7–9 against real PostgreSQL 16 (+ PostGIS /
  pgvector), MariaDB 10.11, Redis 7 and MongoDB 8, plus a CI live-test
  job including SQL Server 2022.

### Changed

- Performance: streamed filtered exports, single-scan global search,
  reduced diff allocations.
- Size: `go-redis` replaced by a minimal RESP2 client (−10 MiB),
  stripped/trimpath release builds, frontend vendor-chunk splitting.

## [0.7.0] - 2026-12-12

### Added

- **Explore tab** (13 sections): global search (`Ctrl+Shift+F`), data
  quality report, schema documentation (Markdown/HTML), SQL notebooks
  (`.dbqnb`), SQL formatter + linter, offline geo map, pgvector
  similarity, saved-query Git sync, Redis and MongoDB browsers,
  Parquet/CSV/JSON data-file query mode, performance dashboard, and
  users & grants viewer.
- **SQL Server dialect** — grid/SQL/editing/designer via the SQL
  dialect (`[ident]` quoting, `@pN` placeholders, OFFSET/FETCH paging,
  `sys.*` introspection, default schema `dbo`, SSH tunnel).
- **`dbqb` CLI companion** — pure-Go command line sharing the desktop
  profiles, keyring secrets and safety guards: `profiles list`,
  `ping`, `query`, `export`, `schema-doc`, `diff`, `search`,
  `quality`, `version`/`help` (Redis/MongoDB profiles: `ping` only in
  this release).
- First-run 3-step onboarding, decluttered toolbar/sidebar (rarely
  used actions under **More**), settings search, and frontend
  code-splitting.

## [0.6.0] - 2026-12-12

### Added

- **Power tools**: PK-based data diff with sync-SQL preview/apply,
  migration generator (plain SQL, Laravel, Goose, golang-migrate),
  anonymize copy with deterministic Myanmar-aware masking, scheduled
  export (while the app is open), query-history analytics, and ERD
  export (PNG/SVG/Copy SVG).
- Themes (Dracula, Nord, Solarized Dark/Light), Vim keybindings,
  column pin/freeze, row bookmarks, and connection groups with colors.

## [0.5.0] - 2026-12-12

### Added

- Table designer / DDL editor (create table, add/drop/rename column,
  rename table, add/drop index, add FK) with SQL preview and typed
  confirmation for drops.
- Excel (`.xlsx`) and JSON import/export through the existing import
  pipeline.
- Restore from backup (preview, typed profile-name confirmation,
  destructive highlighting; app dumps, mysqldump, pg_dump, SQLite).
- Index advisor (EXPLAIN scan suggestions, duplicate/redundant/unused
  index reporting where stats exist).
- Auto-update check against GitHub Releases (at most once a day,
  never auto-downloads or installs).

## [0.4.2] - 2026-12-12

### Changed

- Responsive UI/UX pass: drawer sidebar, sheet modals, sticky grid,
  larger touch targets; usable down to ~390px windows.

## [0.4.1] - 2026-12-12

### Changed

- UI/UX polish and a fully English interface.
- Removed leftover traffic-light window-dot styles.

## [0.4.0] - 2026-12-11

### Added

- EXPLAIN plan view (SQLite/MySQL/PostgreSQL, ANALYZE SELECT-only,
  seq/full-scan warnings, cost bars).
- JSON column editor (tree edit + raw format/minify/validate, diff
  summary) applying through the pending-changes preview path.
- Seeded fake-data generator (Myanmar names/cities, FK parent
  sampling, enum from existing values, preview, cap 100k).
- BYOK AI SQL assistant (OpenAI-compatible incl. local Ollama/LM
  Studio; key in keyring only; schema metadata + question sent, never
  row data; preview only, never auto-run).

## [0.3.0] - 2026-12-11

### Added

- SSH tunnel for MySQL/PostgreSQL (key/password auth,
  `known_hosts` strict/accept-new verification). Passphrase-protected
  keys were not supported in this release (added in 0.8.0 above).
- CSV import wizard (preview, mapping, create/existing table,
  skip/abort, progress).
- Read-only ERD view (SVG FK graph, pan/zoom, search).
- Schema compare with migration-SQL preview.
- Accessibility/quality pass.

## [0.2.0] - 2026-12-11

### Added

- MySQL and PostgreSQL dialects (TLS modes + custom CA, per-session
  read-only enforcement), passwords in the OS keyring with an
  AES-GCM encrypted-file fallback, and connection-URL paste.
- Safe editing: inline cell edit with pending changes, generated SQL
  preview, one transaction with affected-row verification and
  rollback; insert/delete/duplicate row; filter builder; FK quick
  jump; row detail drawer; destructive-statement confirmations; audit
  log.
- Daily-driver polish: `Ctrl+K` command palette, multi-tab SQL
  scratchpad, CodeMirror 6 editor with schema autocomplete, query
  cancellation, streaming export, code generation (Laravel/Go/TS),
  column stats, backup/dump, query-result chart, and settings.

## [0.1.0] - 2026-12-11

### Added

- Phase 1 SQLite vertical slice: Go + Wails v2 desktop app with a
  React/TypeScript UI — connection profiles, schema explorer, data
  grid with structured paging, SQL runner with history, read-only
  banner with disabled mutation buttons, and a browser mock fallback
  with sample data.
- README, CI workflow and packaging (.exe/.deb/.dmg).

[Unreleased]: https://github.com/hidecard/db-quick-browser/compare/v1.0.0...HEAD
[1.0.0]: https://github.com/hidecard/db-quick-browser/compare/v0.11.0...v1.0.0
[0.11.0]: https://github.com/hidecard/db-quick-browser/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/hidecard/db-quick-browser/compare/v0.9.0...v0.10.0
[0.9.0]: https://github.com/hidecard/db-quick-browser/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/hidecard/db-quick-browser/compare/v0.7.2...v0.8.0
[0.7.2]: https://github.com/hidecard/db-quick-browser/compare/v0.7.1...v0.7.2
[0.7.1]: https://github.com/hidecard/db-quick-browser/compare/v0.7.0...v0.7.1
[0.7.0]: https://github.com/hidecard/db-quick-browser/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/hidecard/db-quick-browser/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/hidecard/db-quick-browser/compare/v0.4.2...v0.5.0
[0.4.2]: https://github.com/hidecard/db-quick-browser/compare/v0.4.1...v0.4.2
[0.4.1]: https://github.com/hidecard/db-quick-browser/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/hidecard/db-quick-browser/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/hidecard/db-quick-browser/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/hidecard/db-quick-browser/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/hidecard/db-quick-browser/releases/tag/v0.1.0
