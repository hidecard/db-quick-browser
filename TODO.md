# TODO

## Phase 1 — SQLite vertical slice

- [x] Wails v2 scaffold (`wails.json`, `main.go`, embed `frontend/dist`)
- [x] `internal/model` DTOs incl. typed `Cell` and `AppError`
- [x] `internal/drivers` Dialect interface + SQLite (`mode=ro`, PRAGMA introspection, classify)
- [x] `internal/schema` lazy introspection + cache
- [x] `internal/query` structured FetchPage (whitelist + quoting + params, hasMore, PK tie-breaker)
- [x] `internal/query` RunQuery (timeout, read-only rejection, 10k cap, telemetry)
- [x] `internal/storage` app.db (profiles, history, saved_queries, settings, schema version)
- [x] `internal/app` bound methods + session registry + error mapping
- [x] Frontend: sidebar connections/tables, Data Grid, SQL Runner + history, Connections form
- [x] Frontend browser mock fallback (sample data outside Wails)
- [x] Read-only banner + disabled mutation buttons
- [x] Go tests (12) passing; `go vet` clean
- [x] `npm run build` (tsc + vite) passing; `go build` links full app
- [ ] Launch real Wails window and exercise `window.go.app.App` bridge (needs a desktop machine)
- [ ] Windows build + WebView2 check

## Phase 2 — MySQL + PostgreSQL

- [x] MySQL dialect (`go-sql-driver/mysql`, TLS modes + custom CA, per-connection session read-only via connector wrapper)
- [x] PostgreSQL dialect (`pgx` stdlib, `default_transaction_read_only`, schema support, ILIKE search)
- [x] Passwords in OS keyring (`zalando/go-keyring`), never in app.db; AES-GCM encrypted-file fallback + UI warning when no keyring
- [x] Connection URL paste (`postgres://…` / `mysql://…`, draft-token password handling, prod hostname → read-only suggestion)
- [x] File picker + drag & drop `.db` files; recent connections / session restore (remote never auto-connects)
- [x] Live-server integration tests pass: PostgreSQL 16.16 + MariaDB 10.11 (introspection, grid, runner, layer-3 read-only refusal)
- [ ] Oracle MySQL (not MariaDB) + TLS-enabled server check; real OS keyring / file picker / drag-drop on a desktop machine

## Phase 3 — Safe editing

- [x] Inline cell edit with pending changes + SQL preview + transaction (affected-row verification, rollback on mismatch; Ctrl+Z undoes pending)
- [x] Insert / delete / duplicate row (PK-less tables stay read-only, reason shown; unique-key fallback)
- [x] Filter builder UI (incl. IN/BETWEEN/IS NULL); FK quick jump + referenced-by with counts + back stack
- [x] Row detail drawer (JSON/key-value, copy value/JSON/INSERT with dialect escaping)
- [x] Destructive-statement confirmations (WHERE-less UPDATE/DELETE red warning, DROP/TRUNCATE/ALTER type-the-table-name)
- [x] Audit log in app.db (migration v3) + viewer in Connections tab
- [x] Live mutation tests pass on PostgreSQL 16.16 + MariaDB 10.11 (incl. no-op update via ClientFoundRows, mismatch rollback, read-only rejection)
- [ ] Editing UX in the real Wails window (inline editors, drawers, modals) — needs a desktop machine

## Phase 4 — Daily-driver polish

- [x] Ctrl+K command palette; multi-tab SQL scratchpad + restore; saved queries UI (+ history search, pin/recent tables)
- [x] CodeMirror 6 editor + schema autocomplete; query cancellation button (+ run selected/statement, multi-statement)
- [x] Export CSV/JSON/SQL streaming with progress + cancel (page/filtered/query scopes)
- [x] Code generation (Laravel Model / Go struct / TS type)
- [x] Column stats popover; backup/dump (restore added in Phase 7); query result chart (SVG/PNG)
- [x] Settings (theme dark/light/system, page size, timeouts, result cap, font size); keyboard shortcuts + help
- [ ] Phase 4 UX in the real Wails window (palette, editor, save dialogs, progress events) — needs a desktop machine

## v1.5

- [x] SSH tunnel (key/password auth, known_hosts strict/accept-new, session lifecycle)
- [x] CSV import wizard (preview, mapping, create/existing table, skip/abort, progress)
- [x] Read-only ERD view (SVG FK graph, pan/zoom, search)
- [x] Schema compare (diff + migration SQL preview only)
- [x] Quality pass (a11y focus trap/aria/grid keyboard nav, toasts, sidebar cap, theme tokens fixed)
- [ ] v1.5 UX in the real Wails window; SSH against a real remote host; CSV import live on PG/MySQL (servers down during v1.5 verification)

## Phase 6 — Extra features (candidate list remainder)

