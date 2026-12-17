// Package storage persists the app's own state — profiles, query
// history, saved queries and settings — in a local SQLite database
// (app.db) inside the OS config directory. Passwords are never stored
// here; they live in the OS keyring (internal/secrets), referenced by
// profile.secret_ref.
package storage

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"dbquickbrowser/internal/model"

	_ "modernc.org/sqlite"
)

const schemaVersion = 17

// Store wraps the app.db connection.
type Store struct {
	db   *sql.DB
	path string
	// RecoveryNote is set when Open had to restore app.db from a
	// rotating backup (or start fresh) because the file was corrupt.
	// The UI shows it once; the corrupt file is preserved, never deleted.
	RecoveryNote string
}

// BackupKeep is how many rotating app.db backups are retained
// (app.db.bak1 newest … app.db.bakN oldest).
const BackupKeep = 3

func backupPath(path string, n int) string { return fmt.Sprintf("%s.bak%d", path, n) }

// Path returns the app.db file path (its directory also holds the
// encrypted-secret fallback files).
func (s *Store) Path() string { return s.path }

// DefaultPath returns <config dir>/db-quick-browser/app.db.
// DBQB_DATA_DIR overrides the directory (tests, portable installs).
func DefaultPath() (string, error) {
	if dir := os.Getenv("DBQB_DATA_DIR"); dir != "" {
		return filepath.Join(dir, "app.db"), nil
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfg, "db-quick-browser", "app.db"), nil
}

func openSQLite(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

// integrityOK runs PRAGMA integrity_check. A missing/empty file is a
// fresh database, not corruption.
func integrityOK(path string) (bool, string) {
	info, err := os.Stat(path)
	if err != nil || info.Size() == 0 {
		return true, ""
	}
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return false, err.Error()
	}
	defer db.Close()
	var result string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&result); err != nil {
		return false, err.Error()
	}
	return result == "ok", result
}

// rotateBackup snapshots the current (healthy) app.db into the
// rotating backup set via VACUUM INTO (consistent even under WAL).
// Best-effort: a backup failure never blocks opening the app.
func rotateBackup(db *sql.DB, path string) {
	// Shift bak(n-1) -> bak(n), dropping the oldest.
	for n := BackupKeep; n >= 2; n-- {
		_ = os.Remove(backupPath(path, n))
		_ = os.Rename(backupPath(path, n-1), backupPath(path, n))
	}
	_ = os.Remove(backupPath(path, 1))
	tmp := backupPath(path, 1) + ".tmp"
	_ = os.Remove(tmp)
	if _, err := db.Exec(`VACUUM INTO '` + strings.ReplaceAll(tmp, "'", "''") + `'`); err != nil {
		_ = os.Remove(tmp)
		return
	}
	_ = os.Rename(tmp, backupPath(path, 1))
}

// recoverCorrupt preserves the corrupt file (renamed, never deleted)
// and restores the newest healthy rotating backup, or starts fresh
// when no backup is usable. Returns a user-facing note.
func recoverCorrupt(path, detail string) string {
	stamp := time.Now().UTC().Format("20060102-150405")
	preserved := path + ".corrupt-" + stamp
	_ = os.Rename(path, preserved)
	// Stale WAL/SHM belong to the corrupt file; preserve them too.
	_ = os.Rename(path+"-wal", preserved+"-wal")
	_ = os.Rename(path+"-shm", preserved+"-shm")
	for n := 1; n <= BackupKeep; n++ {
		bak := backupPath(path, n)
		if ok, _ := integrityOK(bak); !ok {
			continue
		}
		if err := copyFile(bak, path); err == nil {
			return fmt.Sprintf("Your app database (profiles, history, settings) was corrupt (%s) and has been restored from backup %s. The corrupt file was kept as %s — nothing was deleted.",
				detail, filepath.Base(bak), filepath.Base(preserved))
		}
	}
	return fmt.Sprintf("Your app database (profiles, history, settings) was corrupt (%s) and no usable backup was found, so a fresh one was started. The corrupt file was kept as %s — nothing was deleted.",
		detail, filepath.Base(preserved))
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// schemaVersionOf reads meta.schema_version (0 when absent/fresh).
func schemaVersionOf(db *sql.DB) int {
	var v int
	_ = db.QueryRow(`SELECT CAST(value AS INTEGER) FROM meta WHERE key='schema_version'`).Scan(&v)
	return v
}

// Open creates (if needed) and migrates the app database at path.
//
// Recovery contract:
//   - PRAGMA integrity_check runs on every open of an existing file.
//   - A corrupt file is preserved renamed (app.db.corrupt-<ts>) and
//     the newest healthy rotating backup is restored; with no usable
//     backup a fresh database starts. Nothing is silently deleted,
//     and Store.RecoveryNote tells the UI what happened.
//   - Before a migration (stored schema version < current) a rotating
//     backup is taken; a fresh backup is also taken after every
//     successful open so recovery always has a recent copy.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, err
	}
	note := ""
	if ok, detail := integrityOK(path); !ok {
		note = recoverCorrupt(path, detail)
	}
	db, err := openSQLite(path)
	if err != nil {
		return nil, err
	}
	s := &Store{db: db, path: path, RecoveryNote: note}
	existed := false
	if info, err := os.Stat(path); err == nil && info.Size() > 0 {
		existed = true
	}
	if existed && schemaVersionOf(db) < schemaVersion {
		rotateBackup(db, path) // pre-migration snapshot
	}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	// Post-open rotating backup: the recovery source for next launch.
	rotateBackup(db, path)
	return s, nil
}

