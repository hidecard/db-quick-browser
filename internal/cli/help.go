package cli

const helpText = `dbqb — command-line companion for Database Engineering Studio
(formerly DB Quick-Browser; the old CLI name remains a deprecated alias)

Usage:
  dbqb [--data-dir DIR] <command> [flags] [args]

Commands:
  connection list|test     List profiles / test a connection (--json)
  schema inspect|diff      Inspect schema / diff two profiles (--json)
  migration generate|status|validate
                           Generate up/down files, list saved, verify checksums
  data export              Export a table (alias of export)
  backup create|verify     Catalogue backup (gzip/encrypt) / verify + restore test
  test run                 Read-only SQL assertions or basic quality tests (CI)
  audit export|verify      Professional: compliance export bundle / hash-chain verify
  profiles list            List saved connection profiles (never passwords)
  query                    Run SQL against a profile
  export                   Export a table to CSV/JSON (streaming)
  schema-doc               Generate schema documentation (Markdown/HTML)
  diff                     Compare a table between two profiles (counts)
  search                   Global text search across tables
  quality                  Data-quality report for one table
  ping                     Test a profile connection (SQL, Redis, MongoDB)
  redis get|scan|export    Read Redis keys (read-only, JSON export)
  mongo find|export        Read MongoDB documents (read-only, JSON/NDJSON)
  version                  Print the dbqb version
  help [command]           Show this help, or help for one command

Profiles are the ones saved in the desktop app (app.db in the OS
config directory). --profile accepts a numeric id or a profile name.
Passwords come from the same OS keyring / encrypted fallback as the
desktop app and are never printed.

Data directory: --data-dir DIR, else $DBQB_DATA_DIR, else
<OS config dir>/db-quick-browser (same as the desktop app).

Safety: read-only profiles reject mutations; destructive statements
(DROP/TRUNCATE/ALTER, UPDATE/DELETE without WHERE) require --yes.
All commands are non-interactive: overwrites and destructive actions
need an explicit --yes, never a prompt. Backup passphrases come from
a named environment variable (--passphrase-env), never argv, and
secrets are never printed.

Exit codes: 0 success · 1 failure (incl. backup-verify / test-run /
migration-validate failure, schema diff with --fail-on-diff, broken
audit chain) · 2 usage error · 3 guard refusal (read-only mutation,
destructive statement or overwrite without --yes, Professional
feature without a licence)

Examples:
  dbqb profiles list
  dbqb ping --profile prod-mysql
  dbqb query --profile 2 "SELECT id, name FROM users LIMIT 10"
  dbqb query --profile shop --format csv --file report.sql > report.csv
  dbqb export --profile shop --table users --format csv --out users.csv
  dbqb schema-doc --profile shop --format md --out schema.md
  dbqb diff --profile-a staging --profile-b prod --table users
  dbqb search --profile shop "yangon"
  dbqb quality --profile shop --table users
  dbqb redis scan --profile cache --pattern "session:*" --limit 50
  dbqb redis get --profile cache session:abc --format json
  dbqb mongo find --profile logs --collection events --filter '{"level":"error"}' --limit 20
  dbqb mongo export --profile logs --collection events --format ndjson --out events.ndjson
  dbqb connection list --json
  dbqb schema inspect --profile shop --json
  dbqb schema diff --profile-a staging --profile-b prod --fail-on-diff
  dbqb migration generate --source staging --target prod --name add_users --out database/migrations
  dbqb migration validate --json
  dbqb backup create --profile shop --out backups/shop.db.gz.enc --compress --passphrase-env BACKUP_PASSPHRASE
  dbqb backup verify --file backups/shop.db.gz.enc --passphrase-env BACKUP_PASSPHRASE --restore-test --json
  dbqb test run --profile shop --file tests.json --json
  dbqb audit verify --json
  dbqb audit export --out audit-evidence --from 2026-12-01 --redact-literals
`