- [x] EXPLAIN plan view (SQLite QUERY PLAN tree, MySQL FORMAT=JSON + tabular fallback, PG FORMAT JSON; ANALYZE SELECT-only; seq/full-scan warnings, cost bars, raw toggle)
- [x] JSON column editor (tree edit + raw format/minify/validate + diff summary; applies via pending-changes/SQL-preview/transaction)
- [x] Fake data generator (seeded, Myanmar names/cities, FK parent sampling, enum from existing values, preview, progress/cancel, read-only rejected, cap 100k)
- [x] AI SQL assistant BYOK (OpenAI-compatible incl. local Ollama/LM Studio; key in keyring only; schema metadata + question sent, never row data; preview card, never auto-run, destructive guard on Run)
- [ ] Phase 6 UX in the real Wails window (explain trees per dialect, fake progress events, AI provider round-trip); live PG/MySQL EXPLAIN (servers down during verification; env-gated live tests written); fake insert live on PG/MySQL

## Phase 7 — Top 5 features

- [x] Table designer / DDL editor (create table, add/drop/rename column, rename table, add/drop index, add FK; per-dialect types, structured backend, SQL preview + typed confirm for drops, read-only rejected, audit log; SQLite add-FK-to-existing refused with reason)
- [x] Excel (.xlsx) + JSON import/export (typed XLSX cells + frozen header, JSON array + NDJSON; import reuses CSV pipeline: mapping, type inference, sheet picker, skip/abort, progress/cancel, error report; nested JSON -> JSON text)
- [x] Restore from backup (preview summary + destructive highlighting, typed profile-name confirm, prod extra confirm, read-only refused, progress/cancel, stop-on-error report, audit log; app dumps, mysqldump DELIMITER, pg_dump COPY, SQLite .dump + .db file)
- [x] Index advisor (EXPLAIN seq/full-scan suggestions with honest benefit, apply via DDL preview path; per-table existing/duplicate/redundant/unused where stats exist, unindexed-FK suggestions, SQLite stats n/a)
- [x] Auto-update check (startup throttled once/day + Settings toggle + manual check, GitHub Releases API, semver compare, banner + download link, no auto-download/install, silent offline)
- [ ] Phase 7 UX in the real Wails window; live PG/MySQL DDL apply, XLSX/JSON import, restore round-trip and index-usage stats (unit/mock/SQLite-live verified; servers not exercised for Phase 7); real GitHub update check from the desktop app

## Phase 8 — Power tools

- [x] Data diff (PK-based added/removed/changed, per-column old->new, filter, diff CSV export, 50k scan cap + truncation honesty) + sync SQL preview via one-time server token, apply in transaction, read-only target rejected, audit log
- [x] Migration generator from schema compare (plain SQL, Laravel PHP up/down, Goose, golang-migrate up/down files; preview + save, never auto-apply, honest TODOs)
- [x] ERD export PNG + SVG + Copy SVG (theme-aware background, zoom-to-fit layout)
- [x] Anonymize copy (per-column rules name/email/phone/address/hash/null/keep, Myanmar-aware fakes, deterministic seed/FK consistency, before/after preview, create-table option, read-only rejected, audit log)
- [x] Scheduled export (app.db schedules + run history, hourly/daily/weekly, CSV/JSON/XLSX/SQL dump, folder + date filename, run-now, ticker while app open, missed run fires once on launch; no daemon when closed — stated in UI)
- [x] Query history analytics (most-run, slowest, runs/day chart, per-connection stats, clear history; local only)
- [x] Column freeze/pin (persisted per profile+table) + row bookmarks (PK in app.db, panel + jump)
- [x] Connection groups/tags (group + color, sidebar group filter, move via edit form with suggestions)
- [x] Themes: Dracula, Nord, Solarized Dark/Light (+ system/dark/light; editor/grid/ERD follow tokens, persisted)
- [x] Vim keybindings toggle (real @replit/codemirror-vim extension, compartment-reconfigured live)
- [x] README reorganized by area (Connect, Browse/Edit, SQL, Import/Export, Backup/Restore, Design/Compare, Power tools, Safety, Shortcuts); ui-preview Power tools tab
- [ ] Phase 8 UX in the real Wails window; live PG/MySQL data diff/anonymize/scheduled export; ERD PNG in WebView; scheduler firing over time on desktop

## Phase 9 — Group A backend + frontend (Group D)

- [x] Global search binding (text columns across tables, views skipped, caps 200 tables/50 cols/500 hits, LIKE/ILIKE via dialect, CancelJob + 60s timeout)
- [x] Data-quality report binding (NULL/empty %, duplicate groups, orphan FK counts, email/phone regex sample; JSON/CSV export text)
- [x] Schema documentation binding (Markdown + self-contained HTML with embedded ERD SVG, escaped)
- [x] SQL notebook backend (.dbqnb save/load/validate, HTML export; cell execution reuses RunQuery frontend-side)
- [x] SQL formatter + linter binding (keyword casing, clause layout, 7 lint rules)
- [x] Geo preview binding (WKT/EWKT/GeoJSON parse, PostGIS ST_AsText, bbox; frontend renders SVG offline)
- [x] pgvector similarity binding (cosine/L2 in Go over capped 5000-row scan, query vector or reference row)
- [x] Saved-query Git sync bindings (status/init/pull --ff-only/push never forced, .sql export/import upsert by name)
- [x] Phase 9 Group A frontend wiring — Explore tab sections (search/quality/docs/notebook/format/geo/vector/git), Ctrl+Shift+F global search, SQL Runner Format button

## Phase 9 — Group B drivers/backend + frontend (Group D)

