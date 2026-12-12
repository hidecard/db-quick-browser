# Local Database Quick-Browser — Revised Spec v2

**Stack:** Go + Wails v2 · React + TypeScript · SQLite / MySQL / PostgreSQL
**Goal:** ကိုယ်တိုင် နေ့စဉ် အမြန်သုံးဖို့။ DBeaver clone မဟုတ်ဘူး — ဖွင့်တာမြန်၊ keyboard နဲ့ အလုပ်ပြီး၊ မှားပြင်မိဖို့ ခက်တဲ့ tool။

## 0. Design Principles (အရင်ဆုံး သတ်မှတ်ရန်)

1. **Fast first:** App ဖွင့်ပြီး နောက်ဆုံး DB data မြင်ရတဲ့အထိ < 2s (local SQLite)။
2. **Safe by default:** Production profile = Read-Only default ON။ Destructive action တိုင်း preview + confirm။
3. **Keyboard-first:** Mouse မကိုင်ဘဲ table ဖွင့်၊ query run၊ tab ပြောင်းနိုင်ရမယ်။
4. **Local-first:** Cloud account မရှိ၊ telemetry မရှိ။ Password က OS keyring ထဲမှာပဲ။
5. **Vertical slice first:** Driver ၃ ခုလုံး တပြိုင်နက် မရေးဘဲ SQLite နဲ့ end-to-end အရင်ပြီးအောင်လုပ်၊ ပြီးမှ MySQL/PG ထည့်။

### Non-Goals (v1 မှာ မလုပ်ဘူး)
ERD designer, backup/restore, DB user/permission management, stored-procedure debugger,
schema migration tool, data import wizard (CSV import က v1.5), SSH tunnel (v1.5 — ဒါပေမဲ့ profile schema မှာ နေရာချန်ထား)။

---

## 1. Core Features (ပြင်ဆင်ပြီး)

### A. Connection & Profile Management
- **Multi-driver:** SQLite (file picker + drag & drop `.db/.sqlite` file ကို window ထဲ ချလိုက်တာနဲ့ ဖွင့်), MySQL, PostgreSQL။
- **Profile fields:** name, driver, host/port/database/user (သို့ SQLite path), group/tag, color label (prod = အနီ၊ staging = အဝါ၊ local = အစိမ်း), read-only flag, connect timeout (default 5s), query timeout (default 30s), TLS mode (MySQL/PG: disable / preferred / required + CA path).
- **Password storage:** Plaintext JSON လုံးဝ မသိမ်း။ OS keyring (Windows Credential Manager / macOS Keychain / Linux Secret Service) မှာ သိမ်းပြီး profile ထဲမှာ secret reference ပဲ ထား (`zalando/go-keyring`)။ Keyring မရတဲ့ Linux မှာ encrypted file fallback + warning ပြရန်။
- **Test Connection:** Ping သာမက server version + database name + read-only အခြေအနေပါ ပြရန်။ Error ကို လူဖတ်လို့ရတဲ့ message ပြောင်းပြရန် (ဥပမာ `connection refused → host/port မှားနေနိုင်တယ်`, `access denied → user/password စစ်ပါ`)။
- **Recent & Quick-Switch:** နောက်ဆုံး သုံးခဲ့တဲ့ ၅ ခု ထိပ်မှာ၊ app ပြန်ဖွင့်ရင် နောက်ဆုံး session (profile + ဖွင့်ထားတဲ့ table/tab) restore လုပ်ရန် — ဒါပေမဲ့ auto-connect က local SQLite ပဲ၊ remote/prod ကို user နှိပ်မှ ချိတ်ရန်။
- **Connection URL paste:** `postgres://user:pass@host:5432/db?sslmode=require` / `mysql://…` ကို ကူးထည့်လိုက်တာနဲ့ profile field တွေ အလိုအလျောက် ဖြည့်ပေးရန်။ URL ထဲက password ကို keyring ထဲ တန်းရွှေ့ပြီး form မှာ mask ပြရန်၊ URL string ကို history/log ထဲ လုံးဝ မသိမ်းရ။ Hostname မှာ `prod` ပါရင် read-only default ON + အနီ label အလိုအလျောက် အကြံပြုရန်။
- **Multi-session:** Profile တစ်ခုထက်ပို တပြိုင်နက် ချိတ်ထားနိုင်ပြီး tab တစ်ခုချင်းက session တစ်ခုနဲ့ ချိတ်ထားရန်။ Session ပိတ်ရင် pool ပိတ်၊ running query cancel။
- **Read-Only ၃ လွှာ (UI lock တစ်ခုတည်း မလုံလောက်):**
  1. UI: edit/delete/run-mutation ခလုတ်တွေ disable + အနီရောင် banner။
  2. Backend: query service က mutation statement ကို reject။
  3. DB session level: SQLite `mode=ro` URI, PostgreSQL `default_transaction_read_only=on`, MySQL `SET SESSION TRANSACTION READ ONLY`။

