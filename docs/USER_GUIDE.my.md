# Database Engineering Studio — အသုံးပြုသူလမ်းညွှန်

[English](USER_GUIDE.md) | **မြန်မာ** · [README](../README.md) · [README (မြန်မာ)](../README.my.md)

ဒီလမ်းညွှန်မှာ **Database Engineering Studio** (အရင်က DB Quick-Browser၊ v1.1.3) ကို နေ့စဉ်အသုံးပြုပုံကို ရှင်းပြထားပါတယ် — database တွေနဲ့ ချိတ်ဆက်တာ၊ data ကို လုံလုံခြုံခြုံ ကြည့်ရှုပြင်ဆင်တာ၊ SQL run တာ၊ import/export လုပ်တာ၊ backup ယူတာ၊ design tool တွေ၊ studio sidebar (Overview / Connections / SQL Studio / Schema Designer / Data Studio စသည်)၊ `dbes` command-line companion (`dbqb` alias ဆက်ထား)၊ keyboard shortcut တွေနဲ့ ပြဿနာဖြေရှင်းနည်းတွေ ပါဝင်ပါတယ်။
Design. Query. Compare. Engineer. — v1.1.3 မှာ Studio Phase 1–13
ပြီးပါပြီ။ Phase 14 (Team Collaboration) ကို လောလောဆယ်
ကျော်ထားပြီး Phase 15 (Licensing & Distribution) ကို
ဆုံးဖြတ်ပြီးပါပြီ — **open-core** ဖြစ်ပါတယ်။ v1.0.0 အထိ
အရာအားလုံးသည် Community edition (အခမဲ့၊ MIT၊ အမြဲတမ်း၊
licence မလို) ဖြစ်ပြီး ပထမဆုံး Professional feature ဖြစ်တဲ့
Audit Export & Compliance (§14b) က `pro/` ထဲမှာ commercial
licence ဖြင့် source-available (MIT မဟုတ်) ဖြစ်ပါတယ်။
[EDITIONS.my.md](EDITIONS.my.md) ကို ကြည့်ပါ — price နှင့်
production signing key မဆုံးဖြတ်ရသေးသောကြောင့် ဘာမှ
မရောင်းသေးပါ။

ဒီလမ်းညွှန်ထဲက screenshot တွေက interactive UI preview ကနေ ယူထားတာဖြစ်ပြီး **sample data (နမူနာ data)** သာ ပြထားပါတယ် — layout ကို ပြဖို့အတွက်ဖြစ်ပြီး တကယ့် database မဟုတ်ပါဘူး။

> **ရိုးရှင်းသော UI:** sidebar တွင် အုပ်စု ၃ ခု / item ၁၀ ခုသာ ရှိသည် —
> Work (Home, Data, SQL, Designer), Engineering (Compare, Migrations,
> Performance, Backup), More (Tools, Settings)။ Connections, Projects,
> Query Builder, Data Engineering, Testing, Activity History တို့သည်
> **Tools** (နှင့် Ctrl K) ထဲတွင် ရှိသည်။ Screen တိုင်းတွင် အပြာ primary
> action တစ်ခုသာ ထင်ရှားပြီး ကျန်သည်များသည် **More** menu ထဲတွင်၊
> destructive action များသည် အနီရောင်ဖြင့် confirm အဆင့်နှင့်အတူ ရှိသည်။
> Feature ဘာမှ မဖြုတ်ထားပါ။


<a id="contents"></a>
## မာတိကာ