- [x] SQL Server dialect (`microsoft/go-mssqldb`, pure Go; `[ident]` quoting, `@pN` placeholders, OFFSET/FETCH paging, INFORMATION_SCHEMA/sys introspection incl. FKs + incoming FKs, schema default `dbo`, `sqlserver://` URL paste, SSH tunnel supported; read-only layers 1–2 + best-effort `ApplicationIntent=ReadOnly` — T-SQL has no session read-only switch)
- [x] Redis browser backend (driver `redis`, DB index in Database field, default port 6379; SCAN + type/TTL, capped values, confirmed set/delete/TTL, read-only rejected, audit log; TLS only when TLS mode is `required` — go-redis has no try-then-fallback mode)
- [x] MongoDB browser backend (driver `mongodb`, default port 27017, authSource = database or `admin`; collections + estimated counts, extended-JSON find capped at 200, confirmed insert/update/delete, read-only rejected, audit log; TLS only when `required`)
- [x] File-query mode (Parquet via parquet-go + CSV/JSON via the import pipeline into a temp read-only SQLite profile, 500k row cap with truncation note; honest DuckDB substitute — DuckDB needs CGO, this build is pure Go; temp files under the OS temp dir, left for OS cleanup)
- [x] Performance dashboard binding (per-driver size/table sizes/connections/uptime/cache/slow queries, `-1` + notes for n/a, local-history slow-query fallback)
- [x] User & grants viewer binding (PG pg_roles + grant summary, MySQL mysql.user + SHOW GRANTS capped, SQL Server database principals/permissions, SQLite honest n/a)
- [x] Phase 9 Group B frontend wiring — Explore Redis/Mongo browsers, SQL Server/Redis/MongoDB in the profile form (Basic/Advanced), data-file open → connect + grid, perf/grants panels
- [ ] Live verification against real SQL Server / Redis / MongoDB (env-gated tests written: `DBQB_TEST_MSSQL_DSN`, `DBQB_TEST_REDIS_ADDR`, `DBQB_TEST_MONGO_URI`; no servers in the build VM)

## Phase 9 — Group D frontend + UI/UX declutter

- [x] Explore tab (13 sections: global search, data quality, schema docs, notebook, format & lint, geo map, vector search, Git sync, Redis, MongoDB, data files, performance, users & grants) with connect-first empty states, confirm-gated mutations, read-only disabling, backend message + next-step hints, browser-mock sample data for every section
- [x] Connection form: SQL Server/Redis/MongoDB drivers with default ports (1433/6379/27017), Redis DB-index / Mongo database labels + helper text, Basic/Advanced split (TLS/schema/timeouts/SSH collapsed; SSH note for Redis/Mongo); NoSQL sidebar/profile actions open Explore instead of erroring; driver badges MSSQL/Redis/Mongo
- [x] First-run 3-step onboarding (Connect → Browse → Query/Explore, localStorage-dismissed, reopenable from Ctrl+K); empty-state primary actions filled (data file, Redis/Mongo)
- [x] Declutter: grid toolbar rarely-used actions into More menu (code/indexes/designer/import/fake/backup/restore/quality), sidebar duplicate actions removed (Schema + Search all kept), header Shortcuts button removed (Ctrl+K + ? remain), Power tools tab shortened to Power; palette entries for all Explore sections with shortcuts in hints; tooltips/aria-labels on icon buttons
- [x] Code-splitting: Explore/Power/ERD/Compare/import/phase6/phase7 modals + Vim extension load on demand — initial JS 1013.3 kB → 828.8 kB (gzip 319.4 → 266.0 kB) even after adding Explore
- [x] Settings search box + Appearance/Query & safety/Updates/Editor sections; shortcuts help gains Ctrl+Shift+F
- [ ] Phase 9 UX in the real Wails window; live Redis/Mongo/SQL Server through the Explore UI (no servers in the build VM)

## Phase 9 — Group C CLI companion

- [x] `dbqb` CLI (`cmd/dbqb` + `internal/cli`, pure Go, no Wails): `profiles list`, `query` (table/csv/json, `--file`, `--limit`, multi-statement pre-guard, history recorded), streaming `export`, `schema-doc` (md/html + ERD), `diff` summary counts (power diff, 50k scan cap), `search`, `quality`, `ping` (SQL + Redis + MongoDB), `version`/`help`; exit codes 0/1/2/3 (ok/failure/usage/guard refusal)
- [x] Shared plumbing extracted so CLI and desktop connect identically: `drivers.For`/`drivers.IsNoSQL` (app `dialectFor` delegates), `internal/connect` SSH open/validate (app delegates); same app.db location (`--data-dir` / `DBQB_DATA_DIR` / OS config dir) and same secrets store (keyring/encrypted fallback, never printed, scrubbed from errors)
- [x] Safety parity: read-only profiles reject mutations (exit 3), destructive statements need `--yes`, Redis/MongoDB SQL commands refuse clearly (`ping` works); CLI tests against temp data dir + SQLite profiles
- [x] CI builds `dbqb` per OS into `dist-artifacts/` (Windows/Linux amd64, macOS universal via lipo) so artifacts + release assets include it; existing asset names unchanged

## Roadmap — deferred drivers