### B. Schema Explorer & Metadata Inspector
- **Lazy loading:** Table ထောင်ချီရှိတဲ့ DB မှာ schema အကုန် တပြိုင်နက် မဆွဲဘဲ tables list အရင်ပြ၊ column/index/FK ကို table ဖွင့်မှ ဆွဲရန်။ Schema cache + manual Refresh (F5) + DDL run ပြီးရင် auto-refresh။
- **Tree:** Database/Schema → Tables, Views (ခွဲပြ) → Columns (PK 🔑 / FK / type / nullable), Indexes, Foreign Keys, Triggers (read-only ကြည့်ရုံ)။
- **Schema search:** `Ctrl+K` command palette — table/column နာမည် ရိုက်ရှာပြီး Enter နဲ့ တန်းဖွင့်။ ဒါက daily-use အတွက် အရေးအကြီးဆုံး feature တစ်ခု။
- **Table info panel:** Row count estimate (exact COUNT ကို မနှိပ်မချင်း မတွက်), size (PG/MySQL), create SQL / DDL ကြည့်ပြီး copy ကူးနိုင်ရန်။
- **Column stats:** Column header hover / info icon နှိပ်ရင် NULL %, distinct count, min/max (numeric/date), အရှည်ဆုံး text length ကို popover နဲ့ ပြရန်။ Stats query ကို on-demand ပဲ run ပြီး result ကို cache ထား (ကြီး table မှာ full scan ဖြစ်နိုင်ကြောင်း hint ပြရန်၊ timeout 10s)။
- **FK Quick Jump:** FK cell မှာ link icon ပြ၊ click ရင် parent table ကို filter နဲ့ tab အသစ်ဖွင့်။ Reverse လည်း ရ: row ပေါ် right-click → "Referenced by" (child table တွေ ရှာပြ)။

### C. Fast Data Grid & Row Operations
- **Pagination:** Page size 100/500/1000 ရွေးနိုင်။ `LIMIT pageSize+1` ဆွဲပြီး hasMore စစ် — exact total count ကို default မတွက်ဘဲ "Count" ခလုတ် နှိပ်မှ တွက် (ကြီး table မှာ COUNT(*) က နှေးလို့)။
- **Stable sort:** Sort လုပ်ရင် PK ကို tie-breaker အဖြစ် အလိုအလျောက် ထည့်မှ page ပြောင်းတိုင်း row မပျောက်/မထပ်မှာ။
- **Filter builder:** Column + operator (=, ≠, >, <, LIKE, IS NULL, IN, BETWEEN) + value — structured filter ကနေ parameterized SQL generate လုပ်ရန်။ Raw WHERE စာသား တိုက်ရိုက် ဆက်ထည့်တာ လုံးဝ မလုပ်ရ။ Quick search က text column တွေမှာ LIKE ရှာရန် (index မသုံးနိုင်ကြောင်း hint ပြရန်)။
- **Typed cell values:** Go ကနေ `[][]any` ဒီအတိုင်း မပို့ရ — NULL နဲ့ empty string ကွဲပြား၊ DECIMAL precision မပျက်၊ BLOB က frontend ကို အကုန် မပို့မိဖို့ typed DTO သုံးရန်:
  ```go
  type Cell struct {
      Kind    string `json:"kind"`    // null|int|float|decimal|bool|text|json|bytes|date|uuid
      Value   string `json:"value"`   // display/transport value (decimal/date က string အတိုင်း)
      Preview string `json:"preview,omitempty"` // long text/blob အတွက် truncated
      Size    int    `json:"size,omitempty"`    // blob/text အရွယ်အစား
  }
  ```
  Long text/blob ကို grid မှာ truncate ပြ၊ အပြည့်ကို Row Drawer ဖွင့်မှ သီးသန့် fetch လုပ်ရန်။
