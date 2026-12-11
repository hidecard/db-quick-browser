# DB Quick-Browser

Local database quick-browser — Go + Wails v2, React + TypeScript.
Full design: [SPEC.md](SPEC.md) · UI preview: [ui-preview.html](ui-preview.html)

**Phase 1 (current): SQLite vertical slice.** Open a `.db` file, browse
tables in a paginated/sortable/searchable grid, run SQL with history.
MySQL/PostgreSQL arrive in Phase 2 behind the same `Dialect` interface.

## What's in Phase 1

- **Profiles** — create/edit/delete SQLite connection profiles, stored in
  the app's own `app.db` (`<config dir>/db-quick-browser/app.db`;
  override with `DBQB_DATA_DIR`). Test Connection reports SQLite version,
  duration and read-only state.
- **Read-only, 3 layers** — UI banner + disabled mutation buttons,
  backend rejection of non-SELECT statements, and the SQLite file opened
  with `mode=ro` + `PRAGMA query_only=ON`. A read-only profile cannot
  write even if a bug let a mutation through.
- **Schema explorer** — tables/views list (row estimates via `dbstat`
  when available, never an exact COUNT while listing), lazy column /
  index / foreign-key metadata with a per-session cache.
- **Data grid** — structured pagination (`LIMIT pageSize+1` → hasMore,
  no exact total by default), stable sort with PK tie-breaker, quick
  search over text columns, typed cells (NULL ≠ empty string, DECIMAL as
  string, BLOB preview-only, JSON detected, long text truncated).
  Identifiers are whitelisted against the schema and quoted; values are
  always bound parameters.
- **SQL runner** — single-statement execution, `Ctrl+Enter` to run,
  telemetry (ms, rows returned/affected, kind), 10,000-row result cap
  with truncated flag, per-profile query timeout, history recorded for
  successes and failures, click a history row to reload it.
- **Browser mock** — outside Wails (`npm run dev`) the UI runs against
  in-memory sample data, so the design can be previewed in a browser.

Not yet: MySQL/PostgreSQL, keyring passwords, inline editing, filter
builder UI, export, Ctrl+K palette, CodeMirror editor — see TODO.md.

## Run it

Prerequisites: Go ≥ 1.26, Node ≥ 20, and the
[Wails v2 CLI](https://wails.io/docs/gettingstarted/installation)
plus its platform deps (Windows: WebView2 runtime; Linux:
`libgtk-3-dev libwebkit2gtk-4.1-dev` or distro equivalent).

```bash
# Desktop app (dev mode, hot reload)
wails dev

# Desktop app (production binary in build/bin/)
wails build

# Frontend only, in a browser with mock data
cd frontend && npm install && npm run dev

# Tests
go test ./...
cd frontend && npm run build   # tsc --noEmit && vite build
```

## Verification status (2026-12-11, build VM)

Verified in the build environment (Go 1.27.5 installed locally, Node 24):

- `go vet ./...` — clean
- `go test ./...` — 12 tests pass (dialect quoting/classify,
  introspection, `mode=ro` + `query_only` write rejection, query-builder
  golden SQL, identifier-injection rejection, pagination/sort/filter/
  search, typed cells, read-only runner rejection, 10k result cap,
  profile CRUD + history)
- `npm run build` — TypeScript clean, Vite production build succeeds
- `go build` — the full app (including embedded frontend) links into a
  Linux binary

**Not verified:** launching the actual Wails desktop window (no display
in the build VM), Windows/macOS builds, and the Wails JS bridge at
runtime (the frontend binding layer is typed against the Go method set
and falls back to a mock in a browser, but `window.go.app.App` calls
have not been exercised in a live shell yet). First `wails dev` run on a
real machine is the check for those.

## Layout

```text
main.go                  Wails entry, embeds frontend/dist
internal/model/          DTOs + AppError (binding contract)
internal/drivers/        Dialect interface + SQLite implementation
internal/schema/         Lazy introspection + cache
internal/query/          Grid query builder, SQL runner, typed cells
internal/storage/        app.db: profiles, history, saved queries, settings
internal/app/            Wails bound methods, session registry
frontend/src/            React UI (App.tsx, lib/api.ts binding+mock, styles.css)
```