- Oracle: DONE in v0.10 Group A (below; CI Oracle Free 23ai matrix). Was deferred: `sijms/go-ora/v2` is a pure-Go driver (no CGO / no Oracle Instant Client), so it is technically addable, but it is a large third-party protocol implementation with its own type/TNS/wallet surface and this project has no Oracle server to verify introspection, paging, read-only behaviour or error mapping against. Adding an unverified dialect would break the safety story; revisit when a test Oracle instance (e.g. Oracle XE/Free in Docker) is available to run env-gated live tests like the other drivers.
- DuckDB: not added — its Go driver requires CGO; file-query mode above is the pure-Go substitute.

## Phase 9 — Group E docs, preview, full verification

- [x] README full Phase 9 update (Explore/Power/CLI feature areas, supported-drivers table with honest per-driver limits, Ctrl+Shift+F shortcut, `dbqb` binaries noted as from-the-next-release, architecture packages incl. phase9/cli/connect, verification + unverified status; version examples stay 0.6.0 — no bump, no tag/release)
- [x] ui-preview.html Explore tab (search, quality, notebook, geo map, Redis, MongoDB, data files, performance, onboarding, decluttered toolbar; sample data labeled, 1280/768/390 toggle kept)
- [x] SPEC.md Phase 9 addendum (brief; original spec untouched)
- [x] Full verification: `gofmt -l` clean, `go vet ./...` clean, `go test ./...` 228 tests / 26 packages pass, `npm run build` clean (initial JS 828.8 kB, gzip 266.0 kB; Explore chunk 53.0 kB lazy), `dbqb version`/`help` smoke, preview 390px overflow spot-check
- [x] Release v0.7.0 (tagged + released after Phase 9; superseded by v0.7.1/v0.7.2/v0.8.0)
- [ ] Phase 9 UX in the real Wails window on a desktop machine (all tabs incl. Explore, onboarding, More menu, settings search)

## Roadmap — deferred / unverified (Phase 9 close-out)

- Oracle driver: DONE in v0.10 Group A (see below).
- Native DuckDB: deferred (CGO); Parquet/CSV/JSON file-query into temp SQLite is the substitute.
- Live-server verification still owed: SQL Server, Redis, MongoDB (env-gated tests written), PostGIS/pgvector extensions, Oracle MySQL, TLS-enabled server, real SSH host, real OS keyring, Windows/macOS packaged builds + `dbqb` binaries on real machines.

## Quality batch (Groups 1–3, after v0.7.0)

- [x] Group 1 perf: stream filtered exports (4.1x), single-scan global search (-24%), cut diff allocs (-48%)
- [x] Group 1 size: minimal RESP2 Redis client replacing go-redis (-10 MiB), strip/trimpath release builds, frontend vendor chunks (dbqb stripped 25.6 MB Linux measured; GUI Windows cross-compile 41 MB; UPX deliberately not used — AV heuristics / macOS signing / startup cost)
- [x] Group 2 live tests: Phase 7–9 coverage on real PostgreSQL 16.16 + PostGIS/pgvector, MariaDB 10.11, Redis 7, MongoDB 8 (20 live pass) + CI live-test job incl. SQL Server 2022 service container
- [x] Group 3 accessibility: keyboard-only path (skip link, sidebar buttons, tab/query-tab arrows, grid Home/End/Page, palette combobox/listbox, More-menu arrows/Esc, focus-trapped dialogs/drawers with focus return), ARIA (grid caption/aria-sort, dialogs, toasts, status, progress bars, icon buttons, 84 form labels associated + aria-invalid/describedby errors), contrast fixed in all themes (scripts/contrast-check.py, all body pairs >= 4.5:1), prefers-reduced-motion/contrast + forced-colors; axe-core 0 violations on mock screens, keyboard drive-through passes
- [x] Group 3 error recovery: connection-loss classification + backoff (internal/recovery), reconnect banner + auto-reconnect (session/SSH/read-only re-applied, 30s heartbeat ping), writes never auto-retried (unknown-outcome message), session restore extended (Explore section, sidebar, notebook draft autosave + unsaved warning; remote never auto-connects), app.db integrity_check + rotating backups (last 3, pre-migration + post-open) + corruption restore with corrupt file preserved; tests for classification/backoff, backup/corruption, persist/restore, reconnect
- [x] Group 3 docs: README verification status (live evidence, size/perf numbers, CI live job, a11y + recovery), ui-preview reconnect banner sample
- [ ] Quality batch UX in the real Wails window (reconnect banner against a real dropped server, keyboard path in WebView); Oracle MySQL; real desktop installers

## Documentation (EN + MY, after v0.7.1)

- [x] README.md polished (EN/MY cross-links, release badge, quick start, screenshots, guide links, stale CLI/JS-size claims fixed)
- [x] README.my.md full Myanmar equivalent
- [x] docs/USER_GUIDE.md complete English user guide (install → CLI → safety → troubleshooting → glossary)
- [x] docs/USER_GUIDE.my.md full Myanmar equivalent, same structure
- [x] docs/README.md index; docs/images/ screenshots from ui-preview (sample data, headless Chromium)
- [x] Internal link/anchor check script run over README + guides (EN/MY)

## Phase 10 — v0.8.0 (released)

