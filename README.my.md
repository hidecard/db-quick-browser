# Database Engineering Studio

**Design. Query. Compare. Engineer.**

*အရင်က DB Quick-Browser — app အတူတူ၊ data directory အတူတူ၊ safety model အတူတူပါပဲ။ CLI က အခု `dbes` ဖြစ်ပြီး `dbqb` ကို deprecated alias အဖြစ် တစ်ခု release cycle ဆက်ထားပေးပါတယ်။ Repository နာမည်ဟောင်းကိုပဲ ဆက်သုံးနေသေးလို့ URL တွေ မပြောင်းပါ။*

[![Build](https://github.com/hidecard/db-quick-browser/actions/workflows/build.yml/badge.svg)](https://github.com/hidecard/db-quick-browser/actions/workflows/build.yml)
[![Release](https://img.shields.io/github/v/release/hidecard/db-quick-browser)](https://github.com/hidecard/db-quick-browser/releases)
![Go](https://img.shields.io/badge/Go-%E2%89%A51.26-00ADD8?logo=go&logoColor=white)
![Wails](https://img.shields.io/badge/Wails-v2-red)
![License](https://img.shields.io/badge/license-MIT-green)

[English](README.md) | **မြန်မာ**

[User Guide (English)](docs/USER_GUIDE.md) · [အသုံးပြုသူ လမ်းညွှန် (မြန်မာ)](docs/USER_GUIDE.my.md) · [Changelog](CHANGELOG.md) ·
[Edition နှင့် licence](docs/EDITIONS.my.md) ·
[Website](https://hidecard.github.io/db-quick-browser/) ·
[Web demo](https://hidecard.github.io/db-quick-browser/demo/)
*(website/demo က GitHub Pages မှာ live ဖြစ်နေပါပြီ —
[docs/PACKAGING.md](docs/PACKAGING.md#8-product-website--web-demo-github-pages)
ကိုကြည့်ပါ၊ source က [website/](website/) ထဲမှာပါ)*

SQLite, MySQL, PostgreSQL, SQL Server နဲ့ Oracle အတွက် default အနေနဲ့
လုံခြုံအောင် တည်ဆောက်ထားတဲ့ **professional database engineering desktop
application** ပါ။ Redis နဲ့ MongoDB အတွက် သီးသန့် browser တွေအပြင်
Parquet/CSV/JSON data file တွေကို query လုပ်နိုင်တဲ့ mode လည်း ပါပါတယ်။
**Go + Wails v2** နဲ့ **React + TypeScript** IDE-style UI (interface က
English — menu bar၊ studio ၁၃ ခုပါ sidebar၊ workspace tab တွေ၊ inspector၊
bottom panel၊ dashboard) ဖြင့် တည်ဆောက်ထားပြီး pure-Go `dbes`
command-line companion (`dbqb` alias ကို တစ်ခု cycle ဆက်ထား) လည်း
ပါဝင်ပါတယ်။ Local-first ဖြစ်ပြီး offline သုံးနိုင်ပါတယ်။ Read-only
profile တွေကို database session level မှာ lock ထားပါတယ်။

> **အခြေအနေ: v1.1.6 ထုတ်ပြီးပါပြီ။** Studio Phase 1–13 ပြီးပါပြီ။
> Phase 14 (Team Collaboration) ကို လောလောဆယ် ကျော်ထားပြီး
> (နောက်မှ phase သီးခြား spec နဲ့)၊ Phase 15 (Licensing &
> Distribution) ကို ဆုံးဖြတ်ပြီးပါပြီ — **open-core** ဖြစ်ပါတယ်။
> v1.0.0 အထိ အရာအားလုံး အခမဲ့ MIT (Community) အဖြစ် ဆက်ရှိပြီး
> ပထမဆုံး Professional feature ဖြစ်တဲ့ Audit Export &
> Compliance က [`pro/`](pro/README.md) ထဲမှာ source-available
> (MIT မဟုတ်) အဖြစ် ပါဝင်ပါတယ် —
> [docs/EDITIONS.my.md](docs/EDITIONS.my.md) ကို ကြည့်ပါ။ Price နှင့်
> production signing key မဆုံးဖြတ်ရသေးသောကြောင့် ဘာမှ
> မရောင်းသေးပါ။ Group C မှာ **declarative plugin
> system** (exporter template များ၊ faker locale များ၊ theme
> အရောင်များ — JSON manifest သက်သက်၊ code မ run ပါ) ပါဝင်ပါတယ်။
> Group B မှာ product website + WASM web demo (`website/`၊ GitHub
> Pages မှာ live ဖြစ်နေပါပြီ) ပါဝင်ပါတယ်။
> Group A မှာ **Oracle** dialect
> (pure-Go `go-ora`)၊ **read-replica routing** (read တွေကို link
> ထားတဲ့ replica ဆီ၊ write တွေကို primary ဆီ၊ badge + fallback
> notice နဲ့) နဲ့ **cross-database** read များ (SQLite ATTACH +
> federated in-memory join) ပါဝင်ပါတယ်။ v0.9.0 သည်
> stability, security & reliability release ဖြစ်ပါတယ် — schema
> snapshot / versioning၊ advanced query workspace၊ monitoring +
> health score၊ CI မှာ database version ၁၂ မျိုးစစ်တဲ့ compatibility
> matrix၊ security scanning (CodeQL, gosec, staticcheck,
> govulncheck, secret scan) နဲ့ release SBOM + `SHA256SUMS` တို့
> ပါဝင်ပါတယ်။ Studio မတိုင်ခင် Phase 10 မှာ
> passphrase ခံထားတဲ့ SSH key များ၊ inline FK hover preview၊
> Visual Query Builder၊ query-result diff နဲ့ read-only
> `dbqb redis` / `dbqb mongo` CLI command များ ပါဝင်ပါတယ်။ Studio မတိုင်ခင် Phase 9 မှာ
> **Explore** tab (global search, data quality, schema docs, SQL
> notebooks, formatter/linter, offline geo map, pgvector similarity,
> saved-query Git sync, Redis/MongoDB browsers, data files,
> performance dashboard, users/grants), SQL Server dialect, `dbqb`
> CLI, first-run onboarding, toolbar/sidebar ကို ရှင်းလင်းအောင်
> ပြန်စီထားမှု (အသုံးနည်းတဲ့ action တွေကို **More** အောက်မှာ ထားပါတယ်)
> နဲ့ code-splitting (quality batch ပြီးနောက် initial JS entry chunk 829 → 189 kB) တို့ ပါဝင်ပါတယ်။
> Design အပြည့်အစုံ: [SPEC.md](SPEC.md) · Roadmap: [TODO.md](TODO.md) ·
> Interactive UI preview: [ui-preview.html](ui-preview.html) ·
> အဆင့်ဆင့် အကူအညီ: [User Guide](docs/USER_GUIDE.md) /
> [အသုံးပြုသူ လမ်းညွှန်](docs/USER_GUIDE.my.md) ·
> Release history: [CHANGELOG.md](CHANGELOG.md)
>

> **ရိုးရှင်းသော UI:** sidebar တွင် အုပ်စု ၃ ခု / item ၁၀ ခုသာ ရှိသည် —
> Work (Home, Data, SQL, Designer), Engineering (Compare, Migrations,
> Performance, Backup), More (Tools, Settings)။ Connections, Projects,
> Query Builder, Data Engineering, Testing, Activity History တို့သည်
> **Tools** (နှင့် Ctrl K) ထဲတွင် ရှိသည်။ Screen တိုင်းတွင် အပြာ primary
> action တစ်ခုသာ ထင်ရှားပြီး ကျန်သည်များသည် **More** menu ထဲတွင်၊
> destructive action များသည် အနီရောင်ဖြင့် confirm အဆင့်နှင့်အတူ ရှိသည်။
> Feature ဘာမှ မဖြုတ်ထားပါ။


<img src="build/appicon.png" alt="Database Engineering Studio icon" width="128">

![Database Engineering Studio data grid](docs/images/grid.png)

*Sidebar connection များနဲ့ table များပါတဲ့ data grid — interactive UI
preview က screenshot ဖြစ်ပြီး sample data နဲ့ပါ၊ တကယ့် database မဟုတ်ပါ။
နောက်ထပ်: [SQL runner](docs/images/sql.png) ·
[Connections](docs/images/conn.png) · [Power tools](docs/images/power.png) ·
[Explore](docs/images/explore.png)။*

![Demo: cell ပြင်၊ pending change ကြည့်၊ generated SQL preview ကို confirm လုပ်](docs/images/demo-sql-preview.gif)

*Interactive UI preview က sample data နဲ့ demo GIF ပါ — safe editing:
pending change → generated SQL preview → confirm → transaction
(audit-log ရေးပြီး row-count မမှန်ရင် rollback လုပ်ပါတယ်)။*

![Demo: column အလိုက် masking rule နဲ့ before/after preview ပါတဲ့ anonymize copy](docs/images/demo-anonymize.gif)

*Interactive UI preview က sample data နဲ့ demo GIF ပါ — anonymize
copy: column အလိုက် rule များ၊ before/after preview၊ source value
တစ်ခုတည်းက fake တစ်ခုတည်းဆီ map ဖြစ်အောင် deterministic seed
သုံးထားပါတယ်။*

<a id="quick-start-5-minutes"></a>

## အမြန်စတင်ခြင်း (၅ မိနစ်)

1. **Download လုပ်ပါ** — သင့် OS အတွက် installer ကို
   [Releases](https://github.com/hidecard/db-quick-browser/releases) ကနေ
   ယူပါ ([Download](#download) ကို ကြည့်ပါ; build တွေက unsigned ပါ —
   ပထမဆုံး run တဲ့အခါ warning တွေကို အဲဒီမှာ ရှင်းပြထားပါတယ်)။
2. **ချိတ်ဆက်ပါ** — app ကို ဖွင့်ပါ, 3-step onboarding ကို လိုက်နာပြီး
   connection တစ်ခု ထည့်ပါ: SQLite အတွက် `.db` file ကို window ပေါ်
   drag လုပ်ပါ, သို့မဟုတ် `postgres://…` / `mysql://…` /
   `sqlserver://…` URL paste လုပ်ပါ, သို့မဟုတ် form ဖြည့်ပါ။
   Production database များအတွက် **Read-only** ကို အမှန်ခြစ်ပါ။
3. **ကြည့်ရှုပါ** — sidebar ထဲက table တစ်ခုကို click လုပ်ပါ; grid
   ထဲမှာ row တွေကို ရှာပါ, filter လုပ်ပါ, sort လုပ်ပြီး page လှန်ပါ။
4. **လုံခြုံစွာ ပြင်ပါ** — cell တစ်ခု ပြောင်းပါ, generated SQL preview
   ကို ပြန်ကြည့်ပါ, ပြီးရင် confirm လုပ်ပါ။ Preview မတိုင်ခင် ဘာမှ
   မရေးပါ။
5. **Query လုပ်ပါ** — နေရာတိုင်းကို ခုန်ဖို့ `Ctrl+K` နှိပ်ပါ, သို့မဟုတ်
   SQL runner ကို ဖွင့်ပြီး `Ctrl+Enter` နှိပ်ပါ။ simple 3-group sidebar က Overview / Connections / Projects /
   SQL Studio / Schema Designer / Migration / Data / Performance /
   Backup စသည်ဖြင့် အလုပ်အလိုက် အုပ်စုခွဲထားပါတယ်။

Walkthrough အပြည့်အစုံ: [User Guide](docs/USER_GUIDE.md) ·
[အသုံးပြုသူ လမ်းညွှန်](docs/USER_GUIDE.my.md)။

<a id="supported-databases--data-files"></a>

## ထောက်ပံ့ထားတဲ့ database နဲ့ data file များ

| Driver | Browse / query | Read-only အာမခံချက် | ရိုးသားစွာ ပြောရမယ့် ကန့်သတ်ချက်များ |
|---|---|---|---|
| **SQLite** | အပြည့်အစုံ: grid, SQL, editing, designer, backup/restore | `mode=ro` + `PRAGMA query_only=ON` (session layer) | File တစ်ခုတည်းသာ; alter တချို့ကို အကြောင်းပြချက်နဲ့ ငြင်းပါတယ် (ဥပမာ ရှိပြီးသား table ကို FK ထည့်တာ) |
| **MySQL / MariaDB** | အပြည့်အစုံ၊ SSH tunnel + TLS အပါအဝင် | pooled connection တိုင်းမှာ `SET SESSION TRANSACTION READ ONLY` | MariaDB 10.11 မှာ live စမ်းပြီးသား; Oracle MySQL ကို မစမ်းရသေးပါ |
| **PostgreSQL** | အပြည့်အစုံ၊ SSH tunnel, TLS, schema, Explore ထဲက PostGIS geo + pgvector အပါအဝင် | `default_transaction_read_only=on` | PostgreSQL 16.16 မှာ PostGIS + pgvector အပါအဝင် live စမ်းပြီးသား |
| **SQL Server** | SQL dialect မှတစ်ဆင့် grid, SQL, editing, designer (`[ident]` quoting, `@pN`, OFFSET/FETCH, `sys.*` introspection, default schema `dbo`), SSH tunnel | UI + backend layer များ၊ အပိုအနေနဲ့ best-effort `ApplicationIntent=ReadOnly` — **T-SQL မှာ session read-only switch မရှိပါ**၊ ဒါကြောင့် hard guarantee လိုရင် SELECT-only login သုံးပါ | CI မှာ SQL Server 2022 (service container) နဲ့ live စမ်းထားပါတယ်; backup/restore/EXPLAIN coverage က PG/MySQL ထက် နည်းပါတယ် |
| **Redis** | Explore ထဲက သီးသန့် browser: type/TTL ပါတဲ့ SCAN page များ၊ cap ထားတဲ့ string/hash/list/set/zset value များ၊ confirm လုပ်ပြီးမှ set/delete/TTL | read-only profile မှာ mutation ငြင်းပါတယ် + confirm + audit log | SQL session မရှိ၊ grid/SQL tab မရှိ၊ SSH tunnel မရှိ; TLS က mode `required` ဖြစ်မှသာ; Redis 7 မှာ live စမ်းပြီးသား |
| **MongoDB** | Explore ထဲက သီးသန့် browser: collection များ + estimated count များ၊ extended-JSON find (cap 200), confirm လုပ်ပြီးမှ insert/update/delete | Redis နဲ့ အတူတူပါပဲ | SQL session မရှိ၊ SSH tunnel မရှိ; TLS က `required` ဖြစ်မှသာ; authSource = database သို့မဟုတ် `admin`; MongoDB 8 မှာ live စမ်းပြီးသား |
| **Data file များ** (Parquet / CSV / JSON) | File ဖွင့်လိုက်ရင် temporary read-only SQLite profile ထဲ import လုပ်ပြီး grid + SQL ပုံမှန်အတိုင်း သုံးနိုင်ပါတယ် | Temporary profile က read-only ပါ | ဒါက import ပါ (cap 500,000 rows, truncation ကို အစီရင်ခံပါတယ်)၊ native DuckDB **မဟုတ်ပါ** — DuckDB ရဲ့ Go driver က CGO လိုပြီး ဒီ build က pure Go ပါ; temp file တွေကို OS cleanup အတွက် ထားခဲ့ပါတယ် |
| **Oracle** | SQL dialect မှတစ်ဆင့် grid, SQL, editing, designer (`"ident"` quoting, `:N` bind များ, OFFSET/FETCH, `ALL_*` introspection, owner = schema field သို့မဟုတ် login user, service name သို့မဟုတ် `sid:<SID>`), SSH tunnel | UI + backend layer များ၊ အပိုအနေနဲ့ pinned single connection ပေါ်မှာ `SET TRANSACTION READ ONLY` — Oracle မှာ session read-only switch မရှိပါ၊ ဒါကြောင့် SELECT-only user က hard guarantee အဖြစ် ဆက်ရှိနေပါတယ် | Pure-Go `go-ora`; TLS `required` = wallet directory နဲ့ TCPS, `preferred` က plain ချိတ်ပါတယ် (try-then-fallback မရှိပါ); EXPLAIN က `PLAN_TABLE` ကို ရေးပါတယ် (read-only မှာ ငြင်းပါတယ်); backup `DROP … IF EXISTS` က 23ai+ လိုပါတယ်; Oracle မှာ empty string က NULL ပါ; CI မှာ Oracle Free 23ai နဲ့ live စမ်းထားပါတယ် |
| DuckDB (native) | — | — | **Roadmap, ရွှေ့ဆိုင်းထားပါတယ်:** CGO လိုအပ်ပါတယ်; အထက်က file-query mode က အစားထိုးပါ |

<a id="features"></a>

## လုပ်ဆောင်ချက်များ

<a id="connect"></a>

### ချိတ်ဆက်ခြင်း (Connect)

- **Connection profile များ** — SQLite file များ (native picker သို့မဟုတ်
  `.db` file ကို window ပေါ် drag & drop), MySQL, PostgreSQL, SQL Server,
  Oracle, Redis နဲ့ MongoDB (host/port/database/user၊ driver အလိုက် default port
  3306/5432/1433/1521/6379/27017၊ PG/SQL Server schema / Oracle owner၊ TLS
  disable/preferred/required + custom CA)။ Form ကို **Basic / Advanced**
  ခွဲထားပါတယ် (TLS, schema, timeout နဲ့ SSH ကို Advanced အောက်မှာ
  ခေါက်ထားပါတယ်; Redis မှာ DB-index field၊ MongoDB မှာ သူ့ database
  ပြပါတယ်)။ မကြာသေးခင်က သုံးခဲ့တဲ့ connection တွေ အရင်ဆုံးစီထားပြီး
  နောက်ဆုံး session (profile/table/tab) ကို စတင်တဲ့အခါ ပြန်ဖွင့်ပေးပါတယ်
  — remote database တွေကို ဘယ်တော့မှ auto-connect မလုပ်ပါ၊ local
  SQLite ကိုတော့ လုပ်ပါတယ်။ Test Connection က server version,
  ကြာချိန်နဲ့ read-only အခြေအနေကို အစီရင်ခံပါတယ်။
- **Connection URL paste လုပ်ခြင်း** — `postgres://…` / `mysql://…` /
  `sqlserver://…` / `oracle://user:pass@host:1521/service`
  (`?sid=`, `?schema=OWNER`, `?wallet=`) က form ကို အလိုအလျောက် ဖြည့်ပေးပါတယ်; password ကို
  server ဘက်မှာ one-time draft token နောက်ကွယ်ကနေ ထုတ်ယူပြီး UI ဆီ
  ဘယ်တော့မှ ပြန်မပို့ပါ။ `prod` hostname ဆိုရင် read-only + အနီရောင်
  label ကို အလိုအလျောက် အကြံပြုပါတယ်။
- **Connection group နဲ့ tag များ** — profile တွေကို group ဖွဲ့ပါ
  (Local / Staging / Prod / custom)၊ group အလိုက် အရောင်နဲ့၊ sidebar ကို
  group အလိုက် filter လုပ်ပါ၊ profile ရဲ့ group ကို ပြင်ပြီး (suggestion
  များနဲ့) ရွှေ့ပါ။
- **Connections manager (Studio Phase 2)** — search + group +
  favourites filter (favourite တွေ အရင်စီပြီး dashboard မှာလည်း
  ပေါ်ပါတယ်)၊ favourite star (`app.db` ထဲ သိမ်းပါတယ်)၊
  **duplicate** (password ကို keyring ထဲမှာ reference အသစ်နဲ့
  copy လုပ်ပြီး ဘယ်တော့မှ မပြပါ)၊ နောက်ဆုံး **test** ရလဒ်ကို
  profile အလိုက် မှတ်ထားခြင်း (dashboard မှာ failed အရေအတွက်
  အမှန်ပြပါတယ်)၊ live **connection-pool status**
  (open/in-use/idle/waits; မချိတ်ထားရင် ရိုးသားစွာ n/a)၊
  **reconnect** ခလုတ်၊ card တိုင်းမှာ connect/query timeout
  ပြထားခြင်း (profile form ရဲ့ Advanced မှာ ပြင်ပါ)။
- **SSH tunnel** — MySQL/PostgreSQL/SQL Server/Oracle ကို bastion host မှတစ်ဆင့်
  (key file သို့မဟုတ် password auth၊ password က OS keyring ထဲမှာ)၊
  `~/.ssh/known_hosts` နဲ့ host-key verification (strict, သို့မဟုတ်
  accept-new TOFU; ပြောင်းသွားတဲ့ key ကို အမြဲ ငြင်းပါတယ်; Redis/MongoDB
  မှာ SSH tunnel မရှိဘူးလို့ form မှာ ပြောထားပါတယ်)။ TLS-required MySQL
  ကတောင် တကယ့် hostname နဲ့ verify လုပ်ပါတယ်။ **Passphrase
  ခံထားတဲ့ key တွေကို support လုပ်ပါတယ်** (v0.8.0) — encrypt
  လုပ်ထားတဲ့ key ကို ရွေးလိုက်ရင် SSH key passphrase field ပေါ်လာပြီး
  passphrase ကို OS keyring (သို့မဟုတ် encrypted-file fallback) ထဲမှာပဲ
  သိမ်းပါတယ်၊ ပြန်ပြမပေးဘဲ **Clear passphrase** နဲ့ ဖျက်လို့ရပါတယ်။
  Passphrase မပါတဲ့ key ဆိုရင် field အပို မပြပါ။
- **Read-replica routing** — primary profile တစ်ခုကို same-driver
  replica profile တွေနဲ့ link လုပ်ပါ (Advanced → Read replicas)။
  Grid, search, SELECT, EXPLAIN, global search နဲ့ export တွေက
  ပထမဆုံး ရောက်နိုင်တဲ့ replica ပေါ်မှာ run ပါတယ် (forced
  read-only, chain မလုပ်ပါ); write, DDL, import, restore နဲ့
  backup တွေက primary ပေါ်မှာပဲ အမြဲ run ပါတယ်။ `reads →
  <replica>` badge နဲ့ result pill တွေက query ဘယ်မှာ run သလဲ
  ပြပါတယ်; replica down ဖြစ်နေရင် read က primary ဆီ notice
  နဲ့အတူ fallback လုပ်ပါတယ် (SQL error တွေကို ဘယ်တော့မှ
  retry မလုပ်ပါ)။ Replication lag က operator ရဲ့ တာဝန်ပါ —
  replica က နောက်ကျနေနိုင်ပါတယ်။ `dbes` CLI က primary-only
  အဖြစ် ဆက်ရှိနေပါတယ်။
- **Password များ OS keyring ထဲမှာ** — Windows Credential Manager /
  macOS Keychain / Linux Secret Service၊ `app.db` ထဲမှာဖြစ်စေ plaintext
  အနေနဲ့ဖြစ်စေ ဘယ်တော့မှ မထားပါ
  ([Safety](#safety-read-only-means-read-only) ကို ကြည့်ပါ)။

<a id="browse--edit"></a>

### ကြည့်ရှုခြင်းနဲ့ ပြင်ဆင်ခြင်း (Browse & edit)

- **Database Explorer (Studio Phase 2)** — tree ပုံစံ:
  connection → database/schema → **Tables / Views / Functions /
  Procedures / Triggers** → column များ (type, PK/FK/NOT NULL
  badge)။ Routine နဲ့ column တွေက ချဲ့မှ lazy-load လုပ်ပြီး
  driver အလိုက် ရိုးသားတဲ့ subset ကို note နဲ့ ပြပါတယ်
  (PostgreSQL/MySQL/SQL Server/Oracle catalog; SQLite က trigger
  ပဲရှိတယ်လို့ ပြောထားပါတယ်)။ Object filter၊ pin/recent၊
  schema ကြီးရင် "show more" နဲ့ အကန့်အသတ်နဲ့ ပြခြင်း၊ context
  menu (right-click): open data, new query, ER diagram, compare,
  copy name, properties။ ညာဘက် **inspector** က connection
  (driver, environment, timeout, pool status, reconnect) နဲ့
  object properties (column/type, PK/FK, index, row estimate,
  driver catalog က ပြရင် size, မပြရင် n/a) ကို ပြပါတယ်။
- **Data grid** — structured pagination (`LIMIT pageSize+1` → hasMore)၊
  PK tie-breaker နဲ့ stable sort၊ quick search၊ typed cell များ
  (NULL ≠ empty, DECIMAL ကို string အနေနဲ့, BLOB က preview-only, JSON
  ကို detect လုပ်ပါတယ်)။ Identifier တွေကို whitelist + quote လုပ်ပြီး
  value တွေကို အမြဲ bound လုပ်ပါတယ်။
- **Filter builder** — column + operator (`=`, `!=`, `>`, `LIKE`,
  `IS NULL`, `IN`, `BETWEEN`, …) row များ၊ bound parameter များနဲ့
  structured ဖြစ်ပါတယ် (raw WHERE text ဘယ်တော့မှ မဟုတ်ပါ)။
- **Safe editing** — inline cell edit က **pending change** တွေကို
  စုဆောင်းပါတယ် (`Ctrl+Z` က pending ကို undo လုပ်ပါတယ်); **generated
  SQL preview** (bound parameter များ၊ secret ဆန်တဲ့ value တွေကို
  mask လုပ်ထားပါတယ်) ကို ပြန်ကြည့်ပြီး confirm မလုပ်မချင်း ဘာမှ
  မရေးပါ။ Insert/duplicate/delete ကလည်း preview အတူတူပဲ သုံးပါတယ်။
  Backend က structured change တွေကနေ plan ကို ပြန်ထုတ်ပါတယ် — UI က
  SQL text ကို ဘယ်တော့မှ execute မလုပ်ပါ — **transaction တစ်ခုတည်း**မှာ
  apply လုပ်ပြီး affected-row count ကို verify လုပ်ပါတယ်၊ မဟုတ်ရင်
  rollback လုပ်ပါတယ်။ PK မရှိတဲ့ table နဲ့ view တွေက grid ထဲမှာ
  read-only အဖြစ်ပဲ ရှိနေပြီး အကြောင်းပြချက်ကို ပြထားပါတယ်။ Apply
  လုပ်လိုက်တဲ့ change တိုင်း local **audit log** ထဲ ဝင်ပါတယ်။
- **JSON column editor** — tree edit (key ထည့်/ဖယ်၊ leaf ပြင်), error
  position ပါတဲ့ raw format/minify/validate, changed-paths diff;
  pending → preview → transaction လမ်းကြောင်း အတူတူကနေပဲ apply
  လုပ်ပါတယ်။
- **FK navigation + hover preview** — FK cell တွေက parent row ဆီ
  ခုန်သွားပါတယ်; "Referenced by" က live count နဲ့ child table တွေကို
  စာရင်းပြပါတယ်; back stack လည်း ပါပါတယ်။ FK cell ပေါ် hover လုပ်ရင်
  (သို့မဟုတ် focus ပေးရင်) grid မှာဖြစ်စေ row drawer မှာဖြစ်စေ cached
  single-row fetch တစ်ခုနဲ့ **parent-row popover** ကို inline ပြပေးပါတယ်
  — navigation မလိုပါ; `Esc` နဲ့ ပိတ်ပါတယ်။
- **Row detail drawer** — key-value view, JSON pretty-print, value /
  row ကို JSON အနေနဲ့ / row ကို INSERT အနေနဲ့ copy (dialect မှန်တဲ့
  escaping နဲ့)။
- **Column stats** — grid header ကနေ NULL %, distinct, min/max, max
  length (on-demand, cached)။
- **Column pin (freeze) + row bookmark များ** — table အလိုက် column
  တွေကို ဘယ်ဘက်မှာ pin လုပ်ပါ (persisted); PK နဲ့ row တွေကို
  bookmark လုပ်ပြီး Power tools → Bookmarks ကနေ ပြန်ခုန်ပါ။
- **Query result chart** — numeric result တွေပေါ်မှာ bar/line, X/Y
  picker များ၊ hand-rolled SVG, PNG/SVG download။

<a id="sql"></a>

### SQL

- **SQL Studio (Phase 3)** — CodeMirror 6 (driver အလိုက် dialect,
  table/column/function autocomplete, folding, `Ctrl+F`
  find & replace, `Ctrl+/` comment toggle), အားလုံး / ရွေးထားတာ /
  cursor အောက်က statement ကို run, dialect-safe multi-statement
  splitting, stop-on-error နဲ့ per-statement result များ၊
  **query cancellation**, tab အလိုက် timeout override (profile
  timeout နဲ့ ကန့်သတ်ထားပါတယ်), telemetry (ms, rows, kind),
  ပြင်ဆင်နိုင်တဲ့ result cap, ရှာဖွေနိုင်တဲ့ history, formatter +
  linter။
- **Multi-tab scratchpad, bound connection** — tab တစ်ခုချင်းစီက
  connection တစ်ခုတည်းနဲ့ ချိတ်ထားပါတယ် (chip မှာ နာမည် +
  READ-ONLY badge + environment ပြပြီး tab ပြောင်းရုံနဲ့ tab ရဲ့
  connection မပြောင်းပါ၊ execution က tab ရဲ့ bound connection
  ပေါ်မှာပဲ run ပါတယ်), auto-restore, search/pin ပါတဲ့ saved
  query များ, **Ctrl+K command palette**။
- **Bound parameter များ** — `:name` သို့မဟုတ် `?` placeholder
  ရေးပါ; run လုပ်ရင် တန်ဖိုးမေးပြီး (text/number/bool/date/NULL)
  **driver argument အဖြစ် bind** လုပ်ပါတယ် — SQL စာသားထဲ
  ဘယ်တော့မှ မထည့်ပါ၊ history/audit log ထဲလည်း မရေးပါ။
- **Transaction control များ** — tab အလိုက် Begin/Commit/Rollback,
  tab ရဲ့ bound connection မှာ pin ထားပြီး အခြေအနေကို မြင်ရအောင်
  ပြပါတယ် (profile, statement အရေအတွက်, စတင်ချိန်)၊ driver
  honesty matrix နဲ့အတူ (PostgreSQL/SQLite DDL transactional;
  MySQL/Oracle DDL implicit commit; SQL Server partial)။ Tab ပိတ်၊
  disconnect, reconnect လုပ်ရင် **rollback** လုပ်ပါတယ် — silent
  commit ဘယ်တော့မှ မလုပ်ပါ။ Read-only connection က write
  transaction စလို့ မရပါ (UI နဲ့ backend နှစ်ခုလုံးမှာ ငြင်းပါတယ်)။
  Begin/commit/rollback နဲ့ SQL-runner mutation တွေကို audit log
  ထဲ ရေးပါတယ် (placeholder ပဲ)။
- **Result grid** — column အလိုက် sort, row filter, pagination,
  column visibility, copy cell / copy row, chart, export။ Result
  က ဒီမှာ read-only ပါ; ပြင်ချင်ရင် Data Studio ရဲ့ structured
  preview → confirm → transaction လမ်းကြောင်းက သွားပါ။
- **Vim keybinding များ** — ရွေးချယ်နိုင်ပါတယ် (Settings), တကယ့်
  CodeMirror Vim extension (normal/insert/visual); `Ctrl+Enter` က
  run ဆက်လုပ်ပါတယ်။
- **EXPLAIN plan view** — cost bar, row estimate, actual time
  (ANALYZE, SELECT-only) ပါတဲ့ plan tree, amber seq/full-scan warning
  များ, raw toggle။ SQLite `EXPLAIN QUERY PLAN`, MySQL `FORMAT=JSON`
  (tabular fallback), PostgreSQL `FORMAT JSON`။
- **Index advisor** — EXPLAIN seq/full scan တွေက filter/join/order
  column တွေကနေ index တစ်ခု အကြံပြုပါတယ် (ရိုးသားတဲ့ qualitative
  benefit, တီထွင်ထားတဲ့ speedup မပါပါ); တစ်ချက်နှိပ်ရုံနဲ့ apply
  မလုပ်ခင် `CREATE INDEX` ကို preview ပြပါတယ်။ Table အလိုက်
  index များ: ရှိပြီးသား/duplicate/redundant-prefix, unindexed-FK
  အကြံပြုချက်များ, ရနိုင်တဲ့နေရာမှာ usage stats (PG
  `pg_stat_user_indexes`, MySQL performance_schema best-effort,
  SQLite က ရိုးသားစွာ n/a)။
- **Destructive-statement guard** — top-level `WHERE` မပါတဲ့
  `UPDATE`/`DELETE` က အနီရောင် warning ရပါတယ်; `DROP`/`TRUNCATE`/`ALTER`
  က table နာမည်ကို ရိုက်ထည့်ဖို့ လိုအပ်ပါတယ်။
- **AI SQL assistant (BYOK, opt-in)** — Ask AI ကို OpenAI-compatible
  endpoint မည်သည့်ဟာမဆို (local Ollama/LM Studio အပါအဝင်) မှတစ်ဆင့်
  သုံးနိုင်ပါတယ်။ Key က keyring ထဲမှာပဲ ရှိပါတယ်။ **Schema metadata +
  သင့်မေးခွန်းကိုပဲ ပို့ပါတယ် — row data ဘယ်တော့မှ မပို့ပါ။** SQL ကို
  preview ပြပြီး ဘယ်တော့မှ auto-run မလုပ်ပါ။
- **Code generation** — table မည်သည့်ဟာကမဆို Laravel Model
  (fillable/casts/relations), Go struct, TypeScript interface။
- **Visual Query Builder** (Builder tab, v0.8.0) — table တွေကို canvas
  ပေါ် ထည့်ပါ၊ column တွေ အမှန်ခြစ်ပါ၊ foreign key ကနေ join
  အကြံပြုပေးပါတယ် (INNER/LEFT/RIGHT/FULL/CROSS)၊ WHERE / GROUP BY /
  HAVING / ORDER BY / LIMIT ကို control တွေကနေ ဆောက်ပါ; generate
  လုပ်ထားတဲ့ SQL ကို dialect မှန်တဲ့ quoting နဲ့ live ပြပေးပါတယ်။
  **Run (read-only)**၊ SQL Runner မှာ ဖွင့်၊ copy လုပ်၊ သို့မဟုတ် query
  save လုပ်လို့ရပါတယ်။ SELECT တွေပဲ ဆောက်ပေးတာပါ — write တွေက
  safe-editing preview လမ်းကြောင်းကပဲ သွားရပါတယ်။
- **Query-result diff** (v0.8.0) — SELECT result နှစ်ခုကို key column
  တွေနဲ့ နှိုင်းယှဉ်ပါ: ထည့်ထားတာ (source မှာပဲ ရှိ)၊ ဖျက်ထားတာ
  (target မှာပဲ ရှိ)၊ ပြောင်းထားတဲ့ cell တွေကို target → source
  ပြပေးပြီး CSV/JSON export ပါပါတယ်။ ဝင်ပေါက်များ: Power, Explore နဲ့
  SQL Runner (**Diff results**)။ နှိုင်းယှဉ်မှုသက်သက်ပါ — ဘယ်တော့မှ
  မရေးပါ (ပြောင်းလဲမှု apply လုပ်ဖို့ Power tools က data diff + sync
  ကို သုံးပါ)။
- **Advanced query workspace** (SQL Runner, v0.9.0) — run တိုင်းက
  ကိုယ်ပိုင် **result tab** နဲ့ ကျန်ပါတယ် (အချိန်၊ ကြာချိန်၊ row အရေအတွက်;
  ပိတ်လို့/နောက်ဆုံးတစ်ခုပဲ ထားလို့ရပြီး query tab တစ်ခုမှာ ၁၀ ခုအထိ)
  ဒါကြောင့် ပြန် run စရာမလိုဘဲ နှိုင်းယှဉ်လို့ရပါတယ်။ **Preset** တွေက
  saved query တွေအပေါ်မှာ bookmark (အပေါ်ဆုံးမှာ pin), tag filter နဲ့
  template (ကိုယ်ပိုင်ရော built-in ပါ) ထပ်ထည့်ပေးပါတယ်။
  **Parameterized preset**: SQL ထဲမှာ `:name` ရေးထားရင် app က တန်ဖိုးတွေ
  မေးပါတယ် (text/number/bool/date)၊ **driver parameter အဖြစ် bind**
  လုပ်ပါတယ် (ဘယ်တော့မှ interpolate မလုပ်ပါ; escaped-literal
  rendering က review/insert အတွက်ပဲ ရပါတယ်) — ပုံမှန်
  classifier/read-only guard ကနေပဲ သွားပြီး မေးထားတဲ့ တန်ဖိုးတွေကို
  ဘယ်တော့မှ မသိမ်းပါ။ **Plan compare** က plain EXPLAIN နှစ်ခု
  (ANALYZE ဘယ်တော့မှ မဟုတ်) ကို ဘေးချင်းယှဉ်ပြပြီး only-in-A /
  only-in-B / changed node တွေနဲ့ root-cost ကွာခြားချက်ကို highlight
  လုပ်ပါတယ်။ **Execution timeline** က local history ကြာချိန်တွေကို
  chart ပြပါတယ် (avg/p95/max, error မှတ်သား)၊ run တစ်ခုကို click
  လုပ်ရင် SQL ကို editor ထဲ ထည့်ပေးပါတယ်။

<a id="import--export"></a>

### Import / export

- **Import wizard (CSV / Excel / JSON)** — delimiter/BOM sniffing,
  header detection, type inference, preview, ရှိပြီးသား သို့မဟုတ် table
  အသစ်ထဲ column mapping, Excel sheet picker, JSON array/NDJSON
  (nested → JSON text, `null` က NULL အဖြစ် ကျန်ပါတယ်), skip/abort
  mode များ, progress + cancel, per-row error report, transactional
  rollback။
- **Export** — streaming CSV / Excel `.xlsx` (typed cell များ, bold
  frozen header) / JSON array / NDJSON / SQL INSERT (page, filtered,
  သို့မဟုတ် SELECT result) ကို progress + cancel နဲ့ spreadsheet
  formula-injection escaping ပါပြီး ထုတ်ပါတယ်။ Cancel လုပ်ရင် partial
  file တွေကို ဖယ်ရှားပါတယ်။
- **Scheduled export** — hourly/daily/weekly schedule များ (table သို့မဟုတ်
  query, CSV/JSON/XLSX/SQL dump, folder, `{table}_{date}_{time}`
  filename များ), run-now, last-run status + run history။ **App
  ဖွင့်ထားစဉ်ပဲ run ပါတယ်** — ပိတ်ထားရင် background daemon မရှိပါ;
  လွတ်သွားတဲ့ run က နောက်တစ်ခါ launch လုပ်တဲ့အခါ တစ်ကြိမ် fire
  လုပ်ပါတယ်။ Password တွေက keyring ထဲမှာပဲ ရှိပါတယ်။

<a id="backup--restore"></a>

### Backup / restore

- **Backup / dump** — SQLite consistent copy (`VACUUM INTO`), MySQL
  `SHOW CREATE TABLE` + data, PostgreSQL ပြန်တည်ဆောက်ထားတဲ့ DDL + data
  + FK များ; streaming, progress + cancel, timestamp ပါတဲ့ filename။
- **Backup & Restore studio (Phase 11)** — manifest sidecar များ
  (table များ, row count များ, SHA-256) ပါတဲ့ catalogue/history,
  full + table တစ်ခုတည်း backup, gzip compression, AES-256-GCM
  passphrase encryption (Argon2id; passphrase ကို ဘယ်တော့မှ မသိမ်းပါ,
  ဒါကြောင့် scheduled job တွေက encrypt မလုပ်နိုင်ပါ), checksum +
  integrity verification နဲ့ scratch SQLite database ထဲ restore test
  (server dump များအတွက် checksum + parse သာ, restore test ကို
  not-run လို့ အမှန်အတိုင်း ပြပါတယ်), manifest comparison, restore
  preview, SQLite file အသစ်ထဲ restore, retention policy (အသစ်ဆုံး N
  ခု သို့မဟုတ် D ရက်) ပါတဲ့ scheduled backup job များ (app ဖွင့်ထားစဉ်
  သာ)။ Verification အောင်မြင်မှသာ backup ကို **verified** လို့
  တံဆိပ်ကပ်ပါတယ်။
- **Restore** — အရင် preview (statement count, table များ, destructive
  statement တွေကို highlight လုပ်ထားပါတယ်), confirm လုပ်ဖို့ target
  profile နာမည်ကို ရိုက်ထည့်ပါ (prod label တပ်ထားတဲ့ target အတွက်
  အပို confirmation; read-only ကို ငြင်းပါတယ်)။ App dump များ,
  mysqldump (`DELIMITER` အပါအဝင်), pg_dump plain (`COPY … FROM stdin`
  အပါအဝင်), SQLite `.dump` / database file။ Progress + cancel,
  stop-on-error report, audit log။ MySQL DDL က implicitly commit
  လုပ်တာမို့ မအောင်မြင်တဲ့ MySQL restore က တစ်စိတ်တစ်ပိုင်း apply
  ဖြစ်သွားနိုင်ပါတယ် — report မှာ ဘယ်လောက်အထိ ရောက်သွားလဲဆိုတာ
  အတိအကျ ပြောထားပါတယ်။

### Projects (Phase 12)

- **Project folder များ** — git-friendly workspace (`project.json`,
  `database/{schema,migrations,seeds}`, `queries/`, `diagrams/`,
  `pipelines/`, `tests/`)။ Environment profile များ
  (dev/staging/prod) က saved connection တွေကို **reference အနေနဲ့သာ**
  map လုပ်ပါတယ်; `project.json` ထဲက secret ပုံစံ field တွေကို
  ငြင်းပါတယ်, password တွေက keyring ထဲမှာပဲ ရှိပါတယ်။
  Create/open, schema snapshot / migration / saved query / ERD
  diagram တွေကို layout ထဲ export, read-only git status (branch,
  dirty file များ, ahead/behind, နောက်ဆုံး commit — အလိုအလျောက်
  commit မလုပ်ပါ), dashboard ပေါ်က recent project များ။

<a id="design--compare"></a>

### Data Engineering (Phase 9) နှင့် Testing Studio (Phase 10)

- **Pipeline များ** — သိမ်းထားနိုင်သော source → target အဓိပ္ပာယ်ဖွင့်ဆိုချက်များ။
  Source သည် connection table သို့မဟုတ် CSV / JSON / Parquet / SQL-dump file
  (INSERT row များကို data အဖြစ်သာ ဖတ်သည်၊ ဘယ်တော့မှ execute မလုပ်ပါ)။
  Target သည် connection table သို့မဟုတ် CSV/JSON file ဖြစ်သည်။ Column mapping၊
  Data Studio transform chain များ (`trim | title`, `date:iso` စသည်)၊ target type
  နှင့် dialect type-mapping table၊ data cleaning (trim၊ whitespace စုစည်းခြင်း၊
  NULL ဖြည့်ခြင်း၊ duplicate ဖယ်ခြင်း)၊ validation rule များ (required, unique,
  regex, range, length, enum, type) နှင့် skip-or-fail ရွေးချယ်မှု၊ ထို့နောက်
  confirm မတိုင်မီ **dry-run preview** (sample row၊ scanned/valid/invalid/duplicate
  အရေအတွက်၊ row အလိုက် error၊ parameterised INSERT preview) ပါဝင်သည်။
  Run များသည် **transaction batch** များဖြင့် progress၊ batch ကြား pause နှင့်
  cancel ပါဝင်ပြီး execution history တွင် batch အလိုက် error report ရှိသည်။
  Failed batch ကို **ကိုယ်တိုင် retry** လုပ်နိုင်သည် (write များကို auto-retry
  ဘယ်တော့မှ မလုပ်ပါ)။ Read-only target ကို ငြင်းပယ်ပြီး run/retry များကို
  audit log တွင် မှတ်တမ်းတင်သည်။ Pipeline များကို app.db နှင့် project
  `pipelines/*.json` အဖြစ် သိမ်း/ထုတ်/သွင်း နိုင်သည်။
- **Testing Studio** — သိမ်းထားနိုင်သော test suite များ။ Schema validation
  (table/column/type/PK)၊ constraint/FK orphan စစ်ဆေးမှု၊ duplicate ရှာဖွေမှု၊
  NULL validation၊ data-integrity စစ်ဆေးမှု (row-count အပိုင်းအခြား + FK)၊
  **custom SQL assertion** (read-only SELECT တစ်ခုတည်းသာ — အခြားအရာကို
  classifier က ငြင်းပယ်ပြီး ဘယ်တော့မှ execute မလုပ်ပါ) နှင့် **migration test**
  (up/down ကို scratch in-memory SQLite တွင်သာ စမ်းသည်၊ သင့် connection တွင်
  မစမ်းပါ) ပါဝင်သည်။ Seed/test data profile များသည် deterministic fake-data
  generator (မြန်မာအမည်များ) ကို preview + confirm insert ဖြင့် သုံးသည်။
  Run report တွင် pass/fail/skip/error၊ ကြာချိန်နှင့် အသေးစိတ်ပါပြီး HTML/JSON
  ထုတ်နိုင်သည်။ Suite များကို app.db သို့မဟုတ် project `tests/*.json` တွင်
  သိမ်းပြီး CI တွင် `dbes test run --suite tests/suite.json` ဖြင့် run နိုင်သည်။

### Design / compare

- **Table designer / DDL editor** — table များ ဖန်တီးပါ (dialect အလိုက်
  type များ, length/precision, nullable, literal default များ,
  PK/autoincrement, unique, FK များ); column add/drop/rename, table
  rename, index add/drop, FK add။ Structured backend သက်သက်ပါ
  (frontend က raw DDL ဘယ်တော့မှ မပေးပါ), apply မလုပ်ခင် SQL preview,
  drop တွေအတွက် typed confirm, read-only ကို ငြင်းပါတယ်,
  audit-logged; မထောက်ပံ့တဲ့ alter များ (ဥပမာ ရှိပြီးသား SQLite
  table ကို FK ထည့်တာ) ကို အကြောင်းပြချက်နဲ့ ငြင်းပါတယ်။
- **ERD view + export** — FK graph (SVG, pinch အပါအဝင် pan/zoom,
  search highlight, table ကို click လုပ်ရင် ဖွင့်ပါတယ်) ကို **PNG /
  SVG export** နဲ့ **Copy SVG** ပါပြီး; export background က လက်ရှိ
  theme အတိုင်း လိုက်ပါတယ်။
- **Schema compare** — connection နှစ်ခုကို diff လုပ်ပါ
  (table/column/index/FK များ) migration-SQL preview သက်သက်နဲ့ပါ။
- **Migration generator** — schema compare ကနေ **plain SQL**,
  **Laravel migration** (PHP up/down), **Goose** သို့မဟုတ်
  **golang-migrate** up/down file များ ထုတ်ပါ။ Preview + save;
  ဘယ်တော့မှ auto-apply မလုပ်ပါ။ Down migration တွေက best-effort
  ဖြစ်ပြီး reversal မလုံခြုံတဲ့နေရာမှာ TODO comment များ ပါပါတယ်
  (drop/type change တွေက compare မှာလိုပဲ up ထဲမှာ comment အဖြစ်
  ကျန်ပါတယ်)။
- **Schema snapshot / versioning** (Compare tab, v0.9.0) — profile
  တစ်ခုရဲ့ schema ကို အမည်၊ အချိန်တံဆိပ်နဲ့ canonical schema ရဲ့
  SHA-256 hash ပါတဲ့ snapshot အဖြစ် app.db ထဲမှာ သိမ်းပါ (metadata
  သက်သက်ပါ၊ row data ဘယ်တော့မှ မပါ; read-only session တွေလည်း
  capture လုပ်လို့ရပြီး profile တစ်ခုမှာ နောက်ဆုံး ၁၀၀ ခု ထားပါတယ်)။
  History timeline က schema မပြောင်းတဲ့ capture တွေကို မှတ်သားပြပါတယ်။
  Snapshot နှစ်ခု (A = လိုချင်တဲ့ schema, B = ပြောင်းရမယ့် target) ကို
  ရွေးပြီး live schema compare နဲ့ engine အတူတူ **diff** လုပ်လို့၊
  သို့မဟုတ် ကြားမှာ **migration preview** (plain SQL / Laravel /
  Goose / golang-migrate, ဘယ်တော့မှ auto-apply မလုပ်) ထုတ်လို့
  ရပါတယ် — နှစ်ခုလုံး offline အလုပ်လုပ်ပါတယ်။ Snapshot တွေကို
  **JSON အဖြစ် export/import** (file သို့မဟုတ် paste) လုပ်လို့ရပြီး
  import လုပ်တဲ့အခါ hash ကို ပြန်တွက်တာကြောင့် ပြင်ထားတဲ့ file ကို
  မယုံဘဲ မှတ်သားပြပါတယ်။

<a id="power-tools"></a>

### Power tools

- **Data diff + sync** — connection နှစ်ခုကြားက table အတူတူရဲ့ PK-based
  row diff (added/removed/changed ကို column အလိုက် old → new နဲ့,
  summary count များ, change-type filter, diff CSV export)။ တစ်ဖက်စီ
  row 50,000 အထိ scan လုပ်ပြီး truncation ကို ရိုးသားစွာ
  အစီရင်ခံပါတယ်။ ရွေးချယ်နိုင်တဲ့ **sync SQL** (INSERT/UPDATE/DELETE) ကို
  server ဘက်မှာ ထုတ်ပြီး preview ပြကာ one-time preview token +
  confirm မှတစ်ဆင့်ပဲ apply လုပ်ပါတယ်၊ transaction တစ်ခုတည်းမှာ,
  audit-logged; read-only target တွေကို ငြင်းပါတယ်။
- **Anonymize copy** — column အလိုက် masking rule များနဲ့ table တစ်ခုကို
  အခြား connection ဆီ copy လုပ်ပါ (name/email/phone/address →
  လက်တွေ့ကျတဲ့ မြန်မာအခြေပြု fake များ, hash, null, keep), before/after
  preview, source value အတူတူက fake အတူတူဆီပဲ အမြဲ map ဖြစ်အောင်
  deterministic seed (FK consistency), progress + cancel, read-only
  target ကို ငြင်းပါတယ်, audit log။
- **Fake data generator** — seeded test row များ (1–100,000):
  မြန်မာအမည်များ/မြို့များ, `09…` ဖုန်းများ, email, money, date များ,
  UUID, ရှိပြီးသား value တွေက enum; FK column တွေက တကယ့် parent key
  တွေကို sample လုပ်ပါတယ်; preview, transaction တစ်ခုတည်း, progress
  + cancel။
- **History analytics** — အများဆုံး run ထားတဲ့နဲ့ အနှေးဆုံး query များ,
  runs-per-day chart, connection အလိုက် stats, history ရှင်းလင်းခြင်း။
  Local သက်သက်ပါ, telemetry မရှိပါ။
- **Theme များ** — System / Dark / Light / **Dracula** / **Nord** /
  **Solarized Dark** / **Solarized Light**; editor, grid နဲ့ ERD က
  theme token တွေအတိုင်း လိုက်ပါတယ်; ရွေးချယ်မှုက persist ဖြစ်ပါတယ်။
- **Update check** — တစ်နေ့ကို အများဆုံး တစ်ကြိမ် (Settings မှာ ပိတ်ပါ)
  အပြင် Settings → About မှာ manual check။ Unauthenticated GitHub
  Releases request တစ်ခုတည်း, telemetry မရှိ, download link ပါတဲ့
  dismissible banner, ဘယ်တော့မှ auto-download/install မလုပ်ပါ။
- **Responsive + accessible** — ~390px window အထိ သုံးနိုင်ပါတယ်
  (sidebar drawer, full-screen modal sheet များ, priority status bar),
  focus-visible outline များ, modal focus trap, grid arrow-key
  navigation, aria label များ, reduced-motion support, toast များ။
- **Onboarding + declutter** — first-run 3-step guide (Connect →
  Browse → Query/Explore, dismissible, `Ctrl+K` ကနေ ပြန်ဖွင့်နိုင်ပါတယ်);
  grid toolbar က နေ့စဉ်သုံး action တွေကို မြင်သာအောင် ထားပြီး ကျန်တာ
  (code gen, index များ, designer, import, fake data, backup/restore,
  quality) ကို **More** menu အောက်ကို ရွှေ့ထားပါတယ်; ထပ်နေတဲ့ sidebar
  action တွေ ဖယ်ရှားထားပါတယ်; Appearance / Query & safety / Updates /
  Editor section များနဲ့ **Settings search**။ Explore, Power, ERD,
  Compare နဲ့ heavy modal တွေက on demand load လုပ်ပါတယ် (initial JS
  entry chunk 189 kB)။
- **Browser mock** — Wails အပြင်မှာ (`npm run dev`) UI က design preview
  အတွက် in-memory sample data နဲ့ run ပါတယ်။

### Plugins (declarative၊ code မရှိ)

- **JSON-manifest plugin များ** ကို `app.db` ဘေးရှိ `plugins/`
  ထဲမှာ ထားပြီး Settings → Plugins မှာ စီမံသည် (folder/.zip မှ
  install၊ enable/disable၊ remove၊ open folder; မမှန်သော manifest
  များကို error နှင့်အတူ ပြသည်)။ အမျိုးအစား သုံးမျိုး —
  **exporter** (`{{col:name}}` / `{{#each}}` placeholder ပါသော
  header/row/footer template များ၊ တန်ဖိုးများကို format အလိုက်
  escape လုပ်သည် — XML/HTML/Markdown/SQL/JSON variant များ)၊
  **faker** (locale စကားလုံးစာရင်းများ + bounded pattern DSL၊
  regex မရှိ)၊ **theme** (dark/light base အပေါ် allowlist ထဲက
  အရောင် token များ)။ Disable လုပ်ထားသော plugin များသည် export
  menu၊ fake-data locale များနှင့် theme picker မှ ပျောက်သွားသည်။
- **လုံခြုံရေး နယ်နိမိတ်** — code execution မရှိ၊ network မရှိ၊
  manifest မှလွဲ၍ ဖိုင် ဖတ်ခွင့်မရှိ၊ အရွယ်အစား ကန့်သတ်ချက်များ၊
  မသိသော field/placeholder ပယ်ချခြင်း၊ install တွင် zip-slip/
  symlink ကာကွယ်မှု၊ `manifest.json` ကိုသာ ကူးယူခြင်း။ Format
  အပြည့်အစုံ + နယ်နိမိတ် — [docs/PLUGINS.my.md](docs/PLUGINS.my.md) /
  [English](docs/PLUGINS.md); နမူနာများ (XML + Markdown exporter၊
  Thai faker၊ Midnight Teal theme) ကို
  [examples/plugins/](examples/plugins/) တွင် ထားသည်။

<a id="explore"></a>

### Explore

Tab တစ်ခု, section 14 ခု, တစ်ခုစီမှာ connect-first empty state,
confirm-gated mutation များ, read-only disabling နဲ့ နောက်တစ်ဆင့်ပါ
plain-language backend message များ ပါပါတယ်:

- **Global search** (`Ctrl+Shift+F`) — table တိုင်းမှာ text value တစ်ခု
  ရှာပါ (view တွေကို ကျော်ပါတယ်; cap 200 table / 50 column / 500 hit,
  cancellable, 60s timeout); hit ကို click လုပ်ရင် table ကို
  ဖွင့်ပါတယ်။
- **Data quality** — table အလိုက် NULL/empty %, duplicate group များ,
  orphan-FK count များ, email/phone pattern sample; JSON/CSV export။
- **Schema docs** — တစ်ချက်နှိပ်ရုံနဲ့ Markdown သို့မဟုတ်
  self-contained HTML documentation (table များ, column များ, index
  များ, FK များ, embedded ERD SVG)။
- **SQL notebook** — markdown + SQL cell များပါတဲ့ `.dbqnb` file များ;
  ချိတ်ထားတဲ့ profile နဲ့ cell တွေကို run ပါ, HTML export လုပ်ပါ။
  မသိမ်းရသေးတဲ့ draft တွေက ဒီ machine မှာ auto-save ဖြစ်ပြီး
  ပြန်ဖွင့်တဲ့အခါ restore ဖြစ်ပါတယ် (file အဖြစ် မသိမ်းမချင်း unsaved
  လို့ မှတ်ထားပါတယ်), close-window warning နဲ့ပါ။
- **Format & lint** — SQL formatter (keyword casing, clause layout;
  SQL runner ထဲမှာ Format button လည်း ပါပါတယ်) + linter (rule 7 ခု)။
- **Geo map** — WKT/EWKT/GeoJSON geometry (PostGIS `ST_AsText`
  အပါအဝင်) ကို offline SVG map ပေါ်မှာ ဆွဲပြပါတယ် — map tile မရှိ,
  network မရှိ။
- **Vector similarity** — pgvector ပုံစံ nearest neighbour များ
  (cap 5,000-row scan ပေါ်မှာ Go ဖြင့် cosine/L2 တွက်ပါတယ်) ကို query
  vector သို့မဟုတ် reference row ကနေ ရှာပါ။
- **Saved-query Git sync** — saved query တွေကို Git repo ထဲမှာ `.sql`
  file များအဖြစ် ထားပါ: status, init, pull `--ff-only`, push
  (ဘယ်တော့မှ forced မလုပ်ပါ), import က နာမည်ဖြင့် upsert လုပ်ပါတယ်။
- **Redis / MongoDB browser များ** နဲ့ **data file များ**
  (Parquet/CSV/JSON) — scope နဲ့ ကန့်သတ်ချက်များအတွက်
  [driver table](#supported-databases--data-files) ကို ကြည့်ပါ။
- **Performance, monitoring & health** (Explore → Performance) —
  database/table size များ, connection များ, uptime, cache, slow
  query များနဲ့ **လက်ရှိပြေးနေသော query များ** ကို long-query
  warning threshold (default 30s; Settings → Monitoring သို့မဟုတ်
  dashboard မှာတင် ပြင်နိုင်; read-only — query ကို ဘယ်တော့မှ
  kill မလုပ်ပါ) နဲ့ ပြပါတယ်။ ဒီ app ရဲ့ connection-pool status,
  server connection limit (ပြပေးတဲ့နေရာမှာ) နဲ့ best-effort
  deadlock counter (မပြနိုင်ရင် ရိုးသားစွာ n/a) ပါပါတယ်။
  **Size history**: database/table size snapshot တွေကို app.db မှာ
  dashboard ကြည့်ချိန် (၁၀ မိနစ်တစ်ခါအများဆုံး) နဲ့ schedule
  (Settings → Monitoring, default နေ့စဉ်, app ဖွင့်ထားစဉ်
  connected session များအတွက် — remote profile ကို snapshot
  အတွက် အလိုအလျောက် connect မလုပ်ပါ) အတိုင်း သိမ်းပြီး
  database နဲ့ table အလိုက် growth chart ပြပါတယ်။
  **Health score**: connection / index / data quality (orphan FK
  row များ) / slow query / size growth — တစ်ခုချင်းစီကို တကယ့်
  တိုင်းတာမှုတွေကပဲ score ပေးပြီး evidence နဲ့ formula အတိအကျ
  ပြထားပါတယ်; တိုင်းမရတဲ့ category က n/a ဖြစ်ပြီး overall
  mean ထဲ မပါပါ၊ ဘယ်တော့မှ မှန်းမပြောပါ။
- **Users & grants** — read-only viewer (PG role များ + grant summary,
  MySQL user များ + `SHOW GRANTS`, SQL Server principal/permission များ,
  Oracle user များ + table privilege များ; SQLite က ရိုးသားစွာ n/a)။
- **Cross-database** — SQLite session တစ်ခုကို SQLite file အပိုတွေ
  attach လုပ်ပါ (အမြဲ read-only) ပြီး schema-qualified နာမည်တွေနဲ့
  (`aux.users`) browse/query လုပ်ပါ၊ အပိုအနေနဲ့ **federated join**:
  profile နှစ်ခုက table သို့မဟုတ် SELECT ကို key column တွေပေါ်မှာ
  memory ထဲ hash-join လုပ်ပါတယ် (inner/left, NULL key တွေ ဘယ်တော့မှ
  မmatch ပါ, per-side cap default 10,000 / max 50,000 — cap ကျော်တဲ့
  side က error ပါ၊ partial join ဘယ်တော့မှ မဟုတ်ပါ; progress +
  cancel; CSV/JSON export)။ ဒီနေရာက အရာအားလုံး read-only ပါ;
  federated side တွေကို profile တစ်ခုစီရဲ့ primary ကနေ fetch
  လုပ်ပါတယ်။

### Edition များ — Community (အခမဲ့) နှင့် Professional

v1.0.0 အထိ အရာအားလုံးသည် **Community edition — အခမဲ့၊ MIT licence
ဖြင့် အမြဲတမ်း** ဖြစ်ပါတယ်။ Licence မလိုပါ၊ ရှိပြီးသား feature
တစ်ခုကိုမှ gate မလုပ်ထားပါ။ ပထမဆုံး **Professional** feature က
**Audit Export & Compliance** (Activity History > Compliance Export)
ဖြစ်ပါတယ် — audit log ကို hash-chain ချိတ်ထားပြီး (entry တစ်ခုစီက
ရှေ့ entry နဲ့ ချိတ်ဆက်ထားပါတယ်) Professional licence ရှိရင်
hash-chain verification၊ filter ဖြင့် compliance export (HTML report
+ CSV + JSON + file အလိုက် hash ပါတဲ့ manifest၊ secret များကို
အမြဲ redact လုပ်ပြီး SQL literal များကို ရွေးချယ် redact လုပ်နိုင်)၊
retention ပါတဲ့ daily/weekly scheduled evidence export များနှင့်
`dbes audit export|verify` တို့ကို သုံးနိုင်ပါတယ်။ Status နှင့်
preview count များက licence မလိုဘဲ ကြည့်နိုင်ပြီး audit log ကိုယ်တိုင်
ကလည်း licence မရှိဘဲ အပြည့်အဝ ဖတ်နိုင်ပါတယ်။ Professional code က
[`pro/`](pro/README.md) ထဲမှာ source-available commercial licence
(MIT မဟုတ်) ဖြင့် ရှိပြီး licence verification က လုံးဝ offline
ဖြစ်ပါတယ် (Settings > Edition & Licence)။
[docs/EDITIONS.my.md](docs/EDITIONS.my.md) ကို ကြည့်ပါ — price နှင့်
production signing key မဆုံးဖြတ်ရသေးသောကြောင့် ယနေ့ ဘာမှ
မရောင်းသေးပါ။

<a id="command-line-companion-dbes"></a>

## Command-line companion (`dbes`)

`dbes` က desktop app ရဲ့ သိမ်းထားတဲ့ profile များ (OS config directory
ထဲက `app.db`; `--data-dir DIR` သို့မဟုတ် `$DBQB_DATA_DIR` ဖြင့် override
လုပ်ပါ), password များ (OS keyring / encrypted fallback အတူတူ,
ဘယ်တော့မှ print မလုပ်ပါ), SSH tunnel များနဲ့ safety guard များကို
မျှဝေသုံးတဲ့ pure-Go CLI ပါ။ CI က desktop app ဘေးမှာ build လုပ်ပါတယ်
(artifact အတူတူထဲမှာ `dbes_<version>_<os>`, deprecated
`dbqb_<version>_<os>` alias binary ကိုလည်း တစ်ခု release cycle
အတွက် တွဲထည့်ပေးပါတယ်); source ကနေ:
`go build -trimpath -ldflags="-s -w" -o dbes ./cmd/dbes`
(alias: `-o dbqb ./cmd/dbqb`)။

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
# Studio command များ (Phase 13, --json အားလုံးပါ; dbqb = deprecated alias):
dbes connection list --json
dbes schema inspect --profile shop --json
dbes schema diff --profile-a staging --profile-b prod --fail-on-diff
dbes migration generate --source staging --target prod --name add_users --out database/migrations
dbes migration validate --dir database/migrations --json
dbes backup create --profile shop --out backups/shop.db.gz.enc --compress --passphrase-env BACKUP_PASSPHRASE
dbes backup verify --file backups/shop.db.gz.enc --passphrase-env BACKUP_PASSPHRASE --restore-test --json
dbes test run --profile shop --file tests.json --json
```

အပြည့်အစုံ reference + CI ဥပမာများ: [docs/CLI.md](docs/CLI.md)
(English) · [docs/CLI.my.md](docs/CLI.my.md) (မြန်မာ)။ Professional
 audit verb များ — `dbes audit verify [--json]` နှင့်
`dbes audit export --out DIR [--from DATE] [--to DATE]
[--profile NAME] [--actor USER] [--kind KIND] [--redact-literals]
[--json]` — နှစ်ခုလုံးက `audit-export` အခွင့်အရေးပါတဲ့
Professional licence (`app.db` ဘေးက `license.json` သို့မဟုတ်
`$DBES_LICENSE_FILE`) လိုပါတယ်။ မရှိလျှင် exit `3` ဖြင့် ငြင်းပြီး
log ကို လုံးဝ မထိပါ။

`--profile` က numeric id သို့မဟုတ် profile နာမည်ကို ယူပါတယ်။ `query` က
statement အများအပြားကို လက်ခံပါတယ် (argument သို့မဟုတ် `--file`);
တစ်ခုမှ မပြေးခင် အားလုံးကို guard-check လုပ်ပါတယ် — read-only profile
တွေက mutation တွေကို ငြင်းပြီး destructive statement များ
(`DROP`/`TRUNCATE`/`ALTER`, `WHERE` မပါတဲ့ `UPDATE`/`DELETE`) က `--yes`
လိုအပ်ပါတယ်။ `export` က row တွေကို stream လုပ်ပါတယ်
(CSV/JSON/NDJSON/SQL/XLSX, `--limit` မရှိရင် cap မရှိ); `diff` က default
အနေနဲ့ တစ်ဖက်စီ row 50,000 အထိပဲ scan လုပ်ပြီး truncation ကို
အစီရင်ခံပါတယ်။ Redis/MongoDB profile တွေက SQL command တွေကို
ရှင်းလင်းတဲ့ message နဲ့ ငြင်းပြီး အစား read-only verb တွေ ရပါတယ်
(v0.8.0): `dbes redis get|scan|export` (`--pattern`၊ scan အတွက်
`--limit` default 100/အများဆုံး 10000; value တွေကို 64 KiB / entry
200 မှာ cap လုပ်ပြီး truncation ကို ဖော်ပြပါတယ်; export က JSON ပါ)
နဲ့ `dbes mongo find|export` (`--collection`၊ `--filter` extended
JSON၊ `--limit` find default 50/အများဆုံး 200, export default
1000/အများဆုံး 10000, JSON/NDJSON)။ Set/delete/insert/update verb ကို
တမင် မထည့်ထားလို့ read-only profile တွေမှာလည်း အလုပ်လုပ်ပြီး ဘာမှ
မပြောင်းလဲပါ; `ping` က နှစ်ခုလုံးမှာ ရပါတယ်။ Exit code
များ: `0` အောင်မြင်, `1` မအောင်မြင် (audit hash chain ကျိုးခြင်းအပါအဝင်),
`2` usage error, `3` safety-guard ငြင်းဆိုမှု (licence မရှိဘဲ
Professional feature သုံးခြင်းအပါအဝင်)။

<a id="keyboard-shortcuts"></a>

## Keyboard shortcut များ

| Keys | လုပ်ဆောင်ချက် |
|---|---|
| `Ctrl+K` | Command palette (table များ, column များ, saved query များ, action များ) |
| `Ctrl+Shift+F` | Global search — table တိုင်းမှာ value တစ်ခု ရှာပါ (Explore) |
| `Ctrl+T` / `Ctrl+W` | Query tab အသစ် / ပိတ်ပါ |
| `Ctrl+Enter` | SQL run ပါ (အားလုံး / ရွေးထားတာ / cursor အောက်က statement) |
| `Ctrl+S` | လက်ရှိ query ကို သိမ်းပါ |
| `Ctrl+Z` | Pending (မထည့်ရသေးတဲ့) cell edit တွေကို undo လုပ်ပါ |
| `F5` | Schema refresh လုပ်ပါ |
| `Esc` | အပေါ်ဆုံး modal / drawer / palette ကို ပိတ်ပါ |
| `?` | Shortcut အကူအညီ |
| `← ↑ ↓ →` | Grid cell တွေကြား ရွှေ့ပါ (cell focused); `Home`/`End` row အစ/အဆုံး, `PgUp`/`PgDn` ±10 rows |
| `←` / `→` tab များပေါ်မှာ | Main tab / query tab တွေကြား ရွှေ့ပါ (`Home`/`End` လည်း) |
| `F2` | Focus လုပ်ထားတဲ့ query tab ကို နာမည်ပြောင်းပါ |
| `↑` / `↓` More ▾ ထဲမှာ | Table-tools menu ထဲမှာ ရွှေ့ပါ (`Esc` က ပိတ်ပြီး focus ပြန်သွားပါတယ်) |
| `Enter` | Focus လုပ်ထားတဲ့ grid cell ကို ပြင်ပါ (သို့မဟုတ် read-only ဖြစ်ရင် row ကြည့်ပါ) |
| `i` / `Esc` | Vim insert / normal mode (Vim keybinding ဖွင့်ထားတဲ့အခါ) |

<a id="safety-read-only-means-read-only"></a>

## Safety: read-only ဆိုတာ တကယ် read-only ပါ

Read-only profile တစ်ခုကို **layer သုံးခု**နဲ့ lock လုပ်ထားတာမို့ layer
တစ်ခုမှာ bug ရှိနေရင်တောင် production database ကို ပြင်၍ မရပါ:

1. **UI** — အနီရောင် banner, mutation button များ disable လုပ်ထားပါတယ်။
2. **Backend** — query service က SELECT မဟုတ်တဲ့ statement တွေကို
   ငြင်းပါတယ်; apply လမ်းကြောင်းတိုင်း (edit များ, DDL, restore, data
   sync, anonymize) က read-only ကို server ဘက်မှာ ပြန်စစ်ပါတယ်။
3. **Database session** — SQLite file တွေက `mode=ro` +
   `PRAGMA query_only=ON` နဲ့ ဖွင့်ပါတယ်; PostgreSQL session တွေက
   `default_transaction_read_only=on` နဲ့ စပါတယ်; pooled MySQL
   connection တိုင်းက သုံး၍မရခင် `SET SESSION TRANSACTION READ ONLY`
   ကို run ပါတယ်။ SQL Server မှာ session read-only switch မရှိတာမို့
   အဲဒီမှာ layer 3 က best-effort သက်သက်ပါ (Availability Group များ
   အတွက် `ApplicationIntent=ReadOnly`) နဲ့ layer 1–2 က အာမခံချက်ကို
   ထမ်းထားပါတယ်။ Oracle မှာလည်း session switch မရှိပါ:
   read-only Oracle session တွေက connection တစ်ခုတည်းကို pin
   လုပ်ပြီး `SET TRANSACTION READ ONLY` run ပါတယ်၊ ဒါကြောင့်
   server ကိုယ်တိုင်က အဲဒီ transaction ထဲမှာ write တွေကို
   ငြင်းပါတယ် (COMMIT/ROLLBACK ကို layer 2 က ငြင်းပါတယ်)။
   အဲဒီမှာ မာကျောတဲ့ အာမခံချက်လိုရင် (နေရာတိုင်းမှာ
   defence-in-depth အဖြစ်လည်း) **SELECT-only account** နဲ့ ချိတ်ပါ၊
   database အလိုက် ဥပမာတွေကို
   [အသုံးပြုသူ လမ်းညွှန်](docs/USER_GUIDE.my.md#18-safety-read-only-means-read-only)
   မှာ ကြည့်ပါ။ Redis/MongoDB mutation တွေက explicit confirm
   လိုအပ်ပြီး read-only profile တွေမှာ လုံးဝ ငြင်းပါတယ်။

Mutation တွေက နေရာတိုင်းမှာ စည်းမျဉ်းတစ်ခုတည်း လိုက်နာပါတယ်:
**structured input → backend generated SQL → preview → explicit confirm
→ transaction → audit log**။ Frontend က edit များ, DDL, sync သို့မဟုတ်
anonymize အတွက် raw SQL ဘယ်တော့မှ မပို့ပါ၊ ထုတ်ထားတဲ့ migration/diff
တွေက file/preview သက်သက်ပါ — ဘယ်တော့မှ auto-apply မလုပ်ပါ။

Password တွေက OS keyring — Windows Credential Manager / macOS Keychain /
Linux Secret Service — ထဲမှာ ရှိပါတယ်၊ `app.db` ထဲမှာဖြစ်စေ plaintext
အနေနဲ့ဖြစ်စေ ဘယ်တော့မှ မထားပါ။ Keyring မရနိုင်ရင် (Linux setup
တချို့), app က `0600` key file ပါတဲ့ AES-256-GCM encrypted file ဆီ
fallback လုပ်ပြီး Connections tab မှာ warning ပြပါတယ်; အဲဒီ fallback
က OS keyring ထက် အားနည်းပါတယ်။ Cloud account မရှိ၊ telemetry မရှိပါ;
အားလုံး local ပါ (network call တွေက သင့် database များ, သင် configure
လုပ်ထားတဲ့ optional SSH/AI endpoint များ, နဲ့ optional GitHub update
check ပဲ ဖြစ်ပါတယ်)။

<a id="accessibility"></a>

### Accessibility

- App တစ်ခုလုံးအတွက် **keyboard-only လမ်းကြောင်း**: skip-to-content
  link, တကယ့် button များအဖြစ် sidebar connection/table များ,
  arrow-key main tab နဲ့ query tab များ, Enter-to-edit ပါတဲ့ grid
  arrow/Home/End/Page navigation, command palette (combobox + listbox
  semantics), More-menu arrow များ, နဲ့ `Esc`/close မှာ focus ပြန်ပေးတဲ့
  focus-trapped modal/drawer များ။
- **ARIA**: label တပ်ထားတဲ့ grid (caption, `aria-sort`, sort button
  များ), dialog များ, toast များ (`aria-live`), status bar, progress
  bar များ, icon-only button များ, နဲ့ form label/error များ
  (`aria-invalid` + described-by)။
- **Contrast**: theme တိုင်း (system/dark/light/Dracula/Nord/Solarized
  Dark/Light) က body text pair များအတွက် WCAG 4.5:1 ကို ကျော်ပါတယ် —
  CSS token တွေကနေ `scripts/contrast-check.py` ဖြင့် audit လုပ်ထားပြီး
  — theme အားလုံးမှာ focus က မြင်သာပါတယ်။ `prefers-reduced-motion`,
  `prefers-contrast: more` နဲ့ forced-colors mode ကို လေးစားပါတယ်။
- Mock app ရဲ့ grid/SQL/Connections/Explore/Power/palette/settings screen
  များပေါ်မှာ **axe-core** (headless Chromium) ဖြင့် စမ်းသပ်ထားပါတယ်:
  **violation 0 ခု**, အပြင် scripted keyboard-only drive-through
  တစ်ခုပါ။

<a id="error-recovery"></a>

### Error recovery

- **Connection ပြတ်သွားခြင်း** (server restart, network, SSH tunnel):
  banner က **Reconnect** ကို ကမ်းလှမ်းပြီး session က backoff နဲ့
  အလိုအလျောက် ပြန်တည်ဆောက်ပါတယ် (1s/2s/4s/8s, အများဆုံး 4 ကြိမ်) —
  SSH tunnel နဲ့ read-only layer တိုင်း အပါအဝင်ပါ။ Remote session
  တွေကို 30s တိုင်း ping လုပ်တာမို့ ပြတ်သွားတာက သင့်နောက် click
  မတိုင်ခင် ပေါ်လာပါတယ်။
- **Write တွေကို ဘယ်တော့မှ auto-retry မလုပ်ပါ။** Connection နဲ့အတူ
  သေသွားတဲ့ write ရဲ့ ရလဒ်က မသိရပါ; app က အဲဒါကို ပြောပြီး တိတ်တိတ်
  replay လုပ်မယ့်အစား reconnect လုပ်ပြီး verify လုပ်ဖို့ ပြောပါတယ်။
  Reconnect ပြီးနောက် read တွေပဲ အလိုအလျောက် refresh ဖြစ်ပါတယ်။
- **Session restore**: ဖွင့်ထားတဲ့ query tab များ + SQL draft များ,
  active profile/table/tab, Explore section နဲ့ sidebar state က launch
  လုပ်တဲ့အခါ restore ဖြစ်ပါတယ်; notebook draft တွေက unsaved လို့
  မှတ်ပြီး restore ဖြစ်ပါတယ်။ Remote/prod profile တွေက
  auto-connect မလုပ်တာ ဆက်ဖြစ်နေပါတယ်။
- **`app.db` integrity**: ဖွင့်တိုင်း `PRAGMA integrity_check`, migration
  များမတိုင်ခင်နဲ့ အောင်မြင်စွာ ဖွင့်ပြီးတိုင်း ယူထားတဲ့ rotating backup
  (နောက်ဆုံး 3 ခု, `app.db.bak1…3`)။ File က corrupt ဖြစ်ရင် နာမည်ပြောင်းပြီး
  သိမ်းထားပါတယ် (`app.db.corrupt-<timestamp>`, ဘယ်တော့မှ မဖျက်ပါ),
  အသစ်ဆုံး ကျန်းမာတဲ့ backup ကို restore လုပ်ပါတယ် (သို့မဟုတ်
  သုံးနိုင်တာ မရှိရင် database အသစ် စပါတယ်), နဲ့ UI က ဘာဖြစ်သွားလဲ
  အတိအကျ အစီရင်ခံပါတယ်။

<a id="download"></a>

## Download

Prebuilt binary တွေကို `main` သို့ push တိုင်းအတွက် GitHub Actions က
ထုတ်လုပ်ပြီး `v*` tag တိုင်းအတွက် GitHub Release မှာ ပူးတွဲထားပါတယ်။
WASM SQLite [web demo](https://hidecard.github.io/db-quick-browser/demo/)
(နမူနာ data ပေါ်က demo အပိုင်းသေးလေး၊ browser ထဲမှာပဲ run ပါတယ်)
ပါတဲ့ static product website လည်း
<https://hidecard.github.io/db-quick-browser/> မှာ ရှိပါတယ် —
**GitHub Pages မှာ live ဖြစ်နေပါပြီ** (v1.1.1 ကတည်းက၊
[docs/PACKAGING.md](docs/PACKAGING.md#8-product-website--web-demo-github-pages)
ကိုကြည့်ပါ၊ source က [website/](website/)၊ deploy က
`.github/workflows/pages.yml`)။

- **Release များ** (tagged version များ, နောက်ဆုံး **v1.1.6**):
  https://github.com/hidecard/db-quick-browser/releases
- **နောက်ဆုံး build artifact များ** (push မည်သည့်ဟာမဆို):
  [Build workflow](https://github.com/hidecard/db-quick-browser/actions/workflows/build.yml)
  ကို ဖွင့်ပါ, အောင်မြင်တဲ့ run တစ်ခု ရွေးပါ, သင့် OS အတွက် artifact
  ကို download လုပ်ပါ။

| Platform | File များ |
|---|---|
| Windows (amd64) | `database-engineering-studio_<version>_windows_amd64_installer.exe` (NSIS installer), `database-engineering-studio_<version>_windows_amd64.exe` (portable) |
| Linux (amd64) | `database-engineering-studio_<version>_amd64.deb` (Debian/Ubuntu), `database-engineering-studio_<version>_linux_amd64.tar.gz` |
| macOS (universal) | `database-engineering-studio_<version>_macos.dmg` (Apple Silicon + Intel), `database-engineering-studio_<version>_macos_app.zip` |
| CLI (platform အားလုံး) | `dbes_<version>_windows_amd64.exe`, `dbes_<version>_linux_amd64`, `dbes_<version>_macos_universal` (deprecated `dbqb_<version>_*` alias binary များပါ တွဲပါ) |

OS အလိုက် install လုပ်ပါ:

- **Windows** — installer ကို run ပါ, သို့မဟုတ် portable `.exe` ကိုပဲ
  run ပါ။
  [WebView2 runtime](https://developer.microsoft.com/en-us/microsoft-edge/webview2/)
  လိုအပ်ပါတယ် (Windows 11 နဲ့ Windows 10 machine အများစုမှာ ကြိုတင်
  install လုပ်ထားပါတယ်)။
- **Linux (Debian/Ubuntu)** —
  `sudo apt install ./database-engineering-studio_<version>_amd64.deb`
  (GTK 3 + WebKitGTK 4.1 dependency များကို ကြေညာထားပါတယ်)။ အခြား
  distro များ: `.tar.gz` ကို extract လုပ်ပြီး binary ကို run ပါ
  (`libgtk-3-0`, `libwebkit2gtk-4.1-0` နှင့် ညီမျှတာများ လိုအပ်ပါတယ်)။
- **macOS** — `.dmg` ကို ဖွင့်ပြီး app ကို Applications ဆီ drag လုပ်ပါ,
  သို့မဟုတ် app zip ကို unzip လုပ်ပါ။ Universal binary (Apple Silicon
  + Intel)။

> **Build တွေက unsigned ပါ။** Windows SmartScreen က ပထမဆုံး run
> မှာ သတိပေးနိုင်ပြီး ("More info" → "Run anyway"), macOS Gatekeeper က
> ပထမအကြိမ်မှာ **right-click → Open** လိုအပ်ပါတယ်။

Package-manager manifest များကို [`packaging/`](packaging/) အောက်မှာ
ထားရှိပါတယ် — **Scoop က live ဖြစ်နေပါပြီ**၊ **Winget** တင်သွင်းမှု
(PR #517777) က validation အောင်ပြီး CLA + moderator review ကို
စောင့်နေပါတယ်။ Homebrew tap, AUR နဲ့ Flatpak ကတော့ draft
ရေးထားပြီး မတင်ရသေးပါ။ Owner အဆင့်များနဲ့ signing ရွေးချယ်စရာများ
(SignPath free OSS signing, Apple Developer ID + notarization) ကို
[docs/PACKAGING.md](docs/PACKAGING.md) မှာ ကြည့်ပါ၊ build တွေက
လောလောဆယ် unsigned ပါ။ Release history:
[CHANGELOG.md](CHANGELOG.md)။

<a id="build-from-source"></a>

## Source ကနေ build လုပ်ခြင်း

Platform တိုင်းမှာ ကြိုတင်လိုအပ်ချက်များ: **Go ≥ 1.26**, **Node ≥ 20**, နဲ့
[Wails v2 CLI](https://wails.io/docs/gettingstarted/installation):

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.8
wails doctor   # checks platform dependencies
```

Platform အပိုများ:

- **Windows** — WebView2 runtime; installer (`-nsis` flag) လိုချင်မှသာ
  NSIS (`choco install nsis`)။
- **Linux** — `sudo apt install libgtk-3-dev libwebkit2gtk-4.1-dev`
  (Debian/Ubuntu; အခြားနေရာမှာ distro ညီမျှတာများ) နဲ့ `webkit2_41`
  tag ဖြင့် build လုပ်ပါ။
- **macOS** — Xcode command line tool များ (`xcode-select --install`)။

```bash
# Desktop app, dev mode with hot reload
wails dev

# Production builds (output in build/bin/)
wails build -platform windows/amd64 -nsis -trimpath          # Windows .exe + installer
wails build -platform linux/amd64 -tags webkit2_41 -trimpath # Linux binary
wails build -platform darwin/universal -trimpath             # macOS .app (universal)

# Packaging helpers (same scripts CI uses)
./scripts/package-deb.sh build/bin/database-engineering-studio 1.1.6 dist-artifacts
./scripts/package-dmg.sh build/bin/database-engineering-studio.app 1.1.6 dist-artifacts

# Frontend only, in a browser with mock data
cd frontend && npm ci && npm run dev
```

<a id="development"></a>

## Development

```bash
go vet ./...
go test ./...                       # Go unit tests
DBQB_LIVE_PG=1 DBQB_LIVE_MYSQL=1 go test ./internal/... -run Live -v
                                    # live-server tests (throwaway dbqb_test DB)
cd frontend && npm ci && npm run build   # tsc --noEmit && vite build
```

CI ([.github/workflows/build.yml](.github/workflows/build.yml)) က
push/PR တိုင်းမှာ test suite ကို run ပါတယ်, တကယ့် PostgreSQL 16 /
MariaDB 10.11 / Redis 7 / MongoDB 8 / SQL Server 2022 service container
များနဲ့ **live-test job** တစ်ခု, ပြီးတော့ Windows, Linux နဲ့ macOS
package တွေကို build လုပ်ပါတယ်။ `v*` tag push လုပ်ရင် installer
အားလုံး ပူးတွဲထားတဲ့ GitHub Release ကို အပိုထုတ်ဝေပါတယ်။

<a id="architecture"></a>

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
   ├── internal/power     Data diff/sync SQL, migration files, anonymize
   │                      masking, schedule math, analytics, ERD SVG
   ├── internal/advisor   Index suggestions + usage analysis
   ├── internal/explain   EXPLAIN plan parsing per dialect
   ├── internal/fakedata  Seeded fake-row generation
   ├── internal/aiassist  BYOK AI SQL (schema metadata only)
   ├── internal/codegen   Laravel Model / Go struct / TypeScript
   ├── internal/sshtunnel SSH tunnel + host-key verification
   ├── internal/updatecheck GitHub Releases update check (throttled)
   ├── internal/storage   app.db: profiles, history, audit, settings,
   │                      schedules, bookmarks (schema v6)
   ├── internal/jsonutil  Shared JSON helpers
   ├── internal/version   Single version constant (1.1.6)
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

<a id="verification-status"></a>

## စမ်းသပ်အတည်ပြုထားတဲ့ အခြေအနေ

Build environment မှာ စမ်းသပ်အတည်ပြုထားပါတယ် (Go 1.27.5, Node 24):

- `gofmt` / `go vet ./...` — clean ဖြစ်ပါတယ်။
- `go test ./...` — **test ပါသော package 33 ခုလုံး pass,
  failure 0 ခု** (v0.10 Group C နောက်ဆုံး စစ်ဆေးမှု; server မရှိပါက
  env-gated live test များ skip သည်), plugin manifest/template/
  zip-traversal/enable-disable test များအပါအဝင် recovery
  classification/backoff, app.db backup/corruption-restore, session
  persist/restore နဲ့ reconnect test များ အပါအဝင်, အပြင် Phase 1–9
  coverage အပြည့်အစုံ (safe-editing transaction များ, dialect အလိုက်
  DDL, XLSX/JSON round-trip များ, restore, index advisor, EXPLAIN,
  fake data, AI privacy assertion များ, SSH, CSV import, ERD/compare,
  cancellation, streaming export, codegen, data diff/sync, anonymize,
  schedule များ, global search/quality/docs/notebook/format-lint/geo/
  vector/Git sync, SQL Server dialect golden များ,
  Redis/MongoDB/file-query, CLI)။
- **Live server များ — live test 20 ခု pass** တကယ့် **PostgreSQL 16.16
  + PostGIS + pgvector**, **MariaDB 10.11**, **Redis 7** နဲ့ **MongoDB
  8** များနဲ့ local မှာ (`docker-compose.test.yml`), Phase 7–9 flow
  များကို လွှမ်းခြုံထားပါတယ် (DDL, import, restore round-trip, diff,
  anonymize, scheduled export, geo/vector, Redis/Mongo browser များ)
  အပြင် connect/introspection/grid/runner/layer-3 read-only ငြင်းဆိုမှု/
  rollback ပါတဲ့ mutation များ/dump များ။ **SQL Server** live test
  တွေက CI ရဲ့ live-test job မှာ run ပါတယ် (SQL Server 2022 service
  container; local VM က run လို့ မရပါ)။
- **Compatibility matrix (CI)**: full live suite ကို primary version
  များ (PostgreSQL 16, MariaDB 10.11, Redis 7, MongoDB 8, SQL
  Server 2022) မှာ run ပြီး parallel `live-matrix` job က core live
  subset (introspection/grid/runner/read-only, safe editing,
  EXPLAIN, monitoring/health catalog query များ; Redis/MongoDB
  browser + CLI; SQL Server dialect + app) ကို PostgreSQL
  14/15/16/17, **တကယ့် MySQL 8.0**, MariaDB 10.11/11.4, Redis 7,
  MongoDB 7/8 နဲ့ SQL Server 2019/2022 များမှာ run ပါတယ်။
  `docker-compose.test.yml` က matrix image/port များကို `matrix`
  profile အောက်မှာ local run အတွက် မှန်တင်ထားပါတယ်။ ပထမ
  matrix run (2026-12-13, commit `ae6cab6`): matrix job 12 ခုလုံး
  pass ပြီး primary full live suite လည်း pass ပါတယ်။
- **အရွယ်အစား** (တိုင်းတာထားပါတယ်): `dbes` CLI stripped (`-trimpath
  -ldflags "-s -w"`) က **Linux မှာ 25.6 MB**; Windows အတွက်
  cross-compile လုပ်ထားတဲ့ GUI က **41 MB**။ UPX ကို တမင် **မသုံးပါ**:
  unsigned binary တွေမှာ antivirus heuristic တွေကို ထိခိုက်စေပါတယ်,
  macOS code signing/notarization ကို ပျက်စီးစေပါတယ်, နဲ့ startup
  decompression ကုန်ကျစရိတ် ထပ်တိုးပါတယ် — strip/trimpath +
  vendor-chunk split က အနိုင်ကို လုံခြုံစွာ ယူပြီးပါပြီ။
- **Performance** (benchmark လုပ်ထားပါတယ်): filtered export streaming
  က **4.1× ပိုမြန်ပါတယ်**, data-diff allocation များ **−48%**, global
  search **−24%** (single scan)။ Frontend initial JS ကို vendor chunk
  များအဖြစ် ခွဲထားပါတယ် (React/CodeMirror ကို app code ကနေ သီးသန့်
  cache လုပ်ထားပါတယ်) Explore/Power/ERD/Compare/modal များကို ပထမဆုံး
  ဖွင့်တဲ့အခါ lazy-load လုပ်ပါတယ်။
- `npm run build` — TypeScript clean, Vite production build အောင်မြင်ပါတယ်။
- **Accessibility**: browser mock ထဲက grid/SQL/Connections/Explore/
  Power/palette/settings များပေါ်မှာ axe-core (headless Chromium) —
  **violation 0 ခု**; named theme 6 ခုလုံးမှာ color-contrast clean
  (system = dark/light); `scripts/contrast-check.py` က body-text token
  pair တိုင်းကို ≥4.5:1 ဖြင့် pass ပါတယ်; scripted keyboard-only
  drive-through (skip link, sidebar Enter, tab arrow များ, grid arrow
  များ, More menu, palette, dialog trap/focus-return) pass ပါတယ်;
  390px သို့မဟုတ် 1280px မှာ horizontal overflow မရှိပါ။
- `dbes` smoke: `dbes version` → `dbes 1.1.6`; `dbqb` alias
  `dbqb version` → `dbes 1.1.6`; `dbes help` ကို ဒီ
  README ရဲ့ CLI section နဲ့ တိုက်ဆိုင် စမ်းသပ်ထားပါတယ်။

**မစမ်းသပ်ရသေးပါ:** တကယ့် Wails desktop window ကို launch လုပ်ခြင်း
(build VM မှာ display မရှိ) နဲ့ live shell ထဲက JS bridge, တကယ့်
window ထဲက native file/folder/save dialog များနဲ့ progress event များ,
တကယ့် machine များပေါ်က Windows/macOS packaged build + installer များ
(unsigned; SmartScreen/Gatekeeper warning များ မျှော်လင့်ရပါတယ်),
desktop ပေါ်က တကယ့် OS keyring (VM မှာ Secret Service မရှိ; encrypted-file
fallback run ခဲ့ပါတယ်), TLS-enabled server များနဲ့ TLS handshake များ,
တကယ့် SSH host end-to-end, Oracle MySQL, တကယ့် server နဲ့ Oracle
TCPS/wallet နဲ့ SSH-to-Oracle (CI က plain Oracle Free 23ai ကို
cover လုပ်ပါတယ်), တကယ့် MySQL/PostgreSQL replication setup နဲ့
replica routing (unit + two-file SQLite test တွေက routing logic
ကို cover လုပ်ပါတယ်), desktop ပေါ်မှာ
scheduled-export အချိန်နဲ့အမျှ fire လုပ်ခြင်း, WebView ထဲက ERD PNG
rendering, နဲ့ တကယ့် editor ထဲက Vim mode။ ဒါတွေအတွက် ပထမဆုံး
real-machine run က စစ်ဆေးမှုပါ — ပျက်တာရှိရင် screenshot နဲ့
အစီရင်ခံပေးပါ။

<a id="license"></a>

## License

MIT License ပါ — [LICENSE](LICENSE) ကို ကြည့်ပါ။ Copyright (c) 2026 Arkar Yan (hidecard)။
ခြွင်းချက် — [`pro/`](pro/README.md) (Professional module များ) သည်
MIT မဟုတ်ဘဲ ၎င်း၏ commercial licence ([pro/LICENSE](pro/LICENSE))
ဖြင့် source-available ဖြစ်ပါတယ်။
