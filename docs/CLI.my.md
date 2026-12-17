# dbes CLI — command အကိုးအကား

[English](CLI.md) | **မြန်မာ**

`dbes` သည် Database Engineering Studio ၏ pure-Go command-line
companion ဖြစ်သည်။ နာမည်ဟောင်း **`dbqb` ကို deprecated alias အဖြစ်**
release တစ်ခုစာ ဆက်ထားသည် — binary နှစ်ခုလုံးသည် command set
အတူတူပင် run ပြီး help တွင် မိမိနာမည်ကို ပြသည်။ Profile များ၊
password များ (OS keyring / encrypted fallback၊ **ဘယ်တော့မှ
မပြပါ**), SSH tunnel နှင့် safety guard များသည် desktop app နှင့်
မျှဝေသုံးသည် (`app.db` သည် OS config directory ထဲတွင်ရှိပြီး
`--data-dir DIR` သို့မဟုတ် `$DBQB_DATA_DIR` ဖြင့် override
လုပ်နိုင်သည်)။

Release asset များ — `dbes_<version>_<os>` (deprecated
`dbqb_<version>_<os>` alias binary ကိုလည်း release တစ်ခုစာ
တွဲထည့်ပေးသည်)။ Source ကနေ build လုပ်ရန် —
`go build -trimpath -ldflags="-s -w" -o dbes ./cmd/dbes`။

Command အားလုံး **non-interactive** ဖြစ်သည် — prompt ဘယ်တော့မှ
မမေးပါ။ Overwrite နှင့် destructive action များအတွက် `--yes` ကို
အတိအလင်း ပေးရမည်။ Studio command တိုင်းတွင် scripting/CI အတွက်
`--json` ပါဝင်သည်။

## Exit code များ (contract၊ စမ်းသပ်ပြီး)

| Code | အဓိပ္ပာယ် |
|---|---|
| 0 | အောင်မြင်သည် (verify/test/validate အောင်မြင်ခြင်းအပါအဝင်) |
| 1 | မအောင်မြင်ပါ — runtime/query error၊ backup-verify မအောင်မြင်၊ test-run မအောင်မြင်၊ migration-validate မကိုက်၊ `--fail-on-diff` ဖြင့် schema ကွာခြား၊ audit hash chain ကျိုး |
| 2 | Usage error (command/flag မှား၊ လိုအပ်သော flag မပါ၊ passphrase env var မရှိ) |
| 3 | Safety-guard ငြင်းပယ်မှု (read-only mutation၊ `--yes` မပါဘဲ destructive statement သို့မဟုတ် file overwrite၊ Redis/MongoDB profile ကို SQL command၊ licence မရှိဘဲ Professional feature) |

## Studio command များ (Phase 13)

```bash
# Connections
dbes connection list --json
dbes connection test --profile prod-mysql --json

# Schema
dbes schema inspect --profile shop --json
dbes schema inspect --profile shop --table users --json
dbes schema diff --profile-a staging --profile-b prod --fail-on-diff   # CI gate

# Migrations (generate/status/validate; apply သည် desktop-only, typed confirm)
dbes migration generate --source staging --target prod --name add_users \
  --out database/migrations
dbes migration status --json
dbes migration validate --dir database/migrations --json   # tamper ဖြစ်လျှင် exit 1

# Data
dbes data export --profile shop --table users --format csv --out users.csv

# Backup (passphrase ကို env var မှ ယူသည်, argv မှ မဟုတ်; manifest sidecar + catalogue)
BACKUP_PASSPHRASE='…' dbes backup create --profile shop \
  --out backups/shop.db.gz.enc --compress --passphrase-env BACKUP_PASSPHRASE
BACKUP_PASSPHRASE='…' dbes backup verify --file backups/shop.db.gz.enc \
  --passphrase-env BACKUP_PASSPHRASE --restore-test --json   # မအောင်မြင်လျှင် exit 1

# Tests (Testing Studio suite, read-only SQL assertion, သို့မဟုတ် basic quality check)
dbes test run --profile shop --suite tests/suite.json --report report.html --json
dbes test run --profile shop --file tests.json --json        # မအောင်မြင်လျှင် exit 1
dbes test run --profile shop --table orders --json
```

`tests.json`:

```json
{"tests":[
  {"name":"users exist","sql":"SELECT COUNT(*) FROM users","expect":"scalar>=1"},
  {"name":"no orphan orders","sql":"SELECT COUNT(*) FROM orders o LEFT JOIN users u ON u.id=o.user_id WHERE u.id IS NULL","expect":"scalar==0"}
]}
```

`expect` — `no-error` · `rows>=N` · `rows==N` · `scalar>=N` ·
`scalar==VALUE` · `scalar!=VALUE`။ SELECT မဟုတ်သော statement
များကို test တစ်ခုချင်းစီတွင် ငြင်းပယ်ပြီး ဘယ်တော့မှ မ run ပါ။

`--suite` သည် Testing Studio suite file (project `tests/*.json`၊
Phase 10) ကို run သည် — schema၊ constraint/FK၊ duplicate၊ null၊
integrity စစ်ဆေးမှုများ၊ read-only SQL assertion များ (`truthy` /
`rows=N` / `rows>=N` / `scalar=value`) နှင့် scratch SQLite ပေါ်တွင်
migration test များဖြစ်သည်။ Test တစ်ခုချင်းစီ၏ pass/fail/skip/error
ကို ပြပြီး (`--json` ဖြင့် report အပြည့်အစုံ)၊ `--report
file.html|file.json` ဖြင့် HTML/JSON report ရေးကာ test တစ်ခုခု
မအောင်မြင်လျှင် exit 1 ဖြင့် ထွက်သည်။