- [x] Passphrase-protected SSH keys (backend + form field; passphrase in OS keyring/encrypted fallback only, never returned to UI, Clear passphrase; unencrypted keys show no field)
- [x] Inline FK hover preview (grid + row drawer parent-row popover, cached single-row fetch, Esc closes)
- [x] Visual Query Builder tab (canvas, FK-suggested joins, WHERE/GROUP BY/HAVING/ORDER BY/LIMIT, live generated SQL, run read-only / open in SQL Runner / copy / save)
- [x] Query-result diff (source vs target SELECT by key columns, added/removed/changed, CSV/JSON export; Power/Explore/SQL Runner entry points; read-only, no sync)
- [x] `dbqb` Redis/MongoDB read-only CLI (`redis get|scan|export`, `mongo find|export` with `--limit`/`--pattern`/`--filter`; no mutation verbs)
- [x] CHANGELOG.md (Keep-a-Changelog, v0.1.0–v0.8.0 from git tags/history), linked from README EN/MY
- [x] Demo GIFs (SQL preview → confirm, anonymize) from ui-preview sample data, embedded in README + user guide EN/MY
- [x] Packaging drafts (`packaging/`: Homebrew cask + dbqb formula, Scoop, Winget set, AUR PKGBUILD, Flatpak draft) + `scripts/update-packaging.sh` (version/sha256 placeholders, --dry-run) + docs/PACKAGING.md owner steps
- [x] Docs EN/MY updated for v0.8.0 (passphrase SSH, FK preview, builder, query diff, Redis/Mongo CLI; stale "passphrase unsupported" claims removed); internal link check run
- [x] Release v0.8.0 (version bump + `v0.8.0` tag + release assets, released 2026-12-12)
- [ ] Owner-only distribution steps (homebrew-tap repo, AUR account, Flathub, SignPath application, Apple Developer ID + notarization) — see docs/PACKAGING.md; Scoop live, Winget PR #517777 open (CLA + moderator owed by Arkar Yan) as of 2026-12-30
- [ ] Phase 10 UX in the real Wails window; passphrase key against a real SSH host; builder/diff/FK preview on live PG/MySQL

## Phase 11 — v0.9.0 hardening (released 2026-12-13)

Acceptance criteria for the hardening batch. A group is done only
when its criteria are met and verified (tests/CI evidence recorded
here), not when the code merely exists. Released as v0.9.0 on
2026-12-13 under Arkar Yan's standing push/release permission.

### Group A — docs consistency, security audit + CI (this batch)

- [x] Docs agree v0.8.0 is released (TODO/README EN+MY/CHANGELOG/
      guides); no stale "not tagged" lines remain
- [x] `docs/REAL_MACHINE_CHECKLIST.md` (EN + MY summary): Windows
      installer/portable, Ubuntu .deb, macOS .dmg, keyring per OS,
      native dialogs, drag-drop, JS↔Go bridge, progress, shortcuts,
      Vim, ERD PNG, restart/session — checkboxes with expected
      results + report template
- [x] `govulncheck` + `npm audit` run; feasible dependency upgrades
      applied; remaining findings documented with reachability
      (npm audit is 403-blocked in the build VM, so CI runs it)
- [x] CI: CodeQL (Go + JS/TS), Dependabot (gomod/npm/actions),
      pinned secret scan, staticcheck + gosec (clean or documented
      exclusions), govulncheck + npm audit jobs
- [x] Release workflow attaches SBOM + `SHA256SUMS` without
      changing existing asset names
- [x] Security regression tests: identifier quoting/injection per
      dialect, multi-statement + classification bypasses, secret
      redaction (logs/errors/preview), read-only bypass attempts
      (incl. SQL Server honesty), reconnect never retries writes,
      SSH passphrase never plaintext (existing, kept)
- [x] SELECT-only account guidance EN+MY, especially SQL Server
- [x] CI green on the pushed commits (CodeQL/security/build) —
      evidence recorded in Group C below (f9236bf) and c919bf3;
      real-machine checklist run by Arkar Yan on actual desktops
- Scan evidence (2026-12-13, local): govulncheck 13 reachable
  (x/net GO-2026-7051; excelize x12) → upgraded x/net v0.65.0,
  excelize v2.11.1 (+x/crypto/text/sys/sync) → 0 vulnerabilities;
  gitleaks v8.30.1 history + working tree: no leaks; staticcheck
  clean after fixes; gosec 120 → clean with documented exclusions
  (SECURITY.md); npm audit 403-blocked in VM (CI runs it),
  npm outdated: only dev majors behind (vite 6, plugin-react 4,
  typescript 5.9) — Dependabot will propose

### Group B — compatibility matrix + monitoring/health (this batch)

- [x] CI `live-matrix` job: parallel, fail-fast off, one real
      server per job — PostgreSQL 14/15/16/17, real MySQL 8.0,
      MariaDB 10.11/11.4, Redis 7, MongoDB 7/8, SQL Server
      2019/2022; core live subset per version (drivers/mutate/
      explain/perfstats, NoSQL browser+CLI+app, SQL Server
      dialect+app+perf), full suite stays on the primary versions
      in `live-test`; per-job timeout 20m, server logs on failure
- [x] `docker-compose.test.yml` mirrors the matrix images/ports
      under the `matrix` profile (default stack unchanged)
