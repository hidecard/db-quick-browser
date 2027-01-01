package csvimport

// Live-server CSV import tests. Skipped unless the matching env var
// is set (same convention as internal/drivers live tests):
//
//	DBQB_LIVE_PG=1 DBQB_LIVE_MYSQL=1 go test ./internal/csvimport/ -run Live -v
//
// Connection settings come from DBQB_LIVE_HOST/PORT/USER/PASS/DB with
// local defaults (user dbqb, database dbqb_test). Point it at a
// throwaway database: the test creates and drops dbqb_csv_people.

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

func liveImport(t *testing.T, d drivers.Dialect, driver string, defaultPort int) {
	t.Helper()
	port := defaultPort
	portEnv := map[string]string{"postgres": "DBQB_LIVE_PG_PORT", "mysql": "DBQB_LIVE_MYSQL_PORT"}[driver]
	if v := os.Getenv(portEnv); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			port = n
		}
	} else if v := os.Getenv("DBQB_LIVE_PORT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			port = n
		}
	}
	env := func(key, fallback string) string {
		if v := os.Getenv(key); v != "" {
			return v
		}
		return fallback
	}
	profile := model.Profile{
		Name: "live-" + driver, Driver: driver,
		Host: env("DBQB_LIVE_HOST", "127.0.0.1"), Port: port,
		Database: env("DBQB_LIVE_DB", "dbqb_test"),
		Username: env("DBQB_LIVE_USER", "dbqb"),
		Schema:   "public", TLSMode: "disable",
		ConnectTimeoutSec: 5, QueryTimeoutSec: 10,
	}
	password := os.Getenv("DBQB_LIVE_PASS") // no default; see SECURITY.md
	db, err := d.Open(profile, password)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("ping: %v", err)
	}
	_, _ = db.ExecContext(ctx, "DROP TABLE IF EXISTS dbqb_csv_people")
	defer func() { _, _ = db.ExecContext(context.Background(), "DROP TABLE IF EXISTS dbqb_csv_people") }()

	path := writeCSV(t, peopleCSV)
	result, err := Import(ctx, db, d, model.CSVImportRequest{
		FilePath: path, Table: "dbqb_csv_people", CreateTable: true,
		HasHeader: true, ConflictMode: "abort", EmptyAsNull: true,
	}, nil)
	if err != nil {
		t.Fatalf("create+import: %v", err)
	}
	if result.RowsInserted != 3 {
		t.Fatalf("result = %+v", result)
	}
	// Re-import into the existing table in skip mode with a duplicate
	// primary key added first.
	if _, err := db.ExecContext(ctx,
		"ALTER TABLE dbqb_csv_people ADD PRIMARY KEY (id)"); err != nil {
		t.Logf("add PK skipped (%v); duplicate check may insert instead", err)
	}
	result, err = Import(ctx, db, d, model.CSVImportRequest{
		FilePath: path, Table: "dbqb_csv_people", HasHeader: true,
		ConflictMode: "skip", EmptyAsNull: true,
	}, nil)
	if err != nil {
		t.Fatalf("skip import: %v", err)
	}
	t.Logf("%s skip re-import: inserted=%d skipped=%d errors=%v",
		driver, result.RowsInserted, result.RowsSkipped, result.Errors)
}

func TestLiveCSVImportPostgres(t *testing.T) {
	if os.Getenv("DBQB_LIVE_PG") == "" {
		t.Skip("DBQB_LIVE_PG not set")
	}
	liveImport(t, drivers.Postgres{Schema: "public"}, "postgres", 5432)
}

func TestLiveCSVImportMySQL(t *testing.T) {
	if os.Getenv("DBQB_LIVE_MYSQL") == "" {
		t.Skip("DBQB_LIVE_MYSQL not set")
	}
	liveImport(t, drivers.MySQL{}, "mysql", 3306)
}
