# Database Engineering Studio — User Guide

**English** | [မြန်မာ](USER_GUIDE.my.md) ·
[README](../README.md) · [README (မြန်မာ)](../README.my.md)

This guide explains how to use **Database Engineering Studio**
(formerly DB Quick-Browser; v1.1.1) day to
day: connecting to databases, browsing and editing data safely,
running SQL, importing/exporting, backups, design tools, the simple-sidebar
sidebar (Overview / Connections / Projects / SQL Studio / Schema
Designer / Query Builder / Migration Studio / Data Studio / Performance /
Data Engineering / Testing / Backup & Restore / Activity History), the
`dbes` command-line companion (`dbqb` alias kept one cycle), keyboard
shortcuts, and troubleshooting. Design. Query. Compare. Engineer.
Studio Phases 1–13 are done (since v1.0.0); Phase 14 (Team
Collaboration) is skipped for now. Phase 15 (Licensing &
Distribution) is decided — **open-core**: everything through
v1.0.0 is Community edition (free, MIT, forever, no licence
needed), and the first Professional feature, Audit Export &
Compliance (§14b), is source-available in `pro/` under a
commercial licence (not MIT). See [EDITIONS.md](EDITIONS.md);
nothing is on sale yet (price and production signing key are
undecided).

Screenshots in this guide come from the interactive UI preview with
**sample data** — they show the layout, not a real database.

> **Simple UI:** the sidebar has 3 groups / 10 items — Work (Home, Data,
> SQL, Designer), Engineering (Compare, Migrations, Performance, Backup),
> More (Tools, Settings). Connections, Projects, Query Builder, Data
> Engineering, Testing and Activity History are in **Tools** (and Ctrl K).
> Each screen shows one blue primary action; other actions are under the
> **More** menu, destructive ones in red with their confirm step. Nothing
> was removed.


## Contents