- [x] Monitoring: running queries per dialect (PG
      pg_stat_activity, MySQL PROCESSLIST, SQL Server
      dm_exec_requests; SQLite honest n/a) with a persisted
      long-query threshold setting (default 30s) + warning banner;
      app pool status (sql.DB Stats) + server connection limit
      where exposed; deadlock counter best-effort (PG
      pg_stat_database, MySQL Innodb_deadlocks status, SQL Server
      performance counters) with honest n/a notes
- [x] Size history: app.db schema v8 `size_snapshots` (newest 200
      per profile, sizes only); recorded on dashboard view
      (10-minute throttle) and on schedule (Settings, default
      daily, connected sessions only while the app is open, never
      auto-connects remote); database + per-table growth SVG
      charts
- [x] Health: connection/index/data-quality (orphan FK rows, cap
      20 FKs)/slow/size-growth categories scored only from real
      measurements, evidence per category, formula shown in UI,
      n/a categories excluded from the overall mean
- [x] Docs EN+MY (README + user guide), CHANGELOG Unreleased,
      ui-preview performance sample; English UI, SVG icons,
      responsive/theme tokens
- [x] CI matrix evidence (run 49009601734 on ae6cab6): all 12
      live-matrix jobs passed (PostgreSQL 14/15/16/17, MySQL 8.0,
      MariaDB 10.11/11.4, Redis 7, MongoDB 7/8, SQL Server
      2019/2022), plus primary full live suite, Test, 3-OS builds,
      CodeQL, gosec, npm audit, gitleaks. govulncheck/staticcheck/
      SonarCloud failed on this head AND on the previous Group A
      head ebe920b (pre-existing CI-side failures; both tools are
      clean locally on this tree) — not introduced by Group B
- [ ] Real Wails window check of the dashboard on a desktop
      machine
- [x] Pre-existing CI govulncheck/staticcheck failures
      investigated and fixed in Group C (below); SonarCloud is an
      external GitHub App check with no config in this repo —
      owner-side only (see SECURITY.md)

### Group C — schema snapshots, query workspace, CI fix (this batch)

- [x] Schema snapshot/versioning: capture per profile into app.db
      (schema v9) named + timestamped + SHA-256 canonical hash,
      metadata only, read-only capture allowed, newest 100/profile;
      history timeline with "no schema change" marks; diff two
      snapshots reusing compare engine (`DiffDetails`); migration
      preview reusing the generator (SQL/Laravel/Goose/
      golang-migrate, never auto-applied, offline); export/import
      JSON (file + paste, format/version validated, hash
      recomputed on import, 32 MiB cap)
- [x] Advanced query workspace: multiple result tabs per query tab
      (cap 10, close/keep-latest); presets with bookmarks
      (pinned first), tags + filtering, templates (own + built-in);
      parameterized presets (`:name` detection skipping
      strings/comments/`::` casts, prompt with typed fields,
      escaped-literal rendering, preview before run, values never
      stored, rendered SQL still guarded); plan comparison (two
      plain EXPLAINs side by side, only-a/only-b/changed
      highlights, root-cost delta, raw plans); execution timeline
      (local history duration SVG chart, avg/p95/max, errors,
      click-to-insert)
- [x] CI fix: govulncheck root cause = setup-go exact Go 1.26.0
      stdlib vulns (GO-2026-7049/7051/7052, fixed 1.26.12;
      reproduced with GOTOOLCHAIN=go1.26.0) — workflows pin the
      1.26 minor + check-latest (newest patched 1.26.x in CI and
      shipped binaries); staticcheck root cause = gitignored
      frontend/dist missing on clean checkout vs go:embed in
      main.go (reproduced locally) — placeholder dist/.gitkeep in
      security/CodeQL jobs, scans not weakened; SonarCloud has no
      repo config (external GitHub App) — documented in
      SECURITY.md, owner token/binding needed if it still fails
- [x] Docs EN+MY (README + user guide), CHANGELOG Unreleased,
      ui-preview snapshot/workspace sample; English UI, SVG icons,
      responsive/theme tokens
- [x] CI green evidence on f9236bf: Build run 49012163171
      (Test, live primary, all 12 live-matrix jobs, 3-OS builds;
      badge passing), Security run 49012163256 completed 3m23s
      with only Node-20 deprecation warnings — govulncheck,
      staticcheck, gosec, npm audit and gitleaks all pass (the
      pre-existing govulncheck/staticcheck failures are fixed);
      CodeQL badge passing
- [ ] Real Wails window check of snapshots/workspace on a desktop
      machine; SonarCloud owner check if the external check still
      fails (no repo config; see SECURITY.md)
- [x] Release v0.9.0 (version bump 0.8.0 → 0.9.0 + `v0.9.0` tag +
      release assets incl. SBOM + `SHA256SUMS`, 2026-12-13;
      packaging manifests updated via
      `scripts/update-packaging.sh --version 0.9.0`)

### v0.10 Group A — Oracle, replica routing, cross-database (this batch)

- [x] Oracle dialect (pure-Go go-ora v2): ALL_* introspection,
      quoting/:N binds/OFFSET-FETCH paging, DDL/import/export/
      explain/backup/perf/users dialect bits, oracle:// URL paste,
      SSH tunnel, read-only = pinned connection +
      SET TRANSACTION READ ONLY + layers 1-2 (documented; no
      session switch exists), TLS required = TCPS + wallet,
      preferred = plain (documented, no driver fallback)
