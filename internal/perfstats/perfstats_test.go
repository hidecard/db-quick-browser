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
		model.Profile{Driver: "sqlite", Path: path}, "3.x", history,
		Options{LongQueryThresholdSec: 5})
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
	// Monitoring: threshold carried through, pool measured,
	// deadlocks honestly n/a, health has all five categories and
	// only measured ones are scored.
	if stats.LongQueryThresholdSec != 5 || stats.LongRunning == nil {
		t.Fatalf("monitoring threshold/long = %d %+v",
			stats.LongQueryThresholdSec, stats.LongRunning)
	}
	if stats.Deadlocks.Available || stats.Deadlocks.Count != -1 ||
		stats.Deadlocks.Note == "" {
		t.Fatalf("sqlite deadlocks = %+v", stats.Deadlocks)
	}
	if len(stats.Health.Categories) != 5 || stats.Health.Formula == "" {
		t.Fatalf("health = %+v", stats.Health)
	}
	byID := map[string]model.PerfHealthCategory{}
	for _, c := range stats.Health.Categories {
		byID[c.ID] = c
		if len(c.Evidence) == 0 {
			t.Fatalf("category %s has no evidence", c.ID)
		}
	}
	if byID["connection"].Score != -1 || byID["connection"].Status != "na" {
		t.Fatalf("sqlite connection category = %+v", byID["connection"])
	}
	if byID["index"].Score < 0 {
		t.Fatalf("sqlite index category = %+v", byID["index"])
	}
	if byID["size"].Score != -1 {
		t.Fatalf("size without snapshots = %+v", byID["size"])
	}
	// Size growth finalizes from snapshot history.
	stats.SizeHistory = []model.PerfSizePoint{
		{CapturedAt: "2026-12-01T00:00:00Z", DatabaseSizeBytes: 1000},
		{CapturedAt: "2026-12-12T00:00:00Z", DatabaseSizeBytes: 2000},
	}
	FinalizeHealth(&stats)
	for _, c := range stats.Health.Categories {
		if c.ID == "size" && c.Score != 0 {
			t.Fatalf("100%% growth size score = %+v", c)
		}
	}
	if stats.Health.Score < 0 {
		t.Fatalf("overall health score = %d", stats.Health.Score)
	}
	grants := UsersGrants(context.Background(), db, drivers.SQLite{})
	if grants.Supported || grants.Note == "" || len(grants.Users) != 0 {
		t.Fatalf("sqlite grants = %+v", grants)
	}
}