// BackupFiles lists existing rotating backups, newest first (tests/UI).
func BackupFiles(path string) []string {
	var out []string
	for n := 1; n <= BackupKeep; n++ {
		if _, err := os.Stat(backupPath(path, n)); err == nil {
			out = append(out, backupPath(path, n))
		}
	}
	sort.Strings(out)
	return out
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS profiles (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			driver TEXT NOT NULL DEFAULT 'sqlite',
			path TEXT NOT NULL DEFAULT '',
			host TEXT NOT NULL DEFAULT '',
			port INTEGER NOT NULL DEFAULT 0,
			database_name TEXT NOT NULL DEFAULT '',
			username TEXT NOT NULL DEFAULT '',
			group_name TEXT NOT NULL DEFAULT '',
			color TEXT NOT NULL DEFAULT 'local',
			read_only INTEGER NOT NULL DEFAULT 0,
			connect_timeout_sec INTEGER NOT NULL DEFAULT 5,
			query_timeout_sec INTEGER NOT NULL DEFAULT 30,
			schema_name TEXT NOT NULL DEFAULT '',
			tls_mode TEXT NOT NULL DEFAULT '',
			tls_ca_path TEXT NOT NULL DEFAULT '',
			secret_ref TEXT NOT NULL DEFAULT '',
			ssh_enabled INTEGER NOT NULL DEFAULT 0,
			ssh_host TEXT NOT NULL DEFAULT '',
			ssh_port INTEGER NOT NULL DEFAULT 0,
			ssh_user TEXT NOT NULL DEFAULT '',
			ssh_key_path TEXT NOT NULL DEFAULT '',
			ssh_host_key_policy TEXT NOT NULL DEFAULT '',
			ssh_secret_ref TEXT NOT NULL DEFAULT '',
			ssh_key_passphrase_ref TEXT NOT NULL DEFAULT '',
			replica_profile_ids TEXT NOT NULL DEFAULT '[]',
			favourite INTEGER NOT NULL DEFAULT 0,
			last_test_at TEXT NOT NULL DEFAULT '',
			last_test_ok INTEGER NOT NULL DEFAULT 0,
			last_test_error TEXT NOT NULL DEFAULT '',
			last_used_at TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS history (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			profile_id INTEGER NOT NULL DEFAULT 0,
			sql_text TEXT NOT NULL,
			kind TEXT NOT NULL DEFAULT '',
			duration_ms INTEGER NOT NULL DEFAULT 0,
			rows_returned INTEGER NOT NULL DEFAULT 0,
			rows_affected INTEGER NOT NULL DEFAULT 0,
			success INTEGER NOT NULL DEFAULT 1,
			error TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS saved_queries (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			sql_text TEXT NOT NULL,
			profile_id INTEGER NOT NULL DEFAULT 0,
			pinned INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
		// v3: local audit log of applied grid edits (Phase 3). sql_preview
		// holds masked preview statements, never raw secret values.
		// v17 adds the hash chain: actor (OS username), prev_hash and
		// entry_hash (SHA-256, model.AuditEntryHash). Pre-v17 rows keep
		// empty hashes and are reported as pre-chain, never backfilled
		// (a backfilled hash would prove nothing about the past).
		`CREATE TABLE IF NOT EXISTS audit_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			profile_id INTEGER NOT NULL DEFAULT 0,
			profile_name TEXT NOT NULL DEFAULT '',
			table_name TEXT NOT NULL,
			kind TEXT NOT NULL,
			affected INTEGER NOT NULL DEFAULT 0,
			sql_preview TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			actor TEXT NOT NULL DEFAULT '',
			prev_hash TEXT NOT NULL DEFAULT '',
			entry_hash TEXT NOT NULL DEFAULT ''
		)`,
		// v6: Phase 8 power tools — scheduled exports + row bookmarks.
		`CREATE TABLE IF NOT EXISTS export_schedules (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL DEFAULT '',
			profile_id INTEGER NOT NULL DEFAULT 0,
			table_name TEXT NOT NULL DEFAULT '',
			query_text TEXT NOT NULL DEFAULT '',
			format TEXT NOT NULL DEFAULT 'csv',
			folder TEXT NOT NULL DEFAULT '',
			frequency TEXT NOT NULL DEFAULT 'daily',
			time_of_day TEXT NOT NULL DEFAULT '02:00',
			weekday INTEGER NOT NULL DEFAULT 1,
			enabled INTEGER NOT NULL DEFAULT 1,
			last_run_at TEXT NOT NULL DEFAULT '',
			last_status TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS schedule_runs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			schedule_id INTEGER NOT NULL,
			started_at TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT '',
			detail TEXT NOT NULL DEFAULT '',
			path TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS row_bookmarks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			profile_id INTEGER NOT NULL DEFAULT 0,
			table_name TEXT NOT NULL,
			key_json TEXT NOT NULL,
			label TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
		// Indexes for the filtered lookups (schedule runs per
		// schedule, bookmarks per profile). IF NOT EXISTS keeps
		// re-running migrate on an existing app.db harmless.
		`CREATE INDEX IF NOT EXISTS idx_schedule_runs_schedule ON schedule_runs(schedule_id, id DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_row_bookmarks_profile ON row_bookmarks(profile_id, id DESC)`,
		// v8: monitoring size snapshots (hardening Group B). Sizes
		// only, never row data; pruned to the newest 200 per profile.
		`CREATE TABLE IF NOT EXISTS size_snapshots (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			profile_id INTEGER NOT NULL DEFAULT 0,
			driver TEXT NOT NULL DEFAULT '',
			database_name TEXT NOT NULL DEFAULT '',
			captured_at TEXT NOT NULL,
			database_size_bytes INTEGER NOT NULL DEFAULT -1,
			tables_json TEXT NOT NULL DEFAULT '[]'
		)`,
		`CREATE INDEX IF NOT EXISTS idx_size_snapshots_profile ON size_snapshots(profile_id, id DESC)`,
		// v9: schema snapshots + query presets (hardening Group C).
		// Snapshots store schema metadata JSON only, never row data;
		// presets store SQL text + tags/parameter metadata, never
		// prompted values.
		`CREATE TABLE IF NOT EXISTS schema_snapshots (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			profile_id INTEGER NOT NULL DEFAULT 0,
			profile_name TEXT NOT NULL DEFAULT '',
			name TEXT NOT NULL,
			driver TEXT NOT NULL DEFAULT '',
			database_name TEXT NOT NULL DEFAULT '',
			hash TEXT NOT NULL DEFAULT '',
			table_count INTEGER NOT NULL DEFAULT 0,
			column_count INTEGER NOT NULL DEFAULT 0,
			schema_json TEXT NOT NULL DEFAULT '[]',
			imported_from TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_schema_snapshots_profile ON schema_snapshots(profile_id, id DESC)`,
		`CREATE TABLE IF NOT EXISTS query_presets (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			sql_text TEXT NOT NULL,
			profile_id INTEGER NOT NULL DEFAULT 0,
			tags_json TEXT NOT NULL DEFAULT '[]',
			params_json TEXT NOT NULL DEFAULT '[]',
			bookmarked INTEGER NOT NULL DEFAULT 0,
			is_template INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_query_presets_bookmark ON query_presets(bookmarked DESC, updated_at DESC)`,
		// v12: Studio Phase 4 schema diagrams — layout + draft model
		// per connection profile. Schema metadata only, never row data
		// or secrets.
		`CREATE TABLE IF NOT EXISTS diagrams (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			profile_id INTEGER NOT NULL DEFAULT 0,
			name TEXT NOT NULL,
			driver TEXT NOT NULL DEFAULT '',
			table_count INTEGER NOT NULL DEFAULT 0,
			diagram_json TEXT NOT NULL DEFAULT '{}',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_diagrams_profile ON diagrams(profile_id, id DESC)`,
		// v13: Studio Phases 5/6 — saved comparisons, versioned
		// migrations and their execution history. Schema metadata
		// and generated SQL only, never row data or secrets.
		// UNIQUE(version) + the app-level checksum check prevent
		// duplicate migrations.
		`CREATE TABLE IF NOT EXISTS saved_comparisons (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			source_label TEXT NOT NULL DEFAULT '',
			target_label TEXT NOT NULL DEFAULT '',
			source_env TEXT NOT NULL DEFAULT '',
			target_env TEXT NOT NULL DEFAULT '',
			ignored_json TEXT NOT NULL DEFAULT '[]',
			diff_json TEXT NOT NULL DEFAULT '{}',
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS migrations (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			version TEXT NOT NULL UNIQUE,
			name TEXT NOT NULL,
			source_label TEXT NOT NULL DEFAULT '',
			target_label TEXT NOT NULL DEFAULT '',
			target_profile_id INTEGER NOT NULL DEFAULT 0,
			target_driver TEXT NOT NULL DEFAULT '',
			up_sql TEXT NOT NULL DEFAULT '',
			down_sql TEXT NOT NULL DEFAULT '',
			checksum TEXT NOT NULL DEFAULT '',
			destructive INTEGER NOT NULL DEFAULT 0,
			irreversible INTEGER NOT NULL DEFAULT 0,
			status TEXT NOT NULL DEFAULT 'pending',
			ignored_json TEXT NOT NULL DEFAULT '[]',
			warnings_json TEXT NOT NULL DEFAULT '[]',
			plan_json TEXT NOT NULL DEFAULT '{}',
			source_schema_json TEXT NOT NULL DEFAULT '[]',
			target_schema_json TEXT NOT NULL DEFAULT '[]',
			created_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_migrations_checksum ON migrations(checksum, target_profile_id)`,
		`CREATE TABLE IF NOT EXISTS migration_runs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			migration_id INTEGER NOT NULL,
			profile_id INTEGER NOT NULL DEFAULT 0,
			profile_name TEXT NOT NULL DEFAULT '',
			direction TEXT NOT NULL DEFAULT 'up',
			status TEXT NOT NULL DEFAULT '',
			log_json TEXT NOT NULL DEFAULT '[]',
			verify_text TEXT NOT NULL DEFAULT '',
			checkpoint TEXT NOT NULL DEFAULT '',
			recovery TEXT NOT NULL DEFAULT '',
			error_text TEXT NOT NULL DEFAULT '',
			remaining INTEGER NOT NULL DEFAULT 0,
			transactional INTEGER NOT NULL DEFAULT 0,
			started_at TEXT NOT NULL,
			finished_at TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_migration_runs_migration ON migration_runs(migration_id, id DESC)`,
		// v14: Studio Phase 11 — backup catalogue/history and
		// scheduled backup jobs. Manifest metadata only: no row data,
		// and never an encryption passphrase (passphrases are not
		// stored anywhere; scheduled jobs therefore cannot encrypt).
		`CREATE TABLE IF NOT EXISTS backup_catalogue (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			job_id INTEGER NOT NULL DEFAULT 0,
			profile_id INTEGER NOT NULL DEFAULT 0,
			profile_name TEXT NOT NULL DEFAULT '',
			driver TEXT NOT NULL DEFAULT '',
			scope TEXT NOT NULL DEFAULT 'full',
			table_name TEXT NOT NULL DEFAULT '',
			file_path TEXT NOT NULL DEFAULT '',
			kind TEXT NOT NULL DEFAULT 'sql',
			bytes INTEGER NOT NULL DEFAULT 0,
			sha256 TEXT NOT NULL DEFAULT '',
			compressed INTEGER NOT NULL DEFAULT 0,
			encrypted INTEGER NOT NULL DEFAULT 0,
			status TEXT NOT NULL DEFAULT 'unverified',
			verify_detail TEXT NOT NULL DEFAULT '',
			manifest_json TEXT NOT NULL DEFAULT '{}',
			created_at TEXT NOT NULL,
			verified_at TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_backup_catalogue_job ON backup_catalogue(job_id, id DESC)`,
		`CREATE TABLE IF NOT EXISTS backup_jobs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL DEFAULT '',
			profile_id INTEGER NOT NULL DEFAULT 0,
			scope TEXT NOT NULL DEFAULT 'full',
			table_name TEXT NOT NULL DEFAULT '',
			folder TEXT NOT NULL DEFAULT '',
			frequency TEXT NOT NULL DEFAULT 'daily',
			time_of_day TEXT NOT NULL DEFAULT '02:00',
			weekday INTEGER NOT NULL DEFAULT 1,
			compress INTEGER NOT NULL DEFAULT 0,
			keep_n INTEGER NOT NULL DEFAULT 0,
			keep_days INTEGER NOT NULL DEFAULT 0,
			enabled INTEGER NOT NULL DEFAULT 1,
			last_run_at TEXT NOT NULL DEFAULT '',
			last_status TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
		// v16: Studio Phases 9+10 — pipeline definitions/run history
		// and test suites/reports. JSON definitions reference
		// connections by id/name only; batch payloads hold a failed
		// batch's converted rows for explicit retry only.
		`CREATE TABLE IF NOT EXISTS pipelines (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			definition_json TEXT NOT NULL DEFAULT '{}',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS pipeline_runs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			pipeline_id INTEGER NOT NULL DEFAULT 0,
			pipeline_name TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT '',
			run_json TEXT NOT NULL DEFAULT '{}',
			payloads_json TEXT NOT NULL DEFAULT '[]',
			started_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_pipeline_runs_pipeline ON pipeline_runs(pipeline_id, id DESC)`,
		`CREATE TABLE IF NOT EXISTS test_suites (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			definition_json TEXT NOT NULL DEFAULT '{}',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS test_runs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			suite_id INTEGER NOT NULL DEFAULT 0,
			suite_name TEXT NOT NULL DEFAULT '',
			report_json TEXT NOT NULL DEFAULT '{}',
			started_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_test_runs_suite ON test_runs(suite_id, id DESC)`,
		// v15: Studio Phase 12 — recent project folders (path + name
		// only; project contents live in the folder, secrets nowhere).
		`CREATE TABLE IF NOT EXISTS recent_projects (
			path TEXT PRIMARY KEY,
			name TEXT NOT NULL DEFAULT '',
			last_opened_at TEXT NOT NULL
		)`,
		fmt.Sprintf(`INSERT INTO meta(key, value) VALUES('schema_version', '%d')
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`, schemaVersion),
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	// v2 columns for databases created by Phase 1 (CREATE TABLE above is
	// a no-op for them). Check pragma first so re-running is harmless.
	existing, err := s.tableColumns("profiles")
	if err != nil {
		return err
	}
	for _, col := range []string{"schema_name", "tls_mode", "tls_ca_path", "secret_ref", "last_used_at"} {
		if existing[col] {
			continue
		}
		if _, err := s.db.Exec(
			`ALTER TABLE profiles ADD COLUMN ` + col + ` TEXT NOT NULL DEFAULT ''`); err != nil {
			return fmt.Errorf("migrate add %s: %w", col, err)
		}
	}
	// v4: saved_queries.pinned (Phase 4 saved-queries UI).
	savedCols, err := s.tableColumns("saved_queries")
	if err != nil {
		return err
	}
	if !savedCols["pinned"] {
		if _, err := s.db.Exec(
			`ALTER TABLE saved_queries ADD COLUMN pinned INTEGER NOT NULL DEFAULT 0`); err != nil {
			return fmt.Errorf("migrate add pinned: %w", err)
		}
	}
	// v5: SSH tunnel profile fields (v1.5). Only non-secret fields and
	// the secret reference live here; the SSH password itself is in the
	// secrets store, like the database password.
	profileColsNow, err := s.tableColumns("profiles")
	if err != nil {
		return err
	}
	// v17: audit hash chain columns for databases created before v17
	// (the CREATE TABLE above already has them for fresh installs).
	auditCols, err := s.tableColumns("audit_log")
	if err != nil {
		return err
	}
	for _, col := range []string{"actor", "prev_hash", "entry_hash"} {
		if auditCols[col] {
			continue
		}
		if _, err := s.db.Exec(
			`ALTER TABLE audit_log ADD COLUMN ` + col + ` TEXT NOT NULL DEFAULT ''`); err != nil {
			return fmt.Errorf("migrate add audit_log.%s: %w", col, err)
		}
	}
	for col, decl := range map[string]string{ // #nosec G101 -- column names only; secret values live in the secrets store
		"ssh_enabled":         "INTEGER NOT NULL DEFAULT 0",
		"ssh_host":            "TEXT NOT NULL DEFAULT ''",
		"ssh_port":            "INTEGER NOT NULL DEFAULT 0",
		"ssh_user":            "TEXT NOT NULL DEFAULT ''",
		"ssh_key_path":        "TEXT NOT NULL DEFAULT ''",
		"ssh_host_key_policy": "TEXT NOT NULL DEFAULT ''",
		"ssh_secret_ref":      "TEXT NOT NULL DEFAULT ''",
		// v7: passphrase-protected SSH keys (v0.8.0). Only the
		// secret reference lives here; the passphrase itself is
		// in the secrets store, like the passwords.
		"ssh_key_passphrase_ref": "TEXT NOT NULL DEFAULT ''",
		// v10: read-replica profile links (JSON array of profile
		// IDs; same-driver checked at connect time).
		"replica_profile_ids": "TEXT NOT NULL DEFAULT '[]'",
		// v11: Studio Phase 2 connection favourites + last
		// connection-test outcome (short mapped message only,
		// never a secret).
		"favourite":       "INTEGER NOT NULL DEFAULT 0",
		"last_test_at":    "TEXT NOT NULL DEFAULT ''",
		"last_test_ok":    "INTEGER NOT NULL DEFAULT 0",
		"last_test_error": "TEXT NOT NULL DEFAULT ''",
	} {
		if profileColsNow[col] {
			continue
		}
		if _, err := s.db.Exec(
			`ALTER TABLE profiles ADD COLUMN ` + col + ` ` + decl); err != nil {
			return fmt.Errorf("migrate add %s: %w", col, err)
		}
	}
	return nil
}

// tableColumns returns the column set of one of the app's own tables.
// The name is only ever a literal from migrate, never user input.
func (s *Store) tableColumns(table string) (map[string]bool, error) {
	rows, err := s.db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols := map[string]bool{}
	for rows.Next() {
		var cid int
		var name, typ string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols[name] = true
	}
	return cols, rows.Err()
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// --- Profiles ---

const profileCols = `id, name, driver, path, host, port, database_name, username,
	group_name, color, read_only, connect_timeout_sec, query_timeout_sec,
	schema_name, tls_mode, tls_ca_path, secret_ref,
	ssh_enabled, ssh_host, ssh_port, ssh_user, ssh_key_path, ssh_host_key_policy,
	ssh_secret_ref, ssh_key_passphrase_ref, replica_profile_ids,
	favourite, last_test_at, last_test_ok, last_test_error,
	last_used_at, created_at, updated_at`

func scanProfile(rows interface{ Scan(...any) error }) (model.Profile, error) {
	var p model.Profile
	var readOnly, sshEnabled, favourite, lastTestOK int
	var replicaJSON string
	err := rows.Scan(&p.ID, &p.Name, &p.Driver, &p.Path, &p.Host, &p.Port,
		&p.Database, &p.Username, &p.Group, &p.Color, &readOnly,
		&p.ConnectTimeoutSec, &p.QueryTimeoutSec,
		&p.Schema, &p.TLSMode, &p.TLSCAPath, &p.SecretRef,
		&sshEnabled, &p.SSHHost, &p.SSHPort, &p.SSHUser, &p.SSHKeyPath,
		&p.SSHHostKeyPolicy, &p.SSHSecretRef, &p.SSHKeyPassphraseRef, &replicaJSON,
		&favourite, &p.LastTestAt, &lastTestOK, &p.LastTestError,
		&p.LastUsedAt, &p.CreatedAt, &p.UpdatedAt)
	p.ReplicaProfileIDs = []int64{}
	if replicaJSON != "" {
		_ = json.Unmarshal([]byte(replicaJSON), &p.ReplicaProfileIDs)
		if p.ReplicaProfileIDs == nil {
			p.ReplicaProfileIDs = []int64{}
		}
	}
	p.ReadOnly = readOnly != 0
	p.Favourite = favourite != 0
	p.LastTestOK = lastTestOK != 0
	p.SSHEnabled = sshEnabled != 0
	p.HasPassword = p.SecretRef != ""
	p.SSHHasPassword = p.SSHSecretRef != ""
	p.SSHHasKeyPassphrase = p.SSHKeyPassphraseRef != ""
	// Password/DraftToken/SSHPassword/SSHKeyPassphrase are transient,
	// never persisted.
	p.Password, p.DraftToken, p.SSHPassword, p.SSHKeyPassphrase = "", "", "", ""
	p.SSHClearKeyPassphrase = false
	return p, err
}

func (s *Store) ListProfiles() ([]model.Profile, error) {
	rows, err := s.db.Query(`SELECT ` + profileCols + ` FROM profiles
		ORDER BY (last_used_at = '') ASC, last_used_at DESC, name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	profiles := []model.Profile{}
	for rows.Next() {
		p, err := scanProfile(rows)
		if err != nil {
			return nil, err
		}
		profiles = append(profiles, p)
	}
	return profiles, rows.Err()
}

func (s *Store) GetProfile(id int64) (model.Profile, error) {
	p, err := scanProfile(s.db.QueryRow(
		`SELECT `+profileCols+` FROM profiles WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return p, model.NewError("profile_not_found", "Profile not found", "", false)
	}
	return p, err
}

// SaveProfile inserts (ID == 0) or updates a profile, applying defaults.
func (s *Store) SaveProfile(p model.Profile) (model.Profile, error) {
	if p.Name == "" {
		return p, model.NewError("invalid_profile", "Profile name is required", "", false)
	}
	if p.Driver == "" {
		p.Driver = "sqlite"
	}
	if p.Color == "" {
		if p.ReadOnly {
			p.Color = "prod"
		} else {
			p.Color = "local"
		}
	}
	if p.ConnectTimeoutSec <= 0 {
		p.ConnectTimeoutSec = 5
	}
	if p.QueryTimeoutSec <= 0 {
		p.QueryTimeoutSec = 30
	}
	if p.TLSMode == "" && p.Driver != "sqlite" {
		p.TLSMode = "preferred"
	}
	if p.Schema == "" && p.Driver == "postgres" {
		p.Schema = "public"
	}
	if p.Schema == "" && p.Driver == "sqlserver" {
		p.Schema = "dbo"
	}
	if p.Port <= 0 {
		switch p.Driver {
		case "oracle":
			p.Port = 1521
		case "mysql":
			p.Port = 3306
		case "postgres":
			p.Port = 5432
		case "sqlserver":
			p.Port = 1433
		case "redis":
			p.Port = 6379
		case "mongodb":
			p.Port = 27017
		}
	}
	if p.Driver == "redis" && p.Database == "" {
		p.Database = "0" // Redis DB index, stored as a numeric string
	}
	if p.SSHEnabled && p.SSHPort <= 0 {
		p.SSHPort = 22
	}
	if p.SSHEnabled && p.SSHHostKeyPolicy == "" {
		p.SSHHostKeyPolicy = "accept-new"
	}
	replicaJSON := "[]"
	if len(p.ReplicaProfileIDs) > 0 {
		if raw, err := json.Marshal(p.ReplicaProfileIDs); err == nil {
			replicaJSON = string(raw)
		}
	} else {
		p.ReplicaProfileIDs = []int64{}
	}
	// Transient fields are never persisted.
	p.Password, p.DraftToken, p.SSHPassword, p.SSHKeyPassphrase, p.TLSServerName = "", "", "", "", ""
	p.SSHClearKeyPassphrase = false
	ts := now()
	if p.ID == 0 {
		res, err := s.db.Exec(`
			INSERT INTO profiles(name, driver, path, host, port, database_name, username,
				group_name, color, read_only, connect_timeout_sec, query_timeout_sec,
				schema_name, tls_mode, tls_ca_path, secret_ref,
				ssh_enabled, ssh_host, ssh_port, ssh_user, ssh_key_path,
				ssh_host_key_policy, ssh_secret_ref, ssh_key_passphrase_ref, replica_profile_ids,
				favourite, last_test_at, last_test_ok, last_test_error, last_used_at, created_at, updated_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			p.Name, p.Driver, p.Path, p.Host, p.Port, p.Database, p.Username,
			p.Group, p.Color, boolToInt(p.ReadOnly), p.ConnectTimeoutSec, p.QueryTimeoutSec,
			p.Schema, p.TLSMode, p.TLSCAPath, p.SecretRef,
			boolToInt(p.SSHEnabled), p.SSHHost, p.SSHPort, p.SSHUser, p.SSHKeyPath,
			p.SSHHostKeyPolicy, p.SSHSecretRef, p.SSHKeyPassphraseRef, replicaJSON,
			boolToInt(p.Favourite), p.LastTestAt, boolToInt(p.LastTestOK), p.LastTestError,
			p.LastUsedAt, ts, ts)
		if err != nil {
			return p, err
		}
		p.ID, _ = res.LastInsertId()
		p.CreatedAt, p.UpdatedAt = ts, ts
		p.HasPassword = p.SecretRef != ""
		p.SSHHasPassword = p.SSHSecretRef != ""
		p.SSHHasKeyPassphrase = p.SSHKeyPassphraseRef != ""
		return p, nil
	}
	_, err := s.db.Exec(`
		UPDATE profiles SET name=?, driver=?, path=?, host=?, port=?, database_name=?,
			username=?, group_name=?, color=?, read_only=?, connect_timeout_sec=?,
			query_timeout_sec=?, schema_name=?, tls_mode=?, tls_ca_path=?, secret_ref=?,
			ssh_enabled=?, ssh_host=?, ssh_port=?, ssh_user=?, ssh_key_path=?,
			ssh_host_key_policy=?, ssh_secret_ref=?, ssh_key_passphrase_ref=?, replica_profile_ids=?,
			favourite=?,
			last_test_at=CASE WHEN ? = '' THEN last_test_at ELSE ? END,
			last_test_ok=CASE WHEN ? = '' THEN last_test_ok ELSE ? END,
			last_test_error=CASE WHEN ? = '' THEN last_test_error ELSE ? END,
			last_used_at=CASE WHEN ? = '' THEN last_used_at ELSE ? END,
			updated_at=? WHERE id=?`,
		p.Name, p.Driver, p.Path, p.Host, p.Port, p.Database, p.Username,
		p.Group, p.Color, boolToInt(p.ReadOnly), p.ConnectTimeoutSec, p.QueryTimeoutSec,
		p.Schema, p.TLSMode, p.TLSCAPath, p.SecretRef,
		boolToInt(p.SSHEnabled), p.SSHHost, p.SSHPort, p.SSHUser, p.SSHKeyPath,
		p.SSHHostKeyPolicy, p.SSHSecretRef, p.SSHKeyPassphraseRef, replicaJSON,
		boolToInt(p.Favourite),
		p.LastTestAt, p.LastTestAt, p.LastTestAt, boolToInt(p.LastTestOK),
		p.LastTestAt, p.LastTestError,
		p.LastUsedAt, p.LastUsedAt, ts, p.ID)
	if err != nil {
		return p, err
	}
	return s.GetProfile(p.ID)
}

func (s *Store) DeleteProfile(id int64) error {
	_, err := s.db.Exec(`DELETE FROM profiles WHERE id = ?`, id)
	return err
}

// TouchProfile records a successful connection for recent-first ordering.
func (s *Store) TouchProfile(id int64) error {
	_, err := s.db.Exec(`UPDATE profiles SET last_used_at = ? WHERE id = ?`, now(), id)
	return err
}

// SetFavourite persists the Studio Phase 2 favourite flag.
func (s *Store) SetFavourite(id int64, favourite bool) (model.Profile, error) {
	res, err := s.db.Exec(`UPDATE profiles SET favourite = ? WHERE id = ?`,
		boolToInt(favourite), id)
	if err != nil {
		return model.Profile{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.Profile{}, model.NewError("profile_not_found", "Profile not found", "", false)
	}
	return s.GetProfile(id)
}

// RecordTestResult stores the last connection-test/connect outcome so
// the dashboard can show a real failed count. errText must already be
// a short mapped message — callers never pass raw driver errors that
// could embed credentials; it is truncated here as a second guard.
func (s *Store) RecordTestResult(id int64, ok bool, errText string) error {
	if len(errText) > 300 {
		errText = errText[:300]
	}
	if ok {
		errText = ""
	}
	_, err := s.db.Exec(
		`UPDATE profiles SET last_test_at = ?, last_test_ok = ?, last_test_error = ? WHERE id = ?`,
		now(), boolToInt(ok), errText, id)
	return err
}

// --- UI state (last profile/table/tab, stored as one settings JSON) ---

const uiStateKey = "ui_state"

func (s *Store) GetUIState() (model.UIState, error) {
	raw := s.GetSetting(uiStateKey, "")
	if raw == "" {
		return model.UIState{}, nil
	}
	var state model.UIState
	if err := json.Unmarshal([]byte(raw), &state); err != nil {
		// Corrupt state should not block startup; start fresh.
		return model.UIState{}, nil
	}
	return state, nil
}

func (s *Store) SetUIState(state model.UIState) error {
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return s.SetSetting(uiStateKey, string(raw))
}

// --- History ---

func (s *Store) AddHistory(h model.HistoryEntry) error {
	_, err := s.db.Exec(`
		INSERT INTO history(profile_id, sql_text, kind, duration_ms, rows_returned,
			rows_affected, success, error, created_at)
		VALUES(?,?,?,?,?,?,?,?,?)`,
		h.ProfileID, h.SQL, h.Kind, h.DurationMs, h.RowsReturned,
		h.RowsAffected, boolToInt(h.Success), h.Error, now())
	return err
}

func (s *Store) ListHistory(limit int) ([]model.HistoryEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.Query(`
		SELECT id, profile_id, sql_text, kind, duration_ms, rows_returned,
			rows_affected, success, error, created_at
		FROM history ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []model.HistoryEntry{}
	for rows.Next() {
		var h model.HistoryEntry
		var success int
		if err := rows.Scan(&h.ID, &h.ProfileID, &h.SQL, &h.Kind, &h.DurationMs,
			&h.RowsReturned, &h.RowsAffected, &success, &h.Error, &h.CreatedAt); err != nil {
			return nil, err
		}
		h.Success = success != 0
		entries = append(entries, h)
	}
	return entries, rows.Err()
}

// --- Saved queries & settings ---
// (Phase 4 methods — SaveSavedQuery/DeleteSavedQuery/SearchHistory and
// the Settings/QueryTabs JSON objects — live in phase4.go.)

// SaveQuery is the Phase 1 name for SaveSavedQuery, kept for existing
// callers.
func (s *Store) SaveQuery(q model.SavedQuery) (model.SavedQuery, error) {
	return s.SaveSavedQuery(q)
}

func (s *Store) ListSavedQueries() ([]model.SavedQuery, error) {
	rows, err := s.db.Query(
		`SELECT id, name, sql_text, profile_id, pinned, created_at
		 FROM saved_queries ORDER BY pinned DESC, name ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	queries := []model.SavedQuery{}
	for rows.Next() {
		var q model.SavedQuery
		var pinned int
		if err := rows.Scan(&q.ID, &q.Name, &q.SQL, &q.ProfileID, &pinned, &q.CreatedAt); err != nil {
			return nil, err
		}
		q.Pinned = pinned != 0
		queries = append(queries, q)
	}
	return queries, rows.Err()
}

func (s *Store) GetSetting(key, fallback string) string {
	var v string
	if err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v); err != nil {
		return fallback
	}
	return v
}

func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(
		`INSERT INTO settings(key, value) VALUES(?,?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// --- Audit log (applied grid edits, hash-chained since v17) ---

// MaxAuditExportEntries caps ListAllAuditAscending. A log larger than
// this is reported as truncated rather than silently cut, so chain
// verification and compliance exports stay honest about coverage.
const MaxAuditExportEntries = 100000

var (
	actorOnce  sync.Once
	actorValue string
)

// auditActor is the OS username recorded on new audit entries,
// resolved once (user.Current can be slow / cgo-backed). Falls back
// to $USER/$USERNAME, then "unknown" — an audit entry is never
// dropped just because the username lookup failed.
func auditActor() string {
	actorOnce.Do(func() {
		if u, err := user.Current(); err == nil && strings.TrimSpace(u.Username) != "" {
			actorValue = u.Username
			return
		}
		for _, env := range []string{"USER", "USERNAME"} {
			if v := strings.TrimSpace(os.Getenv(env)); v != "" {
				actorValue = v
				return
			}
		}
		actorValue = "unknown"
	})
	return actorValue
}

// AddAudit records one successfully applied ChangeSet, extending the
// hash chain: inside one transaction it reads the previous entry's
// hash, inserts the row (actor = OS username unless the caller set
// one, created_at captured now unless preset), then fills entry_hash
// = SHA-256(prev_hash + canonical fields incl. the new id), see
// model.AuditEntryHash. The chain therefore detects later edits,
// deletions and reordering of chained entries in app.db. The first
// chained entry after pre-v17 rows has prev_hash "" — the chain
// starts there; pre-chain rows are never backfilled.
func (s *Store) AddAudit(e model.AuditEntry) error {
	if strings.TrimSpace(e.Actor) == "" {
		e.Actor = auditActor()
	}
	if e.CreatedAt == "" {
		e.CreatedAt = now()
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	var prevHash string
	err = tx.QueryRow(
		`SELECT entry_hash FROM audit_log ORDER BY id DESC LIMIT 1`).Scan(&prevHash)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	e.PrevHash = prevHash
	res, err := tx.Exec(`
		INSERT INTO audit_log(profile_id, profile_name, table_name, kind,
			affected, sql_preview, created_at, actor, prev_hash, entry_hash)
		VALUES(?,?,?,?,?,?,?,?,?,'')`,
		e.ProfileID, e.ProfileName, e.Table, e.Kind, e.Affected,
		e.SQLPreview, e.CreatedAt, e.Actor, e.PrevHash)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	e.ID = id
	if _, err := tx.Exec(`UPDATE audit_log SET entry_hash = ? WHERE id = ?`,
		model.AuditEntryHash(e), id); err != nil {
		return err
	}
	return tx.Commit()
}

const auditCols = `id, profile_id, profile_name, table_name, kind, affected,
	sql_preview, created_at, actor, prev_hash, entry_hash`

func scanAudit(rows interface{ Scan(...any) error }) (model.AuditEntry, error) {
	var e model.AuditEntry
	err := rows.Scan(&e.ID, &e.ProfileID, &e.ProfileName, &e.Table,
		&e.Kind, &e.Affected, &e.SQLPreview, &e.CreatedAt,
		&e.Actor, &e.PrevHash, &e.EntryHash)
	return e, err
}

// ListAudit returns the newest audit entries first. Community feature:
// always available, licence or not.
func (s *Store) ListAudit(limit int) ([]model.AuditEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.Query(`
		SELECT `+auditCols+`
		FROM audit_log ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []model.AuditEntry{}
	for rows.Next() {
		e, err := scanAudit(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

// ListAllAuditAscending returns the whole audit log oldest-first for
// chain verification and compliance export, capped at
// MaxAuditExportEntries. truncated reports whether older entries
// beyond the cap exist (the returned slice is then the FIRST cap
// entries, so the chain prefix still verifies).
func (s *Store) ListAllAuditAscending() (entries []model.AuditEntry, truncated bool, err error) {
	rows, err := s.db.Query(`
		SELECT `+auditCols+`
		FROM audit_log ORDER BY id ASC LIMIT ?`, MaxAuditExportEntries+1)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	entries = []model.AuditEntry{}
	for rows.Next() {
		e, err := scanAudit(rows)
		if err != nil {
			return nil, false, err
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	if len(entries) > MaxAuditExportEntries {
		return entries[:MaxAuditExportEntries], true, nil
	}
	return entries, false, nil
}
