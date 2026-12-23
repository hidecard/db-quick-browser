/* EN/MY switcher for the whole site. English is the inline HTML
   (works with no JS); this file carries the Myanmar strings keyed by
   data-i18n and swaps innerHTML. Choice persists in localStorage. */
(function () {
  "use strict";
  var MY = {
    nav_features: "လုပ်ဆောင်ချက်များ",
    nav_databases: "Database များ",
    nav_screenshots: "မျက်နှာပြင်ပုံများ",
    nav_download: "ဒေါင်းလုဒ်",
    nav_security: "လုံခြုံရေး",
    nav_docs: "စာရွက်စာတမ်း",
    nav_demo: "Live demo",
    hero_title: "Design. Query. Compare. Engineer.",
    hero_tag: "SQLite, MySQL, PostgreSQL, SQL Server နဲ့ Oracle အတွက် မြန်ပြီး default အနေနဲ့ လုံခြုံအောင် တည်ဆောက်ထားတဲ့ <strong>database engineering studio</strong> ပါ (အရင်က DB Quick-Browser)။ Redis နဲ့ MongoDB အတွက် သီးသန့် browser တွေအပြင် Parquet/CSV/JSON data file query mode လည်း ပါပါတယ်။ Go + Wails နဲ့ React + TypeScript UI ဖြင့် တည်ဆောက်ထားပြီး pure-Go <code>dbes</code> command-line companion (<code>dbqb</code> alias ဆက်ထား) လည်း ပါဝင်ပါတယ်။ Local-first ဖြစ်ပြီး offline သုံးနိုင်ပါတယ်။",
    hero_status: "နောက်ဆုံး release: <span id=\"latest-version\">v1.1.3</span> · MIT license · Cloud account မရှိ၊ telemetry မရှိ — အားလုံး သင့်စက်ပေါ်မှာပဲ run ပါတယ်။",
    hero_download: "ဒေါင်းလုဒ်လုပ်ရန်",
    hero_demo: "Browser demo စမ်းကြည့်ရန်",
    hero_source: "GitHub မှာ source ကြည့်ရန်",
    hero_shot_cap: "နမူနာ data ဖြင့် interactive UI preview မှ screenshot ပါ — database အစစ် မဟုတ်ပါ။",
    feat_title: "လုပ်ဆောင်ချက်များ",
    feat_lead: "Write လုပ်သမျှအားလုံးမှာ စည်းမျဉ်းတစ်ခု ရှိပါတယ် — structured input → backend က ထုတ်ပေးတဲ့ SQL → preview → အတည်ပြုချက် → transaction → audit log။ SQL ကို မမြင်ရသေးခင် ဘာမှ မရေးပါ။",
    f_connect_t: "ချိတ်ဆက်ခြင်း (Connect)",
    f_connect: "SQLite file များ (picker သို့မဟုတ် <code>.db</code> ကို drag &amp; drop)၊ MySQL, PostgreSQL, SQL Server, Oracle, Redis နဲ့ MongoDB profile များ — TLS mode များ၊ custom CA၊ SSH tunnel (passphrase ပါတဲ့ key အပါအဝင်) နဲ့ URL paste (<code>postgres://…</code>, <code>oracle://…</code>) ပါဝင်ပါတယ်။ Password တွေက OS keyring ထဲမှာပဲ ရှိပြီး plaintext အနေနဲ့ မသိမ်းပါ။ Read-replica routing က read တွေကို link ထားတဲ့ replica ဆီ၊ write တွေကို primary ဆီ ပို့ပေးပြီး badge + fallback notice ပြပါတယ်။",
    f_browse_t: "လုံခြုံစွာ ကြည့်ရှု/ပြင်ဆင်ခြင်း",
    f_browse: "Grid ထဲမှာ row တွေကို search, filter, sort, page လုပ်နိုင်ပါတယ်။ Cell ကို inline ပြင်ပြီး pending change ကို စစ်ဆေး၊ ထုတ်ပေးတဲ့ SQL preview ကို ကြည့်ပြီး အတည်ပြုရပါတယ်။ FK hover preview၊ bulk operation တွေပါပြီး row-count မကိုက်ရင် audit-logged transaction က rollback လုပ်ပါတယ်။",
    f_sql_t: "SQL workspace",
    f_sql: "Multi-tab SQL runner (<code>Ctrl+Enter</code>)၊ command palette (<code>Ctrl+K</code>)၊ FK-suggested join ပါတဲ့ Visual Query Builder၊ query-result diff၊ formatter/linter၊ EXPLAIN viewer၊ history၊ Git sync ပါတဲ့ saved query နဲ့ SQL notebook များ ပါဝင်ပါတယ်။",
    f_io_t: "Import / export",
    f_io: "Mapping + preview ပါတဲ့ CSV import၊ CSV/JSON/SQL စသည်သို့ export၊ column အလိုက် masking rule၊ before/after preview နဲ့ deterministic seed ပါတဲ့ anonymized copy၊ ပြီးတော့ Parquet/CSV/JSON ကို ယာယီ read-only SQLite profile အဖြစ် ဖွင့်တဲ့ data-file mode ပါဝင်ပါတယ်။",
    f_backup_t: "Backup / restore",
    f_backup: "Dialect အလိုက် backup/restore — ဘာမှ မ run ခင် preview အရင် ပြပါတယ်။ SHA-256 hash ပါတဲ့ schema snapshot၊ snapshot diff နဲ့ အလိုအလျောက် ဘယ်တော့မှ မထည့်တဲ့ migration preview (plain SQL / Laravel / Goose / golang-migrate) ပါဝင်ပါတယ်။",
    f_design_t: "Design / compare",
    f_design: "Dialect က လုံခြုံစွာ alter မလုပ်နိုင်တဲ့နေရာမှာ အကြောင်းပြချက်နဲ့ ငြင်းတဲ့ table designer၊ profile အချင်းချင်း live schema compare၊ cross-database read များ — SQLite ATTACH (read-only) နဲ့ profile နှစ်ခုကြား federated in-memory join ပါဝင်ပါတယ်။",
    f_power_t: "Power tools",
    f_power: "Health score ပါတဲ့ monitoring၊ performance dashboard၊ users/grants viewer၊ data-quality check၊ table အားလုံးကို global search၊ offline geo map (PostGIS) နဲ့ Explore ထဲက pgvector similarity ပါဝင်ပါတယ်။",
    f_explore_t: "Explore",
    f_explore: "သီးသန့် Redis browser (SCAN page များ၊ type/TTL၊ capped value များ၊ အတည်ပြုရတဲ့ mutation များ) နဲ့ MongoDB browser (collection များ၊ extended-JSON find၊ အတည်ပြုရတဲ့ insert/update/delete)၊ schema docs နဲ့ advanced query workspace ပါဝင်ပါတယ်။",
    f_cli_t: "CLI companion (<code>dbes</code>)",
    f_cli: "Profile နဲ့ safety layer အတူတူသုံးတဲ့ pure-Go command-line companion ပါ။ Read-only <code>dbes redis</code> နဲ့ <code>dbes mongo</code> command တွေပါလို့ app မဖွင့်ဘဲ script နဲ့ အမြန်စစ်ဆေးဖို့ အဆင်ပြေပါတယ်။",
    db_title: "ပံ့ပိုးထားတဲ့ database နဲ့ data file များ",
    db_lead: "SQL dialect ငါးခု၊ သီးသန့် browser နှစ်ခုနဲ့ file-query mode တစ်ခု။ ကန့်သတ်ချက်တွေကို ပွင့်ပွင့်လင်းလင်း ဖော်ပြထားပါတယ် — database မှာ session read-only switch မရှိရင် site ရော app ပါ အဲဒီအတိုင်း ပြောပါတယ်။",
    db_h_driver: "Driver",
    db_h_browse: "ကြည့်ရှု / query",
    db_h_ro: "Read-only အာမခံချက်",
    db_h_limits: "ပွင့်လင်းတဲ့ ကန့်သတ်ချက်များ",
    db_sqlite_b: "အပြည့်အစုံ — grid, SQL, ပြင်ဆင်ခြင်း, designer, backup/restore",
    db_sqlite_l: "File တစ်ခုတည်း၊ alter တချို့ကို အကြောင်းပြချက်နဲ့ ငြင်းပါတယ်",
    db_mysql_b: "အပြည့်အစုံ — SSH tunnel + TLS အပါအဝင်",
    db_mysql_l: "MariaDB 10.11 မှာ live စစ်ပြီး၊ Oracle MySQL ကို မစမ်းရသေးပါ",
    db_pg_b: "အပြည့်အစုံ — SSH, TLS, schema, PostGIS geo + pgvector အပါအဝင်",
    db_pg_l: "PostgreSQL 16 မှာ PostGIS + pgvector အပါအဝင် live စစ်ပြီးပါ",
    db_mssql_b: "SQL dialect ဖြင့် grid, SQL, ပြင်ဆင်ခြင်း, designer, SSH tunnel",
    db_mssql_r: "UI + backend layer များ၊ best-effort <code>ApplicationIntent=ReadOnly</code> — T-SQL မှာ session read-only switch မရှိလို့ SELECT-only login သုံးပါ",
    db_mssql_l: "CI မှာ SQL Server 2022 နဲ့ live စစ်ပြီး၊ backup/EXPLAIN က PG/MySQL ထက် နည်းပါတယ်",
    db_oracle_b: "Pure-Go <code>go-ora</code> ဖြင့် grid, SQL, ပြင်ဆင်ခြင်း, designer, SSH tunnel",
    db_oracle_r: "UI + backend layer များ၊ pinned connection ပေါ်မှာ <code>SET TRANSACTION READ ONLY</code> — SELECT-only user က အခိုင်မာဆုံး အာမခံချက်ပါ",
    db_oracle_l: "TLS required = TCPS + wallet၊ EXPLAIN က PLAN_TABLE ရေးလို့ read-only မှာ ငြင်းပါတယ်၊ CI မှာ Oracle Free 23ai နဲ့ live စစ်ပြီးပါ",
    db_redis_b: "သီးသန့် browser — SCAN page, type/TTL, capped value, အတည်ပြုရတဲ့ set/delete/TTL",
    db_redis_r: "Read-only profile မှာ mutation ကို ငြင်းပြီး confirm + audit log ပါပါတယ်",
    db_redis_l: "SQL session / SSH tunnel မပါ၊ Redis 7 မှာ live စစ်ပြီးပါ",
    db_mongo_b: "သီးသန့် browser — collection များ, extended-JSON find (cap 200), အတည်ပြုရတဲ့ insert/update/delete",
    db_mongo_r: "Redis နဲ့ အတူတူပါ",
    db_mongo_l: "SQL session / SSH tunnel မပါ၊ MongoDB 8 မှာ live စစ်ပြီးပါ",
    db_files: "Data file များ (Parquet / CSV / JSON)",
    db_files_b: "ယာယီ read-only SQLite profile ထဲ import လုပ်ပြီးမှ grid + SQL သုံးရပါတယ်",
    db_files_r: "ယာယီ profile က read-only ပါ",
    db_files_l: "Import တစ်ခုပါ (cap row 500,000၊ truncation ကို အစီရင်ခံပါတယ်)၊ native DuckDB မဟုတ်ပါ — build က pure Go ဖြစ်ပြီး CGO မပါပါ",
    shots_title: "မျက်နှာပြင်ပုံများနှင့် demo များ",
    shots_lead: "နမူနာ data ဖြင့် interactive UI preview မှ ပုံများပါ — database အစစ် မဟုတ်ပါ။ App interface က English ဖြစ်ပြီး စာရွက်စာတမ်းတွေက English နဲ့ မြန်မာ နှစ်မျိုးလုံး ရပါတယ်။",
    shot_sql: "SQL runner",
    shot_conn: "Connections",
    shot_explore: "Explore",
    shot_power: "Power tools",
    shot_gif1: "လုံခြုံတဲ့ ပြင်ဆင်မှု — pending change → SQL preview → အတည်ပြုချက် → transaction",
    shot_gif2: "Anonymize copy — column အလိုက် rule, before/after preview, deterministic seed",
    dl_title: "ဒေါင်းလုဒ်",
    dl_lead: "Tag လုပ်ထားတဲ့ GitHub Release တိုင်းမှာ prebuilt binary တွေ ပါပါတယ်။ အောက်က ခလုတ်တွေက နောက်ဆုံး release ကို ညွှန်ထားပြီး သင့် browser က GitHub API ကို ဆက်သွယ်နိုင်ရင် asset file အတိအကျဆီ direct link အဖြစ် အဆင့်မြှင့်ပေးပါတယ်။",
    dl_win: "NSIS installer သို့မဟုတ် install လုပ်စရာမလိုတဲ့ portable <code>.exe</code>။ WebView2 runtime လိုပါတယ် (Windows 11 နဲ့ Windows 10 အများစုမှာ ပါပြီးသားပါ)။",
    dl_win_btn: "Windows — နောက်ဆုံး release",
    dl_linux: "Debian/Ubuntu <code>.deb</code> (GTK 3 + WebKitGTK 4.1 ကြေညာထားပါတယ်) သို့မဟုတ် တခြား distro အတွက် <code>.tar.gz</code>။",
    dl_linux_btn: "Linux — နောက်ဆုံး release",
    dl_mac: "Universal binary (Apple Silicon + Intel) ကို <code>.dmg</code> သို့မဟုတ် app <code>.zip</code> အဖြစ် ရပါတယ်။",
    dl_mac_btn: "macOS — နောက်ဆုံး release",
    dl_cli_t: "CLI (<code>dbes</code>)",
    dl_cli: "Platform သုံးခုလုံးအတွက် pure-Go command-line companion ကို release အတူတူမှာပဲ ထည့်ပေးထားပါတယ်။",
    dl_cli_btn: "CLI — နောက်ဆုံး release",
    dl_unsigned: "<strong>Build တွေက unsigned ပါ။</strong> Windows SmartScreen က ပထမဆုံး run မှာ သတိပေးနိုင်ပြီး (“More info” → “Run anyway”) macOS Gatekeeper က ပထမဆုံးအကြိမ်မှာ <strong>right-click → Open</strong> လိုပါတယ်။ Release တိုင်းမှာ SPDX SBOM နဲ့ <code>SHA256SUMS</code> လည်း ပါလို့ ဒေါင်းလုဒ်လုပ်ထားတာကို စစ်ဆေးနိုင်ပါတယ်။ Package-manager manifest များ (Homebrew tap, Scoop, Winget, AUR, Flatpak) ကို repo ထဲမှာ မူကြမ်းရေးထားပေမယ့် <strong>ဘယ်နေရာမှာမှ မတင်ရသေးပါ</strong>။",
    dl_all: "Release အားလုံး",
    dl_latest: "နောက်ဆုံး release စာမျက်နှာ",
    dl_changelog: "Changelog",
    demo_title: "Browser ထဲမှာ စမ်းကြည့်ပါ",
    demo_lead: "ရှင်းရှင်းလင်းလင်း အမှတ်အသားပြုထားတဲ့ demo အပိုင်းသေးလေးပါ — WebAssembly အဖြစ် compile လုပ်ထားတဲ့ SQLite (sql.js) က မြန်မာဆန်တဲ့ နမူနာ ဆိုင် database ပေါ်မှာ သင့် browser ထဲမှာပဲ run ပါတယ်။ Table တွေ ကြည့်ပါ၊ in-memory copy ပေါ်မှာ SELECT နဲ့ safe DML run ပါ၊ ပြီးရင် reset လုပ်ပါ။ Desktop app မဟုတ်သလို database အစစ်တွေနဲ့လည်း ချိတ်ဆက်လို့ မရပါ။",
    demo_btn: "Web demo ဖွင့်ရန်",
    sec_title: "လုံခြုံရေးနှင့် safety model",
    sec_lead: "Local-only အဖြစ် ဒီဇိုင်းလုပ်ထားပါတယ် — cloud account မရှိ၊ telemetry မရှိ။ Network call ဆိုတာ သင် configure လုပ်ထားတဲ့ database များ၊ သင်ကိုယ်တိုင် setup လုပ်ထားတဲ့ SSH/AI endpoint များနဲ့ optional GitHub update check ပဲ ရှိပါတယ်။",
    sec_ro_t: "Read-only ဆိုတာ တကယ် read-only ပါ",
    sec_ro: "Read-only profile ကို layer သုံးခုနဲ့ သော့ခတ်ထားပါတယ် — (၁) UI: အနီရောင် banner၊ mutation ခလုတ်တွေ ပိတ်ထားပါတယ်။ (၂) Backend: query service က non-SELECT statement တွေကို ငြင်းပြီး apply path တိုင်းက read-only ကို server-side မှာ ပြန်စစ်ပါတယ်။ (၃) Database session: SQLite <code>mode=ro</code> + <code>query_only</code>၊ PostgreSQL <code>default_transaction_read_only=on</code>၊ MySQL <code>SET SESSION TRANSACTION READ ONLY</code>၊ Oracle pinned connection ပေါ်မှာ <code>SET TRANSACTION READ ONLY</code>။ SQL Server မှာ session switch မရှိလို့ အဲဒီမှာ layer ၁–၂ က အာမခံချက်ကို ယူထားပါတယ် — နေရာတိုင်းမှာ အခိုင်မာဆုံးဖြစ်ဖို့ SELECT-only login နဲ့ ချိတ်ပါ။",
    sec_cred_t: "Credential များ",
    sec_cred: "Password နဲ့ SSH passphrase တွေက OS keyring (Windows Credential Manager / macOS Keychain / Linux Secret Service) ထဲမှာပဲ ရှိပြီး <code>app.db</code> ထဲမှာရော plaintext အနေနဲ့ပါ မရှိပါ။ Keyring မရရင် app က <code>0600</code> key file ပါတဲ့ AES-256-GCM encrypted file ကို fallback အဖြစ် သုံးပြီး သတိပေးချက် ပြပါတယ် — အဲဒီ fallback က OS keyring ထက် အားနည်းပြီး app က အဲဒီအတိုင်း ပြောပါတယ်။",
    sec_sign_t: "Signing အခြေအနေ — ပွင့်လင်းစွာ unsigned ပါ",
    sec_sign: "Release binary တွေကို <strong>code-sign မလုပ်ရသေးပါ</strong>၊ ဒါကြောင့် SmartScreen နဲ့ Gatekeeper က ပထမဆုံး run မှာ သတိပေးပါတယ်။ Signing ရွေးချယ်စရာများ (SignPath free OSS signing၊ Apple Developer ID + notarization) က စာရွက်စာတမ်းထဲက owner step များဖြစ်ပြီး မလုပ်ရသေးပါ။ Release တိုင်းမှာ တကယ်ပါတာက SPDX <strong>SBOM</strong> နဲ့ download စစ်ဆေးဖို့ <strong><code>SHA256SUMS</code></strong> ပါ။",
    sec_ci_t: "CI security check များ",
    sec_ci: "CodeQL (Go + JavaScript/TypeScript)၊ govulncheck၊ gosec၊ staticcheck၊ npm audit နဲ့ gitleaks secret scan တို့ကို pinned tool version များနဲ့ CI မှာ run ပါတယ်။ Dependabot က Go module၊ npm နဲ့ GitHub Actions ကို စောင့်ကြည့်ပါတယ်။ Database version ၁၂ မျိုးပါ compatibility matrix က CI မှာ live run ပါတယ်။ Vulnerability တွေကို maintainer ရဲ့ GitHub profile ကနေ သီးသန့် အစီရင်ခံပါ — <a href=\"https://github.com/hidecard/db-quick-browser/blob/main/SECURITY.md\">SECURITY.md</a> ကို ကြည့်ပါ။",
    docs_title: "စာရွက်စာတမ်း",
    docs_readme_t: "README",
    docs_guide_t: "အသုံးပြုသူ လမ်းညွှန်",
    docs_more_t: "နောက်ထပ်",
    docs_changelog: "Changelog",
    docs_security: "Security policy",
    docs_packaging: "Packaging &amp; distribution (owner step များ)",
    docs_spec: "Design spec",
    docs_todo: "Roadmap / TODO",
    faq_title: "မကြာခဏ မေးလေ့ရှိတဲ့ မေးခွန်းများ",
    faq1_q: "အခမဲ့လား။ License က ဘာလဲ။",
    faq1_a: "ဟုတ်ပါတယ် — MIT license၊ Copyright 2026 Arkar Yan ပါ။ Source၊ issue နဲ့ release တွေက GitHub မှာ ရှိပါတယ်။",
    faq2_q: "Windows/macOS က ပထမဆုံး run မှာ ဘာလို့ သတိပေးတာလဲ။",
    faq2_a: "Build တွေက unsigned ဖြစ်လို့ပါ (Security အပိုင်းကို ကြည့်ပါ)။ Windows မှာ “More info” → “Run anyway” ရွေးပါ၊ macOS မှာ ပထမဆုံးအကြိမ် app ကို right-click → Open လုပ်ပါ။ ပိုသေချာချင်ရင် release ရဲ့ <code>SHA256SUMS</code> နဲ့ တိုက်စစ်နိုင်ပါတယ်။",
    faq3_q: "Production database ကို လုံခြုံစွာ ညွှန်လို့ ရလား။",
    faq3_a: "Profile မှာ <strong>Read-only</strong> ကို အမှန်ခြစ်ပါ — UI၊ backend classifier နဲ့ (dialect က ပံ့ပိုးရင်) database session အားလုံးက write ကို ငြင်းပါတယ်။ အခိုင်မာဆုံး အာမခံချက်အတွက် SELECT-only database account နဲ့လည်း ချိတ်ပါ — user guide မှာ database အလိုက် နမူနာတွေ ပါပါတယ်။ Remote database တွေက startup မှာ အလိုအလျောက် ဘယ်တော့မှ မချိတ်ပါ။",
    faq4_q: "ကျွန်တော့် data ကို တစ်နေရာရာကို ပို့လား။",
    faq4_a: "Cloud account မရှိ၊ telemetry မရှိပါ။ Network call ဆိုတာ သင် configure လုပ်ထားတဲ့ database များ၊ သင်ကိုယ်တိုင် setup လုပ်ထားတဲ့ SSH/AI endpoint များနဲ့ optional GitHub update check ပဲ ရှိပါတယ်။ ဒီ site က web demo က နမူနာ data ပေါ်မှာ သင့် browser ထဲမှာပဲ run ပါတယ်။",
    faq5_q: "ဘယ် database တွေ ပံ့ပိုးထားလဲ။",
    faq5_a: "SQLite, MySQL/MariaDB, PostgreSQL, SQL Server နဲ့ Oracle က အပြည့်အစုံ SQL dialect များအဖြစ်၊ Redis နဲ့ MongoDB က သီးသန့် browser များအဖြစ်၊ Parquet/CSV/JSON file တွေက ယာယီ read-only SQLite import အဖြစ် ပံ့ပိုးထားပါတယ်။ Native DuckDB က roadmap မှာ ရှိပေမယ့် ရွှေ့ဆိုင်းထားပါတယ် — သူ့ Go driver က CGO လိုပြီး ဒီ build က pure Go ဖြစ်လို့ပါ။",
    faq6_q: "Command-line version ရှိလား။",
    faq6_a: "ရှိပါတယ် — <code>dbes</code> ဆိုတဲ့ pure-Go CLI companion (<code>dbqb</code> alias ပါ) ကို Windows၊ Linux နဲ့ macOS အတွက် release တိုင်းမှာ ထည့်ပေးထားပြီး read-only Redis/MongoDB command တွေ ပါပါတယ်။",
    faq7_q: "Interface က English ဖြစ်နေတယ် — မြန်မာ စာရွက်စာတမ်း ရှိလား။",
    faq7_a: "App UI က English ဖြစ်ပေမယ့် README နဲ့ user guide အပြည့်အစုံကို မြန်မာလို ရနိုင်ပြီး ဒီ website ရဲ့ အပေါ်မှာ EN/မြန်မာ switcher ပါပါတယ်။",
    faq8_q: "Source ကနေ ဘယ်လို build လုပ်ရမလဲ။",
    faq8_a: "Go ≥ 1.26၊ Node ≥ 20 နဲ့ Wails v2 CLI လိုပါတယ်။ README ရဲ့ “Build from source” အပိုင်းမှာ OS အလိုက် command တွေ ပါပြီး CI ကလည်း script အတူတူပဲ သုံးပါတယ်။",
    footer_lic: "Database Engineering Studio · MIT License · Copyright 2026 Arkar Yan",
    footer_releases: "Release များ",
    footer_changelog: "Changelog",
    footer_demo: "Web demo"
  };

  var nodes = Array.prototype.slice.call(document.querySelectorAll("[data-i18n]"));
  var EN = {};
  nodes.forEach(function (el) { EN[el.getAttribute("data-i18n")] = el.innerHTML; });

  function apply(lang) {
    nodes.forEach(function (el) {
      var key = el.getAttribute("data-i18n");
      el.innerHTML = lang === "my" && MY[key] ? MY[key] : EN[key];
    });
    document.documentElement.lang = lang === "my" ? "my" : "en";
    document.getElementById("lang-en").classList.toggle("on", lang !== "my");
    document.getElementById("lang-my").classList.toggle("on", lang === "my");
    try { localStorage.setItem("dbqb-lang", lang); } catch (e) { /* private mode */ }
    document.dispatchEvent(new CustomEvent("dbqb-lang", { detail: lang }));
  }

  document.getElementById("lang-en").addEventListener("click", function () { apply("en"); });
  document.getElementById("lang-my").addEventListener("click", function () { apply("my"); });

  var saved = null;
  try { saved = localStorage.getItem("dbqb-lang"); } catch (e) { /* ignore */ }
  if (saved === "my") apply("my");
})();