- [x] CI live matrix: Oracle Free 23ai
      (gvenzl/oracle-free:23-slim-faststart) + env-gated live tests
      (drivers/app/perfstats); docker-compose matrix profile
- [x] Read-replica routing: profile replica links (schema v10),
      routing decision package + tests, reads (grid/search/
      SELECT/EXPLAIN/global search/export) to first reachable
      replica, writes/DDL/import/restore/backup to primary,
      badges/pills, fallback with notice, SQLite two-file tests
- [x] Cross-database: SQLite ATTACH (read-only, schema-qualified
      browse/query, SELECT-only) + federated in-memory join
      (cap/progress/cancel, CSV/JSON export), Explore UI
- [x] Docs EN+MY (README + user guide), CHANGELOG Unreleased,
      ui-preview Oracle/replica/cross-db sample; English UI, SVG
      icons, responsive 390
- [ ] Real Wails window check of Oracle/replica/cross-db on a
      desktop; Oracle TCPS/wallet + SSH-to-Oracle against a real
      server; replica routing against real MySQL/PostgreSQL
      replication

### v0.10 Group B — product website, Pages, WASM demo (this batch)

- [x] Product website `website/` (static, no build): hero,
      features by area, databases table, screenshots/GIFs from
      docs/images, per-OS downloads (latest-release fallback +
      GitHub-API direct asset links), security section (honest
      unsigned, SBOM/SHA256SUMS), docs EN+MY, changelog link,
      FAQ, whole-site EN/မြန်မာ switcher, responsive dark theme,
      SVG icons; headless-verified 1280/390, no overflow
