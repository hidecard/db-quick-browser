package storage

import (
	"database/sql"
	"path/filepath"
	"testing"

	"dbquickbrowser/internal/model"

	_ "modernc.org/sqlite"
)

func TestAuditAddList(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	entries, err := store.ListAudit(10)
	if err != nil || len(entries) != 0 {
		t.Fatalf("empty audit = %+v err=%v", entries, err)
	}
	for _, e := range []model.AuditEntry{
		{ProfileID: 1, ProfileName: "local", Table: "users", Kind: "update",
			Affected: 1, SQLPreview: `UPDATE "users" SET "name" = ? -- params: [May]`},
		{ProfileID: 1, ProfileName: "local", Table: "users", Kind: "mixed",
			Affected: 3, SQLPreview: "INSERT ...;\nDELETE ..."},
	} {
		if err := store.AddAudit(e); err != nil {
			t.Fatal(err)
		}
	}
	entries, err = store.ListAudit(10)
	if err != nil || len(entries) != 2 {
		t.Fatalf("audit = %+v err=%v", entries, err)
	}
	// Newest first, fields round-trip, timestamps set.
	if entries[0].Kind != "mixed" || entries[0].Affected != 3 ||
		entries[1].Kind != "update" || entries[1].Table != "users" ||
		entries[0].CreatedAt == "" || entries[0].ID <= entries[1].ID {
		t.Fatalf("audit entries = %+v", entries)
	}
	if limited, err := store.ListAudit(1); err != nil || len(limited) != 1 {
		t.Fatalf("limited audit = %+v err=%v", limited, err)
	}
}

// TestMigrationFromV2 hand-builds a Phase 2 app.db (schema_version=2, v2
// profile columns, no audit_log) and checks Open migrates it to v3
// without losing the profile.
func TestMigrationFromV2(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`INSERT INTO meta(key, value) VALUES('schema_version', '2')`,
		`CREATE TABLE profiles (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL, driver TEXT NOT NULL DEFAULT 'sqlite',
			path TEXT NOT NULL DEFAULT '', host TEXT NOT NULL DEFAULT '',
			port INTEGER NOT NULL DEFAULT 0, database_name TEXT NOT NULL DEFAULT '',
			username TEXT NOT NULL DEFAULT '', group_name TEXT NOT NULL DEFAULT '',
			color TEXT NOT NULL DEFAULT 'local', read_only INTEGER NOT NULL DEFAULT 0,
			connect_timeout_sec INTEGER NOT NULL DEFAULT 5,
			query_timeout_sec INTEGER NOT NULL DEFAULT 30,
			schema_name TEXT NOT NULL DEFAULT '', tls_mode TEXT NOT NULL DEFAULT '',
			tls_ca_path TEXT NOT NULL DEFAULT '', secret_ref TEXT NOT NULL DEFAULT '',
			last_used_at TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`INSERT INTO profiles(name, driver, path, created_at, updated_at)
		 VALUES('v2-local', 'sqlite', '/tmp/v2.db',
			'2026-12-11T00:00:00Z', '2026-12-11T00:00:00Z')`,
		`CREATE TABLE history (
			id INTEGER PRIMARY KEY AUTOINCREMENT, profile_id INTEGER NOT NULL DEFAULT 0,
			sql_text TEXT NOT NULL, kind TEXT NOT NULL DEFAULT '',
			duration_ms INTEGER NOT NULL DEFAULT 0, rows_returned INTEGER NOT NULL DEFAULT 0,
			rows_affected INTEGER NOT NULL DEFAULT 0, success INTEGER NOT NULL DEFAULT 1,
			error TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL)`,
		`CREATE TABLE saved_queries (
			id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL,
			sql_text TEXT NOT NULL, profile_id INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL)`,
		`CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("v2 fixture %q: %v", stmt, err)
		}
	}
	db.Close()

	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	profiles, err := store.ListProfiles()
	if err != nil || len(profiles) != 1 || profiles[0].Name != "v2-local" {
		t.Fatalf("profiles after v2->v3 = %+v err=%v", profiles, err)
	}
	var version string
	if err := store.db.QueryRow(
		`SELECT value FROM meta WHERE key = 'schema_version'`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != "16" {
		t.Fatalf("schema_version = %q, want 16", version)
	}
	// audit_log exists and works on the migrated database.
	if err := store.AddAudit(model.AuditEntry{
		ProfileName: "v2-local", Table: "users", Kind: "delete", Affected: 1,
		SQLPreview: "DELETE ...",
	}); err != nil {
		t.Fatal(err)
	}
	if entries, err := store.ListAudit(10); err != nil || len(entries) != 1 {
		t.Fatalf("audit after migration = %+v err=%v", entries, err)
	}
}
