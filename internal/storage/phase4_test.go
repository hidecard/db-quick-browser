package storage

import (
	"database/sql"
	"path/filepath"
	"testing"

	"dbquickbrowser/internal/model"
)

func TestSavedQueriesCRUDAndPinnedOrder(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	a, err := store.SaveSavedQuery(model.SavedQuery{Name: "alpha", SQL: "SELECT 1"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := store.SaveSavedQuery(model.SavedQuery{Name: "beta", SQL: "SELECT 2", Pinned: true})
	if err != nil {
		t.Fatal(err)
	}
	if a.ID == 0 || b.ID == 0 || a.CreatedAt == "" {
		t.Fatalf("saved = %+v %+v", a, b)
	}
	queries, err := store.ListSavedQueries()
	if err != nil || len(queries) != 2 {
		t.Fatalf("list = %+v err=%v", queries, err)
	}
	if queries[0].Name != "beta" || !queries[0].Pinned {
		t.Fatalf("pinned should sort first: %+v", queries)
	}

	// Update in place.
	a.Name = "alpha-renamed"
	a.Pinned = true
	updated, err := store.SaveSavedQuery(a)
	if err != nil || updated.Name != "alpha-renamed" || !updated.Pinned ||
		updated.CreatedAt != a.CreatedAt {
		t.Fatalf("updated = %+v err=%v", updated, err)
	}
	if _, err := store.SaveSavedQuery(model.SavedQuery{ID: 9999, Name: "x", SQL: "SELECT 1"}); err == nil {
		t.Fatal("update of missing saved query accepted")
	}
	if _, err := store.SaveSavedQuery(model.SavedQuery{Name: "", SQL: "SELECT 1"}); err == nil {
		t.Fatal("empty name accepted")
	}
	if _, err := store.SaveSavedQuery(model.SavedQuery{Name: "x", SQL: "  "}); err == nil {
		t.Fatal("empty SQL accepted")
	}

	if err := store.DeleteSavedQuery(b.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteSavedQuery(b.ID); err != nil {
		t.Fatalf("second delete should be a no-op: %v", err)
	}
	queries, _ = store.ListSavedQueries()
	if len(queries) != 1 || queries[0].Name != "alpha-renamed" {
		t.Fatalf("after delete = %+v", queries)
	}
}

func TestSearchHistory(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, sqlText := range []string{
		"SELECT * FROM users",
		"SELECT * FROM orders WHERE total > 100",
		"UPDATE users SET name = 'x%'",
		"SELECT * FROM USERS_ARCHIVE",
	} {
		if err := store.AddHistory(model.HistoryEntry{SQL: sqlText, Kind: "select", Success: true}); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := store.SearchHistory("users", 10)
	if err != nil || len(entries) != 3 {
		t.Fatalf("search users = %d err=%v (%+v)", len(entries), err, entries)
	}
	// Newest first.
	if entries[0].SQL != "SELECT * FROM USERS_ARCHIVE" {
		t.Fatalf("order = %+v", entries)
	}
	// % in the search text is literal, not a wildcard.
	entries, err = store.SearchHistory("x%", 10)
	if err != nil || len(entries) != 1 {
		t.Fatalf("search x%% = %+v err=%v", entries, err)
	}
	// Empty search = recent history.
	entries, err = store.SearchHistory("", 2)
	if err != nil || len(entries) != 2 {
		t.Fatalf("empty search = %+v err=%v", entries, err)
	}
}

func TestSettingsDefaultsRoundTripAndClamp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := store.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	want := model.DefaultSettings()
	if settings.Theme != want.Theme || settings.DefaultPageSize != 100 ||
		settings.QueryTimeoutSec != 30 || settings.ResultCap != 10000 ||
		!settings.ConfirmBeforeDelete || settings.GridFontSize != 13 ||
		settings.PinnedTables == nil || settings.RecentTables == nil {
		t.Fatalf("defaults = %+v", settings)
	}

	settings.Theme = "dark"
	settings.DefaultPageSize = 250
	settings.ConfirmBeforeDelete = false
	settings.PinnedTables = []string{"1:users"}
	if _, err := store.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	store.Close()

	// Reopen: values persist, explicit false survives the defaults merge.
	store, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	settings, err = store.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if settings.Theme != "dark" || settings.DefaultPageSize != 250 ||
		settings.ConfirmBeforeDelete || len(settings.PinnedTables) != 1 {
		t.Fatalf("persisted = %+v", settings)
	}

	// Invalid values clamp to defaults/ranges.
	saved, err := store.SaveSettings(model.Settings{
		Theme: "neon", DefaultPageSize: -5, QueryTimeoutSec: 99999,
		ResultCap: 0, GridFontSize: 99,
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Theme != "system" || saved.DefaultPageSize != 100 ||
		saved.QueryTimeoutSec != 3600 || saved.ResultCap != 10000 ||
		saved.GridFontSize != 24 {
		t.Fatalf("clamped = %+v", saved)
	}
}

func TestQueryTabsPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	tabs, err := store.GetQueryTabs()
	if err != nil || tabs == nil || len(tabs) != 0 {
		t.Fatalf("initial tabs = %+v err=%v", tabs, err)
	}
	want := []model.QueryTab{
		{ID: "tab-1", Title: "Users", SQL: "SELECT * FROM users", ProfileID: 3},
		{ID: "tab-2", Title: "Scratch", SQL: "SELECT 1; SELECT 2"},
	}
	if err := store.SaveQueryTabs(want); err != nil {
		t.Fatal(err)
	}
	store.Close()

	store, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	tabs, err = store.GetQueryTabs()
	if err != nil || len(tabs) != 2 || tabs[0] != want[0] || tabs[1] != want[1] {
		t.Fatalf("tabs = %+v err=%v", tabs, err)
	}
	if err := store.SaveQueryTabs(nil); err != nil {
		t.Fatal(err)
	}
	tabs, _ = store.GetQueryTabs()
	if tabs == nil || len(tabs) != 0 {
		t.Fatalf("cleared tabs = %+v", tabs)
	}
}

// TestMigrateV3ToV4 creates a pre-Phase-4 app.db (saved_queries without
// pinned) and checks Open migrates it without losing rows.
func TestMigrateV3ToV4(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE saved_queries (
		id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL,
		sql_text TEXT NOT NULL, profile_id INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL);
		INSERT INTO saved_queries(name, sql_text, profile_id, created_at)
		VALUES('old', 'SELECT 1', 0, '2026-12-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	queries, err := store.ListSavedQueries()
	if err != nil || len(queries) != 1 || queries[0].Name != "old" || queries[0].Pinned {
		t.Fatalf("migrated queries = %+v err=%v", queries, err)
	}
	var version string
	if err := store.db.QueryRow(
		`SELECT value FROM meta WHERE key = 'schema_version'`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != "12" {
		t.Fatalf("schema_version = %q, want 12", version)
	}
}