var commandHelpText = map[string]string{
	"profiles": `Usage: dbqb profiles list [--format table|json]

List saved connection profiles: id, name, driver, host, database,
group and read-only flag. Passwords and secret references are never
shown.

Example:
  dbqb profiles list
`,
	"query": `Usage: dbqb query --profile <id|name> [--format table|csv|json]
                  [--limit N] [--yes] "<SQL>"
       dbqb query --profile <id|name> --file query.sql [flags]

Run one or more SQL statements (a file or argument may contain
several, separated by ';'). All statements are guard-checked before
any of them runs: read-only profiles reject mutations, and
destructive statements (DROP/TRUNCATE/ALTER, UPDATE/DELETE without
WHERE) require --yes. Results are capped at --limit rows (default:
the app result-cap setting); truncation is reported. Redis/MongoDB
profiles have no SQL — use dbqb redis / dbqb mongo for those.

Examples:
  dbqb query --profile shop "SELECT COUNT(*) FROM orders"
  dbqb query --profile 2 --format json "SELECT id, name FROM users"
  dbqb query --profile shop --file cleanup.sql --yes
`,
	"export": `Usage: dbqb export --profile <id|name> --table T
                   [--format csv|json|ndjson|sql|xlsx]
                   [--out file] [--limit N]

Stream a whole table to a file (default: stdout; summary then goes
to stderr). Rows stream one by one — no result cap unless --limit
is given. A partial file is removed if the export fails.

Examples:
  dbqb export --profile shop --table users --format csv --out users.csv
  dbqb export --profile shop --table users --format json > users.json
`,
	"schema-doc": `Usage: dbqb schema-doc --profile <id|name> [--format md|html] [--out file]

Generate schema documentation for every table/view (columns,
indexes, foreign keys). HTML is self-contained with an embedded ERD.
Default output is stdout.

Example:
  dbqb schema-doc --profile shop --format md --out schema.md
`,
	"diff": `Usage: dbqb diff --profile-a <id|name> --profile-b <id|name> --table T
                 [--format table|json] [--limit N]

Compare one table between two profiles by primary/unique key and
print summary counts only: rows only in A, only in B, changed and
unchanged. Scans at most --limit rows per side (default 50000);
truncation is reported. Read-only: nothing is written.

Example:
  dbqb diff --profile-a staging --profile-b prod --table users
`,
	"search": `Usage: dbqb search --profile <id|name> [--limit N]
                   [--format table|json] "<term>"

Search text columns across all tables (views skipped; caps: 200
tables, 50 text columns per table, 500 hits). --limit caps hits per
table (default 20, max 100).

Example:
  dbqb search --profile shop "yangon"
`,
	"quality": `Usage: dbqb quality --profile <id|name> --table T
                    [--format table|json|csv]

Data-quality report for one table: NULL/empty percentages, duplicate
groups, orphan foreign keys, email/phone pattern failures (sampled).

Example:
  dbqb quality --profile shop --table users --format json
`,
	"ping": `Usage: dbqb ping --profile <id|name> [--format table|json]

Test a profile connection and print the server version and latency.
Works for SQL drivers, Redis and MongoDB.

Example:
  dbqb ping --profile prod-mysql
`,
	"redis": `Usage: dbqb redis get --profile <id|name> [--format table|json] <key>
       dbqb redis scan --profile <id|name> [--pattern P] [--limit N]
                       [--format table|json]
       dbqb redis export --profile <id|name> [--pattern P] [--limit N]
                         [--format json] [--out file]

Read-only Redis access for a saved redis profile: there is no
delete/set verb, so read-only profiles work and nothing mutates.
get shows one key (string/hash/list/set/zset; value capped at
64 KiB / 200 entries, truncation flagged). scan lists keys
matching --pattern (default *, --limit default 100, max 10000).
export writes matching keys with values as JSON (hash = object,
list/set = array, zset = [{member,score}]) to --out or stdout
(summary then goes to stderr).

Examples:
  dbqb redis get --profile cache session:abc
  dbqb redis scan --profile cache --pattern "user:*" --format json
  dbqb redis export --profile cache --pattern "user:*" --out users.json
`,
	"mongo": `Usage: dbqb mongo find --profile <id|name> --collection C
                       [--filter '<extended JSON>'] [--limit N]
                       [--format table|json|ndjson]
       dbqb mongo export --profile <id|name> --collection C
                         [--filter '<extended JSON>'] [--limit N]
                         [--format json|ndjson] [--out file]

Read-only MongoDB access for a saved mongodb profile: there is
no insert/update/delete verb, so read-only profiles work and
nothing mutates. --filter is extended JSON ({"$oid": "..."}
works). find --limit defaults to 50 (max 200); export defaults
to 1000 (max 10000) and writes a JSON array or NDJSON lines to
--out or stdout (summary then goes to stderr). Truncation (more
documents match than --limit) is always reported.

Examples:
  dbqb mongo find --profile logs --collection events --limit 20
  dbqb mongo find --profile logs --collection events --filter '{"level":"error"}' --format json
  dbqb mongo export --profile logs --collection events --format ndjson --out events.ndjson
  dbqb connection list --json
  dbqb schema inspect --profile shop --json
  dbqb schema diff --profile-a staging --profile-b prod --fail-on-diff
  dbqb migration generate --source staging --target prod --name add_users --out database/migrations
  dbqb migration validate --json
  dbqb backup create --profile shop --out backups/shop.db.gz.enc --compress --passphrase-env BACKUP_PASSPHRASE
  dbqb backup verify --file backups/shop.db.gz.enc --passphrase-env BACKUP_PASSPHRASE --restore-test --json
  dbqb test run --profile shop --file tests.json --json
`,

	"connection": `Usage: dbqb connection list [--json]
       dbqb connection test --profile <id|name> [--json]

List saved connection profiles (never passwords) or test one
connection. Aliases of profiles list / ping with uniform --json.

Examples:
  dbqb connection list --json
  dbqb connection test --profile prod-mysql --json
`,
	"schema": `Usage: dbqb schema inspect --profile <id|name> [--table T] [--json]
       dbqb schema diff --profile-a <id|name> --profile-b <id|name>
                        [--json] [--fail-on-diff]

inspect lists tables/views with column/index/FK counts and a schema
hash, or one table in detail. diff compares source (desired) with
target and prints added/removed/changed tables plus a migration SQL
preview (never executed). --fail-on-diff exits 1 when schemas
differ, for CI gates. Read-only.

Examples:
  dbqb schema inspect --profile shop --table users --json
  dbqb schema diff --profile-a staging --profile-b prod --fail-on-diff
`,
	"migration": `Usage: dbqb migration generate --source <id|name> --target <id|name>
                              [--name NAME] [--out DIR] [--yes] [--json]
       dbqb migration status [--profile <id|name>] [--json]
       dbqb migration validate [--dir DIR] [--json]

generate builds the up/down migration plan from source (desired) to
target and prints it, or writes <version>_<name>.up.sql/.down.sql
with a checksum header to --out (existing files need --yes).
Nothing is executed — apply in Migration Studio with typed confirm.
status lists saved migrations and their last run. validate
recomputes checksums (app.db saved migrations, or files in --dir)
and exits 1 on any mismatch or duplicate.

Examples:
  dbqb migration generate --source staging --target prod --name add_users --out database/migrations
  dbqb migration status --json
  dbqb migration validate --dir database/migrations --json
`,
	"data": `Usage: dbqb data export --profile <id|name> --table T
                        [--format csv|json|ndjson|sql|xlsx] [--json]
                        [--out file] [--limit N]

Alias of export. --json selects JSON data output. Import is
desktop-only (preview + mapping); SQL files run via query --file
with the same guards.
`,
	"backup": `Usage: dbqb backup create --profile <id|name> --out FILE [--table T]
                          [--compress] [--passphrase-env VAR] [--yes] [--json]
       dbqb backup verify --file FILE [--passphrase-env VAR]
                          [--restore-test] [--json]

create writes a catalogue backup (SQLite file copy, SQL dump for
other drivers / single table), optional gzip and AES-256-GCM
encryption. The passphrase is read from the named environment
variable — never argv, never printed, never stored. A manifest
sidecar (tables, row counts, SHA-256) is written and the backup is
recorded in the shared catalogue as UNVERIFIED. Existing --out
needs --yes (exit 3 otherwise).

verify checks the SHA-256 checksum and integrity (SQLite
integrity_check / SQL parse); --restore-test also restores SQLite
backups into a scratch database and compares tables/row counts
(server dumps honestly report not-run). Exit 1 on failure.

Examples:
  BACKUP_PASSPHRASE=... dbqb backup create --profile shop --out backups/shop.db.gz.enc --compress --passphrase-env BACKUP_PASSPHRASE
  BACKUP_PASSPHRASE=... dbqb backup verify --file backups/shop.db.gz.enc --passphrase-env BACKUP_PASSPHRASE --restore-test --json
`,
	"test": `Usage: dbqb test run --profile <id|name> --suite tests/suite.json [--report report.html] [--json]
       dbqb test run --profile <id|name> --file tests.json [--json]
       dbqb test run --profile <id|name> --table T [--json]

--suite runs a Testing Studio suite (schema/constraint/duplicate/
null/integrity checks, read-only SQL assertions, migration tests on
scratch SQLite) for CI. --report writes an HTML or JSON report.

Basic CI tests, always read-only. --file is JSON:
  {"tests":[{"name":"users exist","sql":"SELECT COUNT(*) FROM users",
             "expect":"scalar>=1"}]}
expect: no-error | rows>=N | rows==N | scalar>=N | scalar==VALUE |
scalar!=VALUE. Non-SELECT statements are refused per test, never
executed. --table runs basic data-quality tests (readable, no
orphan FK rows, no duplicate key groups). Exit 1 when any test
fails, 0 when all pass.

Example:
  dbqb test run --profile shop --file tests.json --json
`,
	"audit": `Usage: dbqb audit export --out DIR [--from DATE|RFC3339] [--to DATE|RFC3339]
                          [--profile NAME] [--actor USER] [--kind KIND]
                          [--redact-literals] [--json]
       dbqb audit verify [--json]

Professional feature (Audit Export & Compliance): requires a
Professional licence entitling audit-export (license.json next to
app.db, or $DBES_LICENSE_FILE); without one both verbs exit 3. The
audit log itself stays readable in the desktop app without a licence.

export writes a compliance bundle to --out (required, created if
missing; files 0600): audit-report.html, audit-entries.csv,
audit-entries.json and manifest.json (counts, filter, chain result,
per-file SHA-256, manifest hash). The hash chain is verified over
the whole log; the filter only selects included entries. Secret
patterns in SQL previews are always redacted; --redact-literals
also replaces SQL string literals with ?. Pre-chain entries (before
hash chaining) are reported honestly in the manifest/report.

verify recomputes the audit hash chain over the whole log and
exits 1 when it is broken (or nothing is chained yet).

Examples:
  dbqb audit verify --json
  dbqb audit export --out audit-evidence --from 2026-12-01 --redact-literals
`,
	"version": `Usage: dbqb version

Print the dbqb version (same version as the desktop app).
`,
}
