package storage

import (
	"database/sql"
	"path/filepath"
	"testing"

	"dbquickbrowser/internal/model"

	_ "modernc.org/sqlite"
)

// buildV1DB hand-builds a Phase 1 app.db (schema_version=1, no v2
// columns) with one SQLite profile.
func buildV1DB(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	stmts := []string{
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`INSERT INTO meta(key, value) VALUES('schema_version', '1')`,
		`CREATE TABLE profiles (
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
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`INSERT INTO profiles(name, driver, path, color, read_only,
			connect_timeout_sec, query_timeout_sec, created_at, updated_at)
		 VALUES('legacy-local', 'sqlite', '/tmp/legacy.db', 'local', 0, 5, 30,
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
			t.Fatalf("v1 fixture %q: %v", stmt, err)
		}
	}
}

func TestMigrationFromV1(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	buildV1DB(t, path)

	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	// Phase 1 profile survives with empty v2 fields.
	profiles, err := store.ListProfiles()
	if err != nil || len(profiles) != 1 {
		t.Fatalf("profiles = %+v err=%v", profiles, err)
	}
	legacy := profiles[0]
	if legacy.Name != "legacy-local" || legacy.Path != "/tmp/legacy.db" ||
		legacy.Schema != "" || legacy.TLSMode != "" || legacy.SecretRef != "" ||
		legacy.LastUsedAt != "" || legacy.HasPassword {
		t.Fatalf("legacy profile after migration = %+v", legacy)
	}

	// schema_version bumped to current (3 since Phase 3 audit log).
	if got := store.GetSetting("missing", ""); got != "" {
		t.Fatalf("unexpected setting %q", got)
	}
	var version string
	if err := store.db.QueryRow(
		`SELECT value FROM meta WHERE key = 'schema_version'`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != "11" {
		t.Fatalf("schema_version = %q, want 11", version)
	}

	// New remote profile round-trips v2 fields + defaults.
	saved, err := store.SaveProfile(model.Profile{
		Name: "shop-pg", Driver: "postgres", Host: "db.example.com", Port: 5432,
		Database: "shop", Username: "app", SecretRef: "profile-abc",
		Password: "must-not-persist", DraftToken: "must-not-persist",
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Schema != "public" || saved.TLSMode != "preferred" ||
		!saved.HasPassword || saved.Password != "" || saved.DraftToken != "" {
		t.Fatalf("saved pg profile = %+v", saved)
	}
	got, err := store.GetProfile(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.SecretRef != "profile-abc" || got.Password != "" {
		t.Fatalf("stored pg profile = %+v", got)
	}

	// Re-opening (migration re-run) is harmless.
	store.Close()
	store2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store2.Close()
	if profiles, err := store2.ListProfiles(); err != nil || len(profiles) != 2 {
		t.Fatalf("after reopen profiles=%d err=%v", len(profiles), err)
	}
}

func TestProfileOrderingAndTouch(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	a, _ := store.SaveProfile(model.Profile{Name: "aaa", Driver: "sqlite", Path: "/tmp/a.db"})
	b, _ := store.SaveProfile(model.Profile{Name: "bbb", Driver: "sqlite", Path: "/tmp/b.db"})
	c, _ := store.SaveProfile(model.Profile{Name: "ccc", Driver: "sqlite", Path: "/tmp/c.db"})

	// Never used: alphabetical.
	profiles, _ := store.ListProfiles()
	if profiles[0].ID != a.ID || profiles[1].ID != b.ID || profiles[2].ID != c.ID {
		t.Fatalf("initial order = %+v", profiles)
	}

	// Touch b, then a (later timestamp wins; force distinct times).
	if _, err := store.db.Exec(
		`UPDATE profiles SET last_used_at = '2026-12-11T10:00:00Z' WHERE id = ?`, b.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.TouchProfile(a.ID); err != nil {
		t.Fatal(err)
	}
	profiles, _ = store.ListProfiles()
	if profiles[0].ID != a.ID || profiles[1].ID != b.ID || profiles[2].ID != c.ID {
		t.Fatalf("recent-first order = %+v", profiles)
	}
	if profiles[0].LastUsedAt == "" {
		t.Fatal("TouchProfile did not set last_used_at")
	}

	// Editing a profile without last_used_at must not clear it.
	edited := profiles[0]
	edited.LastUsedAt = ""
	edited.Name = "aaa-renamed"
	if _, err := store.SaveProfile(edited); err != nil {
		t.Fatal(err)
	}
	got, _ := store.GetProfile(a.ID)
	if got.LastUsedAt == "" {
		t.Fatal("edit cleared last_used_at")
	}
}

func TestUIStateRoundTrip(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	state, err := store.GetUIState()
	if err != nil || state.ProfileID != 0 {
		t.Fatalf("empty state = %+v err=%v", state, err)
	}
	want := model.UIState{ProfileID: 7, Table: "users", Tab: "grid"}
	if err := store.SetUIState(want); err != nil {
		t.Fatal(err)
	}
	state, err = store.GetUIState()
	if err != nil || state != want {
		t.Fatalf("state = %+v err=%v, want %+v", state, err, want)
	}
}
