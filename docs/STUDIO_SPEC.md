# Database Engineering Studio — Product & UI Design Specification

> **Status:** Approved by Smith 2026-12-16 (all defaults) — Phase 1 implementation basis.
> Phase 1 (shell + dashboard + rename B), Phase 2 (Connection &
> Explorer), Phase 3 (SQL Studio) and Phase 4 (Schema Designer)
> implemented from this spec; later phases per §9.
> **Base:** `hidecard/db-quick-browser` v0.11.0 (main `f869a30`). Existing
> features are **not rewritten** — this spec re-frames the existing
> Go + Wails v2 + React/TypeScript engine as a professional platform and
> defines what is added, in what order.
> **Companion preview:** `../studio-preview.html` (interactive IDE-shell mock,
> sample data labelled).

---

## 1. Product identity

| | |
|---|---|
| Product | **Database Engineering Studio** |
| Tagline | **Design. Query. Compare. Engineer.** |
| Type | Professional database engineering desktop application |
| Audience | Database developers, backend developers, DBAs, engineering teams |
| Platforms | Windows, Linux, macOS (existing Wails builds + CLI) |
| Backend | Go (existing `internal/` packages) |
| Desktop shell | Wails v2 |
| Frontend | React 19 + TypeScript (existing) |
| App storage | SQLite `app.db` (existing) |
| SQL editor | CodeMirror 6 today; Monaco evaluated in §7.1 (recommendation: keep CodeMirror) |
| Diagram engine | Custom SVG today; React Flow evaluated in §7.2 |
| CLI | Pure Go (`dbqb` today → `dbes` decision in §10) |

### 1.1 Principles (non-negotiable)

1. **Local-first, offline-capable.** Every core workflow works with no
   network. Cloud is never mandatory.
2. **No mandatory AI API.** AI assistance stays BYOK/optional (existing
   `internal/aiassist`); schema metadata + question only, never row data,
   never auto-run.
3. **Secure connections.** Passwords/passphrases only in the OS
   keychain/credential store (existing `internal/secrets`, AES-256-GCM
   encrypted-file fallback with UI warning). Never plaintext in `app.db`,
   never logged, always masked/redacted in UI and errors.
4. **Safety model is preserved exactly** (see §1.2). The rebrand must not
   weaken it; new modules inherit it.
5. **Draft → preview → confirm → execute → verify.** Schema design,
   migration, import, restore and bulk edits never apply directly.
6. **Evidence over claims.** Performance/health/backup screens show only
   real measurements, with honest "n/a" where a driver cannot provide
   data. Recommendations only — the app never auto-creates an index,
   never auto-applies a migration.
7. **Extensible, declarative-first.** Existing plugin system
   (`internal/plugin`, manifest-only, no code execution) is the extension
   model; no arbitrary code plugins.
8. **One workspace, not many dashboards.** Features live as tabs/panels in
   a single IDE shell (§2), not as separate mini-apps.
9. **English UI, SVG icons only** (no emoji), responsive to 390 px,
   keyboard-first, accessible (existing axe/contrast standards kept).
10. **Documentation complete in English + Myanmar** for every shipped
    feature (standing rule).

### 1.2 Safety model (carried over unchanged)

- **3-layer read-only:** UI disabling + backend rejection + DB
  session-level read-only where the driver supports it (PostgreSQL
  `default_transaction_read_only`, MySQL session flag, SQLite `mode=ro`,
  Oracle pinned connection + `SET TRANSACTION READ ONLY`; SQL Server is
  layers 1–2 + `ApplicationIntent=ReadOnly`, documented honestly —
  SELECT-only login advised).
- **Structured mutations only:** the frontend never sends raw SQL for
  edits; backend builds parameterised statements from structured change
  sets, shows SQL preview, runs in a transaction, verifies affected-row
  counts, rolls back on mismatch.
- **Destructive guards:** WHERE-less UPDATE/DELETE red warning;
  DROP/TRUNCATE/ALTER and restore require typing the object/profile name;
  production targets get an extra confirmation.
- **Classifier hardening:** multi-statement, comment-hidden and
  CTE-wrapped mutations are rejected on read-only profiles (regression
  tested since v0.9.0).
- **Audit log** in `app.db` for mutations, DDL, import, restore, sync,
  NoSQL writes; becomes the backbone of Activity History (§4.15).
- **Writes are never auto-retried** after connection loss (unknown
  outcome is reported, not guessed).
- **Per-connection isolation:** every tab, result, job and history entry
  is bound to exactly one connection profile; switching connection never
  silently retargets an open editor (see §2.4).

### 1.3 Non-goals

- Not a cloud database host, not a BI/dashboard product, not an ORM.
- No mandatory account, telemetry, or phone-home (update check stays
  opt-out-able, banner-only, existing behaviour).
- No native DuckDB (CGO); Parquet/CSV/JSON file-query via temp SQLite
  stays the honest substitute (500k cap labelled).
- Team collaboration is **later** and self-hosted/local-network first
  (§4.16); it must not block the single-user professional product.

---

## 2. Information architecture & application shell

### 2.1 Five-area IDE layout

```
┌────────────────────────────────────────────────────────────────────┐
│ Top bar:  menus · global search · connection · theme · bell · gear │
├──────────┬──────────────────────────────────────────┬──────────────┤
│ Sidebar  │  Workspace tabs (VS Code style)          │  Inspector   │
│ (13 nav) ├──────────────────────────────────────────┤  (properties,│
│          │  Active tab content                      │   context)   │
│ Explorer │                                          │              │
│ tree     ├──────────────────────────────────────────┤              │
│          │  Bottom panel: Results/Messages/Logs/    │              │
│          │  History (resizable, collapsible)        │              │
├──────────┴──────────────────────────────────────────┴──────────────┤
│ Status bar: connection · RO badge · driver · rows · job · version │
└────────────────────────────────────────────────────────────────────┘
```

| Area | Contents | Behaviour |
|---|---|---|
| Top bar | Menu bar (File/Edit/View/Database/Query/Schema/Tools/Window/Help), global search (Ctrl+K palette + Ctrl+Shift+F data search), active-connection switcher with READ-ONLY badge, theme toggle, notifications, settings | Menus mirror commands; every menu item also exists in the command palette. On ≤768 px menus collapse into one "Menu" button. |
| Left sidebar | 13-item primary nav (§2.2) + Database Explorer tree for the active connection | Collapsible to icon rail (≤900 px auto), bottom icon bar ≤640 px. Explorer tree is lazy-loaded (existing `internal/schema` cache). |
| Main workspace | Tab strip + active tab (Dashboard, SQL editor, ERD, grid, diff…) | Tabs are closable, reorderable, restorable; dirty tabs show a dot; each tab carries its connection chip (§2.4). |
| Right panel | Inspector: properties of selected object (table/column/connection/index), FK preview, validation messages | Collapsible; hidden by default ≤1024 px, opens as overlay drawer ≤768 px. |
| Bottom panel | Results / Messages / Logs / History tabs | Resizable height, collapsible (Ctrl+J); SQL results live here or in-tab (user setting, default in-tab for SQL Studio, bottom panel for logs/messages). |
| Status bar | Connection dot+name, driver, READ-ONLY badge, environment pill (LOCAL/STAGING/PROD), row count/selection, running job + cancel, app version | Highest-priority items survive at 390 px (connection + RO + job); the rest hide progressively. |