- **Row Detail Drawer:** Key-value + JSON pretty view, copy value / copy row as JSON / copy as INSERT statement။
- **Inline edit — စည်းကမ်းချက်များ:**
  - PK (သို့ unique key) မရှိတဲ့ table = grid read-only (ဘယ် row လဲ အတိအကျ မသိဘဲ UPDATE မလုပ်ရ)။
  - Double-click edit → pending changes စုထား (cell အဝါရောင်ပြ) → **Preview SQL** modal (parameter တန်ဖိုးပါ ပြပြီး password-like column mask) → Confirm မှ transaction နဲ့ execute → affected rows စစ် (1 မဟုတ်ရင် rollback + warning)။
  - Insert row (form drawer, default value တွေ prefill), Delete row (confirm + SQL preview), Duplicate row။
  - `Ctrl+Z` က pending (မ execute ရသေးတဲ့) change တွေအတွက်ပဲ — execute ပြီးတာကို undo မလုပ်ပေးကြောင်း ရှင်းရှင်းပြရန်။
- **Copy:** Cell / row / selected rows ကို TSV, JSON, INSERT အဖြစ် copy ကူးနိုင်။

### D. SQL Query Runner & Export
- **Editor:** CodeMirror 6 (Monaco ထက် ပေါ့တယ်၊ Wails bundle သေးတယ်) + SQL syntax highlight + schema-aware autocomplete (table/column နာမည်)။
- **Multi-tab scratchpad:** Tab တစ်ခုချင်း session တစ်ခုနဲ့ ချိတ်ထား၊ tab တွေ app ပိတ်ပြီး ပြန်ဖွင့်ရင် restore (unsaved query မပျောက်ရ)။
- **Run modes:** Run all / Run selected / Run statement under cursor (`Ctrl+Enter`)။ Multi-statement script ကို dialect အလိုက် ခွဲပြီး တစ်ခုချင်း result ပြရန်။
- **Query cancellation:** Running query တိုင်းမှာ Cancel ခလုတ် (`context.Context` cancel registry — session အလိုက်)။ Timeout ကျော်ရင် auto-cancel + ရှင်းလင်းတဲ့ message။
- **Safety guard:**
  - Statement classify လုပ်: SELECT / INSERT / UPDATE / DELETE / DDL / OTHER။
  - UPDATE/DELETE မှာ WHERE မပါရင် အနီရောင် warning + confirm။
  - DROP/TRUNCATE/ALTER = confirm modal မှာ table နာမည် ပြန်ရိုက်ထည့်မှ execute။
  - SELECT မှာ LIMIT မပါရင် result cap (default 10,000 rows) နဲ့ ဖြတ်ပြီး "truncated" badge ပြရန် — memory မပေါက်စေရ။
  - Read-only session မှာ mutation ကို backend က reject (အပေါ် A ကြည့်)။
- **Telemetry:** Execution time (ms), rows returned / affected, query စတင်ချိန်၊ error ဆိုရင် DB error code + position (PG/MySQL က ပေးရင်)။
- **History & Saved:** History အလိုအလျောက် သိမ်း (profile, SQL, duration, success/error, timestamp) — ရှာနိုင်၊ ပြန် run နိုင်၊ saved query အဖြစ် pin နိုင်။ History ထဲက password-like literal တွေကို သတိထားရန် (local ပဲ သိမ်းတာ ဖြစ်ကြောင်း settings မှာ ရှင်းပြ)။
- **Export:** CSV / JSON / SQL INSERT။ Scope ရွေးနိုင်: current page / filtered အကုန် / query result။ **Go backend က streaming writer နဲ့ တိုက်ရိုက် file ရေးရန်** (frontend memory ထဲ အကုန် မတင်ရ) + progress bar + cancel။ CSV formula injection (`=`, `+`, `-`, `@` နဲ့ စတဲ့ cell) escape လုပ်ရန်။

- **Query result chart:** Result မှာ numeric column ပါရင် Grid / Chart toggle ပြ — bar / line chart ကို column ရွေးပြီး ချက်ချင်း ဆွဲပြရန် (frontend ထဲမှာပဲ၊ library ပေါ့ပေါ့ သုံး၊ result cap အတွင်းက data ပဲ)။ Chart ကို PNG အဖြစ် copy/save လုပ်နိုင်ရန်။

