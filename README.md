# Database Engineering Studio

**Design. Query. Compare. Engineer.**

*Formerly DB Quick-Browser — same app, same data directory, same safety model. The CLI is now `dbes` (`dbqb` remains as a deprecated alias for one release cycle); the repository still keeps its old name, so URLs are unchanged.*

**English** | [မြန်မာ](README.my.md) ·
[User Guide (English)](docs/USER_GUIDE.md) ·
[အသုံးပြုသူ လမ်းညွှန် (မြန်မာ)](docs/USER_GUIDE.my.md) ·
[Changelog](CHANGELOG.md) ·
[Editions & licensing](docs/EDITIONS.md) ·
[Website](https://hidecard.github.io/db-quick-browser/) ·
[Web demo](https://hidecard.github.io/db-quick-browser/demo/)
**English** | မြန်မာ · User Guide (English) · အသုံးပြုသူ လမ်းညွှန် (မြန်မာ) · Changelog · Editions & licensing · Website · Web demo *(live on GitHub Pages; source in website/)*
[docs/PACKAGING.md](docs/PACKAGING.md#8-product-website--web-demo-github-pages);
source in [website/](website/))*

[![Build](https://github.com/hidecard/db-quick-browser/actions/workflows/build.yml/badge.svg)](https://github.com/hidecard/db-quick-browser/actions/workflows/build.yml)
[![Release](https://img.shields.io/github/v/release/hidecard/db-quick-browser)](https://github.com/hidecard/db-quick-browser/releases)
![Go](https://img.shields.io/badge/Go-%E2%89%A51.26-00ADD8?logo=go&logoColor=white)
![Wails](https://img.shields.io/badge/Wails-v2-red)
![License](https://img.shields.io/badge/license-MIT-green)

A professional, safe-by-default **database engineering desktop
application** for SQLite, MySQL, PostgreSQL, SQL Server and Oracle, with
standalone Redis and MongoDB browsers and a Parquet/CSV/JSON data-file
query mode — built with **Go + Wails v2** and a **React + TypeScript**
IDE-style UI (English interface: menu bar, simple 3-group sidebar (Work / Engineering / More), workspace
tabs, inspector, bottom panel, dashboard), plus a pure-Go `dbes`
command-line companion (`dbqb` alias kept one cycle). Local-first and
offline-capable; read-only profiles are locked at the database session
level.

> **Status: v1.1.5 released.** Studio Phases 1–13 are done;
> Phase 14 (Team Collaboration) is skipped for now (later phase,
> separate spec). Phase 15 (Licensing & Distribution) is decided:
> **open-core** — everything through v1.0.0 stays free MIT
> (Community), and the first Professional feature, Audit Export &
> Compliance, ships source-available in [`pro/`](pro/README.md)
> (not MIT; see [docs/EDITIONS.md](docs/EDITIONS.md)). Nothing is
> on sale yet: price and the production signing key are undecided.
> Group C adds the **declarative plugin system** (exporter templates,
> faker locales, theme colours — JSON manifests only, no code runs).
> Group B adds the product website + WASM web demo in
is also a static product website with a WASM SQLite web demo (demo subset over sample data, runs entirely in the browser), live at https://hidecard.github.io/db-quick-browser/ (source in [website/](website/), deployed by .github/workflows/pages.yml).
> Group A adds the **Oracle** dialect (pure-Go `go-ora`), **read-replica
> routing** (reads to a linked replica, writes to the primary, badge +
> fallback notice) and **cross-database** reads (SQLite ATTACH +
> federated in-memory join). v0.9.0 is a
> stability, security & reliability release: schema snapshots /
> versioning, the advanced query workspace, monitoring + health
> score, a 12-version database compatibility matrix in CI,
> security scanning (CodeQL, gosec, staticcheck, govulncheck,
> secret scan) and release SBOM + `SHA256SUMS`. Pre-Studio
> Phase 10 added
> passphrase-protected SSH keys, inline FK hover preview, the Visual
> Query Builder, query-result diff and read-only `dbqb redis` /
> `dbqb mongo` CLI commands. Pre-Studio Phase 9 added the
> **Explore** tab (global search, data
> quality, schema docs, SQL notebooks, formatter/linter, offline
> geo map, pgvector similarity, saved-query Git sync, Redis/MongoDB
> browsers, data files, performance dashboard, users/grants), the
> SQL Server dialect, the `dbqb` CLI, first-run onboarding, a
> decluttered toolbar/sidebar (rarely-used actions under **More**)
> and code-splitting (initial JS entry chunk 829 → 189 kB after the quality batch).
> Full design: [SPEC.md](SPEC.md) · Roadmap: [TODO.md](TODO.md) ·
> Interactive UI preview: [ui-preview.html](ui-preview.html) ·
> Step-by-step help: [User Guide](docs/USER_GUIDE.md) /
> [အသုံးပြုသူ လမ်းညွှန်](docs/USER_GUIDE.my.md) ·
> Release history: [CHANGELOG.md](CHANGELOG.md)
>

> **Simple UI:** the sidebar has 3 groups / 10 items — Work (Home, Data,
> SQL, Designer), Engineering (Compare, Migrations, Performance, Backup),
> More (Tools, Settings). Connections, Projects, Query Builder, Data
> Engineering, Testing and Activity History are in **Tools** (and Ctrl K).
> Each screen shows one blue primary action; other actions are under the
> **More** menu, destructive ones in red with their confirm step. Nothing
> was removed.


![Data grid with sidebar connections and tables](docs/images/grid.png)

*Screenshot from the interactive UI preview with sample data — not a
real database. More: [SQL runner](docs/images/sql.png) ·
[Connections](docs/images/conn.png) · [Power tools](docs/images/power.png) ·
[Explore](docs/images/explore.png).*

![Demo: edit a cell, review pending changes, confirm the generated SQL preview](docs/images/demo-sql-preview.gif)

*Demo GIF from the interactive UI preview with sample data — safe
editing: pending change → generated SQL preview → confirm →
transaction (audit-logged, rollback on row-count mismatch).*

![Demo: anonymize copy with per-column masking rules and before/after preview](docs/images/demo-anonymize.gif)

*Demo GIF from the interactive UI preview with sample data —
anonymize copy: per-column rules, before/after preview,
deterministic seed so the same source value maps to the same fake.*

<img src="build/appicon.png" alt="Database Engineering Studio icon" width="128">

## Quick start (5 minutes)

1. **Download** the installer for your OS from
   [Releases](https://github.com/hidecard/db-quick-browser/releases)
   (see [Download](#download); builds are unsigned — first-run
   warnings are explained there).
2. **Connect** — open the app, follow the 3-step onboarding, and add
   a connection: drag a `.db` file onto the window for SQLite, or
   paste a `postgres://…` / `mysql://…` / `sqlserver://…` URL, or
   fill the form. Tick **Read-only** for production databases.
3. **Browse** — click a table in the sidebar; search, filter, sort
   and page through rows in the grid.
4. **Edit safely** — change a cell, review the generated SQL
   preview, then confirm. Nothing is written before the preview.
5. **Query** — press `Ctrl+K` to jump anywhere, or open the SQL
   runner and press `Ctrl+Enter`. The simple 3-group sidebar (Work / Engineering / More) groups
   everything by job — Overview, Connections, Projects, SQL Studio,
   Schema Designer, Migration, Data, Performance, Backup and more.

Full walkthrough: [User Guide](docs/USER_GUIDE.md) ·
[အသုံးပြုသူ လမ်းညွှန်](docs/USER_GUIDE.my.md).

## Supported databases & data files

| Driver | Browse / query | Read-only guarantee | Honest limits |
|---|---|---|---|
| **SQLite** | Full: grid, SQL, editing, designer, backup/restore | `mode=ro` + `PRAGMA query_only=ON` (session layer) | Single file; some alters refused with a reason (e.g. add FK to existing table) |
| **MySQL / MariaDB** | Full, incl. SSH tunnel + TLS | `SET SESSION TRANSACTION READ ONLY` on every pooled connection | Verified live on MariaDB 10.11; Oracle MySQL not yet exercised |
| **PostgreSQL** | Full, incl. SSH tunnel, TLS, schema, PostGIS geo + pgvector in Explore | `default_transaction_read_only=on` | Verified live on PostgreSQL 16.16 incl. PostGIS + pgvector |
| **SQL Server** | Grid, SQL, editing, designer via the SQL dialect (`[ident]` quoting, `@pN`, OFFSET/FETCH, `sys.*` introspection, default schema `dbo`), SSH tunnel | UI + backend layers, plus best-effort `ApplicationIntent=ReadOnly` — **T-SQL has no session read-only switch**, so use a SELECT-only login for a hard guarantee | Live-tested in CI against SQL Server 2022 (service container); backup/restore/EXPLAIN coverage is thinner than PG/MySQL |
| **Redis** | Standalone browser in Explore: SCAN pages with type/TTL, capped string/hash/list/set/zset values, confirmed set/delete/TTL | Mutations rejected on read-only profiles + confirm + audit log | No SQL session, no grid/SQL tabs, no SSH tunnel; TLS only when mode is `required`; verified live on Redis 7 |
| **MongoDB** | Standalone browser in Explore: collections + estimated counts, extended-JSON find (cap 200), confirmed insert/update/delete | Same as Redis | No SQL session, no SSH tunnel; TLS only when `required`; authSource = database or `admin`; verified live on MongoDB 8 |
| **Data files** (Parquet / CSV / JSON) | Open a file → imported into a temporary read-only SQLite profile, then grid + SQL as usual | Temporary profile is read-only | This is an import (cap 500,000 rows, truncation reported), **not** native DuckDB — DuckDB's Go driver needs CGO and this build is pure Go; temp files are left for OS cleanup |
| **Oracle** | Grid, SQL, editing, designer via the SQL dialect (`"ident"` quoting, `:N` binds, OFFSET/FETCH, `ALL_*` introspection, owner = schema field or login user, service name or `sid:<SID>`), SSH tunnel | UI + backend layers, plus `SET TRANSACTION READ ONLY` on a pinned single connection — Oracle has no session read-only switch, so a SELECT-only user is still the hard guarantee | Pure-Go `go-ora`; TLS `required` = TCPS with an Oracle wallet directory, `preferred` connects plain (no try-then-fallback); EXPLAIN writes `PLAN_TABLE` (refused on read-only); backup `DROP … IF EXISTS` needs 23ai+; empty string is NULL in Oracle; live-tested in CI against Oracle Free 23ai |
| DuckDB (native) | — | — | **Roadmap, deferred:** needs CGO; file-query mode above is the substitute |

## Features

### Connect

- **Connection profiles** — SQLite files (native picker or drag &
  drop a `.db` onto the window), MySQL, PostgreSQL, SQL Server,
  Oracle, Redis and MongoDB (host/port/database/user with per-driver default
  ports 3306/5432/1433/1521/6379/27017, PG/SQL Server schema / Oracle
  owner, TLS
  disable/preferred/required + custom CA). The form splits into
  **Basic / Advanced** (TLS, schema, timeouts and SSH collapsed under
  Advanced; Redis shows a DB-index field, MongoDB its database).
  Recent connections sort first; the last session
  (profile/table/tab) restores on startup — remote databases never
  auto-connect, local SQLite does. Test Connection reports server
  version, duration and read-only state.
- **Connection URL paste** — `postgres://…` / `mysql://…` /
  `sqlserver://…` / `oracle://user:pass@host:1521/service`
  (`?sid=`, `?schema=OWNER`, `?wallet=`) auto-fills
  the form; the password is extracted server-side behind a one-time
  draft token and never sent back to the UI. A `prod` hostname
  suggests read-only + red label automatically.
- **Connection groups & tags** — group profiles (Local / Staging /
  Prod / custom) with a per-group color, filter the sidebar by
  group, move a profile by editing its group (with suggestions).
- **Connections manager (Studio Phase 2)** — search + group +
  favourites filter (favourites sort first and appear on the
  dashboard), star/unstar favourites (persisted in `app.db`),
  **duplicate** a connection (password copied inside the keyring
  under a fresh reference, never shown), **test** with the last
  result tracked per profile (dashboard shows a real failed count),
  live **connection-pool status** (open/in-use/idle/waits from
  `database/sql` stats; honest n/a when not connected), explicit
  **reconnect**, and connect/query timeouts shown on each card
  (edited in the profile form, Advanced).
- **SSH tunnel** — MySQL/PostgreSQL/SQL Server/Oracle through a bastion host
  (key file
  or password auth, password in the OS keyring), host-key verification
  against `~/.ssh/known_hosts` (strict, or accept-new TOFU; a changed
  key is always rejected; Redis/MongoDB have no SSH tunnel and the
  form says so). TLS-required MySQL still verifies against
  the real hostname. **Passphrase-protected keys are supported**
  (v0.8.0): choosing an encrypted key reveals an SSH key passphrase
  field; the passphrase is stored only in the OS keyring (or the
  encrypted-file fallback), never shown again, and removable via
  **Clear passphrase**. Unencrypted keys show no extra field.
- **Read-replica routing** — link one or more same-driver replica
  profiles to a primary profile (Advanced → Read replicas). Grid,
  search, SELECTs, EXPLAIN, global search and exports run on the
  first reachable replica (forced read-only, never chained); writes,
  DDL, import, restore and backup always run on the primary. A
  `reads → <replica>` badge plus per-result pills show where a query
  ran; if the replica is down the read falls back to the primary
  with a notice (SQL errors are never retried). Replication lag is
  the operator's — a replica can be behind. The `dbes` CLI stays
  primary-only.
- **Passwords in the OS keyring** — Windows Credential Manager /
  macOS Keychain / Linux Secret Service, never in `app.db` or
  plaintext (see [Safety](#safety-read-only-means-read-only)).

### Browse & edit

- **Database Explorer (Studio Phase 2)** — tree:
  connection → database/schema → **Tables / Views / Functions /
  Procedures / Triggers** → columns (type, PK/FK/NOT NULL badges).
  Routines lazy-load on expand with an honest per-driver subset
  (PostgreSQL/MySQL/SQL Server/Oracle catalogs; SQLite is triggers
  only and says so). Object filter, pinned/recent tables, capped
  rendering with "show more" for large schemas, and a context menu
  (right-click or row menu button): open data, new query, ER
  diagram, compare, copy name, properties. The right **inspector**
  shows connection (driver, environment, timeouts, pool status,
  reconnect) and object properties (columns/types, PK/FK, indexes,
  row estimate, size where the driver catalog reports it, else
  honest n/a).
- **Data grid** — structured pagination (`LIMIT pageSize+1` →
  hasMore), stable sort with PK tie-breaker, quick search, typed
  cells (NULL ≠ empty, DECIMAL as string, BLOB preview-only, JSON
  detected). Identifiers whitelisted + quoted; values always bound.
- **Filter builder** — column + operator (`=`, `!=`, `>`, `LIKE`,
  `IS NULL`, `IN`, `BETWEEN`, …) rows, structured with bound
  parameters (never raw WHERE text).
- **Safe editing** — inline cell edit collects **pending changes**
  (`Ctrl+Z` undoes pending); nothing is written until you review the
  **generated SQL preview** (bound parameters, secret-like values
  masked) and confirm. Insert/duplicate/delete use the same preview.
  The backend re-derives the plan from structured changes — it never
  executes SQL text from the UI — applies in **one transaction**, and
  verifies affected-row counts or rolls back. PK-less tables and
  views stay read-only in the grid, with the reason shown. Every
  applied change lands in a local **audit log**.
- **JSON column editor** — tree edit (add/remove keys, edit leaves),
  raw format/minify/validate with error position, changed-paths diff;
  applies through the same pending → preview → transaction path.
- **FK navigation + hover preview** — FK cells jump to the parent
  row; "Referenced by" lists child tables with live counts; back
  stack included. Hovering or focusing an FK cell (grid or row
  drawer) shows an inline **parent-row popover** from one cached
  single-row fetch — no navigation needed; `Esc` closes it.
- **Row detail drawer** — key-value view, JSON pretty-print, copy
  value / row as JSON / row as INSERT (dialect-correct escaping).
- **Column stats** — NULL %, distinct, min/max, max length from the
  grid header (on-demand, cached).
- **Column pin (freeze) + row bookmarks** — pin columns left per
  table (persisted); bookmark rows by PK and jump back from
  Power tools → Bookmarks.
- **Query result chart** — bar/line on numeric results, X/Y pickers,
  hand-rolled SVG, PNG/SVG download.

### SQL

- **SQL Studio (Phase 3)** — CodeMirror 6 (per-driver dialect,
  schema-aware autocomplete for tables/columns/functions, folding,
  find & replace `Ctrl+F`, comment toggle `Ctrl+/`), run
  all / selected / statement under cursor, dialect-safe
  multi-statement splitting, per-statement results with
  stop-on-error, **query cancellation**, per-tab timeout override
  (capped by the profile timeout), telemetry (ms, rows, kind),
  configurable result cap, searchable history, formatter + linter.
- **Multi-tab scratchpad, bound connections** — each tab is bound to
  exactly one connection (chip shows name + READ-ONLY badge +
  environment; switching tabs never retargets a tab, execution uses
  the tab's bound connection only), auto-restored, saved queries
  with search/pin, **Ctrl+K command palette**.
- **Bound parameters** — write `:name` or `?` placeholders; running
  prompts for values (text/number/bool/date/NULL) and binds them as
  **driver arguments — never interpolated into the SQL text**, and
  never written to history or the audit log.
- **Transaction controls** — Begin/Commit/Rollback per tab, pinned
  to the tab's bound connection, with visible state (profile,
  statement count, start time) and the driver honesty matrix
  (PostgreSQL/SQLite transactional DDL; MySQL/Oracle DDL implicitly
  commits; SQL Server partial). Closing the tab, disconnecting or
  reconnecting **rolls back** — never a silent commit. Read-only
  connections cannot start a write transaction (refused in UI and
  backend). Begin/commit/rollback and SQL-runner mutations are
  audit-logged (placeholders only).
- **Result grid** — sort by column, filter rows, pagination, column
  visibility, copy cell / copy row, chart, export. Results are
  read-only here; editing goes through Data Studio's structured
  preview → confirm → transaction flow.
- **Vim keybindings** — optional (Settings), real CodeMirror Vim
  extension (normal/insert/visual); `Ctrl+Enter` still runs.
- **EXPLAIN plan view** — plan tree with cost bars, row estimates,
  actual times (ANALYZE, SELECT-only), amber seq/full-scan warnings,
  raw toggle. SQLite `EXPLAIN QUERY PLAN`, MySQL `FORMAT=JSON`
  (tabular fallback), PostgreSQL `FORMAT JSON`.
- **Index advisor** — EXPLAIN seq/full scans suggest an index from
  filter/join/order columns (honest qualitative benefit, no invented
  speedup); one click previews `CREATE INDEX` before applying.
  Indexes per table: existing/duplicate/redundant-prefix,
  unindexed-FK suggestions, usage stats where available (PG
  `pg_stat_user_indexes`, MySQL performance_schema best-effort,
  SQLite honestly n/a).
- **Destructive-statement guard** — `UPDATE`/`DELETE` without a
  top-level `WHERE` gets a red warning; `DROP`/`TRUNCATE`/`ALTER`
  requires typing the table name.
- **AI SQL assistant (BYOK, opt-in)** — Ask AI via any
  OpenAI-compatible endpoint (incl. local Ollama/LM Studio). Key in
  keyring only. **Only schema metadata + your question are sent —
  never row data.** SQL is previewed, never auto-run.
- **Code generation** — Laravel Model (fillable/casts/relations),
  Go struct, TypeScript interface from any table.
- **Visual Query Builder** (Builder tab, v0.8.0) — add tables to a
  canvas, tick columns, joins suggested from foreign keys
  (INNER/LEFT/RIGHT/FULL/CROSS), WHERE / GROUP BY / HAVING /
  ORDER BY / LIMIT from controls; generated SQL shown live with
  dialect-correct quoting. **Run (read-only)**, open in the SQL
  Runner, copy, or save the query. It builds SELECTs only — writes
  still go through the safe-editing preview path.
- **Query-result diff** (v0.8.0) — compare two SELECT results by key
  columns: added (source only), removed (target only), changed
  cells shown as target → source, with CSV/JSON export. Entry
  points: Power, Explore, and SQL Runner (**Diff results**). It is
  a comparison only — it never writes (use data diff + sync in
  Power tools to apply changes).
- **Advanced query workspace** (SQL Runner, v0.9.0) — every run
  keeps its own **result tab** (time, duration, rows; close or keep
  latest, capped at 10 per query tab) so runs compare without
  re-running. **Presets** add bookmarks (pinned first), tags with
  filtering, and templates (yours plus built-ins) on top of saved
  queries. **Parameterized presets**: write `:name` placeholders and
  the app prompts for values (text/number/bool/date) and **binds
  them as driver parameters** (never interpolated; an escaped-literal
  rendering is available for review/insert only) through the normal
  classifier/read-only guard — prompted values are never stored. **Plan compare** runs two plain EXPLAINs
  (never ANALYZE) side by side with only-in-A / only-in-B / changed
  node highlights and root-cost delta. **Execution timeline** charts
  local history durations (avg/p95/max, errors marked); click a run
  to insert its SQL.

### Import / export

- **Import wizard (CSV / Excel / JSON)** — delimiter/BOM sniffing,
  header detection, type inference, preview, column mapping into an
  existing or new table, Excel sheet picker, JSON array/NDJSON
  (nested → JSON text, `null` stays NULL), skip/abort modes,
  progress + cancel, per-row error report, transactional rollback.
- **Export** — streaming CSV / Excel `.xlsx` (typed cells, bold
  frozen header) / JSON array / NDJSON / SQL INSERT (page, filtered,
  or SELECT result) with progress + cancel and spreadsheet
  formula-injection escaping. Partial files removed on cancel.
  Enabled **exporter plugins** (below) join the format list.
- **Scheduled export** — hourly/daily/weekly schedules (table or
  query, CSV/JSON/XLSX/SQL dump, folder, `{table}_{date}_{time}`
  filenames), run-now, last-run status + run history. **Runs while
  the app is open** — no background daemon when closed; a missed run
  fires once on next launch. Passwords stay in the keyring.

### Backup / restore

- **Backup / dump** — SQLite consistent copy (`VACUUM INTO`), MySQL
  `SHOW CREATE TABLE` + data, PostgreSQL reconstructed DDL + data +
  FKs; streaming, progress + cancel, timestamped filename.
- **Backup & Restore studio (Phase 11)** — catalogue/history with
  manifest sidecars (tables, row counts, SHA-256), full + single-table
  backup, gzip compression, AES-256-GCM passphrase encryption
  (Argon2id; passphrase never stored, so scheduled jobs cannot
  encrypt), checksum + integrity verification and a restore test into
  a scratch SQLite database (server dumps: checksum + parse, restore
  test honestly not-run), manifest comparison, restore preview,
  restore to a new SQLite file, scheduled backup jobs (app-open only)
  with retention policies (keep newest N or D days). A backup is only
  labelled **verified** after verification passes.
- **Restore** — preview first (statement count, tables, destructive
  statements highlighted), type the target profile name to confirm
  (extra confirmation for prod-labelled targets; read-only refused).
  App dumps, mysqldump (incl. `DELIMITER`), pg_dump plain (incl.
  `COPY … FROM stdin`), SQLite `.dump` / database file. Progress +
  cancel, stop-on-error report, audit log. MySQL DDL implicitly
  commits, so a failed MySQL restore can be partially applied — the
  report says exactly how far it got.

### Projects (Phase 12)

- **Project folders** — git-friendly workspace (`project.json`,
  `database/{schema,migrations,seeds}`, `queries/`, `diagrams/`,
  `pipelines/`, `tests/`). Environment profiles (dev/staging/prod)
  map to saved connections **by reference only**; secret-shaped
  fields in `project.json` are rejected, passwords stay in the
  keyring. Create/open, export schema snapshots / migrations /
  saved queries / ERD diagrams into the layout, read-only git
  status (branch, dirty files, ahead/behind, last commit — never
  auto-commits), recent projects on the dashboard.

### Data Engineering (Phase 9) and Testing Studio (Phase 10)

- **Pipelines** — saved source → target definitions: source is a
  connection table or a CSV / JSON / Parquet / SQL-dump file (INSERT
  rows are parsed as data, never executed); target is a connection
  table or a CSV/JSON file. Column mapping with Data Studio transform
  chains (`trim | title`, `date:iso`, …), target types with a
  dialect type-mapping table, data cleaning (trim, collapse
  whitespace, NULL fill, duplicate removal), validation rules
  (required, unique, regex, range, length, enum, type) with
  skip-or-fail behaviour, and a **dry-run preview** (sample rows,
  scanned/valid/invalid/duplicate counts, per-row errors,
  parameterised INSERT preview) before a confirm step. Runs write in
  **transaction batches** with progress, pause-between-batches and
  cancel; execution history keeps per-batch error reports, and a
  failed batch can be **retried explicitly** (writes are never
  auto-retried). Read-only targets are refused; runs/retries are
  audit-logged. Pipelines save in app.db and export/import as project
  `pipelines/*.json`.
- **Testing Studio** — saved test suites: schema validation
  (table/columns/types/PK), constraint/FK orphan checks, duplicate
  detection, NULL validation, data-integrity checks (row-count
  bounds + FK), **custom SQL assertions** (a single read-only SELECT
  only — anything else is refused by the classifier and never
  executed), and **migration tests** (up/down applied on a scratch
  in-memory SQLite database, never on your connection). Seed/test
  data profiles use the deterministic fake-data generator (Myanmar
  names) with preview + confirm insert. Run reports show
  pass/fail/skip/error with durations and details, export as
  HTML/JSON, and suites save in app.db or project `tests/*.json` —
  CI runs them with `dbes test run --suite tests/suite.json`.

### Design / compare

- **Table designer / DDL editor** — create tables (per-dialect types,
  length/precision, nullable, literal defaults, PK/autoincrement,
  unique, FKs); add/drop/rename column, rename table, add/drop
  index, add FK. Structured backend only (frontend never supplies
  raw DDL), SQL preview before apply, typed confirm for drops,
  read-only rejected, audit-logged; unsupported alters (e.g. adding
  an FK to an existing SQLite table) refused with a reason.
- **Schema Designer (visual canvas)** — reverse-engineers the
  connected schema into a draft diagram (React Flow, lazy-loaded):
  drag tables, create/edit/delete tables and columns, 1-1 / 1-N /
  M-N (junction) relationships, PK/FK/unique/index badges, zoom/fit/
  auto-layout/grid-snap/minimap/multi-select, undo/redo, search
  highlight, keyboard alternatives for every drag action, and
  PNG / SVG / PDF (via print) export. Editing is **draft-only**: a
  draft bar lists staged changes, Preview SQL shows the generated
  DDL with validation (orphan FK, type mismatch, missing PK,
  unsupported alters refused with a reason), destructive changes
  need a typed confirm, Apply runs in one transaction where the
  dialect supports it (MySQL/Oracle sequential, honestly reported),
  read-only connections cannot apply, and every apply is
  audit-logged with an optional schema-snapshot checkpoint.
  Diagram layouts/drafts save per connection in app.db; diagram →
  SQL generation per dialect; schema version history via snapshots.
  The table designer form above remains the precise single-table
  editor.
- **Schema Comparison Studio** (Migration Studio tab) — compare
  source (desired) vs target: two connections, connection vs
  snapshot, or snapshot vs snapshot, with Dev vs Prod / Local vs
  Remote / Snapshot A vs B presets and environment pills on both
  sides. Visual diff tree (+ added / − removed / ~ modified) over
  tables, columns (type/null/default), indexes, foreign keys,
  primary keys, view definitions and routine inventory where the
  driver introspects them (routine bodies and check constraints are
  not introspected — stated in the UI). Filter by change type,
  **ignore selected changes**, **save comparisons**, and export an
  **HTML report** (PDF via print). The classic Compare tab preview
  remains: there, drops/type changes stay comments only.
- **Migration Studio** — the full workflow: compare → review diff →
  generate → preview up/down SQL → validate → checkpoint (schema
  snapshot; SQLite file backup where applicable) → typed confirm
  (target profile name; production included, no bypass) → execute
  → verify by re-diffing the target → history. Migrations are
  **versioned records in app.db** (storage schema v13) with
  **SHA-256 checksum** (execution refuses a tampered record),
  **duplicate prevention** (same version, or same checksum for the
  same target), dependency-ordered statements, destructive
  warnings (drops, type narrowing), and honest **manual /
  irreversible marking** where a change cannot be generated safely
  (SQLite column alters, routine bodies, FK constraint names).
  Export writes versioned `*.up.sql` / `*.down.sql` + checksum
  manifest to a folder. **Rollback** runs the down migration where
  one exists. The **driver DDL-transaction matrix** is shown in the
  UI — PostgreSQL/SQLite transactional, MySQL/Oracle implicit
  commit, SQL Server partial — and rollback promises match it: a
  failed implicit-commit run records exactly which statements
  applied, with recovery guidance. **Read-only targets are refused
  by the backend**, not just hidden in the UI. Every save, export,
  execute, rollback and failure is audit-logged with a statement
  log in run history. The older file generator (plain SQL /
  Laravel / Goose / golang-migrate from Compare) remains for
  framework projects.
- **Schema snapshots / versioning** (Compare tab, v0.9.0) —
  capture a profile's schema as a named, timestamped snapshot in
  app.db with a SHA-256 hash of the canonical schema (metadata
  only, never row data; read-only sessions can capture; newest 100
  kept per profile). The history timeline marks captures with no
  schema change. Pick any two snapshots (A = desired, B = target)
  to **diff** them with the same engine as live schema compare, or
  generate a **migration preview** between them (plain SQL /
  Laravel / Goose / golang-migrate, never auto-applied) — both work
  offline. Snapshots **export/import as JSON** (file or paste); the
  hash is recomputed on import, so a tampered file is noted, not
  trusted.

### Power tools

- **Data diff + sync** — PK-based row diff of the same table between
  two connections (added/removed/changed with per-column old → new,
  summary counts, change-type filter, diff CSV export). Scans up to
  50,000 rows per side with truncation reported honestly. Optional
  **sync SQL** (INSERT/UPDATE/DELETE) is generated server-side,
  previewed, and applied only via a one-time preview token +
  confirm, in one transaction, audit-logged; read-only targets are
  rejected.
- **Anonymize copy** — copy a table to another connection with
  per-column masking rules (name/email/phone/address → realistic
  Myanmar-aware fakes, hash, null, keep), before/after preview,
  deterministic seed so the same source value always maps to the
  same fake (FK consistency), progress + cancel, read-only target
  rejected, audit log.
- **Fake data generator** — seeded test rows (1–100,000):
  Myanmar names/cities, `09…` phones, email, money, dates, UUID,
  enum from existing values; FK columns sample real parent keys;
  preview, one transaction, progress + cancel.
- **History analytics** — most-run and slowest queries, runs-per-day
  chart, per-connection stats, clear history. Local only, no
  telemetry.
- **Themes** — System / Dark / Light / **Dracula** / **Nord** /
  **Solarized Dark** / **Solarized Light**; editor, grid and ERD
  follow the theme tokens; choice persists.
- **Update check** — at most once a day (disable in Settings) plus
  manual check in Settings → About. One unauthenticated GitHub
  Releases request, no telemetry, dismissible banner with download
  link, never auto-downloads/installs.
- **Responsive + accessible** — usable down to ~390px windows
  (sidebar drawer, full-screen modal sheets, priority status bar),
  focus-visible outlines, modal focus trap, grid arrow-key
  navigation, aria labels, reduced-motion support, toasts.
- **Onboarding + declutter** — first-run 3-step guide (Connect →
  Browse → Query/Explore, dismissible, reopenable from `Ctrl+K`);
  grid toolbar keeps the daily actions visible and moves the rest
  (code gen, indexes, designer, import, fake data, backup/restore,
  quality) under a **More** menu; duplicate sidebar actions removed;
  **Settings search** with Appearance / Query & safety / Updates /
  Editor sections. Explore, Power, ERD, Compare and the heavy modals
  load on demand (initial JS entry chunk 189 kB).
- **Browser mock** — outside Wails (`npm run dev`) the UI runs
  against in-memory sample data for design preview.

### Plugins (declarative, no code)

- **JSON-manifest plugins** in `plugins/` next to `app.db`, managed
  in Settings → Plugins (install from folder/.zip, enable/disable,
  remove, open folder; invalid manifests shown with their error).
  Three types: **exporter** (header/row/footer templates with
  `{{col:name}}` / `{{#each}}` placeholders, values escaped per
  format — XML/HTML/Markdown/SQL/JSON variants), **faker** (locale
  word lists + a bounded pattern DSL, no regex), **theme** (colour
  tokens from an allowlist over the dark/light base). Disabled
  plugins disappear from the export menu, fake-data locales and
  theme picker.
- **Security boundary** — no code execution, no network, no file
  access beyond the manifest; size caps, unknown-field/placeholder
  rejection, zip-slip/symlink protection on install, only
  `manifest.json` is ever copied. Full format + boundary:
  [docs/PLUGINS.md](docs/PLUGINS.md) /
  [မြန်မာ](docs/PLUGINS.my.md); samples (XML + Markdown exporters,
  Thai faker, Midnight Teal theme) in
  [examples/plugins/](examples/plugins/).

### Explore

One tab, 14 sections, each with a connect-first empty state,
confirm-gated mutations, read-only disabling and plain-language
backend messages with a next step:

- **Global search** (`Ctrl+Shift+F`) — find a text value in every
  table (views skipped; caps 200 tables / 50 columns / 500 hits,
  cancellable, 60s timeout); click a hit to open the table.
- **Data quality** — per-table NULL/empty %, duplicate groups,
  orphan-FK counts, email/phone pattern sample; JSON/CSV export.
- **Schema docs** — one-click Markdown or self-contained HTML
  documentation (tables, columns, indexes, FKs, embedded ERD SVG).
- **SQL notebook** — `.dbqnb` files of markdown + SQL cells; run
  cells against the connected profile, export HTML. Unsaved drafts
  auto-save on this machine and restore on reopen (marked unsaved
  until saved to a file), with a close-window warning.
- **Format & lint** — SQL formatter (keyword casing, clause layout;
  also a Format button in the SQL runner) + linter (7 rules).
- **Geo map** — WKT/EWKT/GeoJSON geometry (incl. PostGIS
  `ST_AsText`) drawn on an offline SVG map — no map tiles, no
  network.
- **Vector similarity** — pgvector-style nearest neighbours
  (cosine/L2 computed in Go over a capped 5,000-row scan) from a
  query vector or a reference row.
- **Saved-query Git sync** — keep saved queries as `.sql` files in a
  Git repo: status, init, pull `--ff-only`, push (never forced),
  import upserts by name.
- **Redis / MongoDB browsers** and **data files** (Parquet/CSV/JSON)
  — see the [drivers table](#supported-databases--data-files) for
  scope and limits.
- **Performance, monitoring & health** (Explore → Performance) —
  database/table sizes, connections, uptime, cache, slow queries
  and **currently running queries** with a configurable
  long-query warning threshold (default 30s; Settings → Monitoring
  or inline on the dashboard; read-only — queries are never
  killed). Shows this app's connection-pool status, the server
  connection limit where exposed, and a best-effort deadlock
  counter (honest n/a where the server/account cannot report one).
  **Size history**: snapshots of database/table sizes are stored
  in app.db when the dashboard is viewed (throttled to every
  10 minutes) and on a schedule (Settings → Monitoring, default
  daily, for connected sessions while the app is open — remote
  profiles are never auto-connected), with database and per-table
  growth charts. **Health score**: connection / index / data
  quality (orphan FK rows) / slow queries / size growth, each
  scored only from real measurements with the evidence and the
  exact formula shown; unmeasurable categories are n/a and
  excluded from the overall mean, never guessed.
- **Users & grants** — read-only viewer (PG roles + grant summary,
  MySQL users + `SHOW GRANTS`, SQL Server principals/permissions,
  Oracle users + table privileges; SQLite honestly n/a).
- **Cross-database** — attach extra SQLite files to a SQLite session
  (always read-only) and browse/query with schema-qualified names
  (`aux.users`), plus a **federated join**: a table or SELECT from
  two profiles hash-joined in memory on key columns (inner/left,
  NULL keys never match, per-side cap default 10,000 / max 50,000 —
  a side over the cap is an error, never a partial join; progress +
  cancel; export CSV/JSON). Everything here is read-only; federated
  sides are fetched from each profile's primary.

### Editions: Community (free) and Professional

Everything through v1.0.0 is **Community edition: free, MIT-licensed,
forever** — no licence required, and no existing feature is gated.
The first **Professional** feature is **Audit Export & Compliance**
(Activity History > Compliance Export): the audit log is hash-chained
(each entry links to the previous one), and a Professional licence
unlocks hash-chain verification, filtered compliance export (HTML
report + CSV + JSON + manifest with per-file hashes, secrets always
redacted, SQL literals optionally redacted), scheduled daily/weekly
evidence exports with retention, and `dbes audit export|verify`.
Status and preview counts are licence-free, and the audit log itself
stays fully readable without a licence. Professional code lives in
[`pro/`](pro/README.md) under a source-available commercial licence
(not MIT); licence verification is fully offline (Settings > Edition
& Licence). See [docs/EDITIONS.md](docs/EDITIONS.md) — price and
production signing key are not decided yet, so nothing is on sale
today.

## Command-line companion (`dbes`)

`dbes` is a pure-Go CLI that shares the desktop app's saved profiles
(`app.db` in the OS config directory; override with `--data-dir DIR`
or `$DBQB_DATA_DIR`), passwords (same OS keyring / encrypted
fallback, never printed), SSH tunnels and safety guards. CI builds
it next to the desktop app (`dbes_<version>_<os>` in the same
artifacts and release assets, with the deprecated `dbqb_<version>_<os>`
alias binary alongside for one release cycle); from source:
`go build -trimpath -ldflags="-s -w" -o dbes ./cmd/dbes`
(alias: `-o dbqb ./cmd/dbqb`).

```bash
dbes profiles list                       # id/name/driver/host/database/group/read-only
dbes ping --profile prod-mysql           # SQL, Redis and MongoDB profiles
dbes query --profile shop "SELECT id, name FROM users LIMIT 10"
dbes query --profile 2 --format csv --file report.sql > report.csv
dbes query --profile shop --format json --limit 500 "SELECT * FROM orders"
dbes export --profile shop --table users --format csv --out users.csv
dbes schema-doc --profile shop --format md --out schema.md   # or html
dbes diff --profile-a staging --profile-b prod --table users # counts only
dbes search --profile shop "yangon"      # global text search
dbes quality --profile shop --table users --format json
dbes redis scan --profile cache --pattern "session:*" --limit 50
dbes redis get --profile cache session:abc --format json
dbes redis export --profile cache --pattern "user:*" --out users.json
dbes mongo find --profile logs --collection events --filter '{"level":"error"}' --limit 20
dbes mongo export --profile logs --collection events --format ndjson --out events.ndjson
dbes help query                          # per-command help + examples
# Studio commands (Phase 13, uniform --json; dbqb = deprecated alias):
dbes connection list --json
dbes schema inspect --profile shop --json
dbes schema diff --profile-a staging --profile-b prod --fail-on-diff
dbes migration generate --source staging --target prod --name add_users --out database/migrations
dbes migration validate --dir database/migrations --json
dbes backup create --profile shop --out backups/shop.db.gz.enc --compress --passphrase-env BACKUP_PASSPHRASE
dbes backup verify --file backups/shop.db.gz.enc --passphrase-env BACKUP_PASSPHRASE --restore-test --json
dbes test run --profile shop --suite tests/suite.json --report report.html --json
```

Full reference + CI examples: [docs/CLI.md](docs/CLI.md) (English) ·
[docs/CLI.my.md](docs/CLI.my.md) (မြန်မာ). Professional audit verbs:
`dbes audit verify [--json]` and
`dbes audit export --out DIR [--from DATE] [--to DATE]
[--profile NAME] [--actor USER] [--kind KIND] [--redact-literals]
[--json]` — both need a Professional licence entitling
`audit-export` (`license.json` next to `app.db`, or
`$DBES_LICENSE_FILE`); without one they exit `3` and never touch
the log (see [Editions](#editions-community-free-and-professional)).

`--profile` takes a numeric id or a profile name. `query` accepts
several statements (argument or `--file`); all are guard-checked
before any runs — read-only profiles reject mutations and
destructive statements (`DROP`/`TRUNCATE`/`ALTER`,
`UPDATE`/`DELETE` without `WHERE`) need `--yes`. `export` streams
rows (CSV/JSON/NDJSON/SQL/XLSX, no cap unless `--limit`); `diff`
scans at most 50,000 rows per side by default and reports
truncation. Redis/MongoDB profiles refuse SQL commands with a clear
message and instead get read-only verbs (v0.8.0): `dbes redis
get|scan|export` (`--pattern`, `--limit` default 100/max 10000 for
scan; values capped at 64 KiB / 200 entries, truncation flagged;
export is JSON) and `dbes mongo find|export` (`--collection`,
`--filter` extended JSON, `--limit` find default 50/max 200, export
default 1000/max 10000, JSON/NDJSON). There is deliberately no
set/delete/insert/update verb, so read-only profiles work and
nothing mutates; `ping` works for both. Exit codes: `0` success,
`1` failure (including a broken audit hash chain), `2` usage
error, `3` safety-guard refusal (including a Professional feature
without a licence).

## Keyboard shortcuts

| Keys | Action |
|---|---|
| `Ctrl+K` | Command palette (tables, columns, saved queries, actions) |
| `Ctrl+Shift+F` | Global search — find a value in every table (Explore) |
| `Ctrl+T` / `Ctrl+W` | New / close query tab |
| `Ctrl+Enter` | Run SQL (all / selected / statement under cursor) |
| `Ctrl+S` | Save current query |
| `Ctrl+Z` | Undo pending (unapplied) cell edits |
| `F5` | Refresh schema |
| `Esc` | Close top modal / drawer / palette |
| `?` | Shortcuts help |
| `← ↑ ↓ →` | Move between grid cells (cell focused); `Home`/`End` row start/end, `PgUp`/`PgDn` ±10 rows |
| `←` / `→` on tabs | Move between main tabs / query tabs (`Home`/`End` too) |
| `F2` | Rename focused query tab |
| `↑` / `↓` in More ▾ | Move in the table-tools menu (`Esc` closes, focus returns) |
| `Enter` | Edit focused grid cell (or view row when read-only) |
| `i` / `Esc` | Vim insert / normal mode (when Vim keybindings are on) |

## Safety: read-only means read-only

A read-only profile is locked at **three layers**, so a production
database cannot be modified even if one layer has a bug:

1. **UI** — red banner, mutation buttons disabled.
2. **Backend** — the query service rejects non-SELECT statements;
   every apply path (edits, DDL, restore, data sync, anonymize)
   re-checks read-only server-side.
3. **Database session** — SQLite files open with `mode=ro` +
   `PRAGMA query_only=ON`; PostgreSQL sessions start with
   `default_transaction_read_only=on`; every pooled MySQL connection
   runs `SET SESSION TRANSACTION READ ONLY` before it can be used.
   SQL Server has no session read-only switch, so layer 3 there is
   best-effort only (`ApplicationIntent=ReadOnly` for Availability
   Groups) and layers 1–2 carry the guarantee. Oracle likewise has
   no session switch: read-only Oracle sessions pin one connection
   and run `SET TRANSACTION READ ONLY`, so the server itself refuses
   writes in that transaction (COMMIT/ROLLBACK are rejected by
   layer 2). For a hard
   guarantee there (and as defence-in-depth everywhere), connect
   with a **SELECT-only account**; see the
   [user guide](docs/USER_GUIDE.md#18-safety-read-only-means-read-only)
   for per-database examples. Redis/MongoDB
   mutations need an explicit confirm and are rejected outright on
   read-only profiles.

Mutations follow one rule everywhere: **structured input → backend
generated SQL → preview → explicit confirm → transaction → audit
log**. The frontend never sends raw SQL for edits, DDL, sync or
anonymize. Migration Studio execution is the one deliberate
exception to "generated SQL is preview only": it runs only a saved,
checksum-verified plan, after validation, an optional checkpoint
and typed confirmation of the target profile name, and verifies by
re-diffing afterwards.

Passwords live in the OS keyring — Windows Credential Manager / macOS
Keychain / Linux Secret Service — never in `app.db` or plaintext. If
no keyring is available (some Linux setups), the app falls back to
an AES-256-GCM encrypted file with a `0600` key file and shows a
warning on the connection form; that fallback is weaker than an OS
keyring. There is no cloud account and no telemetry; everything is
local (the only network calls are your databases, optional SSH/AI
endpoints you configure, and the optional GitHub update check).

### Accessibility

- **Keyboard-only path** for the whole app: skip-to-content link,
  sidebar connections/tables as real buttons, arrow-key main tabs and
  query tabs, grid arrow/Home/End/Page navigation with Enter-to-edit,
  command palette (combobox + listbox semantics), More-menu arrows,
  and focus-trapped modals/drawers that return focus on `Esc`/close.
- **ARIA**: labelled grid (caption, `aria-sort`, sort buttons),
  dialogs, toasts (`aria-live`), status bar, progress bars, icon-only
  buttons, and form labels/errors (`aria-invalid` + described-by).
- **Contrast**: every theme (system/dark/light/Dracula/Nord/Solarized
  Dark/Light) passes WCAG 4.5:1 for body text pairs — audited by
  `scripts/contrast-check.py` from the CSS tokens — and focus is
  visible in all themes. `prefers-reduced-motion`,
  `prefers-contrast: more` and forced-colors mode are respected.
- Verified with **axe-core** (headless Chromium) over the mock app's
  grid/SQL/Connections/Explore/Power/palette/settings screens:
  **0 violations**, plus a scripted keyboard-only drive-through.

### Error recovery

- **Dropped connection** (server restart, network, SSH tunnel): a
  banner offers **Reconnect**, and the session re-establishes
  automatically with backoff (1s/2s/4s/8s, max 4 tries) — including
  the SSH tunnel and every read-only layer. Remote sessions are
  pinged every 30s so a drop surfaces before your next click.
- **Writes are never auto-retried.** A write that dies with the
  connection has an unknown outcome; the app says so and tells you
  to reconnect and verify instead of silently replaying it. Only
  reads refresh automatically after a reconnect.
- **Session restore**: open query tabs + SQL drafts, active
  profile/table/tab, Explore section and sidebar state restore on
  launch; notebook drafts restore marked unsaved. Remote/prod
  profiles still never auto-connect.
- **`app.db` integrity**: `PRAGMA integrity_check` on every open, a
  rotating backup (last 3, `app.db.bak1…3`) taken before migrations
  and after each successful open. If the file is corrupt it is
  preserved renamed (`app.db.corrupt-<timestamp>`, never deleted),
  the newest healthy backup is restored (or a fresh database starts
  when none is usable), and the UI reports exactly what happened.

## Download

Prebuilt binaries are produced by GitHub Actions for every push to
`main`, and attached to a GitHub Release for every `v*` tag. There
is also a static product website with a WASM SQLite
[web demo](https://hidecard.github.io/db-quick-browser/demo/)
(demo subset over sample data, runs entirely in the browser) at
<https://hidecard.github.io/db-quick-browser/> — **pending GitHub
Pages enable** (owner step in
[docs/PACKAGING.md](docs/PACKAGING.md#8-product-website--web-demo-github-pages);
source in [website/](website/), deployed by
`.github/workflows/pages.yml`).

- **Releases** (tagged versions, latest **v1.1.5**):
  https://github.com/hidecard/db-quick-browser/releases
- **Latest build artifacts** (any push):
  open the
  [Build workflow](https://github.com/hidecard/db-quick-browser/actions/workflows/build.yml),
  pick a successful run, download the artifact for your OS.

| Platform | Files |
|---|---|
| Windows (amd64) | `database-engineering-studio_<version>_windows_amd64_installer.exe` (NSIS installer), `database-engineering-studio_<version>_windows_amd64.exe` (portable) |
| Linux (amd64) | `database-engineering-studio_<version>_amd64.deb` (Debian/Ubuntu), `database-engineering-studio_<version>_linux_amd64.tar.gz` |
| macOS (universal) | `database-engineering-studio_<version>_macos.dmg` (Apple Silicon + Intel), `database-engineering-studio_<version>_macos_app.zip` |
| CLI (all platforms) | `dbes_<version>_windows_amd64.exe`, `dbes_<version>_linux_amd64`, `dbes_<version>_macos_universal` (plus deprecated `dbqb_<version>_*` alias binaries) |

Install per OS:

- **Windows** — run the installer, or just run the portable `.exe`.
  Needs the
  [WebView2 runtime](https://developer.microsoft.com/en-us/microsoft-edge/webview2/)
  (preinstalled on Windows 11 and most Windows 10 machines).
- **Linux (Debian/Ubuntu)** —
  `sudo apt install ./database-engineering-studio_<version>_amd64.deb`
  (declares GTK 3 + WebKitGTK 4.1 dependencies). Other distros:
  extract the `.tar.gz` and run the binary (needs `libgtk-3-0`,
  `libwebkit2gtk-4.1-0` equivalents).
- **macOS** — open the `.dmg` and drag the app to Applications, or
  unzip the app zip. Universal binary (Apple Silicon + Intel).

> **Builds are unsigned.** Windows SmartScreen may warn on first
> run ("More info" → "Run anyway"), and macOS Gatekeeper requires
> **right-click → Open** the first time.

Package-manager manifests live under [`packaging/`](packaging/): **Scoop is live**; the **Winget** submission (PR #517777) passed validation and awaits CLA + moderator review. Homebrew tap, AUR and Flatpak are drafted, not yet submitted. Signing options (SignPath free OSS signing, Apple Developer ID + notarization) are in docs/PACKAGING.md; builds remain unsigned for now.
**Scoop is live** and the Winget submission passed validation (CLA + moderator review pending); Homebrew tap, AUR and Flatpak manifests are drafted in the repo, not yet submitted.
free OSS signing, Apple Developer ID + notarization) are in
[docs/PACKAGING.md](docs/PACKAGING.md). Release history:
[CHANGELOG.md](CHANGELOG.md).

## Build from source

Prerequisites on every platform: **Go ≥ 1.26**, **Node ≥ 20**, and
the [Wails v2 CLI](https://wails.io/docs/gettingstarted/installation):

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
wails build -platform windows/amd64 -nsis -trimpath          # Windows .exe + installer
wails build -platform linux/amd64 -tags webkit2_41 -trimpath # Linux binary
wails build -platform darwin/universal -trimpath             # macOS .app (universal)

# Packaging helpers (same scripts CI uses)
./scripts/package-deb.sh build/bin/database-engineering-studio 1.1.5 dist-artifacts
./scripts/package-dmg.sh build/bin/database-engineering-studio.app 1.1.5 dist-artifacts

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
the test suite on every push/PR, a **live-test job** against real
PostgreSQL 16 / MariaDB 10.11 / Redis 7 / MongoDB 8 / SQL Server
2022 service containers, then builds Windows, Linux and macOS
packages. Pushing a `v*` tag additionally publishes a GitHub
Release with all installers attached.

## Architecture

```text
Frontend (React + TypeScript)
   │  Wails JS bindings (typed DTOs only)
   ▼
internal/app        Wails bound methods, session registry, error mapping,
                    preview-token applies, export scheduler ticker
   ├── internal/drivers   Dialect interface + SQLite/MySQL/PostgreSQL/SQL Server
   ├── internal/connect   Shared profile -> connection plumbing (SSH open/validate)
   ├── internal/phase9    Global search, data quality, schema docs, notebooks,
   │                      SQL format/lint, geo parsing, pgvector, Git sync
   ├── internal/nosql     Redis + MongoDB standalone browsers (stateless)
   ├── internal/filequery Parquet/CSV/JSON -> temp SQLite file-query mode
   ├── internal/perfstats Performance dashboard + user/grants viewer
   ├── internal/cli       dbes command-line companion (cmd/dbes + cmd/dbqb alias)
   ├── internal/secrets   OS keyring passwords (+ encrypted-file fallback)
   ├── internal/schema    Lazy introspection + per-session cache
   ├── internal/query     Grid query builder, SQL runner, typed cells
   ├── internal/recovery  Connection-loss classification + retry policy
   │                      (reads may retry; writes never auto-retry)
   ├── internal/mutate    Structured changes -> preview/apply (transaction)
   ├── internal/ddl       Table designer DDL generation (structured)
   ├── internal/export    Streaming CSV/JSON/SQL/XLSX writers + escaping
   ├── internal/csvimport CSV/XLSX/JSON preview, inference, import
   ├── internal/backup    SQLite copy, MySQL/PG streaming SQL dump
   ├── internal/restore   Dump preview + guarded restore
   ├── internal/compare   ERD data + schema diff + migration preview
   ├── internal/migrations Comparison/migration plan generation,
   │                      checksum, executor, support matrix, report
   ├── internal/power     Data diff/sync SQL, migration files, anonymize
   │                      masking, schedule math, analytics, ERD SVG
   ├── internal/advisor   Index suggestions + usage analysis
   ├── internal/explain   EXPLAIN plan parsing per dialect
   ├── internal/fakedata  Seeded fake-row generation (+ plugin locales)
   ├── internal/plugin    Declarative plugins: manifest validation,
   │                      exporter templates, install (zip-slip safe)
   ├── internal/aiassist  BYOK AI SQL (schema metadata only)
   ├── internal/codegen   Laravel Model / Go struct / TypeScript
   ├── internal/sshtunnel SSH tunnel + host-key verification
   ├── internal/updatecheck GitHub Releases update check (throttled)
   ├── internal/storage   app.db: profiles, history, audit, settings,
   │                      schedules, bookmarks (schema v6)
   ├── internal/jsonutil  Shared JSON helpers
   ├── internal/version   Single version constant (1.1.5)
   └── internal/model     DTOs + AppError (the binding contract)
```

```text
main.go                  Wails entry, embeds frontend/dist
cmd/dbes/                dbes CLI entry point (cmd/dbqb/ = deprecated alias)
wails.json               Wails project config
build/appicon.png        App icon (1024×1024)
build/linux/             .desktop entry for the .deb package
scripts/                 package-deb.sh / package-dmg.sh /
                         contrast-check.py (theme WCAG audit)
frontend/src/            React UI (App.tsx, components/ incl. lazy
                         phase6/7/8/9 chunks, lib/api.ts binding +
                         browser mock, styles.css themes)
SPEC.md                  Full design spec (features, flow, build order)
TODO.md                  Phase checklist
ui-preview.html          Standalone interactive UI preview (sample data)
docs/USER_GUIDE.md       User guide (English)
docs/USER_GUIDE.my.md    User guide (Myanmar / မြန်မာ)
docs/images/             Screenshots (UI preview, sample data)
```

## Verification status

Verified in the build environment (Go 1.27.5, Node 24):

- `gofmt` / `go vet ./...` — clean.
- `go test ./...` — **passes across 33 packages with tests,
  0 failures** (v0.10 Group C final check; env-gated live tests
  skip without servers), including plugin manifest/template/
  zip-traversal/enable-disable tests, recovery
  classification/backoff, app.db backup/corruption-restore, session
  persist/restore and reconnect tests, plus the full Phase 1–9
  coverage (safe-editing transactions, DDL per dialect, XLSX/JSON
  round-trips, restore, index advisor, EXPLAIN, fake data, AI
  privacy assertions, SSH, CSV import, ERD/compare, cancellation,
  streaming export, codegen, data diff/sync, anonymize, schedules,
  global search/quality/docs/notebook/format-lint/geo/vector/Git
  sync, SQL Server dialect goldens, Redis/MongoDB/file-query, CLI).
- **Live servers — 20 live tests pass** against real
  **PostgreSQL 16.16 + PostGIS + pgvector**, **MariaDB 10.11**,
  **Redis 7** and **MongoDB 8** locally (`docker-compose.test.yml`),
  covering Phase 7–9 flows (DDL, import, restore round-trip, diff,
  anonymize, scheduled export, geo/vector, Redis/Mongo browsers)
  plus connect/introspection/grid/runner/layer-3 read-only refusal/
  mutations with rollback/dumps. **SQL Server** live tests run in
  CI's live-test job (SQL Server 2022 service container; the local
  VM cannot run it).
- **Compatibility matrix (CI)**: the full live suite runs on the
  primary versions (PostgreSQL 16, MariaDB 10.11, Redis 7,
  MongoDB 8, SQL Server 2022), and a parallel `live-matrix` job
  runs the core live subset (introspection/grid/runner/read-only,
  safe editing, EXPLAIN, monitoring/health catalog queries;
  Redis/MongoDB browser + CLI; SQL Server dialect + app) on
  PostgreSQL 14/15/16/17, **real MySQL 8.0**, MariaDB 10.11/11.4,
  Redis 7, MongoDB 7/8 and SQL Server 2019/2022.
  `docker-compose.test.yml` mirrors the matrix images/ports under
  the `matrix` profile for local runs. First matrix run
  (2026-12-13, commit `ae6cab6`): all 12 matrix jobs passed, plus
  the primary full live suite.
- **Size** (measured): `dbes` CLI stripped (`-trimpath -ldflags
  "-s -w"`) is **25.6 MB on Linux**; the GUI cross-compiled for
  Windows is **41 MB**. UPX is deliberately **not** used: it trips
  antivirus heuristics on unsigned binaries, breaks macOS code
  signing/notarization, and adds startup decompression cost — the
  strip/trimpath + vendor-chunk split already took the win safely.
- **Performance** (benchmarked): filtered export streaming is
  **4.1× faster**, data-diff allocations **−48%**, global search
  **−24%** (single scan). Frontend initial JS is split into vendor
  chunks (React/CodeMirror cached separately from app code) with
  Explore/Power/ERD/Compare/modals lazy-loaded on first open.
- `npm run build` — TypeScript clean, Vite production build succeeds.
- **Accessibility**: axe-core (headless Chromium) over grid/SQL/
  Connections/Explore/Power/palette/settings in the browser mock —
  **0 violations**; color-contrast clean in all 6 named themes
  (system = dark/light); `scripts/contrast-check.py` passes every
  body-text token pair at ≥4.5:1; scripted keyboard-only
  drive-through (skip link, sidebar Enter, tab arrows, grid arrows,
  More menu, palette, dialog trap/focus-return) passes; no
  horizontal overflow at 390px or 1280px.
- `dbes` smoke: `dbes version` → `dbes 1.1.5`; `dbqb` alias
  `dbqb version` → `dbes 1.1.5`; `dbes help` verified
  against this README's CLI section.

**Not verified yet:** launching the actual Wails desktop window (no
display in the build VM) and the JS bridge in a live shell, native
file/folder/save dialogs and progress events in the real window,
Windows/macOS packaged builds + installers on real machines
(unsigned; SmartScreen/Gatekeeper warnings expected), a real OS
keyring on a desktop (VM has no Secret Service; encrypted-file
fallback ran), TLS handshakes against a TLS-enabled server, a real
SSH host end-to-end, Oracle MySQL, Oracle TCPS/wallet and
SSH-to-Oracle against a real server (CI covers plain Oracle Free
23ai), replica routing against a real MySQL/PostgreSQL replication
setup (unit + two-file SQLite tests cover the routing logic),
scheduled-export firing
over time on a desktop, ERD PNG rendering in WebView, and Vim mode
in the real editor. First real-machine run is the check for these —
please report anything that breaks with a screenshot.

## License

The Community edition is free and MIT licensed (everything through v1.0.0 stays MIT), Copyright 2026 Arkar Yan. The first Professional feature (Audit Export & Compliance) is source-available in `pro/`, not MIT, and nothing is on sale yet — see Editions & licensing. Source, issues and releases are on GitHub.
Exception: [`pro/`](pro/README.md) (Professional modules) is
source-available under its own commercial licence
([pro/LICENSE](pro/LICENSE)), not MIT.
Latest release: **v1.1.5** (Windows, Linux and macOS installers + `dbes` CLI, unsigned, with SPDX SBOM and `SHA256SUMS`).