- [1. Install လုပ်ခြင်း](#1-install)
- [2. ပထမဆုံးအကြိမ် ဖွင့်ခြင်း](#2-first-run)
- [3. Connection များ](#3-connections)
- [4. Data ကြည့်ရှုခြင်း](#4-browsing-data)
- [5. Data ကို လုံလုံခြုံခြုံ ပြင်ဆင်ခြင်း](#5-editing-data-safely)
- [6. SQL runner](#6-sql-runner)
- [7. Import နှင့် export](#7-import-and-export)
- [8. Backup နှင့် restore](#8-backup-and-restore)
- [9. Table designer နှင့် ERD](#9-table-designer-and-erd)
- [10. Schema compare နှင့် migration များ](#10-schema-compare-and-migrations)
- [11. Power tool များ](#11-power-tools)
- [12. Explore](#12-explore)
- [13. Redis နှင့် MongoDB](#13-redis-and-mongodb)
- [14. Data file များ (Parquet / CSV / JSON)](#14-data-files-parquet--csv--json)
- [14b. Audit Export & Compliance (Professional)](#14b-audit-export--compliance-professional)
- [15. Theme နှင့် settings](#15-themes-and-settings)
- [16. Command line (`dbes`)](#16-command-line-dbes)
- [17. Keyboard shortcut များ](#17-keyboard-shortcuts)
- [18. လုံခြုံရေး — read-only ဆိုတာ တကယ် read-only ပါ](#18-safety-read-only-means-read-only)
- [19. ပြဿနာဖြေရှင်းခြင်းနှင့် အမေးများသောမေးခွန်းများ](#19-troubleshooting-and-faq)
- [20. ဝေါဟာရ ရှင်းလင်းချက်](#20-glossary)

<a id="1-install"></a>
## 1. Install လုပ်ခြင်း

သင့်ရဲ့ operating system အတွက် file ကို [GitHub Releases](https://github.com/hidecard/db-quick-browser/releases) ကနေ download လုပ်ပါ (နောက်ဆုံးဗားရှင်း — **v1.1.3**)။

| Platform | File | Install လုပ်ပုံ |
|---|---|---|
| Windows | `database-engineering-studio_<version>_windows_amd64_installer.exe` | Installer ကို run ပါ |
| Windows (portable) | `database-engineering-studio_<version>_windows_amd64.exe` | တန်းပြီး run လိုက်ပါ — install လုပ်စရာ မလိုပါဘူး |
| Linux (Debian/Ubuntu) | `database-engineering-studio_<version>_amd64.deb` | `sudo apt install ./database-engineering-studio_<version>_amd64.deb` |
| Linux (အခြား) | `database-engineering-studio_<version>_linux_amd64.tar.gz` | Extract လုပ်ပြီး binary ကို run ပါ (GTK 3 + WebKitGTK 4.1 လိုပါတယ်) |
| macOS | `database-engineering-studio_<version>_macos.dmg` | ဖွင့်ပြီး app ကို Applications ထဲ ဆွဲထည့်ပါ |
| macOS (zip) | `database-engineering-studio_<version>_macos_app.zip` | Unzip လုပ်ပြီး run ပါ |
| CLI (အားလုံး) | `dbes_<version>_<os>` | `PATH` ထဲ ထည့်ထားပါ ([§16](#16-command-line-dbes) ကို ကြည့်ပါ) |

လိုအပ်ချက်များ —

- **Windows** မှာ WebView2 runtime လိုပါတယ် (Windows 11 နဲ့ Windows 10 စက်အများစုမှာ ကြိုပြီး ပါပြီးသားပါ)။
- **Linux** မှာ GTK 3 နဲ့ WebKitGTK 4.1 လိုပါတယ် (`.deb` file မှာ ကြေညာထားပြီးသားပါ)။
- **macOS** build က universal ပါ (Apple Silicon + Intel နှစ်မျိုးလုံး ရပါတယ်)။

> **Build တွေက unsigned ပါ။** ပထမဆုံးအကြိမ် run တဲ့အခါ Windows SmartScreen က သတိပေးချက် ပြနိုင်ပါတယ် — **More info → Run anyway** ကို နှိပ်ပါ။ macOS မှာတော့ Gatekeeper ကြောင့် ပထမဆုံးအကြိမ်မှာ **app ကို right-click → Open** လုပ်ရပါမယ်။ Unsigned build တွေမှာ ဒါမျိုး ဖြစ်တတ်ပါတယ်၊ [ပြဿနာဖြေရှင်းခြင်း](#19-troubleshooting-and-faq) ကို ကြည့်ပါ။

<a id="2-first-run"></a>
## 2. ပထမဆုံးအကြိမ် ဖွင့်ခြင်း

![Data grid](images/grid.png)
*UI preview က sample data ပါ။*

ပထမဆုံးအကြိမ် ဖွင့်လိုက်တဲ့အခါ အဆင့် ၃ ဆင့်ပါတဲ့ **onboarding** အတိုလေး ပေါ်လာပါမယ် —

1. Database တစ်ခု ဒါမှမဟုတ် data file တစ်ခုကို **ချိတ်ဆက်ပါ**။
2. Table တွေကို grid ထဲမှာ **ကြည့်ရှုပါ**။
3. SQL၊ search နဲ့ tool တွေနဲ့ **Query / Explore လုပ်ပါ**။

ပြီးရင် ပိတ်လိုက်ပါ။ Command palette (`Ctrl+K` → "onboarding") ကနေ အချိန်မရွေး ပြန်ဖွင့်လို့ ရပါတယ်။

Window layout က ဒီလိုပါ —

- **Titlebar** — app နာမည်၊ လက်ရှိ session (profile · driver · read-only)၊ sidebar toggle၊ `Ctrl+K` search ခလုတ်။
- **Sidebar** — connection profile တွေ (group filter ပါပြီး)၊ pin လုပ်ထားတဲ့ table တွေ၊ row အရေအတွက် ခန့်မှန်းချက်ပါတဲ့ table စာရင်း။
- **Tab များ** — Data Grid၊ SQL Runner၊ Connections၊ Power၊ Explore (ဖွင့်ထားရင် ERD/Compare view တွေလည်း ပါပါတယ်)။
- **Status bar** — connection အခြေအနေ၊ driver/version၊ read-only အညွှန်း (အနီရောင်)၊ table/page/row/query ကြာချိန်၊ pending change တွေ။ Window ကျဉ်းသွားရင် ဒုတိယဦးစားပေး item တွေက အရင်ပျောက်သွားပြီး connection နဲ့ read-only ကတော့ အမြဲမြင်နေရပါမယ်။

နောက်ဆုံး session (profile၊ table၊ tab၊ query draft တွေ) က app ပြန်ဖွင့်တဲ့အခါ အလိုအလျောက် ပြန်ပေါ်လာပါမယ်။ **Remote database တွေကတော့ အလိုအလျောက် ချိတ်ဆက်မှာ မဟုတ်ပါဘူး** — ကိုယ်တိုင် နှိပ်ပြီး ချိတ်ရပါမယ်။ Local SQLite file တွေကတော့ ပြန်ပွင့်ပါတယ်။ Production profile တွေကို အလိုအလျောက် မချိတ်တာက တမင် ဒီဇိုင်းလုပ်ထားတာပါ။

Connection ပြတ်သွားရင် (server restart၊ network ပြဿနာ၊ SSH tunnel ပြတ်တာ) banner တစ်ခုပေါ်လာပြီး **Reconnect** လုပ်ဖို့ ပေးပါမယ်။ App က backoff နဲ့ အလိုအလျောက် ပြန်ကြိုးစားပါမယ် (1s/2s/4s/8s၊ အများဆုံး ၄ ကြိမ်)။ SSH tunnel နဲ့ read-only layer အားလုံးကို ပြန်တည်ဆောက်ပေးပါမယ်။ ပြန်ချိတ်ပြီးရင် read တွေက refresh ဖြစ်သွားပါမယ်။ ဒါပေမယ့် **write တွေကိုတော့ ဘယ်တော့မှ အလိုအလျောက် ပြန် retry မလုပ်ပါဘူး** — connection ပြတ်တဲ့အချိန်မှာ write တစ်ခု သေသွားရင် ရလဒ်ကို မသိနိုင်ကြောင်း app က ပြောပြပြီး ကိုယ်တိုင် စစ်ဆေးခိုင်းပါမယ်။

<a id="3-connections"></a>
## 3. Connection များ

![Connection များ](images/conn.png)
*UI preview က sample data ပါ။*

<a id="31-add-a-connection"></a>
### 3.1 Connection အသစ်ထည့်ခြင်း

**Connections → New connection** ကို ဖွင့်ပါ၊ ဒါမှမဟုတ် `Ctrl+K` နှိပ်ပြီး new-connection action ကို ရွေးပါ။ Form မှာ **Basic** field တွေက အပေါ်မှာရှိပြီး **Advanced** (TLS၊ schema၊ timeout၊ SSH) က ခေါက်ထားပါတယ်။

Support လုပ်တဲ့ driver တွေနဲ့ default port များ —

| Driver | Default port | မှတ်ချက် |
|---|---|---|
| SQLite | — | File path၊ native picker၊ ဒါမှမဟုတ် `.db` file ကို window ပေါ် drag & drop လုပ်ပါ |
| MySQL / MariaDB | 3306 | TLS + SSH tunnel support လုပ်ပါတယ် |
| PostgreSQL | 5432 | Schema field၊ TLS + SSH tunnel၊ Explore မှာ PostGIS/pgvector tool တွေ ပါပါတယ် |
| SQL Server | 1433 | Default schema က `dbo`၊ read-only မှတ်ချက်ကို [§18](#18-safety-read-only-means-read-only) မှာ ကြည့်ပါ |
| Oracle | 1521 | Database field = **service name** (သို့မဟုတ် `sid:<SID>`)၊ Advanced owner field က default login user ပါ၊ [§3.8](#38-oracle) ကို ကြည့်ပါ |
| Redis | 6379 | Explore ထဲက standalone browser၊ DB index field ပါပါတယ် |
| MongoDB | 27017 | Explore ထဲက standalone browser၊ database field ပါပါတယ် |

အဆင့်များ —

1. Driver ကို ရွေးပါ။
2. Host/port/database/user ဖြည့်ပါ (ဒါမှမဟုတ် SQLite file path ပေးပါ)။
3. Password ထည့်ပါ — **OS keyring** ထဲမှာ သိမ်းပါတယ် (Windows Credential Manager / macOS Keychain / Linux Secret Service)။ App database ထဲမှာဖြစ်စေ၊ plaintext အဖြစ်ဖြစ်စေ ဘယ်တော့မှ မသိမ်းပါဘူး။
4. Production ဒါမှမဟုတ် shared database ဆိုရင် **Read-only** ကို အမှန်ခြစ်ပါ။
5. လိုချင်ရင် **group** (Local / Staging / Prod / ကိုယ်ပိုင်အမည်) နဲ့ label အရောင် သတ်မှတ်ပါ။
6. **Test Connection** — server version၊ ကြာချိန်နဲ့ read-only အခြေအနေကို ပြပေးပါမယ်။
7. **Save** လုပ်ပြီး sidebar ထဲက profile ကို နှိပ်ပြီး ချိတ်ဆက်ပါ။

<a id="32-paste-a-connection-url"></a>
### 3.2 Connection URL paste လုပ်ခြင်း

`postgres://…`၊ `mysql://…`၊ `sqlserver://…` ဒါမှမဟုတ်
`oracle://user:pass@host:1521/service` URL ကို URL field ထဲ paste လုပ်လိုက်ရင် form က အလိုအလျောက် ဖြည့်သွားပါမယ်။ Password ကို backend ဘက်မှာ one-time draft token တစ်ခုနဲ့ ထုတ်ယူထားပြီး **UI ဆီ ဘယ်တော့မှ ပြန်မပို့ပါဘူး**။ Hostname ထဲမှာ `prod` ပါရင် read-only + အနီရောင် label ကို အလိုအလျောက် အကြံပြုပေးပါမယ် — သေချာတယ်ဆိုမှသာ ဖြုတ်ပါ။

<a id="33-read-only-profiles"></a>
### 3.3 Read-only profile များ

**Read-only** ကို အမှန်ခြစ်လိုက်ရင် profile ကို layer ၃ ခုမှာ lock လုပ်လိုက်ပါတယ် (UI၊ backend၊ database session)။ Production အတွက် အမြဲသုံးပါ။ အသေးစိတ်နဲ့ SQL Server ရဲ့ ကန့်သတ်ချက်ကို [§18](#18-safety-read-only-means-read-only) မှာ ကြည့်ပါ။

<a id="34-groups-colors-recent"></a>
### 3.4 Group၊ အရောင်နှင့် recent

- Profile တွေကို **Local / Staging / Prod** ဒါမှမဟုတ် ကိုယ်ပိုင်နာမည်တွေနဲ့ group ခွဲပါ။ Group တစ်ခုချင်းစီမှာ အရောင် ထားလို့ရပါတယ်။
- Profile များရင် sidebar ကို group အလိုက် filter လုပ်ပါ။
- Profile တစ်ခုကို ရွှေ့ချင်ရင် သူ့ရဲ့ group ကို ပြင်ပါ (အကြံပြုချက်တွေ ပြပေးပါမယ်)။
- Recent connection တွေက အရင်ဆုံးပေါ်ပြီး၊ မကြာခဏသုံးတဲ့ table တွေကို sidebar မှာ pin လုပ်ထားပါ။

### 3.4a Connections manager၊ favourite၊ explorer (Studio Phase 2)

- **Connections** studio: search၊ group သို့မဟုတ် **Favourites only** filter (favourite တွေ အရင်စီပြီး dashboard မှာလည်း ပေါ်ပါတယ်)။ Card ကို star နှိပ်ရင် favourite ဖြစ်ပြီး `app.db` ထဲ သိမ်းပါတယ်။
- **Duplicate** က profile ကို "<name> copy" အဖြစ် copy လုပ်ပါတယ်။ Password ကို OS keyring ထဲမှာ reference အသစ်နဲ့ copy လုပ်ပြီး ဘယ်တော့မှ မပြပါ။ Replica link နဲ့ last-used/test အခြေအနေကို copy မလုပ်ပါ။
- **Test** က နောက်ဆုံး ရလဒ်ကို profile အလိုက် မှတ်ထားပါတယ်။ Card နဲ့ dashboard မှာ failure တွေကို mapped error message နဲ့ ပြပါတယ် (secret ဘယ်တော့မှ မပါပါ)။ Connect/reconnect ရလဒ်ကလည်း ဒီ record ကို update လုပ်ပါတယ်။
- ချိတ်ထားတဲ့ card နဲ့ ညာဘက် inspector မှာ live **pool status** (open / in use / idle / waits) နဲ့ **Reconnect** ခလုတ် ပြပါတယ်။ Connect/query timeout ကို card တိုင်းမှာ ပြပြီး profile form ရဲ့ Advanced မှာ ပြင်ပါ။ မချိတ်ထားရင် pool status က n/a ပါ — ခန့်မှန်းပြီး မပြပါ။
- **Database Explorer** (sidebar): connection → database/schema → Tables / Views / Functions / Procedures / Triggers → column များ။ Routine နဲ့ column တွေက ချဲ့မှ lazy-load လုပ်ပါတယ်။ Routine group အောက်က note က driver အလိုက် ရိုးသားတဲ့ subset ကို ပြောထားပါတယ် (SQLite: trigger ပဲ)။ Object ကို နာမည်နဲ့ filter လုပ်ပါ။ Schema ကြီးရင် "Show more" နဲ့ စာမျက်နှာခွဲပြပါတယ်။ Table ကို right-click (သို့မဟုတ် menu ခလုတ်) လုပ်ရင် Open data / New query / ER diagram / Compare / Copy name / Properties ရပါတယ်။ Properties က inspector ကိုဖွင့်ပြီး column type နဲ့ PK/FK badge၊ index၊ row estimate၊ driver catalog က ပြရင် size (မပြရင် n/a) ပြပါတယ်။

<a id="35-tls"></a>
### 3.5 TLS

MySQL/PostgreSQL/SQL Server အတွက် TLS ကို **disable / preferred / required** ရွေးပြီး လိုချင်ရင် custom CA file ပေးလို့ရပါတယ်။ Redis/MongoDB ကတော့ mode က `required` ဖြစ်မှသာ TLS သုံးပါတယ်။ SSH tunnel နဲ့ ချိတ်ထားရင်တောင် TLS-required MySQL က တကယ့် hostname နဲ့ verify လုပ်နေပါသေးတယ်။ **Oracle** က မတူပါ — pure-Go driver က TCPS ကို စမ်းပြီး fallback ပြန်မလုပ်နိုင်ပါ၊ ဒါကြောင့် `preferred`/`disable` က plain ချိတ်ပြီး `required` က CA field ထဲက **wallet directory** နဲ့ TCPS သုံးပါတယ်။

<a id="36-ssh-tunnel"></a>
### 3.6 SSH tunnel

MySQL၊ PostgreSQL၊ SQL Server နဲ့ Oracle တို့ကို bastion host ကနေတစ်ဆင့် ချိတ်လို့ရပါတယ် —

1. **Advanced → SSH tunnel** မှာ tunnel ကို enable လုပ်ပါ။
2. SSH host/port/user ထည့်ပြီး **key file** ဒါမှမဟုတ် **password** auth ရွေးပါ (SSH password ကလည်း OS keyring ထဲပဲ သွားပါတယ်)။
3. Host key တွေကို `~/.ssh/known_hosts` နဲ့ တိုက်ပြီး verify လုပ်ပါတယ် — strict mode၊ ဒါမှမဟုတ် accept-new (ပထမဆုံးအကြိမ်မှာ ယုံကြည်လိုက်တာ) ပါ။ **ပြောင်းလဲသွားတဲ့ host key ကို အမြဲ ငြင်းပယ်ပါတယ်**။ ဒီ error မျိုး တွေ့ရင် ရပ်ပြီး `known_hosts` ကို မပြင်ခင် server တကယ် ပြောင်းသွားတာလား အရင် စစ်ဆေးပါ။

**Passphrase ခံထားတဲ့ key တွေကို support လုပ်ပါတယ်** (v0.8.0) —
ရွေးထားတဲ့ private key က encrypt လုပ်ထားတာဆိုရင် form ထဲမှာ **SSH
key passphrase** field ပေါ်လာပါတယ်။ Passphrase ကို တစ်ခါထည့်ပါ —
OS keyring (သို့မဟုတ် encrypted-file fallback) ထဲမှာပဲ သိမ်းပြီး
ပြန်ပြမပေးပါ (သိမ်းပြီးသားဆိုရင် `•••••• (saved — blank keeps
existing)` လို့ ပြပါတယ်)၊ **Clear passphrase** နဲ့ ဖျက်လို့ရပါတယ်။
Passphrase မပါတဲ့ key ဆိုရင် field အပို မပြပါ။ Passphrase မှားနေရင်
ရှင်းလင်းတဲ့ connection error ပြပါမယ် — profile မှာ ပြင်ပြီး ပြန်
connect လုပ်ပါ။

ကန့်သတ်ချက်များ — Redis/MongoDB profile တွေမှာ SSH tunnel မရှိပါဘူး။

<a id="38-oracle"></a>
### 3.8 Oracle

- **Database** field က Oracle **service name** ပါ (ဥပမာ
  `FREEPDB1`)၊ SID နဲ့ ချိတ်ချင်ရင် `sid:<SID>` လို့ ရေးပါ။
- Table တွေကို **owner** (schema) တစ်ခုအတွက် စာရင်းပြပါတယ် —
  Advanced owner field၊ သို့မဟုတ် အလွတ်ထားရင် login user ပါ။
  Grant ရှိတဲ့ အခြား schema ကို ကြည့်ချင်ရင် သတ်မှတ်ပါ။
- URL paste — `oracle://user:pass@host:1521/service`၊ လိုချင်ရင်
  `?sid=ORCL`၊ `?schema=OWNER`၊ `?wallet=/path/to/wallet` ပါ။
- Read-only Oracle profile တွေက connection တစ်ခုတည်းကို pin
  လုပ်ပြီး `SET TRANSACTION READ ONLY` run ပါတယ် — server က
  အဲဒီ transaction ထဲမှာ write တွေကို ငြင်းပါတယ်။ Snapshot ကို
  read တစ်ခုစီမတိုင်ခင် restart လုပ်ပါတယ်၊ ဒါကြောင့် data က
  fresh ဖြစ်နေပြီး အခြားသူတွေရဲ့ နောက်ပိုင်း DDL က read တွေကို
  မပျက်စေပါ။
  Session-level switch မရှိပါ၊ ဒါကြောင့် SELECT-only user က hard
  guarantee အဖြစ် ဆက်ရှိနေပါတယ် ([§18](#18-safety-read-only-means-read-only))။
- ရိုးသားတဲ့ ကန့်သတ်ချက်များ — Oracle မှာ empty string က NULL
  ပါ၊ EXPLAIN က `PLAN_TABLE` ကို ရေးပါတယ် (ဒါကြောင့်
  read-only profile မှာ ငြင်းပြီး app က ပြောပြပါတယ်)၊ backup
  file တွေက `DROP TABLE IF EXISTS … CASCADE CONSTRAINTS`
  (23ai+) သုံးပါတယ် — version အဟောင်းတွေအတွက် အဲဒီ line
  တွေ ဖယ်ပါ၊ တကယ့် Oracle backup အတွက် Data Pump ကို
  ပိုနှစ်သက်ပါ၊ DDL က implicitly commit လုပ်ပါတယ်၊ foreign
  key တွေမှာ `ON UPDATE` action မရှိပါ။

<a id="39-read-replicas"></a>
### 3.9 Read replica များ

**Advanced → Read replicas** မှာ ဒီ (primary) profile ရဲ့ replica
အဖြစ် save လုပ်ထားတဲ့ same-driver profile တွေကို အမှန်ခြစ်ပါ။
Connect လုပ်တဲ့အခါ —

- Grid browsing, search, SELECT, EXPLAIN, global search နဲ့
  export တွေက **ပထမဆုံး ရောက်နိုင်တဲ့ replica** ပေါ်မှာ run
  ပါတယ် — forced read-only ဖြစ်ပြီး replica တွေက သူတို့ရဲ့
  replica တွေဆီ ဘယ်တော့မှ chain မလုပ်ပါ။
- Write, DDL, import, restore နဲ့ backup တွေက **primary**
  ပေါ်မှာပဲ အမြဲ run ပါတယ်။
- Header က `reads → <replica>` badge ပြပြီး result တွေမှာ
  replica pill ပါပါတယ်၊ ဒါကြောင့် query ဘယ်မှာ run သလဲ
  မြင်နိုင်ပါတယ်။
- Replica တစ်ခုမှ မရောက်နိုင်ရင် — သို့မဟုတ် read အလယ်မှာ
  သေသွားရင် — read တွေက primary ဆီ fallback လုပ်ပြီး notice
  က ပြောပြပါတယ်။ SQL error တွေကို primary ပေါ်မှာ ဘယ်တော့မှ
  retry မလုပ်ပါ။ (Export က stream အလယ်မှာ သေသွားရင် တိတ်တိတ်
  restart မလုပ်ဘဲ fail ဖြစ်ပါတယ်၊ partial file ကို ဖယ်ပါတယ်။)
- Replication lag က သင် စီမံရမှာပါ — replica က primary ထက်
  နောက်ကျနေနိုင်ပါတယ်၊ ဒါကြောင့် အခုမှ ရေးလိုက်တဲ့ row တွေ
  read တွေမှာ မပေါ်သေးနိုင်ပါ။
- Redis/MongoDB profile တွေမှာ replica မရှိနိုင်ပါ၊ `dbes` CLI
  က primary ကိုပဲ အမြဲ သုံးပါတယ်။

<a id="37-where-passwords-live"></a>
### 3.7 Password တွေ ဘယ်မှာ သိမ်းသလဲ

Password တွေက OS keyring ထဲမှာ ရှိပါတယ်။ Keyring မရှိရင် (Secret Service မပါတဲ့ Linux setup တချို့မှာ) app က AES-256-GCM နဲ့ encrypt လုပ်ထားတဲ့ file တစ်ခုကို fallback အဖြစ် သုံးပြီး `0600` key file နဲ့ သိမ်းပါတယ်။ Connections tab ထဲမှာ သတိပေးချက်လည်း ပြပေးပါမယ်။ အဲဒီ fallback က OS keyring ထက် အားနည်းပါတယ် — ရနိုင်ရင် Secret Service provider တစ်ခု (ဥပမာ GNOME Keyring) install လုပ်ထားပါ။

<a id="4-browsing-data"></a>
## 4. Data ကြည့်ရှုခြင်း

1. ချိတ်ဆက်ပြီးရင် sidebar ထဲက table ဒါမှမဟုတ် view တစ်ခုကို နှိပ်ပါ။ ပြထားတဲ့ row အရေအတွက်က ခန့်မှန်းချက်သာဖြစ်ပြီး၊ အတိအကျအရေအတွက်ကိုတော့ တောင်းမှသာ ယူပေးပါမယ်။
2. Prev/Next နဲ့ **page လှန်ပါ**။ Page size ကို Settings မှာ ပြောင်းလို့ရပါတယ်။
3. Column header ကို နှိပ်ပြီး **sort လုပ်ပါ** (primary-key tie-breaker က paging ကို တည်ငြိမ်အောင် ထိန်းပေးပါတယ်)။ **Shift+click** နဲ့ sort key တွေ ထပ်ထည့်နိုင်ပါတယ် (asc → desc → ဖယ်ရှား)။ Toolbar မှာ လက်ရှိ sort စာရင်းကို ပြပြီး header တွေမှာ key နံပါတ် ပါပါတယ်။ Header ကို drag လုပ်ပြီး column **အစီအစဉ် ပြောင်းပါ**၊ ညာဘက်အစွန်းကို drag လုပ်ပြီး **အကျယ် ပြောင်းပါ** — အစီအစဉ်နဲ့ အကျယ်ကို table အလိုက် မှတ်ထားပေးပါတယ်။
4. **Quick search** က လက်ရှိ table ရဲ့ text column တွေကို filter လုပ်ပေးပါတယ်။
5. **Filters** က filter builder ကို ဖွင့်ပေးပါတယ် — column + operator (`=`၊ `!=`၊ `>`၊ `LIKE`၊ `IS NULL`၊ `IN`၊ `BETWEEN`၊ …) row တွေပါ။ Value တွေက bound parameter တွေဖြစ်ပြီး၊ raw `WHERE` စာသားကို ကိုယ်တိုင် ရိုက်ထည့်စရာ မလိုပါဘူး။
6. Cell တွေမှာ type ရှိပါတယ် — `NULL` က empty text နဲ့ မတူအောင် ပြပါတယ်၊ DECIMAL က precision အပြည့် ထိန်းထားတယ်၊ BLOB တွေက preview ပြတယ်၊ JSON ကို detect လုပ်ပေးပါတယ်။
7. **Row detail** — row တစ်ခုကို ဖွင့်ပြီး key-value pair တွေ၊ pretty JSON နဲ့ copy action တွေ ကြည့်ပါ — value copy လုပ်တာ၊ row ကို JSON အဖြစ်၊ row ကို `INSERT` အဖြစ် (dialect အလိုက် escaping မှန်မှန်နဲ့) copy လုပ်လို့ရပါတယ်။
8. **Foreign key များ** — FK cell ကို နှိပ်ရင် parent row ဆီ ခုန်သွားပါမယ်။ "Referenced by" က child table တွေကို အရေအတွက်နဲ့ ပြပေးပါတယ်။ Back stack နဲ့ ပြန်လာလို့ရပါတယ်။ FK cell ပေါ် **hover လုပ်ရင် (သို့မဟုတ် focus ပေးရင်)** grid မှာဖြစ်စေ row-detail drawer မှာဖြစ်စေ inline **parent-row preview** popover ကို အရင်ကြည့်လို့ရပါတယ် — cached single-row fetch တစ်ခုပဲ၊ navigation မလိုပါ။ `Esc` နဲ့ ပိတ်ပါတယ်။ Parent row မရှိရင် error မပြဘဲ မရှိကြောင်း ပြောပြပါမယ်။
9. **Column stats** — column header ကနေ ကြည့်ပါ — NULL %၊ distinct အရေအတွက်၊ min/max၊ max length (တောင်းမှသာ တွက်ပြီး cache လုပ်ထားပါတယ်)။
10. Column တွေကို table အလိုက် ဘယ်ဘက်မှာ freeze လုပ်ဖို့ **pin လုပ်ပါ**။ Row တွေကို primary key နဲ့ **bookmark လုပ်ပြီး** Power → Bookmarks ကနေ ပြန်ခုန်သွားပါ။
11. **Chart** — numeric result တွေမှာ chart view ဖွင့်ပြီး X/Y ရွေးကာ PNG/SVG download လုပ်ပါ။

Keyboard — arrow key တွေနဲ့ cell တွေကြား ရွှေ့ပါ၊ `Home`/`End` က row အစ/အဆုံး၊ `PgUp`/`PgDn` က ±10 row၊ `Enter` က edit လုပ်တာ (read-only ဆိုရင် ကြည့်တာ) ပါ။ [§17](#17-keyboard-shortcuts) ကို ကြည့်ပါ။

<a id="5-editing-data-safely"></a>
## 5. Data ကို လုံလုံခြုံခြုံ ပြင်ဆင်ခြင်း

ပြင်ဆင်မှုတိုင်းက စည်းမျဉ်းတစ်ခုတည်းကို လိုက်ပါတယ် — **ပြောင်းလဲခြင်း → SQL preview → confirm → transaction → audit log**။ Preview ကို confirm မလုပ်ခင် ဘာမှ မရေးပါဘူး။

1. Cell တစ်ခုကို နှိပ်ပြီး ပြင်ပါ (ဒါမှမဟုတ် focus ရနေတဲ့ cell ပေါ်မှာ `Enter` နှိပ်ပါ)။ အဲဒီအပြောင်းအလဲက **pending change** ဖြစ်သွားပါမယ် — status bar က pending change အရေအတွက်ကို ပြပေးပြီး `Ctrl+Z` က pending edit တွေကို undo လုပ်ပေးပါတယ်။
2. Insert၊ duplicate နဲ့ delete ကလည်း ဒီပုံစံအတိုင်းပါပဲ။ **Bulk edit** — row တွေ tick လုပ်ပြီး **Bulk edit** ကို ရွေးကာ column နဲ့ value (သို့မဟုတ် NULL) သတ်မှတ်ပါ။ ရွေးထားတဲ့ row တိုင်းအတွက် pending change တစ်ခု စီထားပြီး SQL preview → confirm → transaction → affected-row verification လမ်းကြောင်းအတိုင်းပဲ apply လုပ်ပါတယ်။
3. အဆင်သင့်ဖြစ်ရင် **SQL preview** ကို ဖွင့်ပါ — bound parameter တွေပါတဲ့ generate လုပ်ထားတဲ့ statement တွေကို ပြပေးပြီး၊ secret လိုမျိုး value တွေကို mask လုပ်ထားပါတယ်။
4. Apply လုပ်ဖို့ **confirm လုပ်ပါ**။ Backend က structured change တွေကနေ plan ကို ပြန်ဆွဲပါတယ် (UI က ပို့တဲ့ SQL စာသားကို ဘယ်တော့မှ execute မလုပ်ပါဘူး)၊ အားလုံးကို **transaction တစ်ခုတည်း**မှာ apply လုပ်ပြီး affected-row အရေအတွက်ကို verify လုပ်ပါတယ် — မမှန်ရင် rollback လုပ်လိုက်ပါမယ်။
5. Apply လုပ်လိုက်တဲ့ အပြောင်းအလဲတိုင်းကို local **audit log** ထဲ ရေးမှတ်ထားပါတယ်။

စည်းမျဉ်းများနှင့် ကန့်သတ်ချက်များ —

- **Primary key မရှိတဲ့** table တွေနဲ့ **view** တွေက grid ထဲမှာ read-only ပါ။ အကြောင်းရင်းကိုလည်း ပြပေးပါတယ်။ မဖြစ်မနေ ပြောင်းရမယ်ဆိုရင် SQL runner ကို သုံးပါ၊ destructive guard က စောင့်ကြည့်နေပါမယ်။
- **JSON column** တွေအတွက် tree editor ပါပါတယ် (key ထည့်/ဖြုတ်၊ leaf တွေ ပြင်)၊ ဒါ့အပြင် error position နဲ့ changed-paths diff ပါတဲ့ raw format/minify/validate လည်း ပါပါတယ်။ Pending → preview → transaction လမ်းကြောင်းအတိုင်းပဲ apply လုပ်ပါတယ်။
- **Read-only profile** ပေါ်မှာဆိုရင် editing အားလုံး ပိတ်ထားပြီး backend မှာလည်း ထပ်ပြီး ငြင်းပယ်ပါတယ်။

> Production data ကို ပြင်တာက production data ကို ပြင်တာပါပဲ။ Preview က SQL ကို ဖတ်ဖို့ နောက်ဆုံးအခွင့်အရေးပါ — ဖတ်ပါ။

![Demo: pending change, SQL preview, confirm](images/demo-sql-preview.gif)
*UI preview က sample data နဲ့ demo GIF ပါ။*

<a id="6-sql-runner"></a>
## 6. SQL runner

![SQL runner](images/sql.png)
*UI preview က sample data ပါ။*

- **Editor** — driver အလိုက် dialect၊ schema-aware autocomplete (table, column, function)၊ folding gutter၊ find & replace (`Ctrl+F`)၊ comment toggle (`Ctrl+/`) ပါတဲ့ CodeMirror 6 ပါ။ Settings မှာ **Vim keybinding** ကို ရွေးပြီး ဖွင့်လို့ရပါတယ် (normal/insert/visual၊ `Ctrl+Enter` ကတော့ run နေဦးမှာပါ)။
- **Run** — `Ctrl+Enter` က အားလုံး / selection / cursor အောက်က statement ကို run ပေးပါတယ်။ Multi-statement script တွေကို dialect အလိုက် လုံလုံခြုံခြုံ ခွဲပြီး၊ result ကို statement အလိုက် ပြပေးကာ error တွေ့ရင် ရပ်လိုက်ပါတယ်။
- Run နေတဲ့ query ကို toolbar ကနေ **cancel လုပ်ပါ**။ Telemetry က millisecond၊ row အရေအတွက်နဲ့ statement အမျိုးအစားကို ပြပေးပါတယ်။ သတ်မှတ်လို့ရတဲ့ result cap က UI ကို result အကြီးကြီးတွေကနေ ကာကွယ်ပေးပါတယ်။
- **Tab များ** — multi-tab scratchpad၊ tab တစ်ခုချင်းစီက **connection တစ်ခုတည်းနဲ့ ချိတ်ထား**ပါတယ် (chip မှာ connection၊ READ-ONLY badge၊ environment ပြပြီး tab ပြောင်းရုံနဲ့ tab ရဲ့ connection မပြောင်းပါ — execution က tab ရဲ့ bound connection ပေါ်မှာပဲ run ပြီး လိုရင် အဲ့ဒီကို reconnect လုပ်ပါတယ်)။ အလိုအလျောက် ပြန်ပေါ်လာပါတယ်။ `Ctrl+T`/`Ctrl+W` က အသစ်ဖွင့်/ပိတ်၊ `F2` က နာမည်ပြောင်းတာပါ။ Search/pin ပါတဲ့ **saved query များ** (`Ctrl+S` က save လုပ်ပါတယ်)။ **History** ကိုလည်း search လုပ်လို့ရပါတယ်။ Toolbar မှာ tab အလိုက် **timeout (s)** override ရှိပါတယ် (0/အလွတ် = profile/settings default၊ profile timeout နဲ့ ကန့်သတ်ထားပါတယ်)။
- **Parameter များ** — `:name` သို့မဟုတ် `?` placeholder ရေးထားရင် run လုပ်တဲ့အခါ တန်ဖိုးတစ်ခုချင်းစီကို မေးပါတယ် (text/number/bool/date သို့မဟုတ် NULL)။ တန်ဖိုးတွေက **driver parameter အဖြစ် bind** လုပ်တာဖြစ်လို့ SQL စာသားထဲ ဘယ်တော့မှ မဝင်ပါ၊ history/audit log ထဲလည်း မရေးပါ။
- **Transaction များ** — **Begin transaction** က explicit transaction ကို tab နဲ့ သူ့ရဲ့ bound connection မှာ pin ထားပါတယ်။ အဲ့ဒီ tab ထဲက statement တွေက **Commit** သို့မဟုတ် **Rollback** မလုပ်မချင်း transaction ထဲမှာ run ပါတယ် (result pill: `transaction`)။ Bar မှာ connection၊ statement အရေအတွက်၊ စတင်ချိန်နဲ့ driver honesty note ပြပါတယ် (PostgreSQL/SQLite: DDL transactional; MySQL/Oracle: DDL implicit commit; SQL Server: partial)။ Tab ပိတ်၊ disconnect၊ reconnect လုပ်ရင် အလိုအလျောက် **rollback** လုပ်ပါတယ်။ Read-only connection က write transaction စလို့ မရပါ။ Transaction ဖွင့်ထားချိန်မှာ tab ကို တခြား connection နဲ့ ပြန်ချိတ်တာ ပိတ်ထားပါတယ်။ Begin/commit/rollback နဲ့ SQL-runner mutation တွေကို audit log ထဲ ရေးပါတယ် (placeholder ပဲ)။
- **Result grid** — column header ကို click လုပ်ရင် sort၊ row filter၊ pagination၊ column visibility toggle၊ cell ကို click လုပ်ရင် copy၊ row တစ်ခုလုံး copy လုပ်လို့ရပါတယ်။ Result က ဒီမှာ read-only ပါ။ ပြင်ချင်ရင် Data Studio ရဲ့ structured preview လမ်းကြောင်းက သွားပါ။
- **Command palette** — `Ctrl+K` က table၊ column၊ saved query နဲ့ action တွေဆီ ခုန်သွားပေးပြီး shortcut တွေပါ ပြပေးပါတယ်။
- **Format** ခလုတ်က SQL ကို format လုပ်ပေးပါတယ် (keyword casing၊ clause layout)။ Explore ထဲက linter က anti-pattern တွေကို ထောက်ပြပေးပါတယ် ([§12](#12-explore) ကို ကြည့်ပါ)။
- **Destructive guard** — top-level `WHERE` မပါတဲ့ `UPDATE`/`DELETE` ဆိုရင် အနီရောင် သတိပေးချက် ပြပါတယ်။ `DROP`/`TRUNCATE`/`ALTER` ဆိုရင် table နာမည်ကို ရိုက်ထည့်ရပါမယ်။

<a id="explain-and-the-index-advisor"></a>
### EXPLAIN နှင့် index advisor

- **Explain** က cost bar၊ row ခန့်မှန်းချက်တွေနဲ့ sequential/full scan တွေပေါ်မှာ အဝါရောင် သတိပေးချက်ပါတဲ့ plan tree ကို ပြပေးပါတယ်။ Raw plan toggle လည်း ပါပါတယ်။ **Analyze** (တကယ့်ကြာချိန်) က SELECT-only ဖြစ်ပြီး မ�run ခင် သတိပေးပါတယ်။
- Scan တစ်ခုကို ပြင်လို့ရမယ်လို့ ထင်ရင် **index advisor** က filter/join/order column တွေကနေ index တစ်ခု အကြံပြုပေးပြီး အကျိုးကျေးဇူးကို ရိုးရိုးသားသား qualitative အနေနဲ့ ပြောပြပါတယ် (မရှိတဲ့ speedup ကိန်းဂဏန်းတွေ တီထွင်မပြောပါဘူး)။ တစ်ချက်နှိပ်ရုံနဲ့ `CREATE INDEX` ကို apply မလုပ်ခင် preview ပြပေးပါမယ်။
- Table အလိုက် **Indexes** က ရှိပြီးသား index တွေ၊ duplicate နဲ့ redundant prefix တွေ၊ index မရှိတဲ့ foreign key တွေနဲ့ server က ပြပေးတဲ့နေရာမှာ usage stat တွေကို စာရင်းပြပေးပါတယ် (PostgreSQL `pg_stat_user_indexes`၊ MySQL performance_schema က best-effort၊ SQLite ကတော့ ရိုးရိုးသားသား n/a ပါ)။

<a id="ai-sql-assistant-optional-bring-your-own-key"></a>
### AI SQL assistant (ရွေးချယ်ခွင့်ရှိပြီး ကိုယ့် key ကိုယ်ယူလာရပါမယ်)

**Ask AI** က local Ollama/LM Studio အပါအဝင် OpenAI-compatible endpoint တိုင်းနဲ့ အလုပ်လုပ်ပါတယ်။ API key က keyring ထဲမှာပဲ ရှိပါတယ်။ **Schema metadata + သင့်မေးခွန်းကိုပဲ ပို့ပါတယ် — row data ကို ဘယ်တော့မှ မပို့ပါဘူး။** Generate လုပ်ထားတဲ့ SQL ကို preview card အဖြစ် ပြပေးပြီး အလိုအလျောက် ဘယ်တော့မှ မမောင်းပါဘူး။ ကိုယ်တိုင် run တဲ့အခါမှာလည်း destructive guard က အလုပ်လုပ်နေပါသေးတယ်။

<a id="code-generation"></a>
### Code generation

Table တစ်ခုခုကနေ **Laravel Model** (fillable/casts/relation တွေ)၊ **Go struct** ဒါမှမဟုတ် **TypeScript interface** generate လုပ်ပါ — result ကို copy လုပ်ပါ ဒါမှမဟုတ် save လုပ်ပါ။

<a id="visual-query-builder"></a>
### Visual Query Builder

**Builder** tab က SQL မရိုက်ဘဲ SELECT တစ်ခု ဆောက်ပေးပါတယ် —

1. Table တွေကို canvas ပေါ် ထည့်ပါ (drag လုပ်ပါ၊ ဒါမှမဟုတ် **Add** ခလုတ်)၊ လိုတဲ့ column တွေ အမှန်ခြစ်ပါ။ **DISTINCT** က checkbox ပါ။
2. ဒုတိယ table မှာ canvas ပေါ်က table ဆီ foreign key ရှိရင် join ကို အကြံပြုပေးပါတယ် (`orders.user_id = users.id`) — INNER / LEFT / RIGHT / FULL / CROSS ရွေးပါ။
3. **WHERE** condition တွေ ထည့်ပါ (column + operator + value၊ value တွေက bound parameter တွေပါ)၊ အောက်က control တွေကနေ GROUP BY / HAVING / ORDER BY / LIMIT ဆောက်ပါ။
4. Generate လုပ်ထားတဲ့ SQL က dialect မှန်တဲ့ quoting နဲ့ live update ဖြစ်ပါတယ်။ **Run (read-only)** က read-only query အဖြစ် run ပြီး grid ပြပေးပါတယ်။ **Open in SQL Runner** က editor ဆီ ပို့ပေးပါတယ်။ **Copy SQL** နဲ့ **Save query** ကတော့ နာမည်အတိုင်းပါပဲ။

ကန့်သတ်ချက် — builder က SELECT statement တွေပဲ generate လုပ်ပါတယ်။ ဘယ်တော့မှ မရေးပါ — edit တွေက [§5](#5-editing-data-safely) က pending → preview → confirm လမ်းကြောင်းကပဲ သွားရပါတယ်။

<a id="query-result-diff"></a>
### Query-result diff

SELECT နှစ်ခုရဲ့ result တွေကို (ဥပမာ staging vs production၊ ဒါမှမဟုတ် migration မတိုင်ခင်/ပြီးနောက်) key column တွေနဲ့ နှိုင်းယှဉ်ပါ —

1. Power၊ Explore ကနေ **Query diff** ကို ဖွင့်ပါ၊ ဒါမှမဟုတ် SQL Runner က **Diff results** ကို သုံးပါ။
2. Source SELECT တစ်ခု၊ target SELECT တစ်ခု (သူ့ connection အလိုက်) နဲ့ row တစ်ခုကို သတ်မှတ်တဲ့ key column တွေ ပေးပါ။
3. **Run diff** လုပ်ပါ — row တွေကို **added** (source မှာပဲ ရှိ)၊ **removed** (target မှာပဲ ရှိ)၊ **changed** လို့ ခွဲပြပြီး ပြောင်းထားတဲ့ cell တွေကို target → source ပြပေးပါတယ်။ Diff ကို CSV/JSON export လုပ်လို့ရပါတယ်။

ကန့်သတ်ချက် — ဒါက read-only နှိုင်းယှဉ်မှုသက်သက်ပါ — ဘယ်တော့မှ မရေးပါ၊ sync မလုပ်ပါ။ Connection နှစ်ခုကြား ကွာခြားချက်တွေ apply လုပ်ဖို့ Power tool များက **Data diff + sync** ကို သုံးပါ ([§11](#11-power-tools)) — preview-token + transaction safety လမ်းကြောင်း ပါပါတယ်။

### Advanced query workspace (v0.9.0)

Editor အောက်က **Query workspace** card မှာ section သုံးခု ပါပါတယ် —

- **Presets** — လက်ရှိ tab ကို အမည်၊ tag တွေနဲ့ **Bookmark** (အပေါ်ဆုံးမှာ pin) / **Template** flag တွေပါတဲ့ preset အဖြစ် save လုပ်ပါ။ Tag၊ bookmarked၊ template အလိုက် search/filter လုပ်လို့ရပါတယ်။ **Insert** က SQL ကို editor ထဲ ထည့်ပြီး **Run** က execute လုပ်ပါတယ်။ Built-in template တွေ (rows since date, count by group, search text column) ကို insert လုပ်လို့ ဒါမှမဟုတ် ကိုယ်ပိုင် template အဖြစ် save လုပ်လို့ ရပါတယ်။
- **Parameterized preset** — SQL ထဲမှာ `:name` placeholder တွေ ရေးပါ (ဥပမာ `WHERE city = :city AND total > :min_total`)။ Preset ကို run လုပ်တဲ့အခါ app က parameter တစ်ခုချင်းစီကို မေးပြီး တန်ဖိုးတွေကို **driver parameter အဖြစ် bind** လုပ်ပါတယ် — SQL စာသား၊ history၊ audit log ထဲ ဘယ်တော့မှ မဝင်ပါ။ Preview/Insert rendered က escaped-literal rendering ကို review အတွက်ပဲ ပြပါတယ်။ Number တွေက number အဖြစ် parse ဖြစ်ရမှာဖြစ်ကာ statement က destructive-statement guard နဲ့ read-only check တွေကို ဆက်ဖြတ်ရပါတယ်။ မေးထားတဲ့ တန်ဖိုးတွေကို ဘယ်တော့မှ မသိမ်းပါ။ Template တွေထဲက `:table_name` လို placeholder တွေက identifier အတွက်ဖြစ်လို့ insert လုပ်ပြီးရင် လက်နဲ့ အစားထိုးပါ — prompt တွေက တန်ဖိုးအတွက်ပါ။
- **Plan compare** — statement B ကို ထည့်ပြီး (A က လက်ရှိ tab ကို default ယူပါတယ်) **Compare plans** လုပ်ပါ။ Statement နှစ်ခုလုံးကို plain EXPLAIN လုပ်ပြီး (ဘာမှ execute မဖြစ်; ANALYZE ကို ဒီမှာ ဘယ်တော့မှ မသုံး) plan tree တွေကို ဘေးချင်းယှဉ်ပြကာ A မှာပဲ ရှိတဲ့၊ B မှာပဲ ရှိတဲ့၊ cost/rows ပြောင်းတဲ့ node တွေကို highlight လုပ်ပြီး root-cost အပြောင်းအလဲကိုပါ ပြပါတယ်။
- **Timeline** — local history ကနေ မကြာသေးတဲ့ execution တွေရဲ့ ကြာချိန် chart (avg, p95, max; fail တွေကို အနီရောင်) ကို လက်ရှိ profile ဒါမှမဟုတ် profile အားလုံးအတွက် ပြပါတယ်။ Run တစ်ခုကို click လုပ်ရင် SQL ကို insert လုပ်ပေးပါတယ်။

Execution တိုင်းကလည်း result တွေအပေါ်မှာ ကိုယ်ပိုင် **result tab** (Run 1, Run 2, … အချိန်နဲ့ ကြာချိန်ပါ) နဲ့ ကျန်တာကြောင့် ပြန် run စရာမလိုဘဲ run တွေကြား လှန်ကြည့်လို့ရပါတယ်။ Result tab တွေကို query tab တစ်ခုမှာ ၁၀ ခု cap လုပ်ထားပြီး တစ်ခုချင်း ပိတ်လို့ ဒါမှမဟုတ် နောက်ဆုံးတစ်ခုပဲ ထားလို့ ရပါတယ်။

<a id="7-import-and-export"></a>
## 7. Import နှင့် export

<a id="import-csv--excel--json"></a>
### Import (CSV / Excel / JSON / Parquet)

1. **Import data** ကို ဖွင့်ပါ (grid toolbar ရဲ့ **More** menu၊ ဒါမှမဟုတ် `Ctrl+K`)။ SQL dump တွေအတွက်တော့ **Restore backup** ကို သုံးပါ (statement preview + typed confirm)။
2. `.csv`၊ `.xlsx`၊ `.json`/`.ndjson` ဒါမှမဟုတ် `.parquet` file တစ်ခု ရွေးပါ။ Delimiter/BOM နဲ့ header တွေကို sniff လုပ်ပေးပါတယ်။ Excel ဆိုရင် ဘယ် sheet လဲ မေးပါမယ်။ JSON nested value တွေက JSON text ဖြစ်သွားပြီး JSON/Parquet `null` က `NULL` အတိုင်းပဲ ကျန်ပါတယ်။ Parquet repeated/nested value တွေက JSON array text အဖြစ်၊ raw byte တွေက base64 အဖြစ် import ဖြစ်ပြီး preview မှာ ဖော်ပြထားပါတယ်။
3. Preview နဲ့ ခန့်မှန်းထားတဲ့ type တွေကို ပြန်စစ်ပါ။ Column တွေကို ရှိပြီးသား table ထဲ map လုပ်ပါ ဒါမှမဟုတ် အသစ်တစ်ခု ဖန်တီးပြီး column တိုင်းရဲ့ type ကို သတ်မှတ်ပါ။
4. Column အလိုက် **transform** တွေက type conversion မတိုင်ခင် run ပြီး pipe နဲ့ ခြားထားပါတယ် — `trim`၊ `upper`၊ `lower`၊ `title`၊ `collapse-space`၊ `null-if-empty`၊ `null-if:<value>`၊ `default:<value>`၊ `replace:<old>=><new>`၊ `prefix:`/`suffix:`၊ `date:date|datetime|iso` (slash date ကို ရက်-လ-နှစ် အဖြစ် ဖတ်ပါတယ်)၊ `round:<places>`၊ `abs`။ `default:` ကလွဲလို့ NULL က NULL အတိုင်းပဲ ကျန်ပါတယ်။ မသိတဲ့ rule ကို လျစ်လျူမရှုဘဲ ငြင်းပယ်ပါတယ်။
5. **Duplicate ဖယ်ရှားခြင်း** (ပထမဆုံး row ကို ထားပါတယ်) — mapped column အားလုံး သို့မဟုတ် သတ်မှတ်ထားတဲ့ target column တွေနဲ့ key လုပ်ပါတယ်။
6. **Preview plan (dry run)** က mapping/transform/conversion/duplicate စည်းမျဉ်းအတိအကျနဲ့ file ကို scan လုပ်ပြီး valid အရေအတွက်၊ row error တွေနဲ့ transform လုပ်ပြီးသား sample ကို ပြပေးပါတယ် — ဘာမှ မရေးပါဘူး (scan ကို row 200,000 မှာ ကန့်သတ်ထားပြီး ထိရင် ဖော်ပြပါတယ်)။
7. Error row တွေကို **skip လုပ်မလား** ဒါမှမဟုတ် error တွေ့ရင် **abort လုပ်မလား** ရွေးပြီး import လုပ်ပါ။ Progress + cancel ပြပေးပြီး row အလိုက် error report ရပါမယ်။ Import တွေက transactional ဖြစ်လို့ abort လုပ်ရင် rollback ပြန်လုပ်ပါတယ်။

<a id="export"></a>
### Export

လက်ရှိ page၊ filter လုပ်ထားတဲ့ set၊ ဒါမှမဟုတ် SELECT result တစ်ခုကို **CSV / Excel `.xlsx`** (typed cell တွေ၊ bold လုပ်ထားတဲ့ frozen header) / **JSON array / NDJSON / SQL INSERT / Parquet** အဖြစ် export လုပ်ပါ။ Export တွေက progress + cancel နဲ့ stream လုပ်ပြီး၊ cancel လုပ်ရင် partial file တွေကို ဖျက်ပစ်ပါတယ်။ CSV/Excel cell တွေအတွက် spreadsheet formula-injection escaping ကို apply လုပ်ထားပါတယ်။ Parquet export (pure Go၊ CGO မလို) က integer/double/boolean type တွေကို ထိန်းထားပြီး decimal၊ date နဲ့ JSON က exact text အဖြစ် export ဖြစ်ပါတယ်။ Declared type ထဲ မဆန့်တဲ့ value က တိတ်တိတ် NULL မဖြစ်ဘဲ export ကို fail ဖြစ်စေပါတယ်။

<a id="scheduled-export"></a>
### Scheduled export

Power tool တွေထဲမှာ schedule တွေ ဖန်တီးပါ — hourly/daily/weekly၊ table ဒါမှမဟုတ် query၊ format (CSV/JSON/XLSX/SQL dump)၊ target folder၊ `{table}_{date}_{time}` လိုမျိုး filename template ပါ။ **Run now**၊ နောက်ဆုံး run အခြေအနေနဲ့ run history လည်း ပါပါတယ်။

> Schedule တွေက **app ပွင့်နေတဲ့အချိန်မှာပဲ** run ပါတယ် — ပိတ်ထားရင် background daemon မရှိပါဘူး။ လွတ်သွားတဲ့ run တစ်ခုက နောက်တစ်ကြိမ် ဖွင့်တဲ့အခါ တစ်ကြိမ် fire လုပ်ပါမယ်။ Password တွေက keyring ထဲမှာပဲ ရှိပါတယ်။

<a id="8-backup-and-restore"></a>
## 8. Backup နှင့် restore

<a id="backup--dump"></a>
### Backup / dump

Toolbar ရဲ့ **More** menu ကနေ လုပ်ပါ — SQLite က consistent copy ရပါတယ် (`VACUUM INTO`)။ MySQL/PostgreSQL က DDL + data ကို stream လုပ်ပါတယ် (PostgreSQL မှာ foreign key တွေ ပါပါတယ်)။ Progress + cancel ပါပြီး filename မှာ timestamp ပါပါတယ်။

<a id="restore"></a>
### Restore

1. **Restore** ကို ဖွင့်ပြီး dump file တစ်ခု ရွေးပါ။ Support လုပ်တာတွေက — app dump တွေ၊ mysqldump (`DELIMITER` အပါအဝင်)၊ pg_dump plain (`COPY … FROM stdin` အပါအဝင်)၊ SQLite `.dump` နဲ့ database file တွေပါ။
2. **Preview** ကို ပြန်စစ်ပါ — statement အရေအတွက်၊ ထိခိုက်မယ့် table တွေ၊ destructive statement တွေကို highlight လုပ်ပြထားပါတယ်။
3. Confirm လုပ်ဖို့ **target profile နာမည်**ကို ရိုက်ထည့်ပါ။ Prod label တပ်ထားတဲ့ target တွေဆိုရင် အပို confirmation တစ်ခု ထပ်လိုပြီး **read-only target တွေကိုတော့ ငြင်းပယ်ပါတယ်**။
4. Progress ကို ကြည့်ပါ။ Cancel လုပ်ရင် လုံလုံခြုံခြုံ ရပ်သွားပါမယ်။ Error ဖြစ်ရင် restore က ရပ်ပြီး statement ဘယ်နှစ်ခု run ပြီးသွားပြီလဲ အတိအကျ report လုပ်ပါမယ်။ အားလုံးကို audit-log လုပ်ထားပါတယ်။

> MySQL DDL က implicit commit လုပ်တာကြောင့် မအောင်မြင်တဲ့ MySQL restore တစ်ခုက **တစ်စိတ်တစ်ပိုင်း apply ဖြစ်သွားနိုင်ပါတယ်**။ Report က ဘယ်လောက်ထိ ရောက်သွားပြီလဲ ပြောပြပါမယ် — ပြန်မကြိုးစားခင် target ကို စစ်ပါ။ Target ကို အမြဲ အရင် backup ယူထားပါ။

<a id="9-table-designer-and-erd"></a>
## 9. Schema Designer, table designer နှင့် ERD

<a id="table-designer--ddl-editor"></a>
### Table designer / DDL editor

- **Table ဖန်တီးခြင်း** — dialect အလိုက် type၊ length/precision/scale၊ nullable၊ literal default၊ primary key / autoincrement၊ unique၊ foreign key တွေပါတဲ့ column တွေပါ။
- **Alter လုပ်ခြင်း** — column ထည့်/ဖြုတ်/နာမည်ပြောင်း၊ table နာမည်ပြောင်း၊ index ထည့်/ဖြုတ်၊ foreign key ထည့်တာတွေပါ။
- Backend က structured input ကနေ DDL generate လုပ်ပါတယ် (UI က raw DDL ကို ဘယ်တော့မှ မပို့ပါဘူး)၊ **SQL preview** ပြပေးပြီး drop တွေအတွက် ရိုက်ထည့်ရတဲ့ confirmation လိုပါတယ်။ Read-only profile တွေကို ငြင်းပယ်ပြီး အပြောင်းအလဲတွေကို audit-log လုပ်ထားပါတယ်။
- Support မလုပ်တဲ့ alter တွေကို တိတ်တိတ်လေး rebuild လုပ်မယ့်အစား အကြောင်းရင်းနဲ့တကွ ငြင်းပယ်ပါတယ် — ဥပမာ ရှိပြီးသား SQLite table တစ်ခုထဲ foreign key ထည့်တာမျိုးပါ။

<a id="erd"></a>
### Schema Designer (visual canvas)

Connection ဖွင့်ထားပြီး **Schema Designer** ကို ဖွင့်ပါ။ ချိတ်ထားတဲ့
schema ကို draft diagram အဖြစ် reverse-engineer လုပ်ပေးပါတယ် — PK/FK/
unique/index badge ပါတဲ့ table တွေ၊ 1-1 / 1-N label ပါတဲ့ relationship
edge တွေ၊ view တွေကို read-only အဖြစ် ပြပေးပါတယ်။

- **စီစဉ်ခြင်း** — table တွေကို drag လုပ်ပါ (grid snap ရွေးလို့ရပါတယ်)၊
  pan/zoom၊ **Fit**၊ **Auto-layout**၊ minimap၊ Shift-click/Shift-drag
  multi-select၊ search highlight (Enter နှိပ်ရင် table ဆီ ခုန်သွားပါတယ်)၊
  table ကို double-click လုပ်ရင် data ဖွင့်ပေးပါတယ်။
- **Draft ပြင်ခြင်း** — **New table**၊ inspector column/index editor၊
  **Relationship** (1-N၊ unique FK column နဲ့ 1-1၊ junction table နဲ့
  M-N)၊ ဒါမှမဟုတ် column handle ကနေ တခြား column ဆီ drag လုပ်ပါ။
  Delete က drop ကို stage လုပ်ပြီး **Undo/Redo** (Ctrl+Z / Ctrl+Y) က
  ပြင်သမျှကို cover လုပ်ပါတယ်။ Keyboard အစားထိုး — table list +
  arrow key/nudge button၊ relationship form၊ inspector form တွေရှိလို့
  drag မလိုပါဘူး။
- **Draft bar** — stage လုပ်ထားတဲ့ အပြောင်းအလဲတွေကို validation
  issue တွေနဲ့အတူ (orphan foreign key၊ type မကိုက်ညီမှု၊ primary key
  မရှိမှု) ပြပေးပါတယ်။ **Preview SQL** က DDL အတိအကျကို ပြပေးပြီး
  destructive change တွေအတွက် `DROP` လို့ ရိုက်ထည့်ရပါမယ်။
  **Apply** က dialect က support လုပ်ရင် transaction တစ်ခုတည်းနဲ့
  run ပါတယ် (MySQL/Oracle က အစဉ်လိုက် apply လုပ်ပြီး အဲဒီအတိုင်း
  ပြောပြပါတယ်)၊ မတိုင်ခင် schema snapshot ဖမ်းထားဖို့ ရွေးလို့ရပါတယ်။
  Read-only connection တွေက design/preview လုပ်လို့ရပေမယ့် apply
  လုပ်လို့ မရပါဘူး။ ရှိပြီးသား column ရဲ့ type/nullability/default/PK
  ပြောင်းတာနဲ့ FK ဖြုတ်တာကို အကြောင်းရင်းနဲ့တကွ ငြင်းပယ်ပါတယ် —
  တိတ်တိတ်လေး table rebuild လုပ်မယ့်အစား migration လိုပါတယ်။
- **Save/load** — diagram ကို နာမည်ပေးပြီး **Save diagram** လုပ်ပါ
  (connection အလိုက် app.db ထဲ သိမ်းပါတယ်)၊ နောက်မှ load လုပ်ပြီး
  live schema နဲ့ ဘယ်လို ကွာခြားလဲ ကြည့်ပါ။ **Schema history** က
  snapshot တွေကို ပြပေး/ဖမ်းပေးပါတယ်။
- **Export** — PNG၊ SVG၊ ဒါမှမဟုတ် PDF (via print — print dialog ထဲမှာ
  Save as PDF ရွေးပါ)။ **Generate SQL** က diagram ကို ရွေးထားတဲ့
  dialect အတွက် CREATE TABLE/INDEX SQL အဖြစ် ထုတ်ပေးပါတယ်
  (export သက်သက်ပါ၊ အဲဒီ button က execute မလုပ်ပါဘူး)။

Read-only ERD graph ကို ဒီ canvas နဲ့ အစားထိုးထားပါတယ်၊ schema-doc
export မှာတော့ ERD SVG ပါနေတုန်းပါပဲ။

<a id="10-schema-compare-and-migrations"></a>
## 10. Schema compare နှင့် migration များ

1. **Compare** ကို ဖွင့်ပြီး connection နှစ်ခု ရွေးပါ။
2. ကွာခြားချက်တွေကို ပြန်စစ်ပါ — table၊ column၊ index၊ foreign key တွေပါ။
3. Migration SQL ကို preview ကြည့်ပါ — compare က **အလိုအလျောက် ဘယ်တော့မှ apply မလုပ်ပါဘူး**။
4. **Migration generator** — diff ကို plain SQL၊ **Laravel migration** (PHP up/down)၊ **Goose**၊ ဒါမှမဟုတ် **golang-migrate** up/down file တွေအဖြစ် save လုပ်ပါ။

Down migration တွေက best-effort ပါ — ပြန်လှန်ဖို့ မလုံခြုံတဲ့နေရာတွေမှာ (drop တွေ၊ type အပြောင်းအလဲတွေ) generator က မှန်းဆမယ့်အစား ရိုးသားတဲ့ TODO comment တွေ ထားခဲ့ပါတယ်။

### Schema snapshot များ (v0.9.0)

Schema compare အောက်က **Schema snapshots** က profile တစ်ခုရဲ့ schema version history ကို ထားပေးပါတယ် —

1. ချိတ်ဆက်ပြီး (read-only လည်း ရပါတယ်) "before orders migration" လို အမည် ထည့်ချင်ထည့်ကာ **Capture snapshot** လုပ်ပါ။ Schema metadata (table, column, index, foreign key များ — row data ဘယ်တော့မှ မပါ) ကို အချိန်နဲ့ canonical schema ရဲ့ SHA-256 hash နဲ့အတူ app.db ထဲမှာ သိမ်းပါတယ်။ Profile တစ်ခုမှာ နောက်ဆုံး snapshot ၁၀၀ ခု ထားပြီး hash က အရင်တစ်ခုနဲ့ တူတဲ့ capture တွေကို "no schema change" လို့ မှတ်သားပါတယ်။
2. Timeline ထဲမှာ snapshot တစ်ခုကို **A** (လိုချင်တဲ့ schema)၊ နောက်တစ်ခုကို **B** (target) လို့ မှတ်ပြီး **Diff snapshots** လုပ်ပါ ဒါမှမဟုတ် ကြားမှာ **Migration preview** (plain SQL, Laravel, Goose, golang-migrate) ထုတ်ပါ။ Schema-compare engine ကို ပြန်သုံးထားပြီး offline အလုပ်လုပ်ပါတယ် — connection မလိုပါ။ အမြဲလိုပဲ migration က preview သက်သက်ဖြစ်ပြီး auto-apply ဘယ်တော့မှ မလုပ်ပါ။
3. Snapshot မည်သည့်ဟာကိုမဆို JSON အဖြစ် **Export** လုပ်ပြီး မျှဝေ/archive လုပ်လို့ရပြီး **Import file** / **Paste JSON** က ပြန်ယူလာပေးပါတယ် (timeline filter မှာ ရွေးထားတဲ့ profile နဲ့ ချိတ်ပြီး ဒါမှမဟုတ် unlinked)။ Hash ကို import လုပ်ထားတဲ့ အကြောင်းအရာကနေ ပြန်တွက်တာကြောင့် stored hash ကို ပြင်ထားတဲ့ file ကို ယုံမယ့်အစား timeline ထဲမှာ မှတ်သားပြပါတယ်။

<a id="11-power-tools"></a>

### Schema Comparison & Migration Studio

**Migration Studio** tab က compare လုပ်ပြီး apply လုပ်တဲ့ workflow အပြည့်အစုံပါ။
**Source** က လိုချင်တဲ့ schema၊ **Target** က ပြောင်းရမယ့်ဘက်ပါ။ တစ်ဖက်စီဟာ
connection လည်း ဖြစ်နိုင်တယ်၊ သိမ်းထားတဲ့ snapshot လည်း ဖြစ်နိုင်တယ်။
**Dev vs Prod**၊ **Local vs Remote**၊ **Snapshot A vs B** preset တွေရှိပြီး
နှစ်ဖက်စလုံးမှာ LOCAL / STAGING / PROD pill တွေ ပြထားပါတယ်။

1. **Compare** — diff tree မှာ + ထပ်ထည့် / − ဖယ်ရှား / ~ ပြင်ဆင် ဆိုပြီး
   table, column (type, null ရ/မရ, default), index, foreign key,
   primary key, view definition နဲ့ driver က ပြပေးနိုင်တဲ့ routine တွေကို
   ပြပါတယ်။ Routine body နဲ့ check constraint တွေကို introspect မလုပ်နိုင်ဘူးဆိုတာ
   screen မှာ ရိုးရိုးသားသား ရေးထားပါတယ်။ မရွှေ့ချင်တဲ့ change တွေမှာ
   **ignore** ကို အမှန်ခြစ်ပါ၊ change အမျိုးအစားနဲ့ စစ်ထုတ်ပါ၊
   **Save comparison** လုပ်ပါ၊ ဒါမှမဟုတ် **HTML report** ထုတ်ပါ
   (PDF လိုချင်ရင် report ကို ဖွင့်ပြီး print → Save as PDF လုပ်ပါ)။
2. **Generate** — migration ကို အမည်ပေးပြီး plan ထုတ်ပါ၊ ဒါမှမဟုတ်
   တန်းပြီး save လုပ်ပါ။ Save ထားတဲ့ migration တွေဟာ app.db ထဲမှာ
   version နဲ့တကွ SHA-256 checksum ပါတဲ့ record တွေဖြစ်ပြီး၊ target
   တစ်ခုတည်းအတွက် တူညီတဲ့ plan ကို နှစ်ခါ save လုပ်ရင် ငြင်းပယ်ပါတယ်။
   **Preview** မှာ target dialect အလိုက် up နဲ့ down SQL ကို ပြပါတယ်။
   အန္တရာယ်ရှိတဲ့ change (drop, type ကျဉ်းသွားတာ) တွေကို အမှတ်အသား
   ပြထားပြီး၊ လုံခြုံအောင် မထုတ်နိုင်တဲ့ change (ဥပမာ table rebuild
   လိုတဲ့ SQLite column type အပြောင်းအလဲ၊ routine body) တွေကို
   **MANUAL** လို့ အကြောင်းပြချက်နဲ့တကွ မှတ်ထားပြီး တိတ်တဆိတ်
   execute မလုပ်ပါ။ **Export files** က version ပါတဲ့ `*.up.sql` /
   `*.down.sql` နဲ့ checksum manifest ကို folder တစ်ခုထဲ ထုတ်ပေးပါတယ်။
3. **Validate** — checksum, read-only target, driver ကိုက်ညီမှု,
   destructive/manual သတိပေးချက်တွေနဲ့ driver ရဲ့ DDL-transaction
   support (PostgreSQL/SQLite က transactional, MySQL/Oracle က
   implicit commit, SQL Server က partial — matrix အပြည့်အစုံကို
   screen မှာ ပြထားပါတယ်) ကို စစ်ဆေးပါတယ်။
4. **Checkpoint + confirm + execute** — အရင် schema snapshot တစ်ခု
   ယူထားချင်ရင် ယူပါ (SQLite target ဆိုရင် file backup လည်း ပါပါတယ်)၊
   target profile အမည်ကို အတိအကျ ရိုက်ထည့်ပါ (production target
   လည်း ပါပြီး ကျော်လွှားလို့ မရပါ၊ read-only target ကို backend က
   ငြင်းပယ်ပါတယ်)၊ ပြီးမှ **Execute migration** လုပ်ပါ။
5. **Verify + history** — execute ပြီးရင် app က target ကို လိုချင်တဲ့
   schema နဲ့ ပြန် diff လုပ်ပြီး ဘာတွေ ကွာခြားနေသေးလဲ ဆိုတာ
   အစီရင်ခံပါတယ် (ignore ထားတာနဲ့ manual change တွေပါ ပါပါတယ်)။
   Statement log, checkpoint, status နဲ့ ကျရှုံးရင် recovery
   လမ်းညွှန်ချက်တွေကို run history မှာ သိမ်းထားပြီး၊ down ရှိရင်
   **Roll back (down)** နဲ့ ပြန်လှန်နိုင်ပါတယ်။ Implicit-commit
   driver (MySQL/Oracle) မှာ ကျရှုံးရင် ကျရှုံးတဲ့နေရာမတိုင်ခင်
   statement တွေ apply ဖြစ်ပြီးသား ကျန်နေမှာဖြစ်ပြီး၊ recovery
   မှတ်ချက်က အဲဒါကို အတိအကျ ပြောပြကာ driver က မပေးနိုင်တဲ့
   atomic rollback ကို ကတိပေးမယ့်အစား checkpoint/down migration
   ကို ညွှန်ပြပါတယ်။

## 11. Power tool များ

![Power tool များ](images/power.png)
*UI preview က sample data ပါ။*

- **Data diff + sync** — connection နှစ်ခုကြားက table တစ်ခုတည်းကို primary key နဲ့ နှိုင်းယှဉ်ပါ — ထည့်ထားတဲ့ / ဖျက်ထားတဲ့ / ပြောင်းထားတဲ့ row တွေကို column အလိုက် အဟောင်း → အသစ်၊ summary အရေအတွက်၊ change-type filter၊ diff CSV export နဲ့ ပြပေးပါတယ်။ Scan တွေက တစ်ဘက်ကို row 50,000 မှာ cap လုပ်ပြီး truncation ဖြစ်ရင် report လုပ်ပါတယ်။ ရွေးချယ်ခွင့်ရှိတဲ့ **sync SQL** (INSERT/UPDATE/DELETE) ကို backend မှာ generate လုပ်ပြီး preview ပြကာ one-time preview token + confirm နဲ့မှသာ transaction တစ်ခုတည်းမှာ apply လုပ်ပြီး audit-log လုပ်ထားပါတယ်။ Read-only target တွေကို ငြင်းပယ်ပါတယ်။
- **Anonymize copy** — column အလိုက် masking လုပ်ပြီး table တစ်ခုကို အခြား connection တစ်ခုဆီ copy လုပ်ပါ — name/email/phone/address တွေက မြန်မာအခြေအနေနဲ့ ကိုက်ညီတဲ့ လက်တွေ့ကျတဲ့ fake တွေ ဖြစ်သွားမယ်၊ ဒါမှမဟုတ် hash / null / keep လုပ်လို့ရပါတယ်။ Before/after preview ပြပေးပါတယ်။ Deterministic seed က source value တစ်ခုတည်းကို fake တစ်ခုတည်းဆီ map လုပ်ပေးတာကြောင့် foreign key တွေ ကိုက်ညီနေပါမယ်။ Read-only target တွေကို ငြင်းပယ်ပြီး audit-log လုပ်ထားပါတယ်။ Production data ကို လုံခြုံတဲ့ test data အဖြစ် ပြောင်းဖို့ အကောင်းဆုံးပါ။

![Demo: anonymize copy rule များနဲ့ before/after preview](images/demo-anonymize.gif)
*UI preview က sample data နဲ့ demo GIF ပါ။*
- **Fake data generator** — seed ပါတဲ့ test row တွေ (1–100,000) — မြန်မာနာမည်/မြို့တွေ၊ `09…` ဖုန်းနံပါတ်တွေ၊ email၊ ငွေ၊ ရက်စွဲ၊ UUID၊ ရှိပြီးသား value တွေက enum တွေပါ။ FK column တွေက တကယ့် parent key တွေကို sample ယူပါတယ်။ အရင် preview ကြည့်ပါ။ Transaction တစ်ခုတည်းပါ။ Progress + cancel ပါပါတယ်။
- **History analytics** — အများဆုံး run တဲ့နဲ့ အနှေးဆုံး query တွေ၊ တစ်ရက်ချင်း run အရေအတွက် chart၊ connection အလိုက် stat တွေ၊ history ရှင်းတာပါ။ Local သာဖြစ်ပြီး telemetry မရှိပါဘူး။
- **Query diff** — SELECT result နှစ်ခုကို key column တွေနဲ့ နှိုင်းယှဉ်ပါ (added/removed/changed, CSV/JSON export)။ Read-only ပါ၊ [§6](#6-sql-runner) ကို ကြည့်ပါ။
- **Bookmark များ** — bookmark လုပ်ထားတဲ့ row တွေဆီ ခုန်သွားပါ ([§4](#4-browsing-data) ကို ကြည့်ပါ)။
- **Scheduled export** — [§7](#7-import-and-export) ကို ကြည့်ပါ။

<a id="12-explore"></a>
## 12. Explore

![Explore](images/explore.png)
*UI preview က sample data ပါ။*

Tab တစ်ခုတည်းမှာ section ၁၄ ခု ပါပါတယ်။ ဘာမှ မချိတ်ထားရင် section တိုင်းက connect-first empty state ကို ပြပေးပါတယ်။ Mutation တွေက confirm-gated ဖြစ်ပြီး read-only profile တွေမှာ ပိတ်ထားပါတယ်။

- **Global search** (`Ctrl+Shift+F`) — text value တစ်ခုကို table တိုင်းမှာ ရှာပါ။ View တွေကို ကျော်သွားပါတယ်။ Cap တွေက table 200 / column 50 / hit 500 ပါ။ 60s timeout နဲ့ cancel လုပ်လို့ရပါတယ်။ Hit တစ်ခုကို နှိပ်ရင် search ကို ကြိုဖြည့်ထားပြီး table ကို ဖွင့်ပေးပါမယ်။
- **Data quality** — table အလိုက် — NULL/empty %၊ duplicate group တွေ၊ orphan foreign-key အရေအတွက်တွေ၊ email/phone pattern မကိုက်တာတွေ (sample ယူထားပြီး နည်းလမ်းကို ဖော်ပြထားပါတယ်)။ JSON/CSV export လုပ်ပါ။
- **Schema docs** — တစ်ချက်နှိပ်ရုံနဲ့ Markdown ဒါမှမဟုတ် self-contained HTML documentation generate လုပ်ပေးပါတယ် — table၊ column၊ index၊ FK၊ embedded ERD SVG တွေပါ။ Save လုပ်ပါ ဒါမှမဟုတ် copy လုပ်ပါ။
- **SQL notebook** — markdown + SQL + chart cell တွေပါတဲ့ `.dbqnb` file တွေပါ။ Cell တစ်ခု ဒါမှမဟုတ် cell အားလုံးကို ချိတ်ထားတဲ့ profile နဲ့ run ပါ။ Cell တွေကို အစီအစဉ် ပြန်စီပါ။ HTML export လုပ်ပါ။ Save မလုပ်ရသေးတဲ့ draft တွေက local မှာ အလိုအလျောက် save ဖြစ်ပြီး unsaved အဖြစ် မှတ်သားကာ ပြန်ပေါ်လာပြီး window ပိတ်တဲ့အခါ သတိပေးပါမယ်။
- **Format & lint** — SQL formatter (string/comment တွေ ထိန်းထားပြီး idempotent ဖြစ်ပါတယ်) နဲ့ heuristic rule ၇ ခုပါတဲ့ linter — `SELECT *`၊ `WHERE` မပါတာ၊ `ON` မပါတဲ့ `JOIN`၊ ရှေ့မှာ `%` ပါတဲ့ `LIKE`၊ `!=`၊ implicit-cast hint တွေ၊ `LIMIT` မပါတာတွေပါ။ Heuristic တွေဖြစ်လို့ သတိပေးချက်တွေကို error မဟုတ်ဘဲ အကြံဉာဏ်အဖြစ် သဘောထားပါ။
- **Geo map** — WKT/EWKT/GeoJSON geometry (PostGIS `ST_AsText` အပါအဝင်) ကို offline SVG map ပေါ်မှာ ဆွဲပြပါတယ်။ Map tile မရှိဘူး၊ network မရှိပါဘူး။
- **Vector similarity** — query vector တစ်ခု ဒါမှမဟုတ် reference row တစ်ခုကနေ pgvector ပုံစံ အနီးဆုံး neighbour တွေ (cosine/L2) ကို cap လုပ်ထားတဲ့ row 5,000 scan ပေါ်မှာ Go နဲ့ တွက်ပေးပါတယ်။ နည်းလမ်းကို UI မှာ ဖော်ပြထားပါတယ်။
- **Saved-query Git sync** — saved query တွေကို Git repo ထဲမှာ `.sql` file တွေအဖြစ် ထားပါ — status၊ init၊ pull `--ff-only`၊ push (**force ဘယ်တော့မှ မလုပ်ပါဘူး**)၊ import က နာမည်နဲ့ upsert လုပ်ပါတယ်။ Dirty tree/conflict တွေဆိုရင် report နဲ့ ရပ်သွားပါမယ်။ စက်ပေါ်မှာ `git` လိုပါတယ်။
- **Performance Analyzer** — database/table အရွယ်အစားတွေ (catalog က ခွဲပြတဲ့နေရာမှာ index အချိုးပါ)၊ **evidence အလိုက် အဆင့်စီထားတဲ့ bottleneck များ** (ပြေးနေသော/နှေးသော query များ၊ cache၊ connection ဖိအား၊ deadlock များ၊ ကြီးလွန်းသော/index များလွန်းသော table များ၊ အားနည်းသော health category များ — တစ်ခုစီမှာ တိုင်းထားတဲ့ ကိန်းဂဏန်းတွေ ကိုးကားထားပါတယ်)၊ local **query execution-time stat များ** (အရေအတွက်/ပျမ်းမျှ/p95/အနှေးဆုံး/error များ)၊ **explain box** (relative cost bar ပါတဲ့ plan tree၊ sequential/full-scan detection၊ ရတဲ့နေရာမှာ EXPLAIN ANALYZE)၊ table အလိုက် **index drill-down** (ပြတဲ့နေရာမှာ usage scan များ၊ unused/duplicate flag များ၊ အကြံပြုချက်များ) နဲ့ n/a နေရာတွေ ရှင်းအောင် **ဒီ driver က ဘာတွေ ပြသလဲ** စာရင်းပါ (ဥပမာ SQLite မှာ index-usage stat နဲ့ plan cost မရှိပါ၊ SQL Server plan XML ကို parse မလုပ်ပါ၊ Oracle cache/slow stat ကို မစုပါ၊ NoSQL က ဒီနေရာမှာ n/a ပါ)။ **အကြံပြုချက်သက်သက်ပါ** — အကြံပြုထားတဲ့ index SQL က ကိုယ်တိုင် ပြန်စစ်ဖို့ copy-only ဖြစ်ပြီး app က index ကို အလိုအလျောက် ဘယ်တော့မှ မဖန်တီးပါ။ ဒါ့အပြင် monitoring နဲ့ health dashboard လည်း ပါပါတယ် — database/table အရွယ်အစားတွေ၊ connection တွေ (server limit ပြပေးတဲ့နေရာမှာ ပါပြီး)၊ uptime၊ cache ratio၊ slow query တွေ၊ ဒီ app ရဲ့ connection-pool status နဲ့ server က ပြပေးတဲ့နေရာမှာ best-effort deadlock counter ပါ။ 15s auto-refresh toggle ပါပါတယ်။ မရနိုင်တဲ့ ကိန်းဂဏန်းတွေက **မှတ်ချက်နဲ့တကွ n/a** ပြပါတယ် — ဘယ်တော့မှ တီထွင်မပြောပါဘူး။ Dashboard က read-only ပါ — query ကို kill မလုပ်သလို server ကိုလည်း မပြောင်းပါ။
  - **Running queries**: ဒီ database မှာ လက်ရှိပြေးနေသော statement တွေ (account က မြင်ခွင့်ရှိရင် အခြား session များပါ — MySQL မှာ အခြား session အတွက် `PROCESS`၊ SQL Server မှာ `VIEW SERVER STATE` လိုပါတယ်)။ Query တစ်ခုက **long-query threshold** (default 30 စက္ကန့်; dashboard မှာတင် သို့မဟုတ် Settings → Monitoring မှာ ပြင်နိုင်) ကျော်ပြေးရင် warning banner ပြပါတယ်။
  - **Size history**: database/table size snapshot တွေကို app.db မှာ (size ပဲ၊ row data ဘယ်တော့မှ မပါ; profile တစ်ခုလျှင် နောက်ဆုံး 200) dashboard ကြည့်ချိန် — ၁၀ မိနစ်တစ်ခါအများဆုံး — နဲ့ Settings → Monitoring schedule (default နေ့စဉ်) အတိုင်း app ဖွင့်ထားစဉ် connected session များအတွက် သိမ်းပါတယ်။ Snapshot အတွက် remote profile ကို အလိုအလျောက် connect မလုပ်သလို app ပိတ်ထားချိန်မှာလည်း ဘာမှ မပြေးပါ။ Database နဲ့ table အလိုက် growth chart ကို သိမ်းထားတဲ့ snapshot တွေက ဆွဲပြပါတယ်။
  - **Health score**: category ငါးခု — connection (server connection limit ရဲ့ အချိုး), index (primary key မရှိတဲ့ table များ, usage stat ရှိရင် unused index များ), data quality (orphan foreign-key row များ, FK 20 ခုအထိ စစ်), slow query (worst average နဲ့ threshold ကျော်ပြေးနေသော query များ) နဲ့ size growth (snapshot များအကြား)။ Category တိုင်းမှာ evidence စာရင်းပါပြီး formula အတိအကျကို dashboard မှာ တစ်ချက်နှိပ်ကြည့်နိုင်ပါတယ်။ တိုင်းမရတဲ့ category က n/a ပြပြီး overall score ထဲ မပါပါ — ဘယ်တော့မှ မှန်းမပြောပါ။
- **Users & grants** — read-only viewer ပါ — PostgreSQL role တွေ + grant summary၊ MySQL user တွေ + `SHOW GRANTS`၊ SQL Server principal/permission တွေ၊ Oracle user တွေ + table privilege တွေပါ။ SQLite ကတော့ ရိုးရိုးသားသား n/a ပါ။
- **Cross-database** — SQLite session နဲ့ SQLite file အပိုတွေကို **attach** လုပ်ပါ (အမြဲ read-only) alias တစ်ခုအောက်မှာ ထားပြီး schema-qualified နာမည်တွေနဲ့ browse/query လုပ်ပါ (`SELECT … FROM main.orders JOIN aux.users …`)၊ ပြီးရင် detach လုပ်ပါ။ Cross query တွေက SELECT-only ပါ။ **Federated join** က profile နှစ်ခုက table သို့မဟုတ် SELECT ကို ယူပြီး side တစ်ခုစီကို row cap အထိ (default 10,000၊ max 50,000) fetch လုပ်ကာ key column တွေပေါ်မှာ memory ထဲ hash-join လုပ်ပါတယ် (inner သို့မဟုတ် left၊ NULL key တွေ ဘယ်တော့မှ မmatch ပါ၊ `1` က `1.0` နဲ့ match ဖြစ်ပါတယ်)။ Cap ကျော်တဲ့ side က error ပါ — cap ကို မြှင့်ပါ သို့မဟုတ် SELECT ကို filter လုပ်ပါ၊ app က partial side ကို တိတ်တိတ် ဘယ်တော့မှ join မလုပ်ပါ။ Fetch လုပ်နေစဉ် progress နဲ့ Cancel ပြပါတယ်၊ result ကို CSV သို့မဟုတ် JSON အဖြစ် export လုပ်ပါ။ Federated side တွေကို profile တစ်ခုစီရဲ့ primary ကနေ fetch လုပ်ပါတယ်။
- **Redis / MongoDB browser များ** နှင့် **data file များ** — နောက် section တွေမှာ ကြည့်ပါ။

<a id="13-redis-and-mongodb"></a>
## 13. Redis နှင့် MongoDB

Redis ဒါမှမဟုတ် MongoDB profile တစ်ခုကို အခြား connection တွေလိုပဲ ဖန်တီးပြီး sidebar ကနေ ဖွင့်ပါ — ကိုက်ညီတဲ့ Explore browser က ကြိုရွေးထားပြီး ပွင့်လာပါမယ်။ ဒါတွေက standalone browser တွေပါ — SQL grid/runner မရှိဘူး၊ SSH tunnel မရှိပါဘူး။ TLS က mode က `required` ဖြစ်မှသာ အကျုံးဝင်ပါတယ်။

<a id="redis"></a>
### Redis

- SCAN paging နဲ့ key တွေကို ကြည့်ပါ။ Key တစ်ခုချင်းစီမှာ type နဲ့ TTL ပြပါတယ်။
- String / hash / list / set / zset value တွေကို ကြည့်ပါ (cap လုပ်ထားပါတယ်)။
- Value သတ်မှတ်တာ၊ key ဖျက်တာနဲ့ TTL ပြောင်းတာတွေမှာ တစ်ခုချင်းစီ confirmation လိုပြီး read-only profile တွေမှာ ငြင်းပယ်ကာ audit-log လုပ်ထားပါတယ်။

<a id="mongodb"></a>
### MongoDB

- ခန့်မှန်းအရေအတွက်ပါတဲ့ collection တွေပါ။
- Extended-JSON filter နဲ့ find လုပ်ပါ (result cap 200)။
- Document တွေ insert / update / delete လုပ်ပါ — confirmation လိုပြီး read-only profile တွေက ငြင်းပယ်ကာ audit-log လုပ်ထားပါတယ်။ Auth source က database ဒါမှမဟုတ် `admin` ပါ။

> Redis/MongoDB မှာ SQL editing လိုမျိုး transaction preview မရှိပါဘူး။ Confirm dialog က အစောင့်အရှောက်ပါ — အထူးသဖြင့် delete တွေကို သေချာဖတ်ပါ။

<a id="14-data-files-parquet--csv--json"></a>
## 14. Data file များ (Parquet / CSV / JSON)

`.parquet`၊ `.csv`၊ `.json` ဒါမှမဟုတ် `.ndjson` file တစ်ခု ဖွင့်ပါ (Explore → Data files၊ ဒါမှမဟုတ် empty-state ခလုတ်)။ File ကို **ယာယီ read-only SQLite profile** တစ်ခုထဲ import လုပ်လိုက်ပါတယ် (cap က row 500,000၊ truncation ဖြစ်ရင် report လုပ်ပါတယ်)။ ပြီးရင် grid + SQL က ပုံမှန်အတိုင်း အလုပ်လုပ်ပါမယ်။

ရိုးရိုးသားသား မှတ်ချက်တစ်ခု — ဒါက import လုပ်တာဖြစ်ပြီး **native DuckDB မဟုတ်ပါဘူး** — DuckDB ရဲ့ Go driver က CGO လိုပြီး ဒီ build က pure Go ပါ။ ယာယီ file တွေကို OS cleanup အတွက် ထားခဲ့ပါတယ်။

<a id="15-themes-and-settings"></a>
## 14a. Data Engineering pipeline များနှင့် Testing Studio

**Data Engineering** (sidebar) တွင် သိမ်းထားသော pipeline များရှိသည်။
Pipeline တစ်ခုတွင် source (ချိတ်ထားသော session မှ table သို့မဟုတ် CSV /
JSON / Parquet / SQL-dump file — dump INSERT row များကို data အဖြစ်သာ
ဖတ်သည်၊ ဘယ်တော့မှ execute မလုပ်ပါ)၊ transform chain ပါသော column
mapping များ (`trim | title`, `null-if-empty`, `date:iso`, `round:2` စသည်)၊
target type များ (preview တွင် dialect type-mapping table ပြသည်)၊ data
cleaning ရွေးချယ်မှုများ (trim၊ whitespace စုစည်းခြင်း၊ NULL/empty ဖြည့်ခြင်း၊
duplicate ဖယ်ခြင်း) နှင့် validation rule များ (required, unique, regex,
range, length, enum, type) ပါဝင်သည်။ Invalid row များကို ကျော်သွားမလား
(မှတ်တမ်းတင်ထားမည်) သို့မဟုတ် run တစ်ခုလုံး fail လုပ်မလား ရွေးပါ။
**Preview (dry run)** တွင် sample mapped row၊ scanned/valid/invalid/
duplicate အရေအတွက်၊ row အလိုက် error နှင့် run မည့် parameterised INSERT
ကို ပြသည် — ဘာမှ မရေးသေးပါ။ Confirm box ကို အမှတ်ခြစ်ပြီး **Run
pipeline** ကို နှိပ်ပါ။ Row များကို transaction batch များဖြင့် progress
ပြပြီး ရေးသည်။ **Pause between batches** နှင့် **Cancel** သည် batch
ကြားတွင်သာ အလုပ်လုပ်သည် (commit ပြီးသော batch များ ဆက်ရှိနေပြီး
မှတ်တမ်းပြသည်)။ Execution history တွင် run တိုင်းနှင့် batch အလိုက်
ရလဒ်ရှိသည်။ Failed batch သည် ၎င်း၏ row များကို သိမ်းထားသဖြင့်
**Retry failed batch** ဖြင့် ထို batch ကိုသာ ပြန်သွင်းနိုင်သည် — write
များကို auto-retry ဘယ်တော့မှ မလုပ်ပါ။ Read-only target connection က
run ကို ငြင်းပယ်သည်။ Pipeline များကို app.db တွင် သိမ်းပြီး project
folder ၏ `pipelines/` သို့ ထုတ်/ပြန်သွင်း နိုင်သည်။

**Testing Studio** (sidebar) တွင် သိမ်းထားသော test suite များရှိသည်။
Test အမျိုးအစားများ — schema (table၊ column၊ ရွေးချယ်နိုင်သော `name:TYPE`၊
primary key)၊ constraint (foreign-key orphan နှင့် unique-index duplicate)၊
duplicates၊ nulls၊ integrity (row-count အပိုင်းအခြားနှင့် FK စစ်ဆေးမှု)၊
custom SQL assertion နှင့် migration test။ SQL assertion သည် read-only
SELECT တစ်ခုတည်းသာ ဖြစ်ရမည် — အခြားအရာကို classifier က ငြင်းပယ်ပြီး
ဘယ်တော့မှ execute မလုပ်ပါ။ Expectation များမှာ `truthy`, `no-error`,
`rows=N`, `rows>=N`, `rows<=N` သို့မဟုတ် `scalar=value` ဖြစ်သည်။
Migration test များသည် up/down SQL ကို scratch in-memory SQLite
တွင်သာ စမ်းသည်၊ သင့် connection တွင် မစမ်းပါ။ Disabled test များသည်
skipped အဖြစ် ပြသည်။ **Run suite** တွင် pass/fail/skip/error၊ ကြာချိန်နှင့်
အသေးစိတ် ပြသည်။ Report များကို HTML သို့မဟုတ် JSON ထုတ်နိုင်ပြီး run
history တွင် ရှိသည်။ Seed profile များသည် deterministic fake row
များ (မြန်မာအမည်များ) ထုတ်သည် — အရင် preview ကြည့်၊ confirm အမှတ်ခြစ်၊
ထို့နောက် insert လုပ်ပါ။ Read-only connection က insert ကို ငြင်းပယ်သည်။
Suite များကို project `tests/` folder သို့ ထုတ်ပြီး CI တွင်
`dbes test run --profile <name> --suite tests/suite.json` ဖြင့် run နိုင်သည်။

## 14b. Audit Export & Compliance (Professional)

**Activity History** ကို ဖွင့်ပါ။ Audit log (mutation၊ DDL၊ import၊
restore စသည်) က လူတိုင်းအတွက် အခမဲ့ဖြစ်ပြီး licence မရှိဘဲ
အပြည့်အဝ ဖတ်နိုင်ပါတယ်။ Entry အသစ်တစ်ခုစီကို ရှေ့ entry နဲ့
hash-chain ချိတ်ထားပြီး OS actor ကို မှတ်ထားပါတယ်။ Chain မရှိခင်က
entry များကို **pre-chain** ဟု ရိုးသားစွာ label တပ်ထားပါတယ် —
၎င်းတို့ကို verify လုပ်၍ မရဘဲ နောက်မှ ပြန်ဖြည့်ခြင်းလည်း
မလုပ်ပါ။

**Compliance Export** panel က ပထမဆုံး Professional feature
ဖြစ်ပါတယ် —

- **Licence မရှိဘဲ (Community)** count များ — စုစုပေါင်း၊
  hash-chained နှင့် pre-chain entry အရေအတွက် — ကို ကြည့်နိုင်ပြီး
  export မှာ entry ဘယ်နှစ်ခု ပါမည်ကို preview ကြည့်နိုင်ပါတယ်။
  Export နှင့် verification ကတော့ run မလုပ်ဘဲ upsell ပြပါတယ်။
- **Professional licence ရှိလျှင်** (Settings > Edition & Licence
  မှာ import လုပ်ပါ၊ verification က offline ဖြစ်ပါတယ်) date
  range၊ profile၊ actor၊ kind တို့ဖြင့် filter လုပ်နိုင်ပြီး
  ကိုက်ညီတဲ့ count ကို preview ကြည့်ကာ compliance bundle ကို
  export လုပ်နိုင်ပါတယ် — HTML report၊ CSV၊ JSON နှင့် file
  အလိုက် SHA-256 hash နှင့် manifest hash ပါတဲ့ `manifest.json`
  တို့ပါ။ Secret များကို အမြဲ redact လုပ်ပြီး **Redact SQL
  literals** ကို အမှတ်ခြစ်လျှင် SQL preview ထဲက literal
  တန်ဖိုးများကိုပါ ဖုံးပေးပါတယ်။
- **Verify hash chain** က chained entry အားလုံးကို ပြန်တွက်ပြီး
  valid၊ broken (ပထမဆုံး ကျိုးတဲ့ entry ID နှင့်တကွ) သို့မဟုတ် log
  အားလုံး pre-chain ဖြစ်နေလျှင် verify လုပ်စရာ မရှိသေးကြောင်း
  report လုပ်ပါတယ်။
- **Scheduled export** — retention ကာလ (0 ဆိုလျှင် အမြဲထား)
  နှင့်အတူ daily သို့မဟုတ် weekly export ကို enable လုပ်နိုင်ပါတယ်။
  App ဖွင့်ချိန်မှာ export due ဖြစ်နေလျှင် bundle ကို local
  `audit-exports` folder ထဲ ရေးပြီး အဟောင်း folder များကို
  prune လုပ်ပါတယ်။ App ဖွင့်ထားချိန်မှာသာ run ပါတယ် —
  background service မရှိပါ။
- CLI ဖြင့် — `dbes audit export --out DIR` (bundle file များ —
  `audit-report.html`၊ `audit-entries.csv`၊ `audit-entries.json`၊
  `manifest.json`၊ filter များ `--from/--to/--profile/--actor/
  --kind`၊ `--redact-literals`၊ `--json`) နှင့်
  `dbes audit verify [--json]`။ နှစ်ခုလုံးက `audit-export`
  အခွင့်အရေးပါတဲ့ Professional licence (`app.db` ဘေးက
  `license.json` သို့မဟုတ် `$DBES_LICENSE_FILE`) လိုပါတယ်။
  မရှိလျှင် exit 3 ဖြင့် ငြင်းပြီး log ကို လုံးဝ မထိပါ။
  Verification က log တစ်ခုလုံးကို အမြဲ စစ်ပြီး export filter က
  ပါဝင်မည့် entry များကိုသာ ရွေးပါတယ်။ အပြည့်အစုံ —
  [CLI.my.md](CLI.my.md)။

## 15. Theme နှင့် settings

Settings မှာ search နဲ့ section တွေ ပါပါတယ် — **Appearance**၊ **Query & safety**၊ **Updates**၊ **Editor**၊ **Edition & Licence** တို့ပါ။

- **Edition & Licence** — လက်ရှိ edition (default Community) ကို ပြပြီး licence ရှိလျှင် licensee/seat/expiry ကို ပြကာ licence file ကို import/remove လုပ်နိုင်ပါတယ်။ Verification က လုံးဝ offline ဖြစ်ပါတယ် (Ed25519 လက်မှတ်ပါတဲ့ JSON၊ ဘယ်ကိုမှ မပို့ပါ၊ account မလိုပါ၊ hardware fingerprint မရှိပါ)။ Licence မရှိ၊ မမှန်၊ သက်တမ်းကုန်လျှင် Community သို့ ပြန်ကျသွားရုံသာဖြစ်ပြီး ရှိပြီးသား feature နှင့် သင့် data ကို ဘယ်တော့မှ မပိတ်ပါ။ Licence file ကို `app.db` ဘေးမှာ `license.json` အဖြစ် သိမ်းပြီး `dbes` CLI ကလည်း ထိုနေရာ (သို့မဟုတ် `$DBES_LICENSE_FILE`) မှ ဖတ်ပါတယ်။ Licence signing key မပါတဲ့ build က အမြဲ Community အဖြစ် run ပါတယ်။ [EDITIONS.my.md](EDITIONS.my.md) ကို ကြည့်ပါ။

- **Theme များ** — System / Dark / Light / Dracula / Nord / Solarized Dark / Solarized Light နှင့် enable လုပ်ထားသော **theme plugin** များပါ။ Editor၊ grid နဲ့ ERD က theme အတိုင်း လိုက်ပါတယ်။ Built-in theme တိုင်းက WCAG 4.5:1 body-text contrast ကို ကျော်ပါတယ် (plugin theme များသည် ရေးသူ၏ တာဝန်ဖြစ်သည်)။
- **Query & safety** — page size၊ query timeout၊ result cap၊ font size၊ destructive-guard အပြုအမူတို့ပါ။
- **Editor** — Vim keybinding toggle ပါ။
- **Updates** — update check on/off ပါ။ ဖွင့်ထားရင် app က GitHub Releases ကို တစ်ရက်ကို အများဆုံး တစ်ကြိမ် စစ်ပြီး download link ပါတဲ့ ပိတ်လို့ရတဲ့ banner ပြပေးပါတယ် — **အလိုအလျောက် download လုပ်တာဖြစ်စေ install လုပ်တာဖြစ်စေ ဘယ်တော့မှ မလုပ်ပါဘူး**။ Manual check က Settings → About မှာ ရှိပါတယ်။ Unauthenticated request တစ်ခုတည်းဖြစ်ပြီး telemetry မရှိပါဘူး။
- **Responsive** — ~390px window တွေအထိ သုံးလို့ရပါတယ် — sidebar drawer၊ full-screen modal sheet တွေ၊ priority status bar၊ touch target တွေပါ။
- **Accessibility** — app တစ်ခုလုံးအတွက် keyboard-only လမ်းကြောင်း၊ focus-visible outline တွေ၊ modal focus trap၊ grid arrow-key navigation၊ aria label တွေ၊ reduced-motion support တို့ပါ။ Shortcut တွေအတွက် [§17](#17-keyboard-shortcuts) ကို ကြည့်ပါ။

### Plugins

Settings → **Plugins** (သို့မဟုတ် `Ctrl+K` → Plugins) သည် `app.db`
ဘေးရှိ `plugins/` ထဲတွင် သိမ်းထားသော declarative JSON-manifest
plugin များကို စီမံသည် — **exporter** template များ (export dialog
ထဲက XML/HTML/Markdown/SQL/JSON variant များ)၊ **faker** locale များ
(fake-data generator ၏ locale picker ထဲတွင်၊ built-in မှာ မြန်မာ
`my-MM`) နှင့် **theme** အရောင်များ (အထက်ပါ theme picker ထဲတွင်)
ဖြစ်သည်။ Folder သို့မဟုတ် `.zip` မှ install လုပ်ပါ၊ enable/disable
လုပ်ပါ၊ ဖယ်ရှားပါ၊ သို့မဟုတ် plugins folder ကို ဖွင့်ပါ။ Disable
လုပ်ထားသော plugin များသည် picker သုံးခုလုံးမှ ပျောက်သွားသည်။
ပျက်နေသော manifest ကို ၎င်း၏ တိကျသော error နှင့်အတူ စာရင်းပြပြီး
လုံးဝ မသုံးပါ။

**Plugin code လုံးဝ မ run ပါ။** Plugin တစ်ခုသည် data ဖြစ်သော
`manifest.json` တစ်ခုတည်းဖြစ်သည် — script မရှိ၊ network မရှိ၊
manifest မှလွဲ၍ ဖိုင် ဖတ်ခွင့်မရှိပါ။ Manifest များကို စစ်ဆေးသည်
(အရွယ်အစား ကန့်သတ်ချက်များ၊ သိရှိထားသော placeholder/token များ၊
အရောင်သက်သက်သာ၊ faker pattern များသည် regex မဟုတ်ဘဲ bounded
DSL ဖြစ်သည်)၊ zip install များကို မည်သည့်အရာမျှ မကူးခင် path
traversal အတွက် စစ်ဆေးသည်။ နမူနာများ (XML + Markdown exporter၊
Thai faker၊ Midnight Teal theme) ကို `examples/plugins/` တွင်
ထားသည်။ Format အပြည့်အစုံနှင့် လုံခြုံရေး နယ်နိမိတ်ကို
[PLUGINS.my.md](PLUGINS.my.md) တွင် ကြည့်ပါ။

<a id="16-command-line-dbes"></a>
## 16. Command line (`dbes`)

`dbes` က pure-Go CLI companion ပါ (`dbqb` က တစ်ခု release cycle
အတွက် deprecated alias ဖြစ်ပြီး command တွေ အတူတူပါပဲ;
`dbqb_<version>_<os>` alias asset ကိုလည်း တွဲထည့်ပေးပါတယ်)။ Desktop app ရဲ့ save လုပ်ထားတဲ့ profile တွေ (OS config directory ထဲက `app.db`)၊ password တွေ (OS keyring / encrypted fallback အတူတူပဲ၊ ဘယ်တော့မှ print မလုပ်ပါဘူး)၊ SSH tunnel တွေနဲ့ safety guard တွေကို မျှဝေသုံးပါတယ်။ `dbes_<version>_<os>` ကို Releases ကနေ download လုပ်ပြီး `PATH` ထဲ ထည့်ပါ၊ ဒါမှမဟုတ် ကိုယ်တိုင် build လုပ်ပါ —
`go build -trimpath -ldflags="-s -w" -o dbes ./cmd/dbes`
(alias: `-o dbqb ./cmd/dbqb`)။

```text
dbes [--data-dir DIR] <command> [flags] [args]
```

Data directory — `--data-dir DIR`၊ မဟုတ်ရင် `$DBQB_DATA_DIR`၊ မဟုတ်ရင် `<OS config dir>/db-quick-browser` (desktop app နဲ့ အတူတူပဲ) ပါ။ `--profile` က numeric id ဒါမှမဟုတ် profile နာမည်ကို လက်ခံပါတယ်။

| Command | လုပ်ဆောင်ချက် |
|---|---|
| `dbes profiles list [--format table\|json]` | Profile တွေ စာရင်းပြပါ (id/name/driver/host/database/group/read-only၊ password တွေ ဘယ်တော့မှ မပြပါဘူး) |
| `dbes ping --profile <id\|name> [--format table\|json]` | Connection တစ်ခု စမ်းပါ (SQL၊ Redis၊ MongoDB)၊ server version + latency ပြပေးပါတယ် |
| `dbes query --profile <id\|name> [--format table\|csv\|json] [--limit N] [--yes] "<SQL>"` | SQL run ပါ၊ `--file query.sql` လည်း ရပါတယ် |
| `dbes export --profile <id\|name> --table T [--format csv\|json\|ndjson\|sql\|xlsx] [--out file] [--limit N]` | Table တစ်ခုလုံးကို stream ထုတ်ပါ |
| `dbes schema-doc --profile <id\|name> [--format md\|html] [--out file]` | Schema documentation generate လုပ်ပါ |
| `dbes diff --profile-a A --profile-b B --table T [--format table\|json] [--limit N]` | Profile တွေကြား table တစ်ခုကို နှိုင်းယှဉ်ပါ (အရေအတွက်သာ) |
| `dbes search --profile <id\|name> [--limit N] [--format table\|json] "<term>"` | Table တွေအားလုံးမှာ global text search လုပ်ပါ |
| `dbes quality --profile <id\|name> --table T [--format table\|json\|csv]` | Data-quality report ပါ |
| `dbes redis get --profile <id\|name> [--format table\|json] <key>` | Redis key တစ်ခု ပြပါ (string/hash/list/set/zset၊ value ကို 64 KiB / entry 200 cap၊ truncation ဖော်ပြပါတယ်) |
| `dbes redis scan --profile <id\|name> [--pattern P] [--limit N] [--format table\|json]` | Pattern နဲ့ ကိုက်တဲ့ key တွေ စာရင်းပြပါ (default `*`၊ `--limit` default 100၊ အများဆုံး 10000) |
| `dbes redis export --profile <id\|name> [--pattern P] [--limit N] [--out file]` | ကိုက်တဲ့ key + value တွေကို JSON export လုပ်ပါ (hash = object၊ list/set = array၊ zset = [{member,score}]) |
| `dbes mongo find --profile <id\|name> --collection C [--filter '<extended JSON>'] [--limit N] [--format table\|json\|ndjson]` | Document တွေ ရှာပါ (`--limit` default 50၊ အများဆုံး 200၊ truncation report လုပ်ပါတယ်) |
| `dbes mongo export --profile <id\|name> --collection C [--filter '<extended JSON>'] [--limit N] [--format json\|ndjson] [--out file]` | Document တွေ export လုပ်ပါ (default limit 1000၊ အများဆုံး 10000) |
| `dbes audit verify [--json]` | Professional — audit hash chain ကို verify လုပ်ပါ (ကျိုးနေလျှင် သို့မဟုတ် chained entry မရှိသေးလျှင် exit 1) |
| `dbes audit export --out DIR [--from DATE\|RFC3339] [--to DATE\|RFC3339] [--profile NAME] [--actor USER] [--kind KIND] [--redact-literals] [--json]` | Professional — compliance bundle (HTML/CSV/JSON + `manifest.json`) export လုပ်ပါ |
| `dbes version` | Version ပြပါ (desktop app နဲ့ အတူတူပဲ) |
| `dbes help [command]` | Help၊ ဒါမှမဟုတ် ဥပမာတွေပါတဲ့ command အလိုက် help ပါ |

ဥပမာများ —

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

လုံခြုံရေးနှင့် ကန့်သတ်ချက်များ —

- `query` ထဲမှာ statement အများအပြား ပါနိုင်ပါတယ်။ **တစ်ခုမှ မမောင်းခင် အားလုံးကို guard-check လုပ်ပါတယ်**။ Read-only profile တွေက mutation တွေကို ငြင်းပယ်ပါတယ်။ Destructive statement တွေ (`DROP`/`TRUNCATE`/`ALTER`၊ `WHERE` မပါတဲ့ `UPDATE`/`DELETE`) အတွက် `--yes` လိုပါတယ်။
- Query result တွေက `--limit` မှာ cap လုပ်ပါတယ် (default — app ရဲ့ result-cap setting)။ Truncation ဖြစ်ရင် report လုပ်ပါတယ်။
- `export` က `--limit` မပေးရင် cap မရှိဘဲ row အလိုက် stream လုပ်ပါတယ်။ Export မအောင်မြင်ရင် partial file ကို ဖျက်ပစ်ပါတယ်။ Default output က stdout ပါ (summary က stderr ဆီ သွားပါတယ်)။
- `diff` က default အနေနဲ့ တစ်ဘက်ကို row အများဆုံး 50,000 scan လုပ်ပြီး truncation ကို report လုပ်ပါတယ်။ Read-only ဖြစ်လို့ ဘာမှ မရေးပါဘူး။
- `search` cap များ — table 200၊ table တစ်ခုကို text column 50၊ hit 500 ပါ။ `--limit` က table တစ်ခုချင်းစီအတွက် hit တွေကို cap လုပ်ပါတယ် (default 20၊ အများဆုံး 100)။
- Redis/MongoDB profile တွေက SQL command တွေကို ရှင်းလင်းတဲ့ message နဲ့ ငြင်းပယ်ပါတယ်။ အစား read-only `dbes redis get|scan|export` နဲ့ `dbes mongo find|export` verb တွေကို သုံးပါ (`ping` လည်း ရပါတယ်)။ Set/delete/insert/update verb ကို တမင် မထည့်ထားလို့ read-only profile တွေမှာလည်း အလုပ်လုပ်ပြီး ဘာမှ မပြောင်းလဲပါ။ MongoDB `--filter` က extended JSON ပါ (`{"$oid": "…"}` ရပါတယ်)။ Stdout ကို ရေးတဲ့အခါ export summary တွေက stderr ဆီ သွားလို့ pipe တွေ သန့်နေပါမယ်။

Exit code များ — `0` အောင်မြင် · `1` မအောင်မြင် (audit hash chain ကျိုးခြင်းအပါအဝင်) · `2` usage error · `3` safety-guard က ငြင်းပယ်တာပါ (Professional licence မရှိဘဲ `dbes audit` သုံးခြင်းအပါအဝင် — log ကို မထိခင် ငြင်းပြီး licence ကို `app.db` ဘေးက `license.json` သို့မဟုတ် `$DBES_LICENSE_FILE` မှ ဖတ်ပါတယ်)။ ဒါကြောင့် `dbes` ကို script တွေထဲမှာ လုံလုံခြုံခြုံ သုံးလို့ရပါတယ် — guard ငြင်းပယ်တာနဲ့ တကယ့် failure ကို ခွဲခြားနိုင်ပါတယ်။

Studio command များ (Phase 13, `--json` အားလုံးပါ, non-interactive
`--yes` guard များနဲ့) က automation နဲ့ CI အတွက်ပါ:

```bash
dbes connection list --json
dbes schema diff --profile-a staging --profile-b prod --fail-on-diff
dbes migration generate --source staging --target prod --name add_users --out database/migrations
dbes backup verify --file backups/shop.db.gz.enc --passphrase-env BACKUP_PASSPHRASE --restore-test --json
dbes test run --profile shop --suite tests/suite.json --report report.html --json
```

အပြည့်အစုံနဲ့ CI ဥပမာများ: [CLI.my.md](CLI.my.md) (မြန်မာ) · [CLI.md](CLI.md) (English)။

<a id="17-keyboard-shortcuts"></a>
## 17. Keyboard shortcut များ

| Key များ | လုပ်ဆောင်ချက် |
|---|---|
| `Ctrl+K` | Command palette (table၊ column၊ saved query၊ action တွေ) |
| `Ctrl+Shift+F` | Global search — table တိုင်းမှာ value တစ်ခု ရှာပါ (Explore) |
| `Ctrl+T` / `Ctrl+W` | Query tab အသစ်ဖွင့် / ပိတ် |
| `Ctrl+Enter` | SQL run ပါ (အားလုံး / ရွေးထားတာ / cursor အောက်က statement) |
| `Ctrl+S` | လက်ရှိ query ကို save လုပ်ပါ |
| `Ctrl+Z` | Pending (apply မလုပ်ရသေးတဲ့) cell edit တွေကို undo လုပ်ပါ |
| `F5` | Schema refresh လုပ်ပါ |
| `Esc` | အပေါ်ဆုံး modal / drawer / palette ကို ပိတ်ပါ |
| `?` | Shortcut အကူအညီ |
| `← ↑ ↓ →` | Grid cell တွေကြား ရွှေ့ပါ၊ `Home`/`End` က row အစ/အဆုံး၊ `PgUp`/`PgDn` က ±10 row |
| Tab တွေပေါ်မှာ `←` / `→` | Main tab / query tab တွေကြား ရွှေ့ပါ (`Home`/`End` လည်း ရပါတယ်) |
| `F2` | Focus ရနေတဲ့ query tab ကို နာမည်ပြောင်းပါ |
| More ▾ ထဲမှာ `↑` / `↓` | Table-tools menu ထဲမှာ ရွှေ့ပါ (`Esc` က ပိတ်ပေးပြီး focus ပြန်သွားပါတယ်) |
| `Enter` | Focus ရနေတဲ့ grid cell ကို ပြင်ပါ (read-only ဆိုရင် row ကြည့်ပါ) |
| `i` / `Esc` | Vim insert / normal mode (Vim keybinding ဖွင့်ထားတဲ့အခါ) |

macOS မှာဆိုရင် ဒီ shortcut တွေအတွက် `Ctrl` အစား `Cmd` သုံးလို့ရပါတယ်။

<a id="18-safety-read-only-means-read-only"></a>
## 18. လုံခြုံရေး — read-only ဆိုတာ တကယ် read-only ပါ

Read-only profile တစ်ခုကို **layer ၃ ခု**မှာ lock လုပ်ထားတာကြောင့် layer တစ်ခုမှာ bug ရှိနေရင်တောင် production database ကို ပြင်လို့ မရပါဘူး —

1. **UI** — အနီရောင် banner၊ mutation ခလုတ်တွေ ပိတ်ထားပါတယ်။
2. **Backend** — query service က SELECT မဟုတ်တဲ့ statement တွေကို ငြင်းပယ်ပါတယ်။ Apply လမ်းကြောင်းတိုင်း (edit၊ DDL၊ restore၊ data sync၊ anonymize၊ Redis/MongoDB mutation တွေ) က read-only ဟုတ်မဟုတ် server ဘက်မှာ ပြန်စစ်ပါတယ်။
3. **Database session** — SQLite file တွေက `mode=ro` + `PRAGMA query_only=ON` နဲ့ ပွင့်ပါတယ်။ PostgreSQL session တွေက `default_transaction_read_only=on` နဲ့ စပါတယ်။ Pooled MySQL connection တိုင်းက မသုံးခင် `SET SESSION TRANSACTION READ ONLY` ကို run ပါတယ်။

**SQL Server ရဲ့ ကန့်သတ်ချက် —** T-SQL မှာ session read-only switch မရှိတာကြောင့် အဲဒီမှာ layer 3 က best-effort သာဖြစ်ပြီး (`ApplicationIntent=ReadOnly` က Availability Group တွေအတွက်ပါ) layer 1–2 က အာမခံချက်ကို ထမ်းထားပါတယ်။ SQL Server မှာ မာကျောတဲ့ အာမခံချက် လိုချင်ရင် **SELECT-only login** နဲ့ ချိတ်ပါ။

အခြား လုံခြုံရေးစည်းမျဉ်းများ —

- Mutation တိုင်းမှာ — **structured input → backend က generate လုပ်တဲ့ SQL → preview → ရှင်းလင်းတဲ့ confirm → transaction → audit log** ပါ။ Frontend က edit၊ DDL၊ sync ဒါမှမဟုတ် anonymize အတွက် raw SQL ကို ဘယ်တော့မှ မပို့ပါဘူး။ Generate လုပ်ထားတဲ့ migration/diff တွေက file/preview သာဖြစ်ပါတယ်။
- Password တွေက OS keyring ထဲမှာရှိပြီး plaintext ဘယ်တော့မှ မဟုတ်ပါဘူး။ Encrypted-file fallback က သင့်ကို သတိပေးပါမယ် ([§3.7](#37-where-passwords-live) ကို ကြည့်ပါ)။
- Cloud account မရှိဘူး၊ telemetry မရှိပါဘူး။ Network call တွေဆိုတာ သင့်ရဲ့ database တွေ၊ သင် configure လုပ်ထားတဲ့ ရွေးချယ်ခွင့်ရှိ SSH/AI endpoint တွေနဲ့ ရွေးချယ်ခွင့်ရှိ GitHub update check သာ ဖြစ်ပါတယ်။
- AI assistant က schema metadata + သင့်မေးခွန်းကိုပဲ ပို့ပြီး row data ကို ဘယ်တော့မှ မပို့ပါဘူး ([§6](#6-sql-runner) ကို ကြည့်ပါ)။
- Connection ပြတ်သွားပြီးရင် write တွေကို အလိုအလျောက် ဘယ်တော့မှ ပြန် retry မလုပ်ပါဘူး ([§2](#2-first-run) ကို ကြည့်ပါ)။
- App ရဲ့ ကိုယ်ပိုင် `app.db` ကို ဖွင့်တဲ့အခါ integrity-check လုပ်ပြီး rotating backup တွေ (`app.db.bak1…3`) ထားပါတယ်။ Corrupt ဖြစ်တဲ့ file ကို နာမည်ပြောင်းပြီး ထိန်းသိမ်းထားပါတယ် (`app.db.corrupt-<timestamp>`၊ ဘယ်တော့မှ မဖျက်ပါဘူး)၊ အသစ်ဆုံး ကျန်းမာတဲ့ backup ကို restore လုပ်ပြီး ဘာဖြစ်သွားလဲဆိုတာ UI က report လုပ်ပါမယ်။

### Production အတွက် SELECT-only account သုံးပါ (အထူးသဖြင့် SQL Server)

အထက်က layer သုံးခုက app ကိုယ်တိုင်ရဲ့ bug တွေကနေ ကာကွယ်ပေးပါတယ်။
Write လုံးဝမလုပ်နိုင်တဲ့ database account ကတော့ ကျန်တာအားလုံး —
laptop အခိုးခံရတာ၊ တခြား tool၊ မှားတဲ့ window မှာ paste လုပ်မိတာ —
ကနေပါ ကာကွယ်ပေးပါတယ်။ Production အတွက် သီးခြား read-only
account နဲ့ ချိတ်ပြီး profile မှာလည်း Read-only ကို အမှတ်ခြစ်ပါ။
ဒါက layer 3 က best-effort သက်သက်ဖြစ်တဲ့ **SQL Server** မှာ
အရေးအကြီးဆုံးပါ — အဲဒီမှာ SELECT-only login ကသာ မာကျောတဲ့
အာမခံချက် ဖြစ်ပါတယ်။

ဥပမာများ (နာမည်တွေ ပြင်ပါ၊ admin အဖြစ် တစ်ကြိမ်သာ run ပါ) —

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

-- SQL Server (login + database user, SELECT သက်သက်)
CREATE LOGIN dbes_ro WITH PASSWORD = '…';
USE shop;
CREATE USER dbes_ro FOR LOGIN dbes_ro;
ALTER ROLE db_datareader ADD MEMBER dbes_ro;
-- db_datareader က SELECT သက်သက်ပါ၊ db_datawriter/ddladmin မထည့်ပါနဲ့။
```

SQLite မှာ account မရှိပါ — မာကျောတဲ့ အာမခံချက်လိုရင် file (နဲ့
directory) ကို filesystem level မှာ read-only ထားပါ၊ ဥပမာ
Linux/macOS မှာ `chmod 444 shop.db`။ Redis ဆိုရင် read command
သက်သက်ရတဲ့ ACL user (`+@read`)၊ MongoDB ဆိုရင် built-in `read`
role သုံးပါ။ ဒီ password တွေကို တခြား credential တွေလိုပဲ
rotate လုပ်ပြီး writable account ကို တကယ်လိုတဲ့အချိန်အတွက်သာ
သီးခြား ထားပါ။

အလေ့အကျင့်ကောင်းများ —

- Production profile တိုင်းကို **Read-only** + အနီရောင် label + Prod group အဖြစ် မှတ်ထားပါ။ တကယ် လိုအပ်မှသာ သီးခြား writable profile တစ်ခု သုံးပြီး ပြီးရင် ဖျက်ပစ်ပါ ဒါမှမဟုတ် disable လုပ်ထားပါ။
- Restore၊ DDL drop နဲ့ data sync မလုပ်ခင် backup ယူပါ။
- SQL preview ကို ဖတ်ပါ။ အကြိမ်တိုင်းပါ။

<a id="19-troubleshooting-and-faq"></a>
## 19. ပြဿနာဖြေရှင်းခြင်းနှင့် အမေးများသောမေးခွန်းများ

<a id="windows-says-windows-protected-your-pc-smartscreen"></a>
### Windows က "Windows protected your PC" လို့ ပြောနေတယ် (SmartScreen)

Build က unsigned ပါ။ **More info → Run anyway** ကို နှိပ်ပါ။ သင့်အဖွဲ့အစည်းက unsigned app တွေကို ပိတ်ထားရင် source ကနေ build လုပ်ပါ (README ကို ကြည့်ပါ) ဒါမှမဟုတ် admin ကို မေးပါ။

<a id="macos-says-the-app-cannot-be-opened--unidentified-developer"></a>
### macOS က app ကို "cannot be opened" / unidentified developer လို့ ပြောနေတယ်

Gatekeeper + unsigned build ပါ။ **App ကို right-click → Open** လုပ်ပြီး confirm လုပ်ပါ။ ပထမဆုံးအကြိမ်ပဲ လိုပါတယ်။

<a id="linux-app-does-not-start--blank-window"></a>
### Linux — app မစဘူး / window အလွတ်ဖြစ်နေတယ်

GTK 3 + WebKitGTK 4.1 install လုပ်ထားလား စစ်ပါ (Debian/Ubuntu မှာ `libgtk-3-0`၊ `libwebkit2gtk-4.1-0`၊ `.deb` က ကြေညာထားပါတယ်)။ အခြား distro တွေမှာဆိုရင် အလားတူတွေကို install လုပ်ပါ။

<a id="connection-refused--timeout"></a>
### Connection refused / timeout

- Server က run နေပြီး ရောက်နိုင်လား (host/port/firewall)။
- Cloud database ဆိုရင် သင့် IP ကို allow-list လုပ်ထားလား။
- SSH ကနေဆိုရင် bastion ကို ရောက်နိုင်ပြီး သင့် key ကို လက်ခံလား။
- **Test Connection** ကို စမ်းကြည့်ပါ — version၊ ကြာချိန်နဲ့ အတိအကျ error ကို ပြပေးပါမယ်။ `dbes ping --profile <name>` က terminal ကနေ အတူတူပဲ ပေးပါမယ်။

<a id="host-key-changed-ssh-error"></a>
### "Host key changed" SSH error

Server ရဲ့ SSH host key က `~/.ssh/known_hosts` ထဲကဟာနဲ့ မတူပါဘူး။ App က ဒါကို အမြဲ ငြင်းပယ်ပါတယ်။ `known_hosts` ထဲက အဟောင်းလိုင်းကို မဖျက်ခင် key တကယ် ပြောင်းသွားတာလား (rebuild/migration) server admin နဲ့ အတည်ပြုပါ။ ဘယ်သူမှ ဘာမှ မပြောင်းခဲ့ဘူးဆိုရင် man-in-the-middle ဖြစ်နိုင်တယ်လို့ သဘောထားပြီး ရပ်လိုက်ပါ။

<a id="passphrase-protected-ssh-key-error"></a>
### Passphrase ခံထားတဲ့ SSH key error

v0.8.0 ကစပြီး support လုပ်ပါတယ်။ Passphrase error နဲ့ connect မအောင်မြင်ရင် သိမ်းထားတဲ့ passphrase မှားနေတာ ဒါမှမဟုတ် မရှိတာ ဖြစ်နိုင်ပါတယ် — profile ကို ပြင်ပြီး key passphrase ကို ပြန်ထည့်ပါ (ရွေးထားတဲ့ key က encrypt လုပ်ထားတာဆိုရင် field ပေါ်လာပါတယ်)၊ save လုပ်ပြီး ပြန် connect လုပ်ပါ။ **Clear passphrase** က သိမ်းထားတဲ့ secret ကို keyring ကနေ ဖျက်ပေးပါတယ်။ Passphrase ကို ဘယ်တော့မှ ပြမပေးဘဲ `app.db` ထဲမှာလည်း မသိမ်းပါ။

<a id="keyring-warning-in-connections"></a>
### Connections ထဲက keyring သတိပေးချက်

OS keyring မတွေ့တာကြောင့် password တွေက encrypted-file fallback ကို သုံးနေပါတယ် (အားနည်းပါတယ်)။ Linux မှာ Secret Service provider တစ်ခု (GNOME Keyring / KWallet) install/enable လုပ်ပြီး profile ကို ပြန် save လုပ်ပါ။

<a id="editing-is-disabled--table-is-read-only-in-the-grid"></a>
### Editing ပိတ်ထားတယ် / table က grid ထဲမှာ read-only ဖြစ်နေတယ်

Profile က read-only ဖြစ်နေတာ (အနီရောင် banner — တမင်လုပ်ထားတာပါ)၊ ဒါမှမဟုတ် table မှာ primary key မရှိတာ / view ဖြစ်နေတာပါ။ Grid က အကြောင်းရင်းကို ပြပေးပါတယ်။ PK မရှိတဲ့ table တွေအတွက် SQL runner ကို သုံးပါ၊ သတိထားပြီး သုံးပါ။

<a id="a-write-failed-when-the-connection-dropped"></a>
### Connection ပြတ်တဲ့အခါ write တစ်ခု မအောင်မြင်ခဲ့ဘူး

ရလဒ်ကို ဒီဇိုင်းအရကိုက မသိနိုင်ပါဘူး — write တွေကို အလိုအလျောက် ဘယ်တော့မှ ပြန် retry မလုပ်ပါဘူး။ Double insert တွေ မဖြစ်အောင် ပြန်ချိတ်ပြီး ပြန် apply မလုပ်ခင် data ကို စစ်ပါ။

<a id="very-large-tables-feel-slow"></a>
### Table အကြီးကြီးတွေ နှေးနေတယ်လို့ ခံစားရတယ်

အတိအကျ အရေအတွက်ကို မတောင်းမချင်း row အရေအတွက်တွေက ခန့်မှန်းချက်သာဖြစ်ပါတယ်။ Paging က `LIMIT pageSize+1` ကို သုံးပါတယ်။ Table အကြီးကြီးတွေမှာ quick search ထက် filter ကို ပိုသုံးပါ၊ result cap ကို လျှော့ပါ၊ scroll လုပ်မယ့်အစား export (streaming) ကို သုံးပါ။ Global search နဲ့ diff မှာ ရှင်းလင်းတဲ့ cap တွေ ရှိပြီး truncation ကို report လုပ်ပါတယ်။

<a id="scheduled-export-did-not-run"></a>
### Scheduled export မ�run ခဲ့ဘူး

Schedule တွေက app ပွင့်နေတဲ့အချိန်မှာပဲ run ပါတယ်။ လွတ်သွားတဲ့ run တစ်ခုက နောက်တစ်ကြိမ် ဖွင့်တဲ့အခါ တစ်ကြိမ် fire လုပ်ပါမယ်။ Error တွေအတွက် run history ကို စစ်ပါ (folder မရှိတာ၊ profile password ပြောင်းသွားတာ)။

<a id="update-banner-never-appears"></a>
### Update banner ဘယ်တော့မှ မပေါ်ဘူး

Update check က Settings မှာ ပိတ်ထားတာ ဖြစ်နိုင်တယ်၊ ဒါမှမဟုတ် သင်က နောက်ဆုံးဗားရှင်းပေါ်မှာ ရှိနေပြီးသား ဖြစ်နိုင်ပါတယ်။ Manual check — Settings → About ပါ။ Check အတွက် GitHub ဆီ internet လိုပါတယ်။ Offline failure တွေက တိတ်တိတ်လေးပဲ ဖြစ်ပါတယ်။

<a id="where-is-my-data-stored"></a>
### ကျွန်တော့် data က ဘယ်မှာ သိမ်းထားသလဲ။

Profile၊ history၊ audit log၊ settings၊ schedule နဲ့ bookmark တွေက OS config directory ထဲက `app.db` ထဲမှာ ရှိပါတယ် (`<config>/db-quick-browser/`)၊ rotating backup တွေနဲ့ပါ။ Password တွေက OS keyring ထဲမှာ (ဒါမှမဟုတ် encrypted fallback file ထဲမှာ) ရှိပါတယ်။ Cloud ဆီ ဘာမှ မပို့ပါဘူး။

<a id="does-it-support-oracle--native-duckdb"></a>
### Oracle / native DuckDB ကို support လုပ်သလား။

Oracle ကို support လုပ်ပါတယ် (pure-Go `go-ora` driver၊ CI မှာ Oracle Free 23ai နဲ့ live စမ်းထားပါတယ်) — service name နဲ့ SID၊ owner၊ wallet TLS နဲ့ read-only model အတွက် [§3.8](#38-oracle) ကို ကြည့်ပါ။ Native DuckDB က roadmap item အဖြစ် ဆက်ရှိနေပါတယ် (သူ့ Go driver က CGO လိုပါတယ်)၊ Parquet/CSV/JSON file တွေကတော့ file-query mode နဲ့ ဒီနေ့ အလုပ်လုပ်နေပါပြီ ([§14](#14-data-files-parquet--csv--json))။

<a id="20-glossary"></a>
## 20. ဝေါဟာရ ရှင်းလင်းချက်

| ဝေါဟာရ | အဓိပ္ပာယ် |
|---|---|
| Profile | Save လုပ်ထားတဲ့ connection တစ်ခု (driver၊ host၊ database၊ group၊ read-only flag)။ Password တွေကို keyring ထဲမှာ သီးခြား သိမ်းပါတယ်။ |
| Read-only profile | Data ကို ပြင်လို့မရအောင် UI + backend + database-session layer တွေမှာ lock လုပ်ထားတဲ့ profile တစ်ခုပါ။ |
| Pending changes | Local မှာ စုထားတဲ့ cell edit တွေ၊ apply မလုပ်ရသေးပါဘူး။ SQL preview + confirm ပြီးမှသာ apply လုပ်ပါတယ်။ |
| SQL preview | Mutation တစ်ခု apply မလုပ်ခင် ပြပေးတဲ့ generate လုပ်ထားတဲ့ statement အတိအကျတွေပါ။ |
| Audit log | Apply လုပ်လိုက်တဲ့ အပြောင်းအလဲတွေရဲ့ local မှတ်တမ်းပါ (edit၊ DDL၊ restore၊ sync၊ …)။ |
| DDL | Data Definition Language — table/index `CREATE`/`ALTER`/`DROP` statement တွေပါ။ |
| ERD | Table တွေနဲ့ foreign key တွေရဲ့ entity-relationship diagram ပါ။ |
| FK | Foreign key — အခြား table တစ်ခုရဲ့ key ကို ရည်ညွှန်းထားတဲ့ column တစ်ခုပါ။ |
| EXPLAIN | Database ရဲ့ query execution plan ပါ (cost၊ scan၊ join တွေ)။ |
| Seq/full scan | Index သုံးမယ့်အစား table တစ်ခုလုံးကို ဖတ်တာပါ။ Index တစ်ခုနဲ့ မကြာခဏ ပြင်လို့ရပါတယ်။ |
| Dump | Schema + data ကို SQL အဖြစ် (ဒါမှမဟုတ် SQLite file copy အဖြစ်) သိမ်းထားတဲ့ backup file တစ်ခုပါ။ |
| Anonymize | Personal field တွေကို လက်တွေ့ကျတဲ့ fake တွေနဲ့ အစားထိုးပြီး data copy လုပ်တာပါ။ |
| BYOK | Bring your own key — သင့်ရဲ့ AI provider API key ကို သင်ကိုယ်တိုင် ပေးရတာပါ။ |
| `app.db` | App ရဲ့ ကိုယ်ပိုင် local SQLite store ပါ (profile/history/settings)။ သင့်ရဲ့ database မဟုတ်ပါဘူး။ |
| `dbes` | Profile တွေနဲ့ safety guard တွေကို မျှဝေသုံးတဲ့ command-line companion ပါ (`dbqb` = deprecated alias, တစ်ခု release cycle)။ |

---

*Database Engineering Studio v1.1.3 · [README](../README.md) ·
[English guide](USER_GUIDE.md) · Build တွေက unsigned ပါ။
Community edition က MIT License ဖြစ်ပြီး `pro/` Professional
module များက commercial licence ဖြင့် source-available
ဖြစ်ပါတယ် — [EDITIONS.my.md](EDITIONS.my.md) ကို ကြည့်ပါ။*