### 2.2 Primary navigation (13 items) and mapping from v0.11.0

| # | Studio nav | v0.11.0 home today | Change |
|---|---|---|---|
| 1 | Overview (Dashboard) | Start / Home cards | Expanded into full Dashboard (§4.1) |
| 2 | Connections | Start cards + edit form | Dedicated manager (§4.2) |
| 3 | Projects | — (saved-query Git sync only) | **New** (§4.14) |
| 4 | SQL Studio | Query → SQL Runner | Renamed + tab/inspector polish (§4.4) |
| 5 | Schema Designer | Design → ERD + table designer modal | Unified canvas + draft model (§4.5) |
| 6 | Query Builder | Query → Builder | Promoted to top level (§4.6) |
| 7 | Migration Studio | Design → Compare & snapshots + generator | Workflow studio (§4.8) |
| 8 | Data Studio | Browse grid + Power/Explore import/export | Grid + import/export/transform hub (§4.9) |
| 9 | Performance | Explore → performance + advisor + explain | Unified analyzer (§4.10) |
| 10 | Data Engineering | Power (diff/sync/anonymize/schedule) + file-query | Pipeline framing (§4.11) |
| 11 | Testing | Explore → data quality | Test-suite framing (§4.12) |
| 12 | Backup & Restore | Grid More menu + scheduled export | Dedicated studio (§4.13) |
| 13 | Activity History | Audit viewer + query history/analytics | Unified timeline (§4.15) |
| — | Settings | Rail + top icon (modal) | Full tab, searchable sections (§4.17) |

Rule: **nothing is removed.** Every v0.11.0 tool (Redis/Mongo browsers,
geo/vector, notebook, codegen, fake data, anonymize, cross-DB, plugins…)
keeps a home: NoSQL browsers under Connections/Explorer, specialist tools
under their studio's "More tools" section and always reachable via
Ctrl+K. A feature-mapping checklist is an exit criterion for Phase 1.

### 2.3 Tab model

- Tab kinds: Dashboard, Connection, Table (Data Studio), SQL Query,
  Schema Designer, Query Builder, Diff, Migration, Performance, Backup,
  Project file, Settings, Tool.
- Each tab: icon, title, connection chip (colour dot + short name, RO
  lock when read-only), dirty dot, close button; middle-click closes;
  Ctrl+Tab / Ctrl+Shift+Tab cycles; Ctrl+W closes (confirm if dirty).
- Session restore reopens tabs; **remote/production connections never
  auto-connect** (existing rule) — restored tabs show a reconnect state.
- Split editor (side-by-side tabs) is a Phase-3 stretch goal, not Phase 1.

### 2.4 Connection context model (anti-mixup rule)

- A tab is bound to one profile at creation. The top-bar switcher changes
  the **Explorer/default** connection, never the binding of open tabs.
