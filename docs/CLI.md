# dbes CLI — command reference

**English** | [မြန်မာ](CLI.my.md)

`dbes` is the pure-Go command-line companion to Database Engineering
Studio. The old name **`dbqb` is kept as a deprecated alias** for one
release cycle — both binaries run the identical command set and print
their own name in help. Profiles, passwords (OS keyring / encrypted
fallback, **never printed**), SSH tunnels and safety guards are shared
with the desktop app (`app.db` in the OS config directory; override
with `--data-dir DIR` or `$DBQB_DATA_DIR`).

Release assets: `dbes_<version>_<os>` (plus the deprecated
`dbqb_<version>_<os>` alias binary for one release cycle); from
source: `go build -trimpath -ldflags="-s -w" -o dbes ./cmd/dbes`.

All commands are **non-interactive**: nothing prompts. Overwrites and
destructive actions need an explicit `--yes`. Every Studio command
supports `--json` for scripting/CI.

## Exit codes (contract, tested)

| Code | Meaning |
|---|---|
| 0 | Success (including verify/test/validate passing) |
| 1 | Failure — runtime/query error, backup-verify failure, test-run failure, migration-validate mismatch, schema diff with `--fail-on-diff`, broken audit hash chain |
| 2 | Usage error (unknown command/flag, missing required flag, unset passphrase env var) |
| 3 | Safety-guard refusal (read-only mutation, destructive statement or file overwrite without `--yes`, SQL command against a Redis/MongoDB profile, Professional feature without a licence) |

## Studio commands (Phase 13)

```bash
# Connections
dbes connection list --json
dbes connection test --profile prod-mysql --json

# Schema
dbes schema inspect --profile shop --json
dbes schema inspect --profile shop --table users --json
dbes schema diff --profile-a staging --profile-b prod --fail-on-diff   # CI gate

# Migrations (generate/status/validate; apply is desktop-only, typed confirm)
dbes migration generate --source staging --target prod --name add_users \
  --out database/migrations
dbes migration status --json
dbes migration validate --dir database/migrations --json   # exit 1 on tamper

# Data
dbes data export --profile shop --table users --format csv --out users.csv

# Backup (passphrase from env, never argv; manifest sidecar + catalogue)
BACKUP_PASSPHRASE='…' dbes backup create --profile shop \
  --out backups/shop.db.gz.enc --compress --passphrase-env BACKUP_PASSPHRASE
BACKUP_PASSPHRASE='…' dbes backup verify --file backups/shop.db.gz.enc \
  --passphrase-env BACKUP_PASSPHRASE --restore-test --json   # exit 1 on failure

# Tests (Testing Studio suite, read-only SQL assertions, or basic quality checks)
dbes test run --profile shop --suite tests/suite.json --report report.html --json
dbes test run --profile shop --file tests.json --json        # exit 1 on failure
dbes test run --profile shop --table orders --json
```

`tests.json`:

```json
{"tests":[
  {"name":"users exist","sql":"SELECT COUNT(*) FROM users","expect":"scalar>=1"},
  {"name":"no orphan orders","sql":"SELECT COUNT(*) FROM orders o LEFT JOIN users u ON u.id=o.user_id WHERE u.id IS NULL","expect":"scalar==0"}
]}
```

`expect`: `no-error` · `rows>=N` · `rows==N` · `scalar>=N` ·
`scalar==VALUE` · `scalar!=VALUE`. Non-SELECT statements are refused
per test, never executed.

`--suite` runs a Testing Studio suite file (project `tests/*.json`,
Phase 10): schema, constraint/FK, duplicate, null and integrity
checks, read-only SQL assertions (`truthy` / `rows=N` / `rows>=N` /
`scalar=value`) and migration tests on scratch SQLite. It prints
pass/fail/skip/error per test (or the full report with `--json`),
writes an HTML/JSON report with `--report file.html|file.json`, and
exits 1 when any test fails or errors.

## Audit Export & Compliance (Professional)

```bash
dbes audit verify [--json]
dbes audit export --out DIR [--from DATE|RFC3339] [--to DATE|RFC3339] \
  [--profile NAME] [--actor USER] [--kind KIND] [--redact-literals] [--json]
```

Both verbs are the first Professional feature (`audit-export`,
source-available in `pro/`, not MIT — see [EDITIONS.md](EDITIONS.md)).
They require a Professional licence entitling `audit-export`, read
from `license.json` next to `app.db` (the file Settings > Edition &
Licence imports) or `$DBES_LICENSE_FILE`; verification is offline.
Without a valid licence both exit `3` (`professional_required` in
`--json` output) and never touch the log. The audit log itself, its
hash chain and preview counts stay Community/MIT and readable in
the desktop app without a licence.

`export` writes the compliance bundle to `--out` (required, created
if missing; files `0600`): `audit-report.html`, `audit-entries.csv`,
`audit-entries.json` and `manifest.json` (counts, filter, chain
result, per-file SHA-256 hashes, manifest hash). The hash chain is
verified over the whole log; the filter only selects included
entries. Secret patterns in SQL previews are always redacted;
`--redact-literals` also replaces SQL string literals. Pre-chain
entries (from before hash chaining) are reported honestly as
pre-chain, never backfilled.