- [1. Install](#1-install)
- [2. First run](#2-first-run)
- [3. Connections](#3-connections)
- [4. Browsing data](#4-browsing-data)
- [5. Editing data safely](#5-editing-data-safely)
- [6. SQL runner](#6-sql-runner)
- [7. Import and export](#7-import-and-export)
- [8. Backup and restore](#8-backup-and-restore)
- [9. Table designer and ERD](#9-table-designer-and-erd)
- [10. Schema compare and migrations](#10-schema-compare-and-migrations)
- [11. Power tools](#11-power-tools)
- [12. Explore](#12-explore)
- [13. Redis and MongoDB](#13-redis-and-mongodb)
- [14. Data files (Parquet / CSV / JSON)](#14-data-files-parquet--csv--json)
- [14b. Audit Export & Compliance (Professional)](#14b-audit-export--compliance-professional)
- [15. Themes and settings](#15-themes-and-settings)
- [16. Command line (`dbes`)](#16-command-line-dbes)
- [17. Keyboard shortcuts](#17-keyboard-shortcuts)
- [18. Safety: read-only means read-only](#18-safety-read-only-means-read-only)
- [19. Troubleshooting and FAQ](#19-troubleshooting-and-faq)
- [20. Glossary](#20-glossary)

## 1. Install

Download the file for your operating system from
[GitHub Releases](https://github.com/hidecard/db-quick-browser/releases)
(latest: **v1.1.1**).

| Platform | File | How to install |
|---|---|---|
| Windows | `database-engineering-studio_<version>_windows_amd64_installer.exe` | Run the installer |
| Windows (portable) | `database-engineering-studio_<version>_windows_amd64.exe` | Just run it — no install |
| Linux (Debian/Ubuntu) | `database-engineering-studio_<version>_amd64.deb` | `sudo apt install ./database-engineering-studio_<version>_amd64.deb` |
| Linux (other) | `database-engineering-studio_<version>_linux_amd64.tar.gz` | Extract and run the binary (needs GTK 3 + WebKitGTK 4.1) |
| macOS | `database-engineering-studio_<version>_macos.dmg` | Open, drag the app to Applications |
| macOS (zip) | `database-engineering-studio_<version>_macos_app.zip` | Unzip and run |
| CLI (all) | `dbes_<version>_<os>` | Put it on your `PATH` (see [§16](#16-command-line-dbes)) |

Requirements:

- **Windows** needs the WebView2 runtime (preinstalled on Windows 11
  and most Windows 10 machines).
- **Linux** needs GTK 3 and WebKitGTK 4.1 (the `.deb` declares them).
- **macOS** build is universal (Apple Silicon + Intel).

> **Builds are unsigned.** On first run Windows SmartScreen may
> warn — click **More info → Run anyway**. On macOS, Gatekeeper
> requires **right-click the app → Open** the first time. This is
> expected for unsigned builds; see
> [Troubleshooting](#19-troubleshooting-and-faq).

## 2. First run

![Data grid](images/grid.png)
*Sample data from the UI preview.*

On first launch a short **3-step onboarding** appears:

1. **Connect** a database or data file.
2. **Browse** tables in the grid.
3. **Query / Explore** with SQL, search and tools.

Dismiss it when done; reopen it any time from the command palette
(`Ctrl+K` → "onboarding").

The window layout:

- **Titlebar** — app name, current session (profile · driver ·
  read-only), sidebar toggle, `Ctrl+K` search button.
- **Sidebar** — connection profiles (with group filter), pinned
  tables, table list with row estimates.
- **Tabs** — Data Grid, SQL Runner, Connections, Power, Explore
  (plus ERD/Compare views when opened).
- **Status bar** — connection state, driver/version, read-only
  indicator (red), table/page/rows/query time, pending changes.
  On narrow windows secondary items hide first; connection and
  read-only always stay visible.

Your last session (profile, table, tab, query drafts) restores on
startup. **Remote databases never auto-connect** — you click to
connect. Local SQLite files do reopen. Production profiles are
never auto-connected, by design.

If a connection drops (server restart, network, SSH tunnel), a
banner offers **Reconnect** and the app retries automatically with
backoff (1s/2s/4s/8s, max 4 tries), re-establishing the SSH tunnel
and every read-only layer. Reads refresh after reconnect; **writes
are never auto-retried** — if a write died with the connection, the
app tells you the outcome is unknown and to verify manually.

## 3. Connections

![Connections](images/conn.png)
*Sample data from the UI preview.*

### 3.1 Add a connection

Open **Connections → New connection**, or press `Ctrl+K` and choose
the new-connection action. The form has **Basic** fields up front
and **Advanced** (TLS, schema, timeouts, SSH) collapsed.

Supported drivers and default ports:

| Driver | Default port | Notes |
|---|---|---|
| SQLite | — | File path, native picker, or drag & drop a `.db` file onto the window |
| MySQL / MariaDB | 3306 | TLS + SSH tunnel supported |
| PostgreSQL | 5432 | Schema field, TLS + SSH tunnel; PostGIS/pgvector tools in Explore |
| SQL Server | 1433 | Default schema `dbo`; read-only note in [§18](#18-safety-read-only-means-read-only) |
| Oracle | 1521 | Database field = **service name** (or `sid:<SID>`); Advanced owner field defaults to the login user; see [§3.8](#38-oracle) |
| Redis | 6379 | Standalone browser in Explore; DB index field |
| MongoDB | 27017 | Standalone browser in Explore; database field |

Steps:

1. Pick the driver.
2. Fill host/port/database/user (or the SQLite file path).
3. Enter the password — it is stored in the **OS keyring**
   (Windows Credential Manager / macOS Keychain / Linux Secret
   Service), never in the app database or plaintext.
4. Tick **Read-only** for any production or shared database.
5. Optionally set a **group** (Local / Staging / Prod / custom) and
   label color.
6. **Test Connection** — reports server version, duration and
   read-only state.
7. **Save**, then click the profile in the sidebar to connect.

### 3.2 Paste a connection URL

Paste a `postgres://…`, `mysql://…`, `sqlserver://…` or
`oracle://user:pass@host:1521/service` URL into the
URL field and the form fills itself. The password is extracted on
the backend behind a one-time draft token and is **never sent back
to the UI**. If the hostname contains `prod`, read-only + a red
label are suggested automatically — keep them unless you are sure.

### 3.3 Read-only profiles

Ticking **Read-only** locks the profile at three layers (UI,
backend, database session). Use it for production always. Details
and the SQL Server caveat: [§18](#18-safety-read-only-means-read-only).

### 3.4 Groups, colors, recent

- Group profiles as **Local / Staging / Prod** or your own names;
  each group can have a color.
- Filter the sidebar by group when you have many profiles.
- Move a profile by editing its group (suggestions are offered).
- Recent connections sort first; pin frequently used tables in the
  sidebar.

### 3.4a Connections manager, favourites, explorer (Studio Phase 2)

- **Connections** studio: search, filter by group or **Favourites
  only** (favourites sort first, here and on the dashboard). Star a
  card to favourite it — persisted in `app.db`.
- **Duplicate** copies a profile as "<name> copy"; the password is
  copied inside the OS keyring under a fresh reference and is never
  shown. Replica links and last-used/test state are not copied.
- **Test** records the last result per profile; cards and the
  dashboard show failures with the mapped error message (never a
  secret). Connect/reconnect outcomes update the same record.
- The connected card and the right inspector show live **pool
  status** (open / in use / idle / waits) and a **Reconnect**
  button; connect/query timeouts are on each card and edited under
  Advanced in the profile form. Pool status is n/a when not
  connected — never guessed.
- **Database Explorer** (sidebar): connection → database/schema →
  Tables / Views / Functions / Procedures / Triggers → columns.
  Routines and columns lazy-load when expanded; the note under the
  routines group states the honest per-driver subset (SQLite:
  triggers only). Filter objects by name; large schemas page with
  "Show more". Right-click a table (or its menu button) for Open
  data / New query / ER diagram / Compare / Copy name /
  Properties. Properties open the inspector: columns with types
  and PK/FK badges, indexes, row estimate, and size where the
  driver catalog reports it (otherwise n/a).

### 3.5 TLS

For MySQL/PostgreSQL/SQL Server choose TLS **disable / preferred /
required** and optionally a custom CA file. Redis/MongoDB use TLS
only when the mode is `required`. With an SSH tunnel, TLS-required
MySQL still verifies against the real hostname. **Oracle** is
different: the pure-Go driver cannot try TCPS then fall back, so
`preferred`/`disable` connect plain and `required` uses TCPS with
the **wallet directory** in the CA field.

### 3.6 SSH tunnel

MySQL, PostgreSQL, SQL Server and Oracle can connect through a bastion host:

1. In **Advanced → SSH tunnel**, enable the tunnel.
2. Enter SSH host/port/user and choose **key file** or **password**
   auth (the SSH password goes to the OS keyring too).
3. Host keys are verified against `~/.ssh/known_hosts` — strict
   mode, or accept-new (trust on first use). **A changed host key is
   always rejected**; if you see that error, stop and verify the
   server really changed before editing `known_hosts`.

**Passphrase-protected keys are supported** (v0.8.0): when the
chosen private key is encrypted, an **SSH key passphrase** field
appears in the form. Enter the passphrase once — it is stored only
in the OS keyring (or the encrypted-file fallback, like passwords),
is never shown again (a saved passphrase shows as `•••••• (saved —
blank keeps existing)`), and can be removed with **Clear
passphrase**. Unencrypted keys show no extra field. A wrong
passphrase gives a clear connection error; fix it in the profile
and reconnect.

Limits: Redis/MongoDB profiles have no SSH tunnel.

### 3.8 Oracle

- The **Database** field is the Oracle **service name** (for
  example `FREEPDB1`); write `sid:<SID>` to connect by SID instead.
- Tables are listed for one **owner** (schema): the Advanced owner
  field, or your login user when blank. Set it to browse another
  schema you have grants on.
- URL paste: `oracle://user:pass@host:1521/service`, with optional
  `?sid=ORCL`, `?schema=OWNER`, `?wallet=/path/to/wallet`.
- Read-only Oracle profiles pin a single connection and run
  `SET TRANSACTION READ ONLY` — the server refuses writes in that
  transaction. The snapshot is restarted before each read, so data
  stays fresh and later DDL by others does not break reads. There is no session-level switch, so a SELECT-only
  user is still the hard guarantee ([§18](#18-safety-read-only-means-read-only)).
- Honest limits: an empty string is NULL in Oracle; EXPLAIN writes
  to `PLAN_TABLE` (so it is refused on read-only profiles and the
  app says so); backup files use `DROP TABLE IF EXISTS … CASCADE
  CONSTRAINTS` (23ai+) — remove those lines for older versions, and
  prefer Data Pump for real Oracle backups; DDL commits implicitly;
  foreign keys have no `ON UPDATE` action.

### 3.9 Read replicas

In **Advanced → Read replicas**, tick saved same-driver profiles to
link as replicas of this (primary) profile. When you connect:

- Grid browsing, search, SELECTs, EXPLAIN, global search and
  exports run on the **first reachable replica** — forced
  read-only, and replicas never chain to their own replicas.
- Writes, DDL, import, restore and backup always run on the
  **primary**.
- The header shows a `reads → <replica>` badge and results carry a
  replica pill, so you can see where a query ran.
- If no replica is reachable — or one dies mid-read — reads fall
  back to the primary and a notice says so. SQL errors are never
  retried on the primary. (An export that dies mid-stream fails
  instead of silently restarting; the partial file is removed.)
- Replication lag is yours to manage: a replica can be behind the
  primary, so just-written rows may not appear in reads yet.
- Redis/MongoDB profiles cannot have replicas, and the `dbes` CLI
  always uses the primary.

### 3.7 Where passwords live

Passwords live in the OS keyring. If no keyring is available (some
Linux setups without Secret Service), the app falls back to an
AES-256-GCM encrypted file with a `0600` key file and shows a
warning on the connection form. That fallback is weaker than an OS
keyring — install a Secret Service provider (e.g. GNOME Keyring)
if you can.

## 4. Browsing data

1. Connect, then click a table or view in the sidebar. Row counts
   shown are estimates; an exact count is only fetched when you ask.
2. **Page** with Prev/Next; page size is configurable in Settings.
3. **Sort** by clicking a column header (a primary-key tie-breaker
   keeps paging stable). **Shift+click** adds more sort keys
   (asc → desc → removed); the toolbar shows the active sort list
   and headers carry key numbers. Drag a header to **reorder**
   columns and drag its right edge to **resize** — order and widths
   are remembered per table.
4. **Quick search** filters text columns on the current table.
5. **Filters** opens the filter builder: column + operator
   (`=`, `!=`, `>`, `LIKE`, `IS NULL`, `IN`, `BETWEEN`, …) rows.
   Values are bound parameters — you never type raw `WHERE` text.
6. Cells are typed: `NULL` looks different from empty text, DECIMAL
   keeps full precision, BLOBs show a preview, JSON is detected.
7. **Row detail** — open a row to see key-value pairs, pretty JSON,
   and copy actions: copy value, row as JSON, row as `INSERT`
   (dialect-correct escaping).
8. **Foreign keys** — click an FK cell to jump to the parent row;
   "Referenced by" lists child tables with counts. A back stack
   returns you. **Hover or focus** an FK cell (in the grid or the
   row-detail drawer) to see an inline **parent-row preview**
   popover first — one cached single-row fetch, no navigation;
   `Esc` closes it. If the parent row is missing, the popover says
   so instead of erroring.
9. **Column stats** — from the column header: NULL %, distinct
   count, min/max, max length (on demand, cached).
10. **Pin columns** to freeze them on the left per table;
    **bookmark rows** by primary key and jump back from
    Power → Bookmarks.
11. **Chart** — on numeric results, open the chart view, pick X/Y,
    and download PNG/SVG.

Keyboard: arrow keys move between cells, `Home`/`End` row
start/end, `PgUp`/`PgDn` ±10 rows, `Enter` edits (or views when
read-only). See [§17](#17-keyboard-shortcuts).

## 5. Editing data safely

Editing follows one rule everywhere: **change → SQL preview →
confirm → transaction → audit log**. Nothing is written before you
confirm the preview.

1. Click a cell and edit it (or press `Enter` on a focused cell).
   The change becomes a **pending change** — the status bar counts
   pending changes, and `Ctrl+Z` undoes pending edits.
2. Insert, duplicate and delete work the same way. **Bulk edit**:
   tick rows, choose **Bulk edit**, pick a column and value (or
   NULL) — one pending change is staged per selected row, then the
   same SQL preview → confirm → transaction → affected-row
   verification path applies them.
3. When ready, open the **SQL preview**: generated statements with
   bound parameters; secret-looking values are masked.
4. **Confirm** to apply. The backend re-derives the plan from the
   structured changes (it never executes SQL text from the UI),
   applies everything in **one transaction**, and verifies
   affected-row counts — or rolls back.
5. Every applied change is written to a local **audit log**.

Rules and limits:

- Tables **without a primary key** and **views** are read-only in
  the grid; the reason is shown. Use the SQL runner if you must
  change them, with the destructive guard watching.
- **JSON columns** get a tree editor (add/remove keys, edit leaves)
  plus raw format/minify/validate with error position and a
  changed-paths diff. It applies through the same pending →
  preview → transaction path.
- On a **read-only profile** all editing is disabled and rejected
  again on the backend.

> Editing production data is still editing production data. The
> preview is your last chance to read the SQL — read it.

![Demo: pending change, SQL preview, confirm](images/demo-sql-preview.gif)
*Demo GIF from the UI preview with sample data.*

## 6. SQL runner

![SQL runner](images/sql.png)
*Sample data from the UI preview.*

- **Editor** — CodeMirror 6 with per-driver dialect and
  schema-aware autocomplete (tables, columns, functions), folding
  gutter, find & replace (`Ctrl+F`), comment toggle (`Ctrl+/`).
  Optional **Vim keybindings** in Settings (normal/insert/visual;
  `Ctrl+Enter` still runs).
- **Run** — `Ctrl+Enter` runs all / the selection / the statement
  under the cursor. Multi-statement scripts are split safely per
  dialect; results show per statement, stopping on error.
- **Cancel** a running query from the toolbar; telemetry shows
  milliseconds, rows and statement kind. A configurable result cap
  protects the UI from huge results.
- **Tabs** — multi-tab scratchpad, each tab **bound to one
  connection** (chip shows the connection, READ-ONLY badge and
  environment; switching tabs never retargets a tab — execution
  uses the tab's bound connection only, reconnecting to it if
  needed). Auto-restored; `Ctrl+T`/`Ctrl+W` new/close, `F2`
  rename. **Saved queries** with search/pin (`Ctrl+S` saves).
  **History** is searchable. A per-tab **timeout (s)** override sits
  in the toolbar (0/empty = profile/settings default, capped by
  the profile timeout).
- **Parameters** — write `:name` or `?` placeholders and running
  prompts for each value (text/number/bool/date, or NULL). Values
  bind as **driver parameters**: they are never interpolated into
  the SQL text and never written to history or the audit log.
- **Transactions** — **Begin transaction** pins an explicit
  transaction to the tab and its bound connection; statements in
  that tab run inside it (result pill: `transaction`) until
  **Commit** or **Rollback**. The bar shows the connection,
  statement count and start time, plus the driver honesty note
  (PostgreSQL/SQLite: DDL is transactional; MySQL/Oracle: DDL
  implicitly commits; SQL Server: partial). Closing the tab,
  disconnecting or reconnecting **rolls back** automatically.
  Read-only connections cannot start a write transaction.
  Rebinding a tab to another connection is blocked while its
  transaction is open. Begin/commit/rollback and SQL-runner
  mutations are written to the audit log (placeholders only).
- **Result grid** — click a column header to sort, filter rows,
  page through results, toggle column visibility, click a cell to
  copy it, or copy a whole row. Results are read-only here; edit
  in Data Studio through the structured preview flow.
- **Command palette** — `Ctrl+K` jumps to tables, columns, saved
  queries and actions, with shortcuts shown.
- **Format** button formats SQL (keyword casing, clause layout);
  the linter in Explore flags anti-patterns (see [§12](#12-explore)).
- **Destructive guard** — `UPDATE`/`DELETE` without a top-level
  `WHERE` gets a red warning; `DROP`/`TRUNCATE`/`ALTER` requires
  typing the table name.

### EXPLAIN and the index advisor

- **Explain** shows the plan tree with cost bars, row estimates and
  amber warnings on sequential/full scans; raw plan toggle included.
  **Analyze** (actual times) is SELECT-only and warns before running.
- When a scan looks fixable, the **index advisor** suggests an index
  from filter/join/order columns with an honest qualitative benefit
  (no invented speedup numbers). One click previews `CREATE INDEX`
  before applying.
- **Indexes** per table lists existing indexes, duplicates and
  redundant prefixes, unindexed foreign keys, and usage stats where
  the server exposes them (PostgreSQL `pg_stat_user_indexes`, MySQL
  performance_schema best-effort, SQLite honestly n/a).

### AI SQL assistant (optional, bring your own key)

**Ask AI** works with any OpenAI-compatible endpoint, including
local Ollama/LM Studio. The API key lives in the keyring only.
**Only schema metadata + your question are sent — never row data.**
Generated SQL is shown as a preview card and never auto-runs; the
destructive guard still applies when you run it.

### Code generation

From any table, generate a **Laravel Model** (fillable/casts/
relations), **Go struct** or **TypeScript interface** — copy or
save the result.

### Visual Query Builder

The **Builder** tab builds a SELECT without typing SQL:

1. Add tables to the canvas (drag, or the **Add** button) and tick
   the columns you want; **DISTINCT** is a checkbox.
2. When a second table has a foreign key to one already on the
   canvas, the join is suggested for you (`orders.user_id =
   users.id`) — pick INNER / LEFT / RIGHT / FULL / CROSS.
3. Add **WHERE** conditions (column + operator + value, values are
   bound), and GROUP BY / HAVING / ORDER BY / LIMIT from the
   controls below.
4. The generated SQL updates live with dialect-correct quoting.
   **Run (read-only)** executes it as a read-only query and shows
   the grid; **Open in SQL Runner** hands it to the editor;
   **Copy SQL** and **Save query** do what they say.

Limits: the builder generates SELECT statements only. It never
writes — edits still go through the pending → preview → confirm
path in [§5](#5-editing-data-safely).

### Query-result diff

Compare the results of two SELECTs (for example staging vs
production, or before/after a migration) by key columns:

1. Open **Query diff** from Power, Explore, or **Diff results** in
   the SQL Runner.
2. Give a source SELECT, a target SELECT (each on its connection)
   and the key column(s) that identify a row.
3. **Run diff** — rows are classified **added** (in source only),
   **removed** (in target only) and **changed**, with changed
   cells shown as target → source. Export the diff as CSV/JSON.

Limits: this is a read-only comparison — it never writes or syncs.
To apply differences between two connections, use **Data diff +
sync** in Power tools ([§11](#11-power-tools)), which has the
preview-token + transaction safety path.

### Advanced query workspace (v0.9.0)

Below the editor, the **Query workspace** card has three sections:

- **Presets** — save the current tab as a preset with a name, tags,
  and optional **Bookmark** (pins to the top) / **Template** flags.
  Search and filter by tag, bookmarked, or templates. **Insert**
  puts the SQL in the editor; **Run** executes it. Built-in
  templates (rows since date, count by group, search text column)
  can be inserted or saved as your own templates.
- **Parameterized presets** — write `:name` placeholders in the SQL
  (for example `WHERE city = :city AND total > :min_total`). When
  you run the preset, the app prompts for each parameter and
  **binds the values as driver parameters** — they never enter the
  SQL text, history or audit log. Preview/Insert rendered shows an
  escaped-literal rendering for review only. Numbers must parse as
  numbers, and the statement still passes the destructive-statement
  guard and read-only checks. Prompted values are never saved. Note that
  `:table_name`-style placeholders in templates are for identifiers
  — replace those by hand after inserting; prompts are for values.
- **Plan compare** — enter statement B (A defaults to the current
  tab) and **Compare plans**. Both statements get a plain EXPLAIN
  (nothing executes; ANALYZE is never used here) and the plan trees
  appear side by side with nodes only in A, only in B, or changed
  in cost/rows highlighted, plus the root-cost change.
- **Timeline** — a duration chart of your recent executions from
  local history (avg, p95, max; failures in red), for the current
  profile or all profiles. Click a run to insert its SQL.

Every execution also keeps its own **result tab** above the results
(Run 1, Run 2, … with time and duration), so you can flip between
runs without re-running. Result tabs are capped at 10 per query
tab; close individual tabs or keep only the latest.

## 7. Import and export

### Import (CSV / Excel / JSON / Parquet)

1. Open **Import data** (grid toolbar **More** menu, or `Ctrl+K`).
   SQL dumps use **Restore backup** instead (statement preview +
   typed confirm).
2. Pick a `.csv`, `.xlsx`, `.json`/`.ndjson` or `.parquet` file.
   Delimiter/BOM and headers are sniffed; Excel asks which sheet;
   JSON nested values become JSON text; JSON/Parquet `null` stays
   `NULL`. Parquet repeated/nested values import as JSON array
   text, raw bytes as base64 — labelled in the preview.
3. Review the preview and inferred types; map columns into an
   existing table or create a new one, and set each column's type.
4. Optional per-column **transforms** run before type conversion,
   pipe-separated: `trim`, `upper`, `lower`, `title`,
   `collapse-space`, `null-if-empty`, `null-if:<value>`,
   `default:<value>`, `replace:<old>=><new>`, `prefix:`/`suffix:`,
   `date:date|datetime|iso` (slash dates read day-first),
   `round:<places>`, `abs`. NULL stays NULL except `default:`.
   Unknown rules are refused, never ignored.
5. Optional **duplicate removal** (first row wins), keyed on all
   mapped columns or the target columns you list.
6. **Preview plan (dry run)** scans the file with the exact
   mapping/transform/conversion/duplicate rules and shows valid
   counts, row errors and a transformed sample — nothing is
   written (scan capped at 200,000 rows, stated when hit).
7. Choose **skip** bad rows or **abort** on error, then import.
   Progress + cancel are shown; you get a per-row error report.
   Imports are transactional — an abort rolls back.

### Export

Export the current page, the filtered set, or a SELECT result to
**CSV / Excel `.xlsx`** (typed cells, bold frozen header) /
**JSON array / NDJSON / SQL INSERT / Parquet** — plus any enabled
**exporter plugin** formats (see [Plugins](#15-themes-and-settings)).
Exports stream with progress
+ cancel; partial files are removed on cancel. Spreadsheet
formula-injection escaping is applied to CSV/Excel cells. Parquet
export (pure Go, no CGO) keeps integer/double/boolean types;
decimal, date and JSON export as exact text, and a value that
cannot fit its declared type fails the export instead of being
silently nulled.

### Scheduled export

In Power tools, create schedules: hourly/daily/weekly, table or
query, format (CSV/JSON/XLSX/SQL dump), target folder, filename
template like `{table}_{date}_{time}`. **Run now**, last-run status
and run history are included.

> Schedules run **while the app is open** — there is no
> background daemon when it is closed. A missed run fires once on
> next launch. Passwords stay in the keyring.

## 8. Backup and restore

### Backup / dump

From the toolbar **More** menu: SQLite gets a consistent copy
(`VACUUM INTO`); MySQL/PostgreSQL stream DDL + data (PostgreSQL
includes foreign keys). Progress + cancel; timestamped filename.

### Restore

1. Open **Restore** and pick a dump file. Supported: app dumps,
   mysqldump (including `DELIMITER`), pg_dump plain (including
   `COPY … FROM stdin`), SQLite `.dump` and database files.
2. Review the **preview**: statement count, tables affected,
   destructive statements highlighted.
3. Type the **target profile name** to confirm. Prod-labelled
   targets need an extra confirmation; **read-only targets are
   refused**.
4. Watch progress; cancel stops safely. On error, restore stops and
   reports exactly how many statements ran. Everything is
   audit-logged.

> MySQL DDL implicitly commits, so a failed MySQL restore can be
> **partially applied**. The report says how far it got — check the
> target before retrying. Always back up the target first.

## 9. Schema Designer, table designer and ERD

### Table designer / DDL editor

- **Create table**: columns with per-dialect types,
  length/precision/scale, nullable, literal defaults, primary key /
  autoincrement, unique, foreign keys.
- **Alter**: add/drop/rename column, rename table, add/drop index,
  add foreign key.
- The backend generates DDL from structured input (the UI never
  sends raw DDL), shows a **SQL preview**, and requires a typed
  confirmation for drops. Read-only profiles are rejected; changes
  are audit-logged.
- Unsupported alters are refused with a reason instead of silently
  rebuilding — e.g. adding a foreign key to an existing SQLite
  table.

### Schema Designer (visual canvas)

Open **Schema Designer** with a connection active. The connected
schema is reverse-engineered into a draft diagram: tables with
PK/FK/unique/index badges, relationship edges labelled 1-1 or 1-N,
views shown read-only.

- **Arrange**: drag tables (grid snap optional), pan/zoom, **Fit**,
  **Auto-layout**, minimap, Shift-click/Shift-drag multi-select,
  search highlight (Enter jumps to the table), double-click a table
  to open its data.
- **Edit the draft**: **New table**, inspector column/index editor,
  **Relationship** (1-N, 1-1 via a unique FK column, or M-N via a
  junction table), or drag from a column handle to another column.
  Delete stages a drop; **Undo/Redo** (Ctrl+Z / Ctrl+Y) covers every
  edit. Keyboard alternatives: table list + arrow keys/nudge buttons,
  relationship form, inspector forms — no drag required.
- **Draft bar**: staged changes are listed with validation issues
  (orphan foreign key, type mismatch, missing primary key).
  **Preview SQL** shows the exact DDL; destructive changes need you
  to type `DROP`; **Apply** runs in one transaction where the
  dialect supports transactional DDL (MySQL/Oracle apply
  sequentially and say so), optionally capturing a schema snapshot
  first. Read-only connections can design and preview but never
  apply. Existing-column type/nullability/default/PK changes and FK
  removal are refused with a reason — they need a migration, not a
  silent table rebuild.
- **Save/load**: name the diagram and **Save diagram** (stored per
  connection in app.db); load it later to see how it differs from
  the live schema. **Schema history** lists/captures snapshots.
- **Export**: PNG, SVG, or PDF (via print — choose Save as PDF in
  the print dialog). **Generate SQL** renders the diagram as
  CREATE TABLE/INDEX SQL for a chosen dialect (export only, never
  executed by that button).

The read-only ERD graph is replaced by this canvas; schema-doc
export still embeds an ERD SVG.

## 10. Schema compare and migrations

1. Open **Compare**, pick two connections.
2. Review differences: tables, columns, indexes, foreign keys.
3. Preview the migration SQL — compare **never auto-applies**.
4. **Migration generator**: save the diff as plain SQL, a **Laravel
   migration** (PHP up/down), **Goose**, or **golang-migrate**
   up/down files.

Down migrations are best-effort: where reversal is not safe (drops,
type changes) the generator leaves honest TODO comments instead of
guessing.

### Schema snapshots (v0.9.0)

Under schema compare, **Schema snapshots** keep a version history
of a profile's schema:

1. Connect (read-only is fine), optionally type a name such as
   "before orders migration", and **Capture snapshot**. The schema
   metadata (tables, columns, indexes, foreign keys — never row
   data) is stored in app.db with the time and a SHA-256 hash of
   the canonical schema. The newest 100 snapshots per profile are
   kept; captures whose hash matches the previous one are marked
   "no schema change".
2. In the timeline, mark one snapshot **A** (desired schema) and
   another **B** (target), then **Diff snapshots** or generate a
   **Migration preview** (plain SQL, Laravel, Goose, or
   golang-migrate) between them. This reuses the schema-compare
   engine and works offline — no connection needed. As always, the
   migration is a preview only and is never auto-applied.
3. **Export** any snapshot as JSON to share or archive it;
   **Import file** / **Paste JSON** brings one back (linked to the
   profile chosen in the timeline filter, or unlinked). The hash is
   recomputed from the imported contents, so a file whose stored
   hash was tampered with is flagged in the timeline instead of
   being trusted.

### Schema Comparison & Migration Studio

The **Migration Studio** tab is the full compare-and-apply workflow.
**Source** is the desired schema, **Target** is what changes. Each
side can be a connection or a saved snapshot; presets cover
**Dev vs Prod**, **Local vs Remote** and **Snapshot A vs B**, with
LOCAL / STAGING / PROD pills on both sides.

1. **Compare** — the diff tree shows + added / − removed /
   ~ modified tables, columns (type, nullability, default),
   indexes, foreign keys, primary keys, view definitions and
   routines where the driver exposes them. Routine bodies and
   check constraints are not introspected, and the screen says so.
   Tick **ignore** on changes you do not want migrated, filter by
   change type, **Save comparison**, or export an **HTML report**
   (for PDF, open the report and print → Save as PDF).
2. **Generate** — name the migration and generate the plan, or
   generate and save it directly. Saved migrations are versioned
   records in app.db with a SHA-256 checksum; saving the identical
   plan twice for the same target is refused. **Preview** shows
   the up and down SQL per target dialect. Destructive changes
   (drops, type narrowing) are flagged; changes that cannot be
   generated safely (for example a SQLite column type change,
   which needs a table rebuild, or a routine body) are marked
   **MANUAL** with the reason and are never silently executed.
   **Export files** writes versioned `*.up.sql` / `*.down.sql`
   plus a checksum manifest to a folder.
3. **Validate** — checksum, read-only target, driver match,
   destructive/manual warnings and the driver DDL-transaction
   support line (PostgreSQL/SQLite transactional, MySQL/Oracle
   implicit commit, SQL Server partial — the full matrix is on
   the screen).
4. **Checkpoint + confirm + execute** — optionally capture a
   schema snapshot first (plus a file backup for SQLite targets),
   type the target profile name exactly (production targets
   included — there is no bypass; read-only targets are refused
   by the backend), then **Execute migration**.
5. **Verify + history** — after executing, the app re-diffs the
   target against the desired schema and reports what still
   differs (ignored and manual changes included). The statement
   log, checkpoint, status and any failure recovery guidance are
   kept in run history; **Roll back (down)** runs the down
   migration where one exists. If a run fails on an
   implicit-commit driver (MySQL/Oracle), statements before the
   failure stay applied — the recovery note says exactly that and
   points at the checkpoint/down migration instead of promising
   an atomic rollback the driver cannot give.

## 11. Power tools

![Power tools](images/power.png)
*Sample data from the UI preview.*

- **Data diff + sync** — compare the same table between two
  connections by primary key: added / removed / changed rows with
  per-column old → new, summary counts, change-type filter, diff
  CSV export. Scans cap at 50,000 rows per side with truncation
  reported. Optional **sync SQL** (INSERT/UPDATE/DELETE) is
  generated on the backend, previewed, and applied only via a
  one-time preview token + confirm, in one transaction,
  audit-logged. Read-only targets are rejected.
- **Anonymize copy** — copy a table to another connection with
  per-column masking: name/email/phone/address become realistic
  Myanmar-aware fakes, or hash / null / keep. Preview before/after;
  a deterministic seed maps the same source value to the same fake,
  so foreign keys stay consistent. Read-only targets rejected;
  audit-logged. Ideal for turning production data into safe test
  data.

![Demo: anonymize copy rules and before/after preview](images/demo-anonymize.gif)
*Demo GIF from the UI preview with sample data.*
- **Fake data generator** — seeded test rows (1–100,000): Myanmar
  names/cities, `09…` phones, emails, money, dates, UUIDs, enums
  from existing values. FK columns sample real parent keys. Preview
  first; one transaction; progress + cancel.
- **History analytics** — most-run and slowest queries, runs per
  day chart, per-connection stats, clear history. Local only, no
  telemetry.
- **Query diff** — compare two SELECT results by key columns
  (added/removed/changed, CSV/JSON export); read-only, see
  [§6](#6-sql-runner).
- **Bookmarks** — jump to bookmarked rows (see [§4](#4-browsing-data)).
- **Scheduled export** — see [§7](#7-import-and-export).

## 12. Explore

![Explore](images/explore.png)
*Sample data from the UI preview.*

One tab, 14 sections. Each shows a connect-first empty state when
nothing is connected; mutations are confirm-gated and disabled on
read-only profiles.

- **Global search** (`Ctrl+Shift+F`) — find a text value in every
  table. Views are skipped; caps are 200 tables / 50 columns / 500
  hits; cancellable with a 60s timeout. Click a hit to open the
  table with the search prefilled.
- **Data quality** — per table: NULL/empty %, duplicate groups,
  orphan foreign-key counts, email/phone pattern failures (sampled,
  method stated). Export JSON/CSV.
- **Schema docs** — one click generates Markdown or self-contained
  HTML documentation: tables, columns, indexes, FKs, embedded ERD
  SVG. Save or copy.
- **SQL notebook** — `.dbqnb` files of markdown + SQL + chart cells.
  Run a cell or all cells against the connected profile; reorder
  cells; export HTML. Unsaved drafts auto-save locally and restore
  marked unsaved, with a close-window warning.
- **Format & lint** — SQL formatter (strings/comments preserved,
  idempotent) and a linter with 7 heuristic rules: `SELECT *`,
  missing `WHERE`, `JOIN` without `ON`, `LIKE` with leading `%`,
  `!=`, implicit-cast hints, missing `LIMIT`. Heuristics — treat
  warnings as advice, not errors.
- **Geo map** — WKT/EWKT/GeoJSON geometry (including PostGIS
  `ST_AsText`) drawn on an offline SVG map. No map tiles, no
  network.
- **Vector similarity** — pgvector-style nearest neighbours
  (cosine/L2) from a query vector or a reference row, computed in
  Go over a capped 5,000-row scan; the method is stated in the UI.
- **Saved-query Git sync** — keep saved queries as `.sql` files in a
  Git repo: status, init, pull `--ff-only`, push (**never forced**),
  import upserts by name. Dirty trees/conflicts stop with a report.
  Requires `git` on the machine.
- **Performance Analyzer** — database/table sizes (with the index
  share where the catalog separates it), **evidence-ranked
  bottlenecks** (running/slow queries, cache, connection pressure,
  deadlocks, oversized/index-heavy tables, weak health categories —
  each citing its measured numbers), local **query execution-time
  stats** (count/average/p95/slowest/errors), an **explain box**
  (plan tree with relative cost bars, sequential/full-scan
  detection, EXPLAIN ANALYZE where supported), per-table **index
  drill-down** (usage scans where reported, unused/duplicate
  flags, suggestions), and a **what this driver reports** list so
  n/a areas are explicit (e.g. SQLite has no index-usage stats or
  plan costs; SQL Server plan XML is not parsed; Oracle cache/slow
  stats are not collected; NoSQL is n/a here). **Recommendations
  only**: suggested index SQL is copy-only for your review — the
  app never creates an index automatically. Plus the monitoring
  and health dashboard:
  connections (with the server limit where exposed), uptime, cache
  ratio, slow queries, this app's connection-pool status and a
  best-effort deadlock counter where the server exposes them;
  15s auto-refresh toggle. Unavailable numbers show **n/a with a
  note** — never invented. The dashboard is read-only: it never
  kills queries or changes the server.
  - **Running queries**: statements currently executing on this
    database (other sessions included where your account may see
    them — PostgreSQL needs no extra grant for your own database,
    MySQL needs `PROCESS` for other sessions, SQL Server needs
    `VIEW SERVER STATE`). A warning banner appears when a query
    runs past the **long-query threshold** (default 30 seconds;
    change it inline on the dashboard or in Settings → Monitoring).
  - **Size history**: database/table size snapshots are stored in
    app.db (sizes only, never row data; newest 200 per profile)
    when you view the dashboard — at most one every 10 minutes —
    and on the schedule in Settings → Monitoring (default daily)
    for sessions that are connected while the app is open. The app
    never auto-connects a remote profile just to take a snapshot,
    and nothing runs while the app is closed. Database and
    per-table growth charts are drawn from the stored snapshots.
  - **Health score**: five categories — connection (share of the
    server connection limit), index (tables without a primary key,
    unused indexes where usage stats exist), data quality (orphan
    foreign-key rows, up to 20 FKs checked), slow queries (worst
    average plus queries currently past the threshold) and size
    growth (across snapshots). Every category lists its evidence;
    the exact formula is one click away on the dashboard.
    Categories that cannot be measured on your server show n/a and
    are excluded from the overall score — they are never guessed.
- **Users & grants** — read-only viewer: PostgreSQL roles + grant
  summary, MySQL users + `SHOW GRANTS`, SQL Server
  principals/permissions, Oracle users + table privileges. SQLite
  is honestly n/a.
- **Cross-database** — with a SQLite session, **attach** extra
  SQLite files (always read-only) under an alias and browse/query
  with schema-qualified names (`SELECT … FROM main.orders JOIN
  aux.users …`); detach when done. Cross queries are SELECT-only.
  The **federated join** takes a table or SELECT from two profiles
  (any SQL drivers), fetches each side up to the row cap (default
  10,000, max 50,000), and hash-joins in memory on the key columns
  (inner or left; NULL keys never match; `1` matches `1.0`). A side
  over the cap is an error — raise the cap or filter the SELECT;
  the app never joins a partial side silently. Progress and Cancel
  are shown while fetching; export the result as CSV or JSON.
  Federated sides are fetched from each profile's primary.
- **Redis / MongoDB browsers** and **data files** — next sections.

## 13. Redis and MongoDB

Create a Redis or MongoDB profile like any other connection, then
open it from the sidebar — the matching Explore browser opens
preselected. These are standalone browsers: no SQL grid/runner, no
SSH tunnel. TLS applies only when the mode is `required`.

### Redis

- Browse keys with SCAN paging; each key shows type and TTL.
- View string / hash / list / set / zset values (capped).
- Set value, delete key and change TTL — each needs confirmation,
  is rejected on read-only profiles, and is audit-logged.

### MongoDB

- Collections with estimated counts.
- Find with an extended-JSON filter (result cap 200).
- Insert / update / delete documents — confirmation required,
  read-only profiles reject, audit-logged. Auth source is the
  database or `admin`.

> Redis/MongoDB have no transaction preview like SQL editing.
> The confirm dialog is the guard — read it, especially deletes.

## 14. Data files (Parquet / CSV / JSON)

Open a `.parquet`, `.csv`, `.json` or `.ndjson` file (Explore →
Data files, or the empty-state button). The file is imported into
a **temporary read-only SQLite profile** (cap 500,000 rows,
truncation reported), then grid + SQL work as usual.

Honest note: this is an import, **not native DuckDB** — DuckDB's Go
driver needs CGO and this build is pure Go. Temporary files are
left for OS cleanup.

## 14a. Data Engineering pipelines and Testing Studio

**Data Engineering** (sidebar) holds saved pipelines. A pipeline has
a source (a table on the connected session, or a CSV / JSON /
Parquet / SQL-dump file — dump INSERT rows are read as data, never
executed), column mappings with transform chains (`trim | title`,
`null-if-empty`, `date:iso`, `round:2`, …), target types (the
preview shows the dialect type-mapping table), data-cleaning options
(trim, collapse whitespace, fill NULL/empty, remove duplicates) and
validation rules (required, unique, regex, range, length, enum,
type). Choose whether invalid rows are skipped (and reported) or
fail the whole run. **Preview (dry run)** shows sample mapped rows,
scanned/valid/invalid/duplicate counts, per-row errors and the
parameterised INSERT that will run — nothing is written. Tick the
confirm box, then **Run pipeline**: rows write in transaction
batches with progress; **Pause between batches** and **Cancel** act
between batches (committed batches stay committed and are reported).
Execution history lists every run with per-batch results; a failed
batch keeps its rows so **Retry failed batch** can re-insert exactly
that batch — writes are never auto-retried. A read-only target
connection refuses the run. Pipelines save in app.db and export to a
project folder's `pipelines/` (import reads them back).

**Testing Studio** (sidebar) holds saved test suites. Test kinds:
schema (table, columns, optional `name:TYPE`, primary key),
constraint (foreign-key orphans and unique-index duplicates),
duplicates, nulls, integrity (row-count bounds plus FK checks),
custom SQL assertions and migration tests. SQL assertions must be a
single read-only SELECT — the classifier refuses anything else and
it is never executed; expectations are `truthy`, `no-error`,
`rows=N`, `rows>=N`, `rows<=N` or `scalar=value`. Migration tests
apply up/down SQL on a scratch in-memory SQLite database only, never
on your connection. Disabled tests report as skipped. **Run suite**
shows pass/fail/skip/error with durations and details; reports
export as HTML or JSON and stay in run history. Seed profiles
generate deterministic fake rows (Myanmar names) — preview first,
tick confirm, then insert; read-only connections refuse the insert.
Suites export to a project `tests/` folder and run in CI with
`dbes test run --profile <name> --suite tests/suite.json`.

## 14b. Audit Export & Compliance (Professional)

Open **Activity History**. The audit log (mutations, DDL, import,
restore, …) is free for everyone and stays fully readable without a
licence. Each new entry is hash-chained to the previous one and
records the OS actor; entries from before the chain existed are
honestly labelled **pre-chain** — they cannot be verified and are
never backfilled.

The **Compliance Export** panel is the first Professional feature:

- **Without a licence (Community)** you still see the counts — total,
  hash-chained and pre-chain entries — and can preview how many
  entries an export would include. Export and verification show an
  upsell instead of running.
- **With a Professional licence** (import it in Settings > Edition &
  Licence; verification is offline) you can filter by date range,
  profile, actor and kind, preview the matching counts, and export a
  compliance bundle: HTML report, CSV, JSON and `manifest.json` with
  per-file SHA-256 hashes and a manifest hash. Secrets are always
  redacted; tick **Redact SQL literals** to also mask literal values
  in SQL previews.
- **Verify hash chain** recomputes every chained entry and reports
  valid, broken (with the first broken entry ID), or nothing
  verifiable yet when the log is all pre-chain.
- **Scheduled export**: enable daily or weekly exports with a
  retention period (0 keeps them forever). The bundle is written to
  the local `audit-exports` folder when the app opens and an export
  is due; older folders are pruned. It only runs while the app is
  open — there is no background service.
- CLI equivalent: `dbes audit export --out DIR` (bundle files:
  `audit-report.html`, `audit-entries.csv`, `audit-entries.json`,
  `manifest.json`; filters `--from/--to/--profile/--actor/--kind`,
  `--redact-literals`, `--json`) and `dbes audit verify [--json]`.
  Both need a Professional licence entitling `audit-export`
  (`license.json` next to `app.db`, or `$DBES_LICENSE_FILE`);
  without one they exit 3 and never touch the log. Verification
  always covers the whole log; export filters only select which
  entries are included. Full reference: [CLI.md](CLI.md).

## 15. Themes and settings

Settings has search and sections: **Appearance**, **Query &
safety**, **Updates**, **Editor**, **Edition & Licence**.

- **Edition & Licence**: shows the current edition (Community by
  default), licensee/seats/expiry when licensed, and imports or
  removes a licence file. Verification is fully offline
  (Ed25519-signed JSON; nothing is sent anywhere, no account, no
  hardware fingerprint). A missing, invalid or expired licence
  simply falls back to Community — existing features and your
  data are never locked. The licence file is stored as
  `license.json` next to `app.db`, which is also where the `dbes`
  CLI looks (or `$DBES_LICENSE_FILE`). A build with no licence
  signing key configured always runs as Community. See
  [EDITIONS.md](EDITIONS.md).

- **Themes**: System / Dark / Light / Dracula / Nord / Solarized
  Dark / Solarized Light, plus enabled **theme plugins**. Editor,
  grid and ERD follow the theme; every built-in theme passes WCAG
  4.5:1 body-text contrast (plugin themes are the author's
  responsibility).
- **Query & safety**: page size, query timeout, result cap, font
  size, destructive-guard behaviour.
- **Editor**: Vim keybindings toggle.
- **Updates**: update check on/off. When on, the app checks GitHub
  Releases at most once a day and shows a dismissible banner with a
  download link — it **never auto-downloads or installs**. Manual
  check lives in Settings → About. One unauthenticated request, no
  telemetry.
- **Responsive**: usable down to ~390px windows — sidebar drawer,
  full-screen modal sheets, priority status bar, touch targets.
- **Accessibility**: keyboard-only path for the whole app,
  focus-visible outlines, modal focus trap, grid arrow-key
  navigation, aria labels, reduced-motion support. Shortcuts:
  [§17](#17-keyboard-shortcuts).

### Plugins

Settings → **Plugins** (or `Ctrl+K` → Plugins) manages declarative
JSON-manifest plugins stored in `plugins/` next to `app.db`:
**exporter** templates (XML/HTML/Markdown/SQL/JSON variants in the
export dialog), **faker** locales (in the fake-data generator's
locale picker; built-in is Myanmar `my-MM`), and **theme** colours
(in the theme picker above). Install from a folder or `.zip`,
enable/disable, remove, or open the plugins folder. Disabled
plugins disappear from all three pickers; a broken manifest is
listed with its exact error and never used.

**No plugin code ever runs.** A plugin is one `manifest.json` of
data — no scripts, no network, no file access beyond the manifest.
Manifests are validated (size caps, known placeholders/tokens,
plain colours only, faker patterns are a bounded DSL not regex) and
zip installs are checked for path traversal before anything is
copied. Samples (XML + Markdown exporters, Thai faker, Midnight
Teal theme) are in `examples/plugins/`; the full format and
security boundary are in [PLUGINS.md](PLUGINS.md).


## 16. Command line (`dbes`)

`dbes` is the pure-Go CLI companion (`dbqb` is a deprecated alias
for one release cycle — identical commands; the `dbqb_<version>_<os>`
alias asset ships alongside). It shares the desktop app's
saved profiles (`app.db` in the OS config directory), passwords
(same OS keyring / encrypted fallback, never printed), SSH tunnels
and safety guards. Download `dbes_<version>_<os>` from Releases and
put it on your `PATH`, or build it:
`go build -trimpath -ldflags="-s -w" -o dbes ./cmd/dbes`
(alias: `-o dbqb ./cmd/dbqb`).

```text
dbes [--data-dir DIR] <command> [flags] [args]
```

Data directory: `--data-dir DIR`, else `$DBQB_DATA_DIR`, else
`<OS config dir>/db-quick-browser` (same as the desktop app).
`--profile` accepts a numeric id or a profile name.

| Command | What it does |
|---|---|
| `dbes profiles list [--format table\|json]` | List profiles (id/name/driver/host/database/group/read-only; never passwords) |
| `dbes ping --profile <id\|name> [--format table\|json]` | Test a connection (SQL, Redis, MongoDB); prints server version + latency |
| `dbes query --profile <id\|name> [--format table\|csv\|json] [--limit N] [--yes] "<SQL>"` | Run SQL; `--file query.sql` also works |
| `dbes export --profile <id\|name> --table T [--format csv\|json\|ndjson\|sql\|xlsx] [--out file] [--limit N]` | Stream a whole table out |
| `dbes schema-doc --profile <id\|name> [--format md\|html] [--out file]` | Generate schema documentation |
| `dbes diff --profile-a A --profile-b B --table T [--format table\|json] [--limit N]` | Compare a table between profiles (counts only) |
| `dbes search --profile <id\|name> [--limit N] [--format table\|json] "<term>"` | Global text search across tables |
| `dbes quality --profile <id\|name> --table T [--format table\|json\|csv]` | Data-quality report |
| `dbes redis get --profile <id\|name> [--format table\|json] <key>` | Show one Redis key (string/hash/list/set/zset; value capped 64 KiB / 200 entries, truncation flagged) |
| `dbes redis scan --profile <id\|name> [--pattern P] [--limit N] [--format table\|json]` | List keys matching a pattern (default `*`, `--limit` default 100, max 10000) |
| `dbes redis export --profile <id\|name> [--pattern P] [--limit N] [--out file]` | Export matching keys + values as JSON (hash = object, list/set = array, zset = [{member,score}]) |
| `dbes mongo find --profile <id\|name> --collection C [--filter '<extended JSON>'] [--limit N] [--format table\|json\|ndjson]` | Find documents (`--limit` default 50, max 200; truncation reported) |
| `dbes mongo export --profile <id\|name> --collection C [--filter '<extended JSON>'] [--limit N] [--format json\|ndjson] [--out file]` | Export documents (default limit 1000, max 10000) |
| `dbes audit verify [--json]` | Professional: verify the audit hash chain (exit 1 if broken or nothing chained yet) |
| `dbes audit export --out DIR [--from DATE\|RFC3339] [--to DATE\|RFC3339] [--profile NAME] [--actor USER] [--kind KIND] [--redact-literals] [--json]` | Professional: export the compliance bundle (HTML/CSV/JSON + `manifest.json`) |
| `dbes version` | Print the version (same as the desktop app) |
| `dbes help [command]` | Help, or per-command help with examples |

Examples:

```bash
dbes profiles list
dbes ping --profile prod-mysql
dbes query --profile shop "SELECT id, name FROM users LIMIT 10"
dbes query --profile 2 --format csv --file report.sql > report.csv
dbes query --profile shop --format json --limit 500 "SELECT * FROM orders"
dbes export --profile shop --table users --format csv --out users.csv
dbes schema-doc --profile shop --format md --out schema.md
dbes diff --profile-a staging --profile-b prod --table users
dbes search --profile shop "yangon"
dbes quality --profile shop --table users --format json
dbes redis scan --profile cache --pattern "session:*" --limit 50
dbes redis get --profile cache session:abc --format json
dbes redis export --profile cache --pattern "user:*" --out users.json
dbes mongo find --profile logs --collection events --filter '{"level":"error"}' --limit 20
dbes mongo export --profile logs --collection events --format ndjson --out events.ndjson
dbes help redis
dbes help query
```

Safety and limits:

- `query` may contain several statements; **all are guard-checked
  before any runs**. Read-only profiles reject mutations;
  destructive statements (`DROP`/`TRUNCATE`/`ALTER`,
  `UPDATE`/`DELETE` without `WHERE`) need `--yes`.
- Query results cap at `--limit` (default: the app result-cap
  setting); truncation is reported.
- `export` streams row by row with no cap unless `--limit` is
  given; a partial file is removed if the export fails. Default
  output is stdout (summary goes to stderr).
- `diff` scans at most 50,000 rows per side by default and reports
  truncation. It is read-only — nothing is written.
- `search` caps: 200 tables, 50 text columns per table, 500 hits;
  `--limit` caps hits per table (default 20, max 100).
- Redis/MongoDB profiles refuse SQL commands with a clear message;
  use the read-only `dbes redis get|scan|export` and
  `dbes mongo find|export` verbs instead (plus `ping`). There is
  deliberately no set/delete/insert/update verb, so read-only
  profiles work and nothing mutates. MongoDB `--filter` is extended
  JSON (`{"$oid": "…"}` works). Export summaries go to stderr when
  writing to stdout, so pipes stay clean.

Exit codes: `0` success · `1` failure (including a broken audit
hash chain) · `2` usage error · `3` safety-guard refusal
(including `dbes audit` without a Professional licence — it
refuses before touching the log; the licence is read from
`license.json` next to `app.db` or `$DBES_LICENSE_FILE`). That makes `dbes` safe to use in scripts:
a guard refusal is distinguishable from a real failure.

Studio commands (Phase 13, uniform `--json`, non-interactive
`--yes` guards) cover automation and CI:

```bash
dbes connection list --json
dbes schema diff --profile-a staging --profile-b prod --fail-on-diff
dbes migration generate --source staging --target prod --name add_users --out database/migrations
dbes backup verify --file backups/shop.db.gz.enc --passphrase-env BACKUP_PASSPHRASE --restore-test --json
dbes test run --profile shop --suite tests/suite.json --report report.html --json
```

Full reference + CI examples: [CLI.md](CLI.md) (English + Myanmar).

## 17. Keyboard shortcuts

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
| `← ↑ ↓ →` | Move between grid cells; `Home`/`End` row start/end, `PgUp`/`PgDn` ±10 rows |
| `←` / `→` on tabs | Move between main tabs / query tabs (`Home`/`End` too) |
| `F2` | Rename focused query tab |
| `↑` / `↓` in More ▾ | Move in the table-tools menu (`Esc` closes, focus returns) |
| `Enter` | Edit focused grid cell (or view row when read-only) |
| `i` / `Esc` | Vim insert / normal mode (when Vim keybindings are on) |

On macOS, `Cmd` works in place of `Ctrl` for these shortcuts.

## 18. Safety: read-only means read-only

A read-only profile is locked at **three layers**, so a production
database cannot be modified even if one layer has a bug:

1. **UI** — red banner, mutation buttons disabled.
2. **Backend** — the query service rejects non-SELECT statements;
   every apply path (edits, DDL, restore, data sync, anonymize,
   Redis/MongoDB mutations) re-checks read-only server-side.
3. **Database session** — SQLite files open with `mode=ro` +
   `PRAGMA query_only=ON`; PostgreSQL sessions start with
   `default_transaction_read_only=on`; every pooled MySQL connection
   runs `SET SESSION TRANSACTION READ ONLY` before use.

**SQL Server caveat:** T-SQL has no session read-only switch, so
layer 3 there is best-effort (`ApplicationIntent=ReadOnly` for
Availability Groups) and layers 1–2 carry the guarantee. For a hard
guarantee on SQL Server, connect with a **SELECT-only login**.

Other safety rules:

- Mutations everywhere: **structured input → backend-generated SQL
  → preview → explicit confirm → transaction → audit log**. The
  frontend never sends raw SQL for edits, DDL, sync or anonymize.
  Generated migrations/diffs are files/previews only.
- Passwords in the OS keyring, never plaintext; the encrypted-file
  fallback warns you (see [§3.7](#37-where-passwords-live)).
- No cloud account, no telemetry. Network calls are only your
  databases, optional SSH/AI endpoints you configure, and the
  optional GitHub update check.
- AI assistant sends schema metadata + your question only, never
  row data (see [§6](#6-sql-runner)).
- Writes are never auto-retried after a dropped connection
  (see [§2](#2-first-run)).
- The app's own `app.db` is integrity-checked on open with rotating
  backups (`app.db.bak1…3`); a corrupt file is preserved renamed
  (`app.db.corrupt-<timestamp>`, never deleted) and the newest
  healthy backup restored, with the UI reporting what happened.

### Use a SELECT-only account for production (especially SQL Server)

The three layers above protect you from the app's own bugs. A
database account that *cannot* write protects you from everything
else too — a compromised laptop, another tool, a pasted statement
in the wrong window. For production, connect with a dedicated
read-only account **and** tick Read-only on the profile. This
matters most on **SQL Server**, where layer 3 is best-effort only:
there, a SELECT-only login is the hard guarantee.

Examples (adapt names; run as an admin, once):

```sql
-- PostgreSQL
CREATE ROLE dbes_ro LOGIN PASSWORD '…';
GRANT CONNECT ON DATABASE shop TO dbes_ro;
GRANT USAGE ON SCHEMA public TO dbes_ro;
GRANT SELECT ON ALL TABLES IN SCHEMA public TO dbes_ro;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
  GRANT SELECT ON TABLES TO dbes_ro;

-- MySQL / MariaDB
CREATE USER 'dbes_ro'@'%' IDENTIFIED BY '…';
GRANT SELECT, SHOW VIEW ON shop.* TO 'dbes_ro'@'%';

-- SQL Server (login + database user, SELECT only)
CREATE LOGIN dbes_ro WITH PASSWORD = '…';
USE shop;
CREATE USER dbes_ro FOR LOGIN dbes_ro;
ALTER ROLE db_datareader ADD MEMBER dbes_ro;
-- db_datareader is SELECT-only; do NOT add db_datawriter/ddladmin.
```

SQLite has no accounts: keep the file (and its directory)
read-only at the filesystem level for a hard guarantee, e.g.
`chmod 444 shop.db` on Linux/macOS. Redis: use an ACL user with
only read commands (`+@read`); MongoDB: the built-in `read` role.
Rotate these passwords like any other credential, and keep a
separate writable account only for the moments you truly need it.

Good habits:

- Mark every production profile **Read-only** + red label + Prod
  group. Use a separate writable profile only when you truly need
  it, and delete/disable it afterwards.
- Back up before restore, DDL drops and data sync.
- Read the SQL preview. Every time.

## 19. Troubleshooting and FAQ

### Windows says "Windows protected your PC" (SmartScreen)

The build is unsigned. Click **More info → Run anyway**. If your
organisation blocks unsigned apps, build from source (see README)
or ask your admin.

### macOS says the app "cannot be opened" / unidentified developer

Gatekeeper + unsigned build. **Right-click the app → Open**, then
confirm. Only needed the first time.

### Linux: app does not start / blank window

Check GTK 3 + WebKitGTK 4.1 are installed
(`libgtk-3-0`, `libwebkit2gtk-4.1-0` on Debian/Ubuntu; the `.deb`
declares them). On other distros install the equivalents.

### Connection refused / timeout

- Is the server running and reachable (host/port/firewall)?
- For cloud databases, is your IP allow-listed?
- Through SSH: is the bastion reachable and your key accepted?
- Try **Test Connection** — it reports version, duration and the
  exact error. `dbes ping --profile <name>` gives the same from a
  terminal.

### "Host key changed" SSH error

The server's SSH host key differs from `~/.ssh/known_hosts`. The
app always rejects this. Verify with the server admin that the key
really changed (rebuild/migration) before removing the old line
from `known_hosts`. If nobody changed anything, treat it as a
possible man-in-the-middle and stop.

### Passphrase-protected SSH key error

Supported since v0.8.0. If connecting fails with a passphrase
error, the stored passphrase is probably wrong or missing: edit
the profile, re-enter the key passphrase (the field appears when
the chosen key is encrypted), save, and reconnect. **Clear
passphrase** deletes the stored secret from the keyring. The
passphrase is never displayed and never stored in `app.db`.

### Keyring warning in Connections

No OS keyring was found, so passwords use the encrypted-file
fallback (weaker). Install/enable a Secret Service provider
(GNOME Keyring / KWallet) on Linux and re-save the profile.

### Editing is disabled / table is read-only in the grid

Either the profile is read-only (red banner — intended), or the
table has no primary key / is a view. The grid shows the reason.
Use the SQL runner for PK-less tables, carefully.

### A write failed when the connection dropped

The outcome is unknown by design — writes are never auto-retried.
Reconnect and check the data before re-applying, to avoid double
inserts.

### Very large tables feel slow

Row counts are estimates until you ask for an exact count; paging
uses `LIMIT pageSize+1`. Prefer filters over quick search on huge
tables, lower the result cap, and use export (streaming) instead of
scrolling. Global search and diff have explicit caps and report
truncation.

### Scheduled export did not run

Schedules only run while the app is open. A missed run fires once
on next launch. Check the run history for errors (folder missing,
profile password changed).

### Update banner never appears

Update check may be off in Settings, or you are already on the
latest version. Manual check: Settings → About. The check needs
internet access to GitHub; offline failures are silent.

### Where is my data stored?

Profiles, history, audit log, settings, schedules and bookmarks
live in `app.db` in the OS config directory
(`<config>/db-quick-browser/`), with rotating backups. Passwords
live in the OS keyring (or the encrypted fallback file). Nothing is
sent to a cloud.

### Does it support Oracle / native DuckDB?

Oracle is supported (pure-Go `go-ora` driver, live-tested in CI
against Oracle Free 23ai) — see [§3.8](#38-oracle) for service
name vs SID, owner, wallet TLS and the read-only model. Native
DuckDB is still a roadmap item (its Go driver needs CGO);
Parquet/CSV/JSON files work today via file-query mode
([§14](#14-data-files-parquet--csv--json)).

## 20. Glossary

| Term | Meaning |
|---|---|
| Profile | A saved connection (driver, host, database, group, read-only flag). Passwords are stored separately in the keyring. |
| Read-only profile | A profile locked at UI + backend + database-session layers so it cannot modify data. |
| Pending changes | Cell edits collected locally, not yet applied. Applied only after SQL preview + confirm. |
| SQL preview | The exact generated statements shown before any mutation is applied. |
| Audit log | Local record of applied changes (edits, DDL, restore, sync, …). |
| DDL | Data Definition Language — `CREATE`/`ALTER`/`DROP` table/index statements. |
| ERD | Entity-relationship diagram of tables and foreign keys. |
| FK | Foreign key — a column referencing another table's key. |
| EXPLAIN | The database's query execution plan (costs, scans, joins). |
| Seq/full scan | Reading a whole table instead of using an index; often fixable with an index. |
| Dump | A backup file of schema + data as SQL (or a SQLite file copy). |
| Anonymize | Copying data with personal fields replaced by realistic fakes. |
| BYOK | Bring your own key — you supply your AI provider API key. |
| `app.db` | The app's own local SQLite store (profiles/history/settings). Not your database. |
| `dbes` | The command-line companion sharing profiles and safety guards (`dbqb` = deprecated alias, one release cycle). |

---

*Database Engineering Studio v1.1.1 · [README](../README.md) ·
[မြန်မာ လမ်းညွှန်](USER_GUIDE.my.md) · Builds are unsigned.
Community edition is MIT licensed; `pro/` Professional modules
are source-available under a commercial licence — see
[EDITIONS.md](EDITIONS.md).*