### E. Code Generation & Backup (Smith ရွေးချယ်ပြီး 2026-12-11)
- **Code generation:** Table ပေါ် right-click → "Generate code" — **Laravel Model** (fillable, casts, relations FK ကနေ), **Go struct** (db/json tag, nullable → pointer/sql.Null*), **TypeScript type/interface** ထုတ်ပြီး copy ကူးနိုင်ရန်။ Type mapping ကို dialect အလိုက် table တစ်ခုတည်းမှာ ထိန်းရန် (ဥပမာ PG `timestamptz` → Go `time.Time` / TS `string` / Laravel cast `datetime`)။
- **Backup / Dump:** Profile/table ပေါ်ကနေ တစ်ချက်နှိပ် backup — SQLite က `VACUUM INTO` နဲ့ consistent copy, MySQL/PG က schema+data SQL dump ကို Go ကနေ streaming ရေးရန် (external `mysqldump`/`pg_dump` binary ကို မှီခိုရင် မရှိတဲ့စက်မှာ ပျက်မယ် — v1 မှာ built-in dump: CREATE TABLE + INSERT batch၊ ကြီး DB အတွက် progress + cancel)။ Dump file မှာ timestamp ပါ နာမည်ပေးပြီး ပြီးရင် file size + row count အကျဉ်းပြရန်။ **Restore က v1 မှာ မပါ** (မှားပြီး overwrite လုပ်မိဖို့ လွယ်လို့ — restore လိုရင် SQL runner ကနေ ကိုယ်တိုင် run ခိုင်းရန်)။

### F. App-level (အသစ်ထည့်သင့်)
- **Keyboard shortcuts:** `Ctrl+K` palette, `Ctrl+T/W` tab, `Ctrl+Enter` run, `Ctrl+S` save query, `F5` refresh schema, `Esc` drawer/modal ပိတ်။
- **Settings:** Theme (dark/light/system), grid font size, default page size, query timeout, result cap, confirm-before-delete on/off (prod profile မှာ off လုပ်လို့ မရ)။
- **Error model တစ်ခုတည်း:** Backend error တိုင်း `{code, message, detail, retryable}` ပုံစံနဲ့ ပြန်ပြီး frontend က toast + detail expand ပြရန်။ Raw Go error string ကို UI မှာ ဒီအတိုင်း မပြရ။

---

## 2. Project Flow (ပြင်ဆင်ပြီး)

### Step 1: Startup
1. Go က app data dir (`os.UserConfigDir()/db-quick-browser/`) ထဲက **app ကိုယ်ပိုင် SQLite DB** (`app.db`) ကို ဖွင့် — profiles, saved queries, history, settings, session restore state အကုန် ဒီထဲမှာ။ JSON file တွေထက် query/ရှာရလွယ်၊ migration version နဲ့ စီမံရန်။
2. Frontend ကို initial state ပို့၊ နောက်ဆုံး session restore (local SQLite auto-connect, remote က click စောင့်)။

### Step 2: Connect
1. `ConnectProfile(profileID)` → keyring က password ယူ → driver အလိုက် DSN တည် → `sql.DB` pool ဖွင့် (MaxOpenConns: SQLite 1 writer သတိထား / MySQL·PG 5, ConnMaxLifetime 5m)။
2. `PingContext` (timeout 5s) → server version စစ် → read-only ဆိုရင် session-level lock ချ → sessionID ပြန်။
3. Connect fail ရင် error code အလိုက် လူဖတ်လို့ရတဲ့ message + retry။

### Step 3: Schema Introspection (lazy)
1. Tables/views list အရင်ဆွဲ → tree render။
2. Table ဖွင့်မှ columns/indexes/FK ဆွဲ → cache ထား။ DDL execute ပြီးရင် သက်ဆိုင်ရာ cache invalidate။

### Step 4: Browse / Query
1. Structured request (table, page, sort, filters) → query builder က **identifier ကို schema whitelist + dialect quoting** (SQLite/PG `"name"`, MySQL `` `name` ``) နဲ့၊ value ကို parameter binding နဲ့ SQL တည်။
2. Execute (context + timeout + cancel registry) → typed cells + hasMore + duration ပြန်။
3. Grid က TanStack Virtual နဲ့ virtualized render။