`verify` recomputes the hash chain over the whole log and exits `1`
when it is broken (naming the first broken entry) or nothing is
chained yet, `0` when valid.

## CI examples

```yaml
# GitHub Actions sketch — profile must exist in app.db on the runner
# (seed it once, or point --data-dir at a prepared directory).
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

## Classic commands (unchanged)

`profiles list`, `ping`, `query`, `export`, `schema-doc`, `diff`,
`search`, `quality`, `redis get|scan|export`, `mongo find|export`,
`audit export|verify` (Professional, above), `version`,
`help [command]`. `profiles list` and `ping` also accept
`--json`. Run `dbes help <command>` for per-command help.

Safety: read-only profiles reject mutations; destructive statements
(`DROP`/`TRUNCATE`/`ALTER`, `UPDATE`/`DELETE` without `WHERE`)
require `--yes`. Redis/MongoDB verbs are read-only by design (no
set/delete/insert/update verb exists).

---

# dbes CLI — မြန်မာ အကျဉ်း

`dbes` သည် Database Engineering Studio ၏ pure-Go command-line
companion ဖြစ်သည်။ နာမည်ဟောင်း **`dbqb` ကို deprecated alias အဖြစ်**
release တစ်ခုစာ ဆက်ထားပြီး command set အတူတူပင် run သည်။
Profile များ၊ password များ (OS keyring / encrypted fallback,
**ဘယ်တော့မှ မပြပါ**), SSH tunnel နှင့် safety guard များသည် desktop
app နှင့် မျှဝေသုံးသည် (`--data-dir DIR` သို့မဟုတ်
`$DBQB_DATA_DIR` ဖြင့် override လုပ်နိုင်သည်)။

Release asset များ: `dbes_<version>_<os>` (deprecated
`dbqb_<version>_<os>` alias binary ကိုလည်း တစ်ခု release cycle
အတွက် တွဲထည့်ပေးသည်); source ကနေ:
`go build -trimpath -ldflags="-s -w" -o dbes ./cmd/dbes`။

Command အားလုံး **non-interactive** ဖြစ်သည် — prompt မမေးပါ။
Overwrite နှင့် destructive action များအတွက် `--yes` ကို အတိအလင်း
ပေးရမည်။ Studio command တိုင်းတွင် scripting/CI အတွက် `--json`
ပါဝင်သည်။

## Exit code များ (contract, စမ်းသပ်ပြီး)

| Code | အဓိပ္ပာယ် |
|---|---|
| 0 | အောင်မြင်သည် (verify/test/validate အောင်မြင်ခြင်းအပါအဝင်) |
| 1 | မအောင်မြင်ပါ — runtime/query error, backup-verify မအောင်မြင်, test-run မအောင်မြင်, migration checksum မကိုက်, `--fail-on-diff` ဖြင့် schema ကွာခြား |
| 2 | Usage error (command/flag မှား, လိုအပ်သော flag မပါ, passphrase env var မရှိ) |
| 3 | Safety-guard ငြင်းပယ်မှု (read-only mutation, `--yes` မပါဘဲ destructive statement သို့မဟုတ် file overwrite, Redis/MongoDB profile ကို SQL command) |

## Studio command များ (Phase 13)

အထက်ပါ English ဥပမာများကို ကြည့်ပါ — `connection list|test`,
`schema inspect|diff`, `migration generate|status|validate`
(apply သည် desktop-only, typed confirm), `data export`,
`backup create|verify` (passphrase ကို env var မှ ယူသည်, argv မှ
မဟုတ်; manifest sidecar + catalogue), `test run` (Testing Studio
suite `--suite tests/suite.json` — schema/constraint/duplicate/null/
integrity စစ်ဆေးမှု၊ read-only SQL assertion၊ scratch SQLite တွင်
migration test; `--report report.html` ဖြင့် HTML/JSON report ထုတ်နိုင်;
မအောင်မြင်ရင် exit 1)။

Professional command — `dbes audit verify [--json]` နှင့်
`dbes audit export --out DIR [--from/--to/--profile/--actor/--kind]
[--redact-literals] [--json]` — `audit-export` အခွင့်အရေးပါတဲ့
Professional licence (`app.db` ဘေးက `license.json` သို့မဟုတ်
`$DBES_LICENSE_FILE`) လိုပြီး မရှိလျှင် exit 3 ဖြင့် ငြင်းကာ log ကို
မထိပါ။ Audit log ကိုယ်တိုင်က Community/MIT အဖြစ် licence မလိုဘဲ
ဖတ်နိုင်ပါတယ်။ အပြည့်အစုံ မြန်မာဘာသာဖြင့် [CLI.my.md](CLI.my.md)
တွင် ဖတ်ပါ။

Classic command များ (`profiles list`, `ping`, `query`, `export`,
`schema-doc`, `diff`, `search`, `quality`, `redis`, `mongo`) ကို
မပြောင်းဘဲ ဆက်ထားသည်။ `dbes help <command>` ဖြင့် command တစ်ခုချင်း
help ကို ကြည့်နိုင်သည်။
