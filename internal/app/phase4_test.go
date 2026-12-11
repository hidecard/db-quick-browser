package app

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dbquickbrowser/internal/model"
)

// connectSQLiteFixture creates a database file with a users table and
// connects a session to it through the bound methods.
func connectSQLiteFixture(t *testing.T, a *App, readOnly bool) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fixture.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`CREATE TABLE orgs (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`,
		`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL,
			balance DECIMAL(10,2), org_id INTEGER REFERENCES orgs(id),
			created_at TIMESTAMP, updated_at TIMESTAMP)`,
		`INSERT INTO orgs VALUES (1, 'Acme'), (2, 'Globex')`,
		`INSERT INTO users (id, name, balance, org_id) VALUES
			(1, 'Arkar', 1500.50, 1), (2, 'Thiri', 0, 2),
			(3, 'May', 20, NULL), (4, 'Zaw', 99.99, 1)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	saved, err := a.SaveProfile(model.Profile{
		Name: "fixture", Driver: "sqlite", Path: path, ReadOnly: readOnly,
	})
	if err != nil {
		t.Fatal(err)
	}
	info, err := a.ConnectProfile(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Disconnect(info.ID) })
	return info.ID
}

func TestRunQueryTabMultiStatement(t *testing.T) {
	a := testApp(t)
	sessionID := connectSQLiteFixture(t, a, false)

	results, err := a.RunQueryTab(sessionID, "tab-1",
		"SELECT 'a;b' AS x; SELECT COUNT(*) AS n FROM users; -- done\nSELECT 3")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 3 {
		t.Fatalf("results = %+v", results)
	}
	if results[0].Result.Rows[0][0].Value != "a;b" ||
		results[1].Result.Rows[0][0].Value != "4" ||
		results[2].Index != 2 {
		t.Fatalf("results = %+v", results)
	}
	// One history entry per statement.
	history, err := a.SearchHistory("COUNT", 10)
	if err != nil || len(history) != 1 {
		t.Fatalf("history search = %+v err=%v", history, err)
	}

	// Stops at the first error; later statements never run.
	results, err = a.RunQueryTab(sessionID, "tab-1",
		"SELECT 1; SELECT * FROM missing_table; SELECT 3")
	if err != nil {
		t.Fatalf("top-level error should be nil: %v", err)
	}
	if len(results) != 2 || results[1].Error == "" {
		t.Fatalf("stop-on-error results = %+v", results)
	}

	// Empty text: no statements, no error.
	results, err = a.RunQueryTab(sessionID, "tab-1", "  -- nothing\n")
	if err != nil || len(results) != 0 {
		t.Fatalf("empty tab = %+v err=%v", results, err)
	}

	spans, err := a.SplitSQL(sessionID, "SELECT 1; SELECT 'x;y'")
	if err != nil || len(spans) != 2 || spans[1].SQL != "SELECT 'x;y'" {
		t.Fatalf("spans = %+v err=%v", spans, err)
	}
}

func TestRunQueryTabReadOnlyAndCap(t *testing.T) {
	a := testApp(t)
	sessionID := connectSQLiteFixture(t, a, true)
	results, err := a.RunQueryTab(sessionID, "tab-ro",
		"SELECT 1; DELETE FROM users; SELECT 2")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || !strings.Contains(results[1].Error, "read-only") {
		t.Fatalf("read-only results = %+v", results)
	}

	// Settings result cap applies per statement.
	if err := a.SaveSettings(model.Settings{
		Theme: "dark", DefaultPageSize: 50, QueryTimeoutSec: 30,
		ResultCap: 2, ConfirmBeforeDelete: true, GridFontSize: 13,
	}); err != nil {
		t.Fatal(err)
	}
	results, err = a.RunQueryTab(sessionID, "tab-ro", "SELECT id FROM users ORDER BY id")
	if err != nil || len(results) != 1 {
		t.Fatalf("cap results = %+v err=%v", results, err)
	}
	if results[0].Result.RowsReturned != 2 || !results[0].Result.Truncated {
		t.Fatalf("cap not applied: %+v", results[0].Result)
	}
}

func TestCancelQueryTab(t *testing.T) {
	a := testApp(t)
	sessionID := connectSQLiteFixture(t, a, false)

	// Cancelling with nothing running is harmless.
	if err := a.CancelQuery("no-such-tab"); err != nil {
		t.Fatal(err)
	}
	if err := a.CancelJob("no-such-job"); err != nil {
		t.Fatal(err)
	}

	done := make(chan []model.StatementResult, 1)
	go func() {
		results, _ := a.RunQueryTab(sessionID, "tab-slow",
			`WITH RECURSIVE cnt(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM cnt)
			 SELECT COUNT(*) FROM cnt`)
		done <- results
	}()
	// Let the statement get going, then cancel it. The CTE is
	// unbounded, so without cancellation this would run until the
	// 30s timeout; the guard below proves cancellation worked.
	time.Sleep(150 * time.Millisecond)
	if err := a.CancelQuery("tab-slow"); err != nil {
		t.Fatal(err)
	}
	select {
	case results := <-done:
		if len(results) != 1 || !strings.Contains(results[0].Error, "cancelled") {
			t.Fatalf("cancelled results = %+v", results)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("query did not cancel within 10s")
	}
}

func TestSavedSettingsTabsViaApp(t *testing.T) {
	a := testApp(t)
	saved, err := a.SaveSavedQuery(model.SavedQuery{
		Name: "daily", SQL: "SELECT 1", Pinned: true,
	})
	if err != nil || saved.ID == 0 {
		t.Fatalf("saved = %+v err=%v", saved, err)
	}
	queries, err := a.ListSavedQueries()
	if err != nil || len(queries) != 1 || !queries[0].Pinned {
		t.Fatalf("queries = %+v err=%v", queries, err)
	}
	if err := a.DeleteSavedQuery(saved.ID); err != nil {
		t.Fatal(err)
	}
	queries, _ = a.ListSavedQueries()
	if len(queries) != 0 {
		t.Fatalf("queries after delete = %+v", queries)
	}

	settings, err := a.GetSettings()
	if err != nil || settings.Theme != "system" || settings.ResultCap != 10000 {
		t.Fatalf("settings = %+v err=%v", settings, err)
	}
	settings.Theme = "light"
	settings.RecentTables = []string{"1:users"}
	if err := a.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	settings, _ = a.GetSettings()
	if settings.Theme != "light" || len(settings.RecentTables) != 1 {
		t.Fatalf("settings after save = %+v", settings)
	}

	tabs := []model.QueryTab{{ID: "t1", Title: "One", SQL: "SELECT 1", ProfileID: 2}}
	if err := a.SaveQueryTabs(tabs); err != nil {
		t.Fatal(err)
	}
	got, err := a.GetQueryTabs()
	if err != nil || len(got) != 1 || got[0] != tabs[0] {
		t.Fatalf("tabs = %+v err=%v", got, err)
	}
}

func TestExportScopesViaApp(t *testing.T) {
	a := testApp(t)
	sessionID := connectSQLiteFixture(t, a, false)
	dir := t.TempDir()

	// Page scope: exactly the requested page.
	pagePath := filepath.Join(dir, "page.csv")
	result, err := a.ExportData(sessionID, model.ExportRequest{
		JobID: "job-page", Format: "csv", Scope: "page", FilePath: pagePath,
		Page: model.PageRequest{Table: "users", Page: 2, PageSize: 2, SortColumn: "id"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Rows != 2 || result.Bytes == 0 || result.Format != "csv" {
		t.Fatalf("page result = %+v", result)
	}
	content, _ := os.ReadFile(pagePath)
	if !strings.Contains(string(content), "May") || strings.Contains(string(content), "Arkar") {
		t.Fatalf("page csv:\n%s", content)
	}

	// Filtered scope: all matching rows across chunk boundaries.
	if _, err := a.RunQuery(sessionID,
		`WITH RECURSIVE cnt(x) AS (SELECT 5 UNION ALL SELECT x + 1 FROM cnt WHERE x < 2504)
		 INSERT INTO users (id, name, balance, org_id)
		 SELECT x, 'bulk-' || x, 1, 1 FROM cnt`); err != nil {
		t.Fatal(err)
	}
	filteredPath := filepath.Join(dir, "filtered.json")
	result, err = a.ExportData(sessionID, model.ExportRequest{
		JobID: "job-filtered", Format: "json", Scope: "filtered", FilePath: filteredPath,
		Page: model.PageRequest{
			Table: "users", SortColumn: "id",
			Filters: []model.Filter{{Column: "org_id", Operator: "eq", Value: "1"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	// org 1: Arkar, Zaw + 2500 bulk rows.
	if result.Rows != 2502 {
		t.Fatalf("filtered rows = %d, want 2502", result.Rows)
	}
	raw, _ := os.ReadFile(filteredPath)
	var decoded []map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil || len(decoded) != 2502 {
		t.Fatalf("filtered json rows=%d err=%v", len(decoded), err)
	}

	// Query scope (SQL format into a named table).
	queryPath := filepath.Join(dir, "query.sql")
	result, err = a.ExportData(sessionID, model.ExportRequest{
		JobID: "job-query", Format: "sql", Scope: "query", Table: "top_users",
		SQL:      "SELECT id, name FROM users WHERE id <= 2 ORDER BY id",
		FilePath: queryPath,
	})
	if err != nil {
		t.Fatal(err)
	}
	content, _ = os.ReadFile(queryPath)
	if result.Rows != 2 || !strings.Contains(string(content), `INSERT INTO "top_users"`) ||
		!strings.Contains(string(content), "'Arkar'") {
		t.Fatalf("query sql result=%+v:\n%s", result, content)
	}

	// Non-SELECT query export is rejected and leaves no file.
	badPath := filepath.Join(dir, "bad.csv")
	if _, err := a.ExportData(sessionID, model.ExportRequest{
		Format: "csv", Scope: "query", SQL: "DELETE FROM users", FilePath: badPath,
	}); err == nil {
		t.Fatal("DELETE export accepted")
	}
	if _, err := os.Stat(badPath); !os.IsNotExist(err) {
		t.Fatalf("rejected export left a file: %v", err)
	}
	// Unknown format/scope rejected.
	if _, err := a.ExportData(sessionID, model.ExportRequest{
		Format: "xml", Scope: "page", FilePath: badPath,
	}); err == nil {
		t.Fatal("xml export accepted")
	}
	// No file path and no window: clear error, not a hang.
	if _, err := a.ExportData(sessionID, model.ExportRequest{
		Format: "csv", Scope: "page",
		Page: model.PageRequest{Table: "users"},
	}); err == nil {
		t.Fatal("path-less export accepted without dialog")
	}
}

func TestExportCancelRemovesPartial(t *testing.T) {
	a := testApp(t)
	sessionID := connectSQLiteFixture(t, a, false)
	path := filepath.Join(t.TempDir(), "slow.csv")
	done := make(chan error, 1)
	go func() {
		_, err := a.ExportData(sessionID, model.ExportRequest{
			JobID: "job-slow", Format: "csv", Scope: "query", FilePath: path,
			SQL: `WITH RECURSIVE cnt(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM cnt)
			      SELECT COUNT(*) AS n FROM cnt`,
		})
		done <- err
	}()
	time.Sleep(150 * time.Millisecond)
	if err := a.CancelJob("job-slow"); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "cancelled") {
			t.Fatalf("cancelled export err = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("export did not cancel within 10s")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("partial export left behind: %v", err)
	}
}

func TestColumnStatsAndCodegenViaApp(t *testing.T) {
	a := testApp(t)
	sessionID := connectSQLiteFixture(t, a, false)

	stats, err := a.ColumnStats(sessionID, "users", "org_id")
	if err != nil {
		t.Fatal(err)
	}
	if stats.TotalRows != 4 || stats.NullCount != 1 || stats.DistinctCount != 2 ||
		stats.NullPercent != 25 || stats.Cached {
		t.Fatalf("stats = %+v", stats)
	}
	stats, err = a.ColumnStats(sessionID, "users", "org_id")
	if err != nil || !stats.Cached {
		t.Fatalf("second stats should be cached: %+v err=%v", stats, err)
	}
	if _, err := a.ColumnStats(sessionID, "users", "nope"); err == nil {
		t.Fatal("unknown column stats accepted")
	}

	code, err := a.GenerateCode(sessionID, "users", "laravel")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"class User extends Model",
		"public function org(): BelongsTo",
		"'balance' => 'decimal:2'",
	} {
		if !strings.Contains(code, want) {
			t.Errorf("laravel code missing %q:\n%s", want, code)
		}
	}
	// Incoming FK: orgs hasMany users.
	code, err = a.GenerateCode(sessionID, "orgs", "laravel")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(code, "public function users(): HasMany") {
		t.Fatalf("orgs laravel missing hasMany:\n%s", code)
	}
	if _, err := a.GenerateCode(sessionID, "users", "cobol"); err == nil {
		t.Fatal("cobol target accepted")
	}
}

func TestBackupViaApp(t *testing.T) {
	a := testApp(t)
	sessionID := connectSQLiteFixture(t, a, true) // read-only session

	// No window context: BackupDatabase cannot show the dialog.
	if _, err := a.BackupDatabase(sessionID, "job-1"); err == nil {
		t.Fatal("dialog-less backup accepted")
	}
	s, err := a.getSession(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "fixture-backup.db")
	result, err := a.backupToPath(s, "job-1", dest)
	if err != nil {
		t.Fatal(err)
	}
	if result.Tables != 2 || result.Rows != 6 || result.Bytes == 0 {
		t.Fatalf("backup result = %+v", result)
	}
	copyDB, err := sql.Open("sqlite", "file:"+dest+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer copyDB.Close()
	var n int
	if err := copyDB.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n); err != nil || n != 4 {
		t.Fatalf("backup users = %d err=%v", n, err)
	}
}

func TestEffectiveTimeout(t *testing.T) {
	cases := []struct {
		profile, settings int
		want              time.Duration
	}{
		{30, 30, 30 * time.Second},
		{10, 30, 10 * time.Second},
		{30, 5, 5 * time.Second},
		{0, 0, 30 * time.Second},
		{0, 45, 45 * time.Second},
	}
	for _, tc := range cases {
		got := effectiveTimeout(
			model.Profile{QueryTimeoutSec: tc.profile},
			model.Settings{QueryTimeoutSec: tc.settings})
		if got != tc.want {
			t.Errorf("effectiveTimeout(%d,%d) = %v, want %v",
				tc.profile, tc.settings, got, tc.want)
		}
	}
}