### Step 5: Mutate / Export
1. Pending changes → SQL preview → confirm → transaction execute → affected-rows စစ် → grid refresh + local audit log (ဘယ် profile/table/row ကို ဘယ်ချိန် ပြင်ခဲ့လဲ)။
2. Export က Go streaming writer + progress event (Wails Events) နဲ့။

---

## 3. Architecture & Module Flow

```text
Frontend (React + TS + Zustand + TanStack Virtual + CodeMirror 6)
   │  Wails bindings (typed DTO only)        ▲ Wails Events (export progress, query done)
   ▼                                          │
internal/app        ── Wails bound methods, session registry, error mapping
   ├── internal/drivers   ── Dialect interface + SQLite/MySQL/PG implementations
   ├── internal/schema    ── Introspection queries, schema cache
   ├── internal/query     ── Builder (filter/sort/page), runner, classifier, export
   ├── internal/storage   ── app.db (profiles/history/saved/settings) + keyring
   └── internal/model     ── DTOs (Profile, Session, Table, Column, Cell, Page…)
```

### Dialect interface (အဓိက design ဆုံးဖြတ်)
Driver သုံးခုရဲ့ ကွဲပြားချက်အကုန်ကို interface တစ်ခုနောက်မှာ ပုန်းထားရန် — အပေါ် layer တွေက dialect မသိရ။

```go
type Dialect interface {
    Name() string                              // sqlite | mysql | postgres
    Open(p Profile, secret string) (*sql.DB, error)
    QuoteIdent(name string) string             // "x" vs `x`
    Placeholder(n int) string                  // ? vs $n
    ListTables(ctx, db) ([]TableInfo, error)
    ListColumns(ctx, db, table string) ([]ColumnInfo, error)
    ListIndexes(ctx, db, table string) ([]IndexInfo, error)
    ListForeignKeys(ctx, db, table string) ([]FKInfo, error)
    ApplyReadOnly(ctx, db) error
    Classify(sql string) StmtKind              // select/insert/update/delete/ddl/other
}
```

### Driver ရွေးချယ်မှု
| DB | Driver | မှတ်ချက် |
|---|---|---|
| SQLite | `modernc.org/sqlite` | Pure Go, CGO မလို → Wails cross-compile လွယ်။ `mattn/go-sqlite3` က CGO လိုလို့ build ရှုပ်တယ် |
| PostgreSQL | `jackc/pgx/v5/stdlib` | `database/sql` interface နဲ့ သုံးနိုင် |
| MySQL | `go-sql-driver/mysql` | `parseTime=true`, TLS config သတိထား |

### Wails Bound API (frontend ↔ backend contract)
```text
Profiles:  ListProfiles, SaveProfile, DeleteProfile, TestConnection
Sessions:  ConnectProfile, Disconnect, ListSessions
Schema:    ListTables(sessionID), DescribeTable(sessionID, table), RefreshSchema
Data:      FetchPage(sessionID, table, page, sort, filters), FetchRowDetail
Mutate:    PreviewChanges(changes) → SQL, ApplyChanges(changes)
SQL:       RunQuery(sessionID, sql, tabID), CancelQuery(tabID)
Saved:     ListSavedQueries, SaveQuery, ListHistory, SearchHistory
Export:    ExportData(request) → progress events
Settings:  GetSettings, SaveSettings
Extras:    ParseConnectionURL(url), ColumnStats(sessionID, table, column),
           GenerateCode(sessionID, table, target), BackupDatabase(sessionID, scope)
```

### Folder structure
```text
db-quick-browser/
├── main.go                  # Wails app entry
├── internal/{app,drivers,schema,query,storage,model}/
├── frontend/src/
│   ├── components/{Sidebar,SchemaTree,DataGrid,SqlEditor,RowDrawer,Modals}/
│   ├── stores/              # Zustand: session, tabs, settings
│   └── lib/                 # DTO types, shortcuts, formatters
└── testdata/                # SQLite fixture DBs
```

---

## 4. Build Order (အဆင့်လိုက် — တစ်ဆင့်ချင်း သုံးလို့ရအောင်)