## Audit Export & Compliance (Professional)

```bash
dbes audit verify [--json]
dbes audit export --out DIR [--from DATE|RFC3339] [--to DATE|RFC3339] \
  [--profile NAME] [--actor USER] [--kind KIND] [--redact-literals] [--json]
```

Verb နှစ်ခုလုံးသည် ပထမဆုံး Professional feature (`audit-export`၊
`pro/` ထဲတွင် source-available၊ MIT မဟုတ် —
[EDITIONS.my.md](EDITIONS.my.md) ကို ကြည့်ပါ) ဖြစ်သည်။
`audit-export` အခွင့်အရေးပါသော Professional licence လိုအပ်ပြီး
licence ကို `app.db` ဘေးရှိ `license.json` (Settings > Edition &
Licence က import လုပ်သော file) သို့မဟုတ် `$DBES_LICENSE_FILE`
မှ ဖတ်သည်။ Verification သည် offline ဖြစ်သည်။ Licence မမှန်လျှင်
နှစ်ခုလုံး exit `3` (`--json` output တွင် `professional_required`)
ဖြင့် ထွက်ပြီး log ကို လုံးဝ မထိပါ။ Audit log ကိုယ်တိုင်၊ ၎င်း၏
hash chain နှင့် preview count များသည် Community/MIT အဖြစ်
licence မလိုဘဲ desktop app တွင် ဖတ်နိုင်ဆဲဖြစ်သည်။

`export` သည် compliance bundle ကို `--out` သို့ ရေးသည်
(မဖြစ်မနေလိုပြီး မရှိလျှင် ဖန်တီးပေးသည်၊ file များ `0600`) —
`audit-report.html`၊ `audit-entries.csv`၊ `audit-entries.json` နှင့်
`manifest.json` (count များ၊ filter၊ chain result၊ file အလိုက်
SHA-256 hash များ၊ manifest hash) တို့ဖြစ်သည်။ Hash chain ကို
log တစ်ခုလုံးအပေါ် verify လုပ်ပြီး filter က ပါဝင်မည့် entry
များကိုသာ ရွေးသည်။ SQL preview ထဲက secret pattern များကို အမြဲ
redact လုပ်ပြီး `--redact-literals` က SQL string literal များကိုပါ
အစားထိုး ဖုံးပေးသည်။ Pre-chain entry များ (hash chaining မရှိခင်က)
ကို pre-chain ဟု ရိုးသားစွာ report လုပ်ပြီး နောက်မှ ပြန်မဖြည့်ပါ။

`verify` သည် hash chain ကို log တစ်ခုလုံးအပေါ် ပြန်တွက်ပြီး
ကျိုးနေလျှင် (ပထမဆုံး ကျိုးသော entry ကို ဖော်ပြပြီး) သို့မဟုတ်
chained entry မရှိသေးလျှင် exit `1`၊ မှန်ကန်လျှင် exit `0`
ဖြင့် ထွက်သည်။

## CI ဥပမာများ

```yaml
# GitHub Actions နမူနာ — profile သည် runner ပေါ်က app.db ထဲတွင် ရှိရမည်
# (တစ်ကြိမ် seed လုပ်ပါ, သို့မဟုတ် --data-dir ကို ပြင်ဆင်ထားသော directory သို့ ညွှန်ပါ)။
- name: Schema drift gate
  run: dbes schema diff --profile-a staging --profile-b prod --fail-on-diff
- name: Migration checksums
  run: dbes migration validate --dir database/migrations --json
- name: Data tests
  run: dbes test run --profile shop --suite tests/suite.json --report report.html --json
- name: Backup + verify
  env:
    BACKUP_PASSPHRASE: ${{ secrets.BACKUP_PASSPHRASE }}
  run: |
    dbes backup create --profile shop --out backup.db.gz.enc \
      --compress --passphrase-env BACKUP_PASSPHRASE --json
    dbes backup verify --file backup.db.gz.enc \
      --passphrase-env BACKUP_PASSPHRASE --restore-test --json
```

## Classic command များ (မပြောင်းလဲ)

`profiles list`၊ `ping`၊ `query`၊ `export`၊ `schema-doc`၊ `diff`၊
`search`၊ `quality`၊ `redis get|scan|export`၊ `mongo find|export`၊
`audit export|verify` (Professional၊ အထက်တွင်ကြည့်ပါ)၊ `version`၊
`help [command]`။ `profiles list` နှင့် `ping` တို့တွင်လည်း
`--json` ရသည်။ Command တစ်ခုချင်းစီ၏ help အတွက်
`dbes help <command>` ကို run ပါ။

လုံခြုံရေး — read-only profile များက mutation များကို ငြင်းပယ်သည်။
Destructive statement များ (`DROP`/`TRUNCATE`/`ALTER`၊ `WHERE`
မပါသော `UPDATE`/`DELETE`) အတွက် `--yes` လိုအပ်သည်။
Redis/MongoDB verb များသည် design အရ read-only ဖြစ်သည်
(set/delete/insert/update verb မရှိပါ)။
