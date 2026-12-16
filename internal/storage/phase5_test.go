package storage

import (
	"database/sql"
	"path/filepath"
	"testing"

	"dbquickbrowser/internal/model"

	_ "modernc.org/sqlite"
)

// TestSSHProfileRoundTripAndMigrationV5: SSH fields persist (without
// any password), and a v4 app.db gains the v5 columns on open.
func TestSSHProfileRoundTripAndMigrationV5(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.db")

	// Hand-build a v4 profiles table (no ssh_* columns).
	raw, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`INSERT INTO meta(key, value) VALUES('schema_version', '4')`,
		`CREATE TABLE profiles (
			id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL,
			driver TEXT NOT NULL DEFAULT 'sqlite', path TEXT NOT NULL DEFAULT '',
			host TEXT NOT NULL DEFAULT '', port INTEGER NOT NULL DEFAULT 0,
			database_name TEXT NOT NULL DEFAULT '', username TEXT NOT NULL DEFAULT '',
			group_name TEXT NOT NULL DEFAULT '', color TEXT NOT NULL DEFAULT 'local',
			read_only INTEGER NOT NULL DEFAULT 0,
			connect_timeout_sec INTEGER NOT NULL DEFAULT 5,
			query_timeout_sec INTEGER NOT NULL DEFAULT 30,
			schema_name TEXT NOT NULL DEFAULT '', tls_mode TEXT NOT NULL DEFAULT '',
			tls_ca_path TEXT NOT NULL DEFAULT '', secret_ref TEXT NOT NULL DEFAULT '',
			last_used_at TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`INSERT INTO profiles(name, driver, host, created_at, updated_at)
		 VALUES('legacy', 'postgres', 'db.internal', '2026-01-01', '2026-01-01')`,
	} {
		if _, err := raw.Exec(stmt); err != nil {
			t.Fatalf("fixture %q: %v", stmt, err)
		}
	}
	raw.Close()

	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var version string
	if err := store.db.QueryRow(
		`SELECT value FROM meta WHERE key = 'schema_version'`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != "11" {
		t.Fatalf("schema_version = %q, want 11", version)
	}
	profiles, err := store.ListProfiles()
	if err != nil || len(profiles) != 1 || profiles[0].SSHEnabled {
		t.Fatalf("legacy profiles = %+v err=%v", profiles, err)
	}

	saved, err := store.SaveProfile(model.Profile{
		Name: "tunneled", Driver: "mysql", Host: "db.internal", Port: 3306,
		Database: "shop", Username: "app",
		SSHEnabled: true, SSHHost: "bastion", SSHUser: "smith",
		SSHKeyPath: "~/.ssh/id_ed25519", SSHHostKeyPolicy: "strict",
		SSHSecretRef: "profile-abc:ssh", SSHPassword: "never-persisted",
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.SSHPort != 22 || saved.SSHPassword != "" || !saved.SSHHasPassword {
		t.Fatalf("saved = %+v", saved)
	}
	got, err := store.GetProfile(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.SSHEnabled || got.SSHHost != "bastion" || got.SSHUser != "smith" ||
		got.SSHKeyPath != "~/.ssh/id_ed25519" || got.SSHHostKeyPolicy != "strict" ||
		got.SSHSecretRef != "profile-abc:ssh" || got.SSHPassword != "" {
		t.Fatalf("round trip = %+v", got)
	}
	// The transient SSH password is nowhere in app.db.
	var leaks int
	if err := store.db.QueryRow(
		`SELECT COUNT(*) FROM profiles WHERE ssh_host LIKE '%never-persisted%'
		 OR ssh_user LIKE '%never-persisted%' OR ssh_secret_ref LIKE '%never-persisted%'`).
		Scan(&leaks); err != nil {
		t.Fatal(err)
	}
	if leaks != 0 {
		t.Fatal("SSH password persisted in app.db")
	}
}
