package perfstats

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"

	_ "modernc.org/sqlite"
)

func TestCollectSQLiteAndGrants(t *testing.T) {
	path := filepath.Join(t.TempDir(), "perf.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE items (id INTEGER PRIMARY KEY, name TEXT);
		INSERT INTO items(name) VALUES ('a'), ('b'), ('c')`); err != nil {
		t.Fatal(err)
	}
	history := HistorySlow([]model.HistoryEntry{
		{SQL: "SELECT * FROM items", DurationMs: 120, Success: true},
		{SQL: "SELECT * FROM items", DurationMs: 90, Success: true},
		{SQL: "SELECT 1", DurationMs: 5, Success: true},
		{SQL: "SELECT broken", DurationMs: 999, Success: false},
	})
	if len(history) != 2 || history[0].AvgMs != 120 ||
		history[0].Source != "local history" {
		t.Fatalf("history slow = %+v", history)
	}
	stats := Collect(context.Background(), db, drivers.SQLite{},
		model.Profile{Driver: "sqlite", Path: path}, "3.x", history)
	if stats.DatabaseSizeBytes <= 0 {
		t.Fatalf("database size = %d", stats.DatabaseSizeBytes)
	}
	if stats.ActiveConnections != -1 || stats.UptimeSec != -1 ||
		stats.CacheHitRatio != -1 {
		t.Fatalf("sqlite n/a fields = %+v", stats)
	}
	if len(stats.TableSizes) == 0 || stats.TableSizes[0].Table != "items" {
		t.Fatalf("table sizes = %+v", stats.TableSizes)
	}
	if len(stats.SlowQueries) != 2 {
		t.Fatalf("slow queries = %+v", stats.SlowQueries)
	}
	if len(stats.Notes) == 0 {
		t.Fatal("expected honest n/a notes for SQLite")
	}
	grants := UsersGrants(context.Background(), db, drivers.SQLite{})
	if grants.Supported || grants.Note == "" || len(grants.Users) != 0 {
		t.Fatalf("sqlite grants = %+v", grants)
	}
}