- [x] GitHub Pages workflow `.github/workflows/pages.yml`
      (website/** paths filter + workflow_dispatch, pinned
      configure/upload/deploy-pages actions); owner step
      documented in docs/PACKAGING.md §8 + website/README.md
- [x] WASM web demo `website/demo/`: sql.js 1.10.3 via cdnjs
      pinned + SRI with CDN-blocked fallback, Myanmar-flavoured
      sample shop DB (users/products/orders), table browser,
      SQL runner (SELECT/WITH + safe DML, DDL refused), reset;
      headless-verified query/DML/refusal/reset/fallback;
      kept out of the desktop bundle
- [x] Docs EN+MY (README website/demo links marked pending Pages
      enable), CHANGELOG Unreleased
- [x] GitHub Pages enabled (Source = GitHub Actions); website +
      demo live since v1.1.1 at
      https://hidecard.github.io/db-quick-browser/ (+ /demo/);
      "pending" wording removed from READMEs/docs 2027-01-01

### v0.10 Group C — declarative plugin system (this batch, final)

- [x] `internal/plugin`: single-`manifest.json` plugins in
      `plugins/` next to app.db; types exporter (header/row/footer
      templates, `{{col:name}}`/`{{#each sep=…}}` placeholders,
      per-format escaping XML/HTML/Markdown/SQL/JSON, typed
      `{{valueJson}}`/`{{valueSql}}`, rowSeparator), faker (locale
      word lists + bounded pattern DSL — no regex), theme
      (allowlisted colour tokens, plain colours only, dark/light
      base)
- [x] Validation + security boundary: unknown fields/placeholders/
      tokens rejected, size caps (manifest 256 KiB, template
      32 KiB, zip 1 MiB/16 entries, lists 500×100), folder name =
      manifest id, install copies only `manifest.json` atomically,
      install-over-existing refused, zip-slip/symlink/traversal
      rejection before any write, enable/disable persisted in
      `plugins/state.json`; documented EN+MY in docs/PLUGINS.md /
      docs/PLUGINS.my.md (no code exec, no network, no file access
      beyond the manifest)
- [x] Plugin manager UI (Settings → Plugins + Ctrl+K): list with
      type/detail/author, enable/disable, install from folder/.zip
      (pickers + path), remove with confirm, open plugins folder,
      invalid manifests shown with their error; English UI, SVG
      icons, responsive 390
- [x] Integration: enabled exporter plugins in the export dialog
      (`plugin:<id>` format, manifest extension, unknown-column
      template fails before file creation), faker locales in the
      fake-data picker (`FakeRequest.locale`, unknown/disabled/
      ambiguous locale = clear error, unique phone/address via
      pattern slots), theme plugins in the settings theme picker
      (`plugin:<id>` persisted, disabled/removed falls back for
      display without erasing the choice); disabled plugins
      disappear from all three
- [x] Samples in `examples/plugins/` (XML exporter, Markdown
      exporter, Thai faker th-TH, Midnight Teal theme) + README;
      sample validity covered by tests
- [x] Tests: manifest validation matrix, template rendering +
      escaping per format, unknown-column failure, faker locale
      generation/determinism/unique patterns, theme validation,
      zip install + traversal rejection, enable/disable
      persistence, app-level export/fake/theme flow with samples
- [x] Docs EN+MY (README + user guide + PLUGINS), CHANGELOG
      Unreleased, ui-preview plugin-manager sample
- [x] CI evidence: first push f76bf65 — Build + CodeQL green,
      Security failed only on gosec G115 (int->byte in faker
      pattern rendering), fixed in 4c935c8 (full gosec clean
      locally); second push — Security + CodeQL green, Build Test +
      live primary + all 13 live-matrix jobs (incl. Oracle Free
      23ai) + Windows/Ubuntu builds green. macOS build job failed
      on the .dmg step, then on Install Wails CLI on the docs-only
      retry, although the identical plugin code built green on
      macOS in the first push — treated as runner/tool-install
      flakiness, not a code failure (darwin/arm64 internal build
      also passes locally). Pages workflow untouched (owner
      enable still pending)
- [ ] Real Wails window check of the plugin manager / pickers /
      theme application on a desktop machine; open-folder file
      manager behaviour per OS

### v0.10 — complete (Groups A+B+C, unreleased)

- [x] Group A: Oracle dialect, read-replica routing,
      cross-database reads (above)
- [x] Group B: product website, GitHub Pages workflow, WASM demo
      (above; Pages enable is owner-only, still pending)
- [x] Group C: declarative plugin system (above)
- [x] Release v0.10.0 (version bump 0.9.0 → 0.10.0 + `v0.10.0`
      tag + release assets, 2026-12-13; owner-only Pages enable
      and real-machine checks listed per group still pending)


## Database Engineering Studio — Phases 1–13 (final sweep 2026-12-17)

- [x] Phase 1 shell/dashboard, Phase 2 Connections/Explorer,
      Phase 3 SQL Studio, Phase 4 Schema Designer, Phase 5 Schema
      Diff, Phase 6 Migration Studio, Phase 7 Data Studio,
      Phase 8 Performance, Phase 11 Backup & Restore, Phase 12
      Projects, Phase 13 CLI & Automation (see docs/STUDIO_SPEC.md
      §9 for per-phase evidence)
- [x] Phase 9 Data Engineering: pipelines (connection-table or
      CSV/JSON/Parquet/SQL-dump source -> mapping/transforms/
      cleaning/validation -> table or CSV/JSON file target),
      dry-run preview + confirm, transaction batches with
      progress/pause-between-batches/cancel, execution history,
      per-batch error reports, explicit failed-batch retry (never
      auto-retry), read-only target refused, audit, app.db v16,
      project `pipelines/*.json` export/import; placeholder hub
      replaced
- [x] Phase 10 Testing Studio: suites (schema, constraint/FK,
      duplicate, null, integrity, classifier-gated read-only SQL
      assertions, migration up/down on scratch SQLite), seed
      profiles (deterministic, Myanmar names, preview + confirm
      insert), pass/fail/skip/error reports, HTML/JSON export,
      app.db v16, project `tests/*.json`, `dbes test run --suite`
      CI wiring; placeholder hub replaced — no placeholder screens
      remain (HubScreen component removed)
- [ ] Phase 14 Team Collaboration — later phase, separate spec,
      skipped until Arkar Yan reopens it
- [x] Phase 15 Licensing foundation — Arkar Yan chose open-core
      (2026-12-17): edition/feature registry + offline Ed25519
      licence verify + Settings edition UI; v1.0.0 features stay
      free MIT forever, no gates. Remaining Arkar Yan decisions:
      price, first Professional feature, private repo, production
      signing key (docs/EDITIONS.md). Distribution submits still
      owner actions.
- [ ] **[Arkar Yan only]** Real-desktop (Windows/macOS/Linux
      Wails window) verification; signing certificates +
      store/tap/bucket submits (GitHub Pages done — live since
      v1.1.1; v1.0.0 released 2026-12-17)

## Post-v1.1.5 quality batch (2027-01-01)

- [x] SonarCloud hardcoded-credential fix: CI live-test database
      passwords moved out of `.github/workflows/build.yml`,
      `docker-compose.test.yml` and the Go live tests into five
      repository secrets / environment variables
      (`DBQB_TEST_USER_PASSWORD`, `DBQB_TEST_ROOT_PASSWORD`,
      `DBQB_TEST_MSSQL_SA_PASSWORD`,
      `DBQB_TEST_ORACLE_ROOT_PASSWORD`,
      `DBQB_TEST_ORACLE_USER_PASSWORD` — see SECURITY.md).
      No built-in default password remains in the live tests.
- [x] **[Arkar Yan only]** Five repository secrets above created
      (Settings → Secrets and variables → Actions) before this
      batch was pushed (confirmed 2027-01-02); without them the
      live-test / live-matrix jobs fail at container start.
- [x] Dependencies: direct Go updates applied (parquet-go
      0.34.2, Wails 2.17.8 + CI CLI pin sync); frontend only
      @xyflow/react 13 major outstanding (not bumped blind);
      npm audit endpoint blocked by registry policy locally,
      CI runs it.
- [x] Docs current: Pages-live wording (README EN/MY,
      docs/PACKAGING EN/MY §8, website/README, pages.yml),
      Scoop-live / Winget PR #517777 state in README EN/MY,
      owner name Arkar Yan in current docs/metadata
      (wails.json, .deb maintainer, Winget locale Author).
- [ ] SonarCloud re-analysis on the pushed commit clears the
      hardcoded-credential findings (owner check; old commits
      keep theirs). Winget PR #517777 CLA + moderator and
      Scoop-live state unchanged by this batch.