| Phase | ပါဝင်တာ | ပြီးကြောင်း စံချိန် (Acceptance) |
|---|---|---|
| **1. SQLite vertical slice** | Scaffold, profile CRUD (SQLite), connect, schema tree, paginated grid, SQL runner + history | ကိုယ့် `.db` file တစ်ခု ဖွင့်၊ table ကြည့်၊ query run လို့ ရပြီ — နေ့စဉ် စသုံးလို့ရ |
| **2. MySQL + PostgreSQL** | Dialect ၂ ခု၊ keyring password, TLS, test connection, read-only ၃ လွှာ၊ **connection URL paste** | Local MySQL/PG (Docker) ချိတ်၊ schema/grid/query အကုန် အလုပ်လုပ် |
| **3. Safe editing** | Inline edit + preview + transaction, insert/delete/duplicate, FK jump, filter builder | PK ရှိတဲ့ table ပြင်လို့ရ၊ PK မရှိရင် read-only၊ prod profile ပြင်လို့ လုံးဝ မရ |
| **4. Daily-driver polish** | Ctrl+K palette, multi-tab + restore, saved queries, export streaming, shortcuts, settings, dark/light, **code generation (Laravel/Go/TS), column stats, backup/dump, query result chart** | App ပိတ်ဖွင့်ရင် အခြေအနေ ပြန်ရ၊ export 100k rows memory မပေါက် |
| **5. (v1.5)** | SSH tunnel, CSV import, ERD view (read-only), compare table structure | လိုမှ လုပ် |

## 5. Testing
- **Unit:** Query builder (filter/sort/page → SQL + params) dialect ၃ ခုလုံး golden test၊ statement classifier၊ cell type conversion။
- **Integration:** SQLite fixture file နဲ့ အမြဲတမ်း test၊ MySQL/PG က Docker testcontainers (CI မှာ)။
- **Frontend:** Vitest — grid state, pending changes, shortcut handling။
- **Manual checklist:** Prod read-only စမ်း၊ WHERE မပါတဲ့ DELETE warning၊ 1M-row table pagination၊ blob/JSON/NULL cell ပြပုံ။

## 6. Risks / သတိထားရန်
- **Wails v2 ကိုပဲ သုံး** (v3 က alpha)။ Windows WebView2 runtime ရှိ/မရှိ installer မှာ စစ်ရန်။
- SQLite file ကို တခြား app က lock ထားရင် error message ရှင်းရှင်းပြရန် (`database is locked`)။
- ကြီးတဲ့ result ကို frontend ကို ပို့ရင် Wails bridge နှေးတယ် — page size cap + long value truncate က မဖြစ်မနေ။
- MySQL `ONLY_FULL_GROUP_BY`, PG schema search_path စတဲ့ dialect ကွဲပြားချက်တွေကို Dialect interface ထဲမှာပဲ ဖြေရှင်းရန်။

## Phase 6 note (2026-12-12)
Candidate-list remainder implemented: EXPLAIN plan view (per-dialect,
ANALYZE SELECT-only), JSON column tree editor (applies via pending
changes), seeded fake-data generator (FK sampling, Myanmar lists),
BYOK AI SQL assistant (OpenAI-compatible incl. local endpoints; key in
secret store only; schema metadata + question sent, never row data;
generated SQL previewed, never auto-run).

## Phase 9 note (2026-12-12)

Explore tab (13 sections): global search (Ctrl+Shift+F), data-quality
report, schema docs (Markdown/HTML + ERD), SQL notebooks (.dbqnb),
SQL formatter/linter, offline geo SVG map (WKT/GeoJSON/PostGIS),
pgvector similarity (Go-side cosine/L2, capped scan), saved-query
Git sync (ff-only pull, never forced). New drivers: SQL Server
dialect (read-only layers 1-2 + best-effort ApplicationIntent —
T-SQL has no session read-only switch), standalone Redis and MongoDB
browsers (stateless, no SQL session/SSH, confirm + audit mutations),
Parquet/CSV/JSON file-query into a temp read-only SQLite profile
(honest DuckDB substitute; DuckDB needs CGO, build is pure Go).
Performance dashboard + users/grants viewer (n/a reported, never
invented). `dbqb` CLI companion shares profiles/keyring/guards with
the desktop app; CI builds it per OS. Onboarding, decluttered
toolbar (More menu), settings search, code-splitting (initial JS
1013 -> 829 kB). Oracle deferred: pure-Go go-ora exists but no
server to verify against. Live SQL Server/Redis/MongoDB unverified
(env-gated tests written). Version stays 0.6.0 until the next
release bump (v0.7.0 decision pending).