- Running a query always shows its target in the tab chip and in the
  confirm dialog for destructive statements ("Run on **prod-main**
  (read-only)?" → blocked; "Run on **staging**?").
- Environment pills (LOCAL / STAGING / PROD·RO) and per-profile colour
  are shown in sidebar, tabs, status bar and every confirm dialog.
- Replica routing (existing) is shown as a badge: "reads → replica-1".

### 2.5 Responsive behaviour

| Width | Layout |
|---|---|
| ≥1280 | Full 5-area shell |
| 1024–1279 | Inspector collapsible overlay; sidebar labelled |
| 768–1023 | Icon rail; inspector drawer; bottom panel full-width |
| 641–767 | Icon rail; menus collapse; tabs scroll horizontally |
| ≤640 (incl. 390) | Bottom icon bar (5 primary + More sheet), single-column screens, full-screen sheets for dialogs, status bar minimal |

Desktop-first product, but every screen must remain usable and
overflow-free at 390 px (existing verified standard).

---

## 3. Design system

### 3.1 Colour

Semantic tokens only (existing theme system extended; 7 themes today:
System/Dark/Light/Dracula/Nord/Solarized Dark/Light + plugin themes).
New Studio default themes: **Studio Dark** and **Studio Light**.

| Token | Dark | Light | Use |
|---|---|---|---|
| `--bg` | `#0d1117` | `#f6f8fa` | App background |
| `--surface` | `#161b22` | `#ffffff` | Panels, cards |
| `--surface-2` | `#1c2330` | `#eef1f5` | Raised/hover |
| `--border` | `#2a3342` | `#d5dbe3` | Dividers |
| `--text` | `#e6edf3` | `#1a2230` | Primary text |
| `--muted` | `#8b98a9` | `#5b6b7f` | Secondary text |
| `--accent` | `#3b82f6` | `#2563eb` | Primary actions, focus |
| `--accent-2` | `#14b8a6` | `#0d9488` | Engineering highlights (diff add, success paths) |
| `--danger` | `#f85149` | `#d1242f` | Destructive, errors |
| `--warn` | `#d29922` | `#9a6700` | Pending changes, warnings |
| `--ok` | `#3fb950` | `#1a7f37` | Success, connected |
| `--diff-add-bg` / `--diff-del-bg` / `--diff-chg-bg` | tinted green/red/amber | same hues, lighter | Schema/data diff |

Rules: all body-text pairs ≥ 4.5:1 in every theme (existing
`scripts/contrast-check.py` gate); colour is never the only signal
(diff also uses +/−/~ glyphs; status also uses icon+label); no
red/yellow/green traffic-light window dots (standing rule).

### 3.2 Typography & spacing

- UI font: system stack (`-apple-system, "Segoe UI", Roboto, "Noto Sans",
  sans-serif`) — no webfont download (offline). Mono: `"JetBrains Mono",
  "Cascadia Code", Consolas, "DejaVu Sans Mono", monospace` fallback chain.
- Scale (px): 11 caption · 12 secondary · 13 body (default) · 14 emphasis ·
  16 section title · 20 screen title · 24 dashboard number.
- Spacing scale: 4/8/12/16/24/32. Panel padding 12–16; card gap 12.
- Radius: 6 controls, 8 cards, 10 dialogs. Border 1 px token colour.
- Density setting: Comfortable / Compact (grid row 32/26 px).
- Focus: 2 px accent outline, always visible on keyboard focus.
- Motion: ≤150 ms ease for panels/toasts; respects
  `prefers-reduced-motion`; no decorative animation.

### 3.3 Icons

Existing hand-written SVG set (`frontend/src/components/Icon.tsx`, 71
icons, stroke, `currentColor`, no dependency) is extended, not replaced.
New icons needed: project/folder-git, pipeline, test/flask, backup/archive,
activity/pulse, migration/branch, performance/gauge, inspector/panel,
notification/bell, environment/shield. Driver icons stay distinct
shape+colour per engine. **Emoji scan must remain 0** in `frontend/src`.

### 3.4 Component library (shared, in `frontend/src/components/`)

| Component | Used by | Notes |
|---|---|---|
| `AppSidebar` | Shell | 13 nav items, collapse, badges |
| `AppHeader` | Shell | Menus, search, connection switcher |
| `CommandPalette` | Global | Existing Ctrl+K, extended registry |
| `ConnectionTree` | Explorer | Lazy tree, context menus, filter |
| `TabManager` | Workspace | §2.3 model |
| `SqlEditor` | SQL Studio, Builder, Migration | CodeMirror 6 wrapper (existing) |
| `DataGrid` | Data Studio, results | Virtualised, typed cells, pin columns |
| `SchemaCanvas` | Designer, ERD | SVG today; React Flow spike §7.2 |
| `DiffViewer` | Diff, Migration, result diff | +/−/~ tree + side-by-side |
| `PropertyPanel` | Inspector | Object properties, validation |
| `LogConsole` | Bottom panel | Streaming job logs |
| `StatusBar` | Shell | §2.1 priorities |
| `ConfirmDialog` | Dangerous actions | Tiered (§5.3), typed confirm |
| `Toast` | Notifications | Bottom-right, action buttons |
| `EmptyState` / `LoadingState` | All screens | One primary action; skeletons |
| `JobProgress` | Import/backup/migration | Progress + cancel (existing events) |
| `EnvPill` / `RoBadge` | Everywhere | Environment + read-only visibility |

### 3.5 Screen states (every screen must define all four)

1. **Empty** — illustration-free, one sentence + one primary action
   (e.g. Dashboard with no connections → "New connection").
2. **Loading** — skeleton matching layout; no layout shift; cancel for
   long jobs.
3. **Error** — backend message + next-step hint + retry; never a raw
   stack trace; secrets redacted.
4. **No connection / read-only** — connect-first state; mutation
   controls disabled with reason tooltip, not hidden.

---

## 4. Screens

### 4.1 Overview — Dashboard (first screen on launch)

Layout: header (greeting-free, product title + version), quick-action
row, then card grid (2–3 columns desktop, 1 column ≤640).

- **Quick actions:** New connection · New SQL query · Open project ·
  Create ER diagram · Import data · Compare schema.
- **Connection overview:** total / active / failed (last test) counts;
  recent + favourite connection cards (driver icon, env pill, RO badge,
  last used, Open / SQL actions) — evolves existing Home cards.
- **Database overview** (connected profiles only, labelled as such):
  database count, tables, views, stored procedures/functions where the
  driver exposes them, total size where supported (honest n/a otherwise).
- **Recent activity:** recent queries, schema changes, migrations,
  backups — from audit/history stores; click opens the relevant studio.
- **System information:** app version, backend status, driver list with
  versions, `app.db` size + storage usage, update-available banner
  (existing check, never auto-download).
- **Empty state:** 3-step onboarding (Connect → Explore → Query/Design),
  reopenable from Ctrl+K (existing onboarding, restyled).
- Data rule: counts come from real stores/introspection only; nothing is
  estimated or faked. Failed-connection count = last recorded test
  result per profile.

### 4.2 Connections — Connection Manager

- Card + list views; search, group filter, favourites first; duplicate,
  edit, delete (confirm), test (with latency + server version result).
- Form sections: Basics (name, driver, host/port/database or file),
  Authentication (user, password → keychain only, show/hide, never
  pre-filled from storage), Security (TLS mode + CA, SSH tunnel
  incl. passphrase keys — existing), Advanced (schema, timeouts, pool
  size, read-only toggle, environment tag, colour, group, replica link).
- URL paste (`postgres://`, `mysql://`, `sqlserver://`, `oracle://` —
  existing) with prod-hostname → read-only suggestion.
- Pool status per active connection (existing `sql.DB` stats) in
  inspector; reconnect action; session restore never auto-connects
  remote/prod.
- Drivers: SQLite, PostgreSQL, MySQL, MariaDB (P0); SQL Server, MongoDB,
  Redis (P1); **Oracle already shipped (v0.10.0) and stays** — it is
  listed as supported, not dropped to match the P0/P1 list.

### 4.3 Database Explorer (sidebar tree + inspector)

- Tree: Connection → Database/Schema → Tables / Views / Functions /
  Procedures / Indexes / Triggers (per-driver capability) → Columns
  (type, PK/FK/unique badges). Lazy load + cache + refresh; filter box;
  pinned tables section (existing).
- Context menus: Open data, New query (pre-filled SELECT), View ERD,
  Design table, Compare, Backup table, Copy name/DDL, Export.
- Inspector shows selected object: columns, indexes, FKs (in/out),
  row estimate, size, DDL preview (read-only), grants summary where
  available (existing users/grants viewer).
- NoSQL: Redis key tree (SCAN, type/TTL) and Mongo collections keep
  their existing browsers, surfaced through the same tree.

### 4.4 SQL Studio

- Editor: syntax highlighting, schema-aware autocomplete (tables,
  columns, functions — existing), formatting + lint (existing), find &
  replace, folding, comment toggle, multiple cursors (CodeMirror),
  Vim mode toggle (existing), error highlighting from backend
  classification.
- Tabs: multiple query tabs, each bound to one connection (§2.4),
  autosaved drafts, saved queries with bookmarks/tags/templates and
  parameterised presets (`:name` prompts — existing).
- Execution: Run all / Run statement / Run selection, Cancel, timeout
  setting, transaction controls (Begin/Commit/Rollback with visible
  transaction state per tab — **new**, see gap table), Explain +
  Explain Analyze (SELECT-only guard — existing), plan visualisation
  (tree, cost bars, seq-scan warnings, plan comparison — existing).
- Results: grid with sort/filter, inline edit via pending-changes flow
  (existing), row selection, copy cell/row, export CSV/JSON/XLSX,
  pagination, column visibility/pin, typed formatting (existing typed
  `Cell` DTO), multiple result tabs (existing), result diff (existing).
- History per connection + analytics (existing); execution statistics
  (duration, rows, server time where available).
- Guardrails unchanged: read-only rejection, destructive confirm,
  multi-statement pre-guard, audit log.

### 4.5 Schema Designer (visual)

- Canvas: drag-and-drop tables, zoom/fit, auto-layout + manual layout,
  grid snap, minimap, multi-select, undo/redo (**new**), export
  PNG/SVG (existing) + PDF (**new**, §7.4).
- Editing model: **draft changes only.** Create/edit/delete table,
  columns, PK/FK/unique/index, 1-1/1-N/N-N relationships are staged in a
  draft; a Changes panel lists them; "Preview SQL" shows generated DDL;
  Apply runs the existing structured DDL path (preview + typed confirm
  for drops + audit). The live DB is never edited by dragging.
- Reverse engineer: load existing schema into canvas (existing ERD
  introspection). Diagram → SQL generation; diagram → database via the
  draft/apply flow. Schema + relationship validation with inspector
  messages (orphan FK target, missing PK warning, type mismatch).
- Saved diagrams: layout + draft persisted (app.db; project file
  `diagrams/*.json` when inside a Project, §4.14). Schema version
  history via existing snapshots.
- Table designer form (existing DDL editor) remains as the precise
  property editor inside the inspector — canvas for structure, form for
  detail.

### 4.6 Query Builder

- Existing visual builder promoted: select tables, drag/click columns,
  FK-suggested joins (INNER/LEFT/RIGHT/FULL/CROSS), WHERE, GROUP BY,
  HAVING, ORDER BY, LIMIT, DISTINCT, aggregates; live generated SQL
  with dialect quoting; Run (read-only) / Open in SQL Studio / Copy /
  Save.
- SQL → Visual: only for the supported SELECT subset; anything else
  opens as read-only SQL view with an honest "not representable
  visually" note. No silent lossy conversion.

### 4.7 Schema Comparison Studio

- Sources: two connections, connection vs snapshot, snapshot vs
  snapshot (existing compare engine + snapshots). Dev vs Prod is a
  first-class preset with environment pills on both sides.
- Visual diff tree: tables/columns/indexes/constraints/relationships/
  views/procedures with + added / − removed / ~ modified (existing
  `DiffDetails`), filter by change type, ignore selected changes
  (**new**), save comparison (**new**).
- Outputs: generate migration SQL (existing generator: plain SQL,
  Laravel, Goose, golang-migrate), preview, export report HTML
  (existing schema-doc HTML pattern) + PDF (§7.4), hand off to
  Migration Studio (§4.8) — never auto-apply from diff screen.

### 4.8 Migration Studio (selling point)

Workflow (wizard + persistent history):

```
Source → Target → Compare → Review diff → Generate → Preview SQL →
Validate → Backup/checkpoint → Confirm → Execute → Verify → History
```

- Migration files: versioned, up + down, checksum (SHA-256 of content),
  duplicate prevention, dependency order, status per environment
  (applied/pending/failed) — **mostly new**; today the generator emits
  files but there is no runner/history (see gap table).
- Safety: destructive-operation warnings (drop table/column, type
  narrowing), pre-migration backup/checkpoint offer, typed confirm for
  production targets, execution log streaming, failed-migration
  recovery guidance (what ran, what didn't, restore point).
- **Driver DDL-transaction support matrix** (Appendix A) is shown in UI:
  PostgreSQL/SQLite transactional DDL; MySQL/MariaDB implicit commits;
  SQL Server partial; Oracle implicit commit. Rollback promises match
  the matrix — never claim atomicity the driver cannot give.
- Validation: dry-run where possible (transaction + rollback on
  supporting drivers), syntax/classifier check, read-only target
  refusal, checksum mismatch refusal.

### 4.9 Data Studio

- Table viewer = existing grid: inline cell edit (pending changes →
  SQL preview → transaction), insert/delete/duplicate row, bulk edit,
  advanced filter builder, multi-column sort, global data search
  (Ctrl+Shift+F), pagination, column resize/reorder/pin, FK jump +
  hover preview, row drawer, JSON editor (all existing).
- Import: CSV/JSON/XLSX/SQL dump (existing pipelines) + Parquet
  (file-query exists; import-to-table **new**), column mapping, type
  conversion, null handling, duplicate removal, string/date transforms,
  preview before import, error report, progress/cancel.
- Export: CSV/JSON/XLSX/SQL (existing streaming) + Parquet export
  (**new**), scopes page/filtered/query/table/database.
- PK-less tables stay read-only with reason shown (existing rule).

### 4.10 Performance Analyzer

- Existing: explain plans + cost visualisation, index advisor
  (seq/full-scan + unindexed-FK + redundant/unused where stats exist),
  table/index sizes, slow-query history + analytics, running queries,
  pool status, deadlock counters, size history + growth charts, health
  score from real measurements with formula shown.
- Studio framing: per-connection overview cards → drill into query,
  table, index; bottleneck list ranked by evidence (cost, scans,
  duration); index usage stats per driver capability.
- Rule: **recommendations + evidence only.** "Create index" always goes
  through DDL preview + confirm; nothing is created automatically.

### 4.11 Data Engineering Studio

- Pipelines (**new framing** over existing parts): source (connection/
  table/file) → column mapping → transforms → validation rules →
  preview → target (connection/table/file); batch processing with
  progress/cancel; save/run/pause/cancel; run history, error reports,
  retry failed batch.
- Existing parts reused: data diff/sync, anonymize copy, fake-data
  generator, cross-DB federated join + SQLite ATTACH, file-query
  (Parquet/CSV/JSON), scheduled export, CSV/JSON/XLSX import pipelines.
- Data tools: type mapping table per dialect pair, data cleaning
  (trim/case/null-fill), duplicate detection (existing quality checks).

### 4.12 Testing Studio

- Suites (**new framing**): schema validation, constraint checks, FK
  integrity (orphan detection — existing quality), duplicate detection,
  null validation, custom SQL assertions (SELECT returning pass/fail),
  migration tests (apply up/down on a scratch copy where feasible).
- Seed/test data generator = existing fake-data (seeded, FK-aware,
  Myanmar names) with saved profiles.
- Run view: pass/fail/skipped, duration, error details, export report
  (HTML/JSON); CLI `dbes test run` for CI (§4.16/§6).
- Tests run read-only by default; any test that writes requires an
  explicit non-production target + confirm.

### 4.13 Backup & Restore Studio

- Existing: full/table backup (dump), restore with preview + typed
  confirm, scheduled export. Studio adds: backup catalogue with
  history, compression (gzip), **encryption** (passphrase → key
  derivation, **new**), retention policies (keep N / days, **new**),
  scheduled backup jobs (app-open scheduler honesty kept; no daemon
  claim), restore to new database, restore preview diff.
- **Verification rule:** a backup is only "verified" after an integrity
  check (checksum + parse) and, where feasible, a restore test into a
  scratch SQLite/temp database. UI shows Verified / Unverified /
  Failed honestly; unverified is the default state, not success.
- Backup comparison: schema-level diff of two backups via snapshots.

### 4.14 Projects

- A project is a **folder** (git-friendly), opened/saved as a workspace:
  ```
  my-project/
    project.json          (name, environments, connection refs — no secrets)
    database/schema/      snapshots
    database/migrations/  versioned up/down files + checksums
    database/seeds/
    queries/              .sql files, collections
    diagrams/             ERD layout JSON
    pipelines/            pipeline definitions
    tests/                test suites
  ```
- Connection references by name/profile id; secrets stay in keychain,
  never in `project.json`. Environment profiles (dev/staging/prod)
  map logical names → profiles.
- Git: status/init/pull --ff-only/push (never forced) — existing
  saved-query Git sync generalised to the project folder; the app never
  commits without user action.
- Recent projects on Dashboard; project tabs show file tree in sidebar.

### 4.15 Activity History

- Unified timeline over existing stores: queries (history), mutations +
  DDL (audit log), migrations, backups/restores, imports/exports, sync,
  test runs, connection events. Filter by connection/type/date; search;
  click → open relevant studio/record; export CSV/JSON.
- Retention setting for history/audit (size-capped, existing rotation
  patterns); clear-history with confirm.

### 4.16 Team Collaboration (later phase)

- Self-hosted/local-network first; no mandatory cloud. Shared projects,
  shared SQL collections, schema/migration review + approval, activity
  feed, roles: Owner / Admin / Engineer / Developer / Viewer
  (read-only). Design constraint now: project folder + audit/activity
  model must not preclude it; no server is built in early phases.

### 4.17 Settings

- Searchable sections (existing): Appearance (theme incl. plugin
  themes, density, font size), Editor (Vim, autocomplete, format),
  Query & safety (timeouts, result cap, confirmations, read-only
  defaults), Connections (pool, reconnect, session restore), Jobs &
  schedules, Plugins (existing manager), Updates (existing check),
  Storage (app.db location/size, backups of app.db, clear history),
  About (version, licences, SBOM link).
- Every setting shows its effect scope (global vs per-connection).

---

## 5. Cross-cutting UX

### 5.1 Command palette & search

- Ctrl+K: commands, connections, tables, saved queries, studios, recent
  tabs (existing palette, registry extended per studio).
- Ctrl+Shift+F: global data search across text columns (existing caps +
  cancel). Search box in top bar opens palette; results grouped by kind.

### 5.2 Jobs, progress, notifications

- Long operations (import, export, backup, migration, sync, fake data)
  run as jobs: progress bar + cancel in status bar and bottom panel,
  completion toast with action (Open file / View log), failure toast
  with error + retry where safe. Writes are never auto-retried.
- Notification centre (bell): job completions, update available,
  connection loss/reconnect, long-running query warnings (existing).

### 5.3 Confirmation tiers

| Tier | Examples | UX |
|---|---|---|
| 1 Info | Close dirty tab, clear history | Simple confirm |
| 2 Destructive | Delete rows, drop column, restore | Red summary + SQL preview + confirm |
| 3 Typed | Drop table, restore over prod, migration on prod | Type object/profile name + env pill + preview |

### 5.4 Keyboard (core map; full list in Help)

Ctrl+K palette · Ctrl+Shift+F data search · Ctrl+J bottom panel ·
Ctrl+B sidebar · Ctrl+Tab tabs · Ctrl+W close tab · Ctrl+Enter run ·
Ctrl+Shift+Enter run selection · Ctrl+S save query/project file ·
Ctrl+Z undo pending/draft · F5 refresh explorer · ? shortcuts help.
All existing shortcuts keep working; conflicts resolved in favour of
existing muscle memory and documented.

### 5.5 Accessibility

Keyboard-only path for shell/nav/grid/editor/dialogs (existing),
ARIA roles/labels, focus trap + return in dialogs, contrast gate,
`prefers-reduced-motion`/`forced-colors`, axe 0 violations on mock
screens as a release gate (existing practice).

---

## 6. Technical architecture (gradual, modular monolith)

Current packages already map well; **no big-bang moves.** New code lands
in new packages; old packages are renamed only when touched for other
reasons, behind the same bound-method API.

| Target area | Existing package(s) | New work |
|---|---|---|
| drivers / connect / secrets | `internal/drivers`, `connect`, `sshtunnel`, `secrets`, `routing` | pool status surface, favourites |
| schema / explorer | `internal/schema`, `storage` snapshots | procedures/triggers introspection per driver |
| query | `internal/query`, `explain`, `advisor`, `perfstats` | transaction session control |
| mutate / ddl | `internal/mutate`, `ddl`, `compare`, `power` | draft-change model shared by designer+migration |
| migrations | `power` generator, `compare` | `internal/migrations` runner/history/checksum |
| data studio | `csvimport`, `export`, `restore`, `backup`, `filequery` | Parquet import/export, transforms |
| data engineering | `power`, `crossdb`, `phase9` | `internal/pipeline` definitions + runner |
| testing | `phase9` quality, `fakedata` | `internal/testing` suites/assertions |
| backup | `backup`, `restore` | catalogue, encryption, retention, verify |
| projects | `phase9` gitsync, `workspace` | `internal/projects` folder model |
| activity | `storage` audit/history | unified query API |
| cli | `internal/cli`, `cmd/dbqb` | `dbes` commands (§6.1) |
| plugins | `internal/plugin` | unchanged model |
| ai | `internal/aiassist` | unchanged guardrails |

Frontend: feature folders (`features/dashboard`, `features/sql-studio`,
…) are introduced **per studio as it is rebuilt**; `App.tsx` (3,070
lines) shrinks by extraction, not by rewrite. Shared components (§3.4)
first, so studios compose rather than duplicate. Code-splitting per
studio keeps initial JS near today's ~829 kB (gzip ~266 kB).

State: tab/session state in a small store; server state via existing
bound methods; no new heavy framework. Job events reuse existing Wails
progress events.

### 6.1 CLI (`dbes`)

Existing `dbqb` (profiles, query, export, schema-doc, diff, search,
quality, ping, redis/mongo read, version/help; exit codes 0/1/2/3)
grows: `connection list|test`, `schema inspect|diff`, `migration
generate|status|validate|apply` (apply requires `--yes`, refuses
read-only/prod without explicit flag), `data export|import`, `backup
create|verify`, `test run`. All commands: `--json` output,
non-interactive mode, documented exit codes, secrets never printed.
Binary naming decision in §10 (ship both names during transition).

---

## 7. Technology evaluations (honest)

### 7.1 Monaco vs CodeMirror 6 — recommendation: **keep CodeMirror 6**

| | CodeMirror 6 (today) | Monaco |
|---|---|---|
| Bundle | Editor chunk already code-split; total initial JS ~829 kB / gzip ~266 kB | Monaco core + SQL language ≈ 2–4 MB minified before workers; would roughly triple frontend payload in the desktop binary |
| Offline | Fully bundled, works in Wails WebView today | Also bundleable offline, but needs web-worker wiring (`MonacoEnvironment`) that is fiddly under Wails asset serving; fallback = main-thread jank |
| Features today | Schema autocomplete, Vim mode, folding, multi-cursor, find/replace, lint/format hooks — all shipped | VS Code-grade IntelliSense feel, minimap; but schema completion still must be hand-built either way |
| Risk | Zero migration | Editor rewrite, Vim extension loss/replacement, theme rework (7 themes), a11y re-verification |
| Gain | — | Familiarity for VS Code users; richer hover/peek |

Verdict: the visible gain does not justify bundle + rewrite risk now.
Revisit only if a concrete editor capability is blocked on CodeMirror.
Invest instead in completion quality (FK-aware joins, function
signatures) inside CodeMirror.

### 7.2 React Flow vs custom SVG ERD — recommendation: **spike in Phase 4, lazy-load if adopted**

Today: read-only SVG ERD (pan/zoom/search, PNG/SVG export) + separate
table-designer forms. Schema Designer needs drag/edit/undo/minimap/
multi-select — hand-building all of that on raw SVG is real work, but
so is bending React Flow (xyflow) to dense 100+ table diagrams.

| | Custom SVG (extend) | React Flow (@xyflow/react) |
|---|---|---|
| Bundle | 0 new deps | ~150–250 kB minified (gzip ~50–80 kB), lazy-loadable per studio |
| Gets free | Full control, existing export path | Drag, zoom, minimap, selection, edge routing basics |
| Still custom | Undo/redo, snap, layout, hit-testing | Table node rendering, FK edge semantics, draft model, export, performance with many tables |
| Risk | Interaction bugs we own | Dependency + WebView performance; styling overrides |

Verdict: time-boxed spike at Phase 4 start with a 60-table schema;
adopt only if pan/drag stays smooth in the real Wails WebView and
export still works. Either way the draft-change model (§4.5) is ours.

**Spike evidence (Phase 4, 2026-12-17) — ADOPTED.** Minimal Vite app,
`@xyflow/react` 12.12.1 behind `React.lazy`, 60 tables x 8 columns,
86 FK edges, custom table nodes, minimap + snap + multi-select on.
Lazy designer chunk 184.1 kB raw / 58.9 kB gzip + 15.4/2.6 kB CSS;
entry chunk unchanged and the designer chunk is not fetched until
opened (verified via resource timing). Headless Chromium (CDP,
1280x800, synthetic pointer events — not the real Wails WebView):
chunk load + first render 391 ms from a local server; 2 s synthetic
pan drag and 2 s node drag both 60 fps average, p95 frame 16.7-16.8 ms,
0 frames over 50 ms, one 62 ms long task (initial render). All 60
nodes/86 edges in DOM. In the shipped app the lazy designer chunk is
220.3 kB / 69.8 kB gzip (includes our designer UI) + 15.4/2.6 kB CSS;
main index chunk 228.4 kB, unchanged from pre-Phase-4. Bundled locally
— no CDN, works offline. Caveats: headless Chromium is a proxy for
WebView2/WKWebView/WebKitGTK, synthetic events are not a human hand,
and >120-table diagrams switch to visible-elements-only rendering.
Export is ours (draft-aware SVG generated from the diagram model),
so the export criterion does not depend on xyflow. The draft-change
model (§4.5) is ours, in `internal/designer`, reusing `internal/ddl`.

### 7.3 Parquet

`parquet-go` already vendored for file-query. Import-to-table and
export reuse it; watch binary size (CLI ~38 MB today) and type-mapping
honesty (nested types → JSON text, labelled).

### 7.4 PDF export

No heavy PDF engine. Generate print-ready HTML (existing schema-doc
pattern) + "Print / Save as PDF" via WebView; ERD PDF = SVG embedded in
print HTML. Honest label: "PDF (via print)". Revisit only if users
demand true vector PDF files.

---

## 8. Gap analysis — spec vs v0.11.0 (evidence from code)

Status: **Exists** = shipped and usable today · **Partial** = foundation
exists, studio framing/completion needed · **Missing** = not present.
Evidence points at packages/components/TODO records, not marketing copy.

| # | Capability | Status | Evidence in v0.11.0 |
|---|---|---|---|
| 1 | 5-area IDE shell | Partial | Rail + top bar + status bar (`App.tsx`); no menu bar, inspector, or bottom panel |
| 2 | Menu bar (File…Help) | Missing | Commands live in palette/buttons only |
| 3 | 13-item studio sidebar | Partial | 6 rail groups (Start/Browse/Query/Design/Tools/Settings) |
| 4 | Universal workspace tabs | Partial | SQL tabs + result tabs exist; no cross-studio TabManager |
| 5 | Right inspector panel | Missing | Row drawer + FK popover exist; no persistent inspector |
| 6 | Bottom panel (results/logs) | Missing | Toasts + status bar only |
| 7 | Command palette + global search | Exists | Ctrl+K palette; Ctrl+Shift+F (`internal/phase9/search.go`) |
| 8 | Dashboard | Partial | Start home cards; no aggregate overview/activity/system cards |
| 9 | Favourite connections | Missing | Pinned tables/columns exist; connection favourites do not |
| 10 | Recent + failed connections | Partial | Recent/session restore exist; failed-test tracking does not |
| 11 | Database overview aggregates | Partial | Perf dashboard sizes (`internal/perfstats`); not on Dashboard |
| 12 | System/driver status | Partial | Version + update check exist; driver status panel does not |
| 13 | Connection CRUD + test | Exists | Profile form, test, groups/tags, env pills, URL paste |
| 14 | Duplicate connection | Missing | No clone-profile action in app/frontend |
| 15 | SSH tunnel + TLS + keychain secrets | Exists | `internal/sshtunnel`, `internal/secrets`, passphrase keys |
| 16 | Pool status + reconnect | Exists | Pool stats in monitoring; auto-reconnect (`internal/recovery`) |
| 17 | Drivers P0+P1 + Oracle | Exists | SQLite/PG/MySQL/MariaDB/SQL Server/Mongo/Redis/Oracle; live matrix 13/13 |
| 18 | Explorer tree (tables/views/columns) | Exists | Lazy introspection + cache (`internal/schema`) |
| 19 | Procedures/functions/triggers in tree | Missing | No routine/trigger introspection in schema/drivers |
| 20 | SQL editor (highlight/complete/format) | Exists | CodeMirror 6 + schema autocomplete + formatter/linter |
| 21 | Multi-tab queries, params, bookmarks | Exists | Query tabs, `:name` presets, tags/templates (`groupc`) |
| 22 | Run/cancel/timeout/explain viz | Exists | `internal/query`, `internal/explain`, plan comparison |
| 23 | Transaction controls (begin/commit) | Missing | Mutations are transactional internally; no user session-txn UI |
| 24 | Result grid (edit/export/paginate) | Exists | Typed cells, pending changes, CSV/JSON/XLSX export |
| 25 | Query history + analytics | Exists | History, slowest/most-run, timeline |
| 26 | ERD view + PNG/SVG export | Exists | SVG FK graph, pan/zoom/search, export |
| 27 | Visual schema editing (drag/draft) | Exists (Phase 4) | React Flow canvas + draft model (`internal/designer`), preview/confirm/apply, read-only cannot apply |
| 28 | Designer undo/redo/minimap/snap | Exists (Phase 4) | Undo/redo history, minimap, grid snap, multi-select, auto-layout, keyboard alternatives |
| 29 | Diagram save + version history | Exists (Phase 4) | Diagrams saved per profile in app.db (schema v12); snapshots wired as version history + pre-apply checkpoint |
| 30 | ERD PDF export | Exists (Phase 4) | PNG/SVG + PDF (via print) honest label per §7.4 |
| 31 | Visual query builder | Exists | `internal/querybuilder`, FK joins, generated SQL |
| 32 | SQL → visual (subset) | Missing | Builder is visual → SQL only |
| 33 | Schema compare + visual diff | Exists | `internal/compare`, snapshots diff |
| 34 | Ignore changes / save comparison | Exists (Phase 5) | Per-change ignore keys, saved comparisons in app.db |
| 35 | Migration generation (4 formats) | Exists | SQL/Laravel/Goose/golang-migrate, preview, never auto-apply |
| 36 | Migration runner + history/status | Exists (Phase 6) | Versioned records, runs with statement log, status per migration |
| 37 | Migration checksum/duplicate guard | Exists (Phase 6) | SHA-256 of version/name/up/down; duplicate version + same-checksum-per-target refused |
| 38 | Pre-migration backup/checkpoint | Exists (Phase 6) | Schema snapshot + SQLite file copy in the execute flow |
| 39 | DDL-transaction support matrix | Partial | Behaviour known per driver; not surfaced in UI/docs as matrix |
| 40 | Data grid editing + filters + FK | Exists | Pending changes, filter builder, FK jump/hover |
| 41 | Import CSV/JSON/XLSX/SQL | Exists | `internal/csvimport`, restore pipeline, mapping/preview |
| 42 | Parquet read (file-query) | Exists | `internal/filequery` via parquet-go, 500k cap |
| 43 | Parquet import-to-table / export | Missing | Read-only file-query only |
| 44 | Import transforms (type/null/dedupe) | Partial | Mapping + type inference exist; transform rules do not |
| 45 | Performance dashboard + health | Exists | `internal/perfstats`, monitoring, size history, health score |
| 46 | Index advisor (evidence-only) | Exists | `internal/advisor`, apply via DDL preview |
| 47 | Seq-scan detection / slow queries | Exists | Explain warnings + history analytics |
| 48 | Data diff/sync + anonymize | Exists | `internal/power`, deterministic seed |
| 49 | Cross-DB query / federated join | Exists | `internal/crossdb`, ATTACH + capped join |
| 50 | Pipelines (save/run/retry/history) | Exists (Phase 9) | `internal/pipeline` definitions/runner/history/retry, app.db v16, project `pipelines/*.json` |
| 51 | Scheduled export | Exists | App-open scheduler, run history, honest no-daemon note |
| 52 | Data-quality checks | Exists | NULL/dup/orphan/regex (`internal/phase9/quality.go`) |
| 53 | Test suites + assertions + reports | Exists (Phase 10) | `internal/teststudio` suites/assertions/reports, app.db v16, project `tests/*.json`, `dbes test run --suite` |
| 54 | Seed/test data generator | Exists | `internal/fakedata`, seeded, FK-aware, Myanmar names; saved seed profiles in suites (Phase 10) |
| 55 | Backup + restore (preview/confirm) | Exists | `internal/backup`, `internal/restore` |
| 56 | Backup verify / restore test | Missing | No integrity/restore-test verification state |
| 57 | Backup encryption + retention | Missing | No encrypted backup or retention policy |
| 58 | Scheduled backup jobs | Partial | Scheduled export exists; backup catalogue/jobs do not |
| 59 | Projects (git folder workspace) | Missing | Saved-query Git sync only (`internal/phase9/gitsync.go`) |
| 60 | Environment profiles | Partial | Env pills/groups exist; logical env→profile mapping does not |
| 61 | Activity history (unified) | Partial | Audit log + query history separate; no unified timeline |
| 62 | Team collaboration / roles | Missing | Later phase by design (§4.16) |
| 63 | CLI companion + exit codes | Exists | `cmd/dbqb`, `internal/cli`, codes 0/1/2/3 |
| 64 | CLI JSON output everywhere | Partial | Query JSON exists; not uniform `--json` across commands |
| 65 | CLI migration/backup/test commands | Missing | No such subcommands today |
| 66 | Declarative plugins | Exists | `internal/plugin`, manager UI, 4 samples |
| 67 | AI assistant (BYOK, guarded) | Exists | `internal/aiassist`, schema-only, never auto-run |
| 68 | Themes + density + a11y | Exists | 7 themes + plugin themes, contrast/axe gates |
| 69 | Read-replica routing | Exists | `internal/routing`, badges, fallback notice |
| 70 | Licensing / editions | Missing | MIT open source today; no licence mechanism (§10) |
| 71 | Real-machine verification | Partial | CI matrix 13/13; real Wails window/installers still unverified |
| 72 | Distribution (stores/tap/bucket) | Partial | Manifests at v1.1.5 + script; Scoop live, Winget PR #517777 open (CLA/moderator owed); unsigned builds |

**Summary (v0.11.0 baseline): 72 capabilities — 32 Exists, 17
Partial, 23 Missing.** Rows are updated inline as phases land
(Phases 1–13 done as of 2026-12-17; the remaining Missing rows are
Team collaboration and Licensing/editions, both pending decisions —
§9 rows 14/15).

---

## 9. Phased roadmap (mapped to Smith's 15 phases)

Sequencing rule: shell first (everything hangs off it), then deepen
studios in selling-point order; each phase ships usable software and
keeps CI matrix + safety gates green. No phase rewrites a working
feature; UI moves are mapping-checked (§2.2).

| Phase | Scope | Exit criteria |
|---|---|---|
| 1. UI/UX redesign (shell) | Design tokens, menu bar, 13-item sidebar, TabManager, inspector, bottom panel, status bar; feature-mapping checklist; preview approved before push | All v0.11.0 features reachable; 390/1280 light/dark screenshot-verified; axe 0 |
| 2. Connection & Explorer | Dashboard (§4.1), favourites, duplicate, failed tracking, routines/triggers introspection, inspector properties | Dashboard real-data only; explorer context menus complete |
| 3. SQL Studio | Tab binding polish, transaction controls, completion quality, bottom-panel results option | Per-connection isolation tested; txn state visible |
| 4. Schema Designer | React Flow spike → canvas draft model, undo/redo, minimap, validation, diagram save, PDF-via-print | **Done 2026-12-17** — spike adopted (§7.2 evidence); draft→preview→apply only; 60-table check in headless Chromium (real WebView still to confirm on a desktop build) |
| 5. Schema Diff | Ignore changes, save comparison, HTML/PDF report, dev-vs-prod preset | **Done 2026-12-17** — comparison studio in Migration Studio tab (connection/snapshot sides, presets, +/−/~ tree, ignore, save, HTML report/PDF-via-print); routine bodies + check constraints not introspected (stated in UI) |
| 6. Migration Studio | Runner, history/status, checksum, checkpoint backup, support matrix in UI, recovery guidance | **Done 2026-12-17** — versioned up/down in app.db (v13), SHA-256 checksum + duplicate prevention, validate/checkpoint/typed-confirm/execute/verify/rollback, support matrix in UI, recovery guidance; execute/verify/rollback/failure tested on real SQLite, live PG/MySQL tests gated (no local servers in this environment) |
| 7. Data Studio | Parquet import/export, transform rules, bulk-edit polish | **Done 2026-12-17** — Parquet import/export (pure-Go parquet-go, typed int/double/bool, decimal/date/JSON exact text, nested labelled JSON text), transform chains + duplicate removal + dry-run plan preview for CSV/XLSX/JSON/Parquet (SQL dumps via restore preview), bulk edit via pending→preview→tx, multi-column sort, column reorder/resize/pin |
| 8. Performance | Studio framing, bottleneck ranking, index-usage drill-down | **Done 2026-12-17** — evidence-ranked bottlenecks, query-time stats, explain box (plan tree/cost bars/seq-scan detection), table+index sizes, index drill-down (incl. SQL Server usage stats), per-driver capability list; recommendations copy-only, never auto-created. Honest subsets: SQLite no index usage/plan costs, SQL Server plan XML not parsed, Oracle cache/slow not collected, NoSQL n/a |
| 9. Data Engineering | Pipeline definitions/runner/history/retry over existing parts | **Done 2026-12-17** — pipelines (table/CSV/JSON/Parquet/SQL-dump source → mapping/transforms/cleaning/validation → table or CSV/JSON file target), dry-run preview + confirm, transaction batches with progress/pause-between-batches/cancel, history + per-batch error reports + explicit failed-batch retry (never auto-retry), read-only target refused, audit, app.db v16 + project `pipelines/*.json`; run/retry/cancel/validation tested on real SQLite |
| 10. Testing Studio | Suites, SQL assertions, reports, seed profiles | **Done 2026-12-17** — suites (schema/constraint-FK/duplicate/null/integrity, classifier-gated read-only SQL assertions, migration up/down on scratch SQLite), seed profiles (deterministic, Myanmar names, preview+confirm insert), pass/fail/skip/error reports + HTML/JSON export, app.db v16 + project `tests/*.json`, `dbes test run --suite` CI wiring with exit-code contract; assertion refusal, seed determinism and report counts tested |
| 11. Backup & Restore | Catalogue, verify + restore test, encryption, retention, jobs | **Done 2026-12-17** — catalogue/history (app.db v14) + manifest sidecars, full/table backup (SQLite file, SQL dump others with fidelity notes), gzip, AES-256-GCM + Argon2id passphrase encryption (passphrase never stored; scheduled jobs therefore cannot encrypt), SHA-256 + integrity verify, restore test into scratch SQLite with table/row-count comparison (server dumps: checksum+parse, restore test honestly not-run), manifest comparison, restore preview / typed-confirm restore (read-only refused) / restore to new SQLite DB, scheduled jobs (app-open) + retention (keep-N or keep-days), audit entries; encrypt/verify/restore-test/retention tested on real SQLite |
| 12. Projects | Folder model, env profiles, git integration, recent projects | **Done 2026-12-17** — git-friendly folder (project.json + database/{schema,migrations,seeds} + queries/diagrams/pipelines/tests), create/open, dev/staging/prod environment profiles mapped to connection references only (secret-shaped project.json fields rejected on load and save; profile password proven absent from the whole folder in tests), schema snapshot/migration/query/diagram artifact export, read-only git status/history (branch, dirty files, ahead/behind with honest unknown, last commit; never auto-commits), recent projects (app.db v15) on Dashboard + Projects screen, dashboard Open Project wired |
| 13. CLI & Automation | `dbes` command set, uniform `--json`, CI examples | **Done 2026-12-17** — `connection list\|test`, `schema inspect\|diff` (CI `--fail-on-diff`), `migration generate\|status\|validate` (apply desktop-only), `data export`, `backup create\|verify` (passphrase via env, manifest + catalogue, restore test), `test run` (read-only SQL assertions + basic quality tests); uniform `--json`, non-interactive explicit `--yes` guards, secrets never printed, `dbqb` alias kept; exit-code contract 0/1/2/3 documented (docs/CLI.md EN+MY, CI examples) and tested |
| 14. Team Collaboration | Self-hosted design + roles/review (later; separate spec) | **Pending — later phase, skipped in the 1–13 build** (separate spec; only after 1–13 stable) |
| 15. Licensing & Distribution | Editions decision (§10), signing, store/tap/bucket submits, Pages live | **Pending Smith's editions decision (§10.3)** — repo stays public MIT at v0.11.0 until he decides; signing/store submits/Pages enable are owner actions |

Realistic note: Phases 1–3 are the visible transformation; 4–6 are the
differentiation; 7–13 deepen. Each phase is a releasable increment
(v0.12, v0.13, …) — **v1.0 is declared when Phases 1–6 + 11–13 are
done and real-machine verification passes** (§10), not by calendar.

### Risks

- **Shell regression:** moving 8 tabs/13 Explore sections into 13
  studios can strand features → mapping checklist + palette coverage
  test as Phase-1 gate.
- **Bundle growth:** Monaco/React Flow decisions (§7) protect binary
  size (Windows portable ~54 MB, CLI ~38 MB today).
- **WebView variance:** canvas/editor perf must be checked in real
  Wails windows (still the standing unverified area), not only headless
  Chromium.
- **Migration runner safety:** applying DDL is the highest-risk new
  capability → checkpoint + matrix honesty + live-matrix tests per
  driver before release.
- **Scope creep:** 15 phases is a multi-release programme; protect the
  "ship each phase" rule and Smith's preview-before-UI-push rule.

---

## 10. Rename, versioning, editions — decisions for Smith

### 10.1 Rename scope

"Database Engineering Studio" can be adopted at three depths:

| Depth | What changes | Cost/risk |
|---|---|---|
| A. Product name only | App title, About, website, README headline; repo/binary stay `db-quick-browser`/`dbqb` | Lowest; slight name mismatch |
| B. A + binary/CLI | App binary + `dbes` CLI (ship `dbqb` alias for one cycle), packaging manifests, app.db path migration | Medium; installer/upgrade paths must migrate data dir safely |
| C. B + repo | GitHub repo rename (redirects work), website/Pages URL, portfolio links | Medium; external links rely on GitHub redirects |

Recommendation: **B now, C when v1.0 ships** (repo rename with the 1.0
announcement). Data-dir migration must copy, never move, and keep the
old folder readable for downgrade.

### 10.2 Versioning / v1.0 criteria

Stay on 0.x per phase. **v1.0.0 when all true:** Phases 1–6, 11–13
done; real-machine checklist passed on Windows + macOS + Linux;
signed (or explicitly accepted unsigned) installers; docs EN+MY
complete; upgrade path from v0.11.0 data verified.

### 10.3 Editions & licensing — needs Smith's decision

Current reality: the repo is **public and MIT-licensed**. Code already
released under MIT cannot be retroactively closed. Options:

1. **Stay fully open (MIT), monetise support/services/hosting extras.**
   Simplest; community trust; no licence code.
2. **Open core:** Community = current MIT codebase; Professional/Team
   features (migration runner, pipelines, team server) in a separate
   private module/repo with offline licence activation. Requires
   keeping the boundary clean from Phase 6 onward — decide **before**
   building Professional features, or they land in MIT by default.
3. **Source-available relicense for future versions** (e.g. BSL):
   legally possible for new code, but community/adoption cost and
   contributor implications; needs careful wording.

Offline activation design (if option 2): signed licence file
(Ed25519), verified locally, no phone-home, grace period, seat count
in file. No DRM that breaks offline use.

**This decision gates Phase 6+ scope placement and Phase 15; it does
not block Phases 1–5.**

---

## 11. Decisions needed from Smith (numbered)

1. **Approve this spec + preview** as the Phase-1 basis, or mark changes.
2. **Rename depth:** A / B (recommended) / C — and CLI name `dbes` ok?
3. **Editor:** keep CodeMirror 6 (recommended) or insist on Monaco?
4. **Designer canvas:** React Flow spike in Phase 4 (recommended) or
   custom SVG only?
5. **Editions:** open MIT / open-core (decide before Phase 6) /
   source-available?
6. **v1.0 criteria** (§10.2) accepted?
7. **Phase order** as §9, or reprioritise (e.g. Backup before Designer)?

---

## Appendix A — Driver capability & DDL-transaction matrix (draft)

| Driver | Session RO | Transactional DDL | Routines introspection | Size stats | Notes |
|---|---|---|---|---|---|
| SQLite | `mode=ro` | Yes | n/a (triggers yes) | File size | PK-less tables read-only in grid |
| PostgreSQL | `default_transaction_read_only` | Yes (mostly) | pg_catalog | Yes | PostGIS/pgvector supported |
| MySQL / MariaDB | Session flag | No (implicit commit) | information_schema | Yes | Migration checkpoint essential |
| SQL Server | Layers 1–2 + ReadOnly intent | Partial | sys.* | Yes | SELECT-only login advised |
| Oracle | Pinned + `SET TRANSACTION READ ONLY` | No (implicit commit) | ALL_* | Yes | TCPS/wallet for TLS |
| MongoDB | Backend rejection | n/a | Collections | Yes | No SQL; browser model |
| Redis | Backend rejection | n/a | Keys/types/TTL | INFO | No SQL; browser model |

## Appendix B — What stays exactly as-is

Safety model (§1.2), keychain secrets, audit log, classifier guards,
live-matrix CI (13/13), SBOM + SHA256SUMS releases, EN+MY docs rule,
English UI + SVG icons, preview-before-UI-push, release only when
Smith names the version.
