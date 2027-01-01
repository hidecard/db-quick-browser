package explain_test

// Live-server EXPLAIN tests. Skipped unless the matching env var is
// set, e.g.:
//
//	DBQB_LIVE_PG=1 DBQB_LIVE_MYSQL=1 go test ./internal/explain/ -run Live -v
//
// Connection settings follow the other live tests:
// DBQB_LIVE_HOST/PORT/USER/PASS/DB with local defaults (user dbqb,
// database dbqb_test). The test creates and drops its own table;
// point it at a throwaway database.

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/explain"
	"dbquickbrowser/internal/model"
)

func liveProfile(driver string, defaultPort int) model.Profile {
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
	return model.Profile{
		Name: "live-" + driver, Driver: driver,
		Host: env("DBQB_LIVE_HOST", "127.0.0.1"), Port: port,
		Database: env("DBQB_LIVE_DB", "dbqb_test"),
		Username: env("DBQB_LIVE_USER", "dbqb"),
		Schema:   "public", TLSMode: "disable",
		ConnectTimeoutSec: 5, QueryTimeoutSec: 10,
	}
}

// livePassword has no built-in default: the throwaway CI/local
// container password comes from the environment (repository
// secret DBQB_TEST_USER_PASSWORD in CI; see SECURITY.md).
func livePassword() string {
	return os.Getenv("DBQB_LIVE_PASS")
}

func exerciseLiveExplain(t *testing.T, d drivers.Dialect, p model.Profile) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	db, err := d.Open(p, livePassword())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("ping: %v", err)
	}
	for _, stmt := range []string{
		`DROP TABLE IF EXISTS dbqb_explain_users`,
		`CREATE TABLE dbqb_explain_users (id INTEGER PRIMARY KEY, email VARCHAR(255), name VARCHAR(255))`,
		`CREATE INDEX idx_dbqb_explain_email ON dbqb_explain_users(email)`,
		`INSERT INTO dbqb_explain_users (id, email, name) VALUES (1, 'a@example.com', 'Aye')`,
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("setup %q: %v", stmt, err)
		}
	}
	defer db.ExecContext(context.Background(),
		`DROP TABLE IF EXISTS dbqb_explain_users`)

	plain, err := explain.Explain(ctx, db, d,
		`SELECT * FROM dbqb_explain_users WHERE name = 'Aye'`, false, false)
	if err != nil {
		t.Fatalf("plain explain: %v", err)
	}
	if plain.Root == nil || plain.Raw == "" || plain.Analyze {
		t.Fatalf("plain = %+v", plain)
	}
	t.Logf("%s plain root=%q warnings=%v", d.Name(), plain.Root.Label, plain.Warnings)

	analyzed, err := explain.Explain(ctx, db, d,
		`SELECT * FROM dbqb_explain_users WHERE email = 'a@example.com'`, true, false)
	if err != nil {
		t.Fatalf("analyze explain: %v", err)
	}
	if analyzed.Root == nil {
		t.Fatalf("analyze = %+v", analyzed)
	}
	// PostgreSQL always executes; MySQL 8.0.18+ executes, MariaDB
	// falls back with a warning. Either way it must be explicit.
	if d.Name() == "postgres" && !analyzed.Analyze {
		t.Fatalf("postgres analyze not executed: %+v", analyzed)
	}
	if !analyzed.Analyze &&
		!strings.Contains(strings.Join(analyzed.Warnings, "\n"), "EXPLAIN ANALYZE") {
		t.Fatalf("analyze fallback without warning: %+v", analyzed)
	}
	t.Logf("%s analyze=%v root=%q", d.Name(), analyzed.Analyze, analyzed.Root.Label)

	if _, err := explain.Explain(ctx, db, d,
		`DELETE FROM dbqb_explain_users`, true, false); err == nil {
		t.Fatal("analyze of DELETE accepted")
	}
	var count int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM dbqb_explain_users`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("count after rejected analyze = %d err=%v", count, err)
	}
}

func TestLiveExplainPostgres(t *testing.T) {
	if os.Getenv("DBQB_LIVE_PG") == "" {
		t.Skip("DBQB_LIVE_PG not set")
	}
	exerciseLiveExplain(t, drivers.Postgres{Schema: "public"},
		liveProfile("postgres", 5432))
}

func TestLiveExplainMySQL(t *testing.T) {
	if os.Getenv("DBQB_LIVE_MYSQL") == "" {
		t.Skip("DBQB_LIVE_MYSQL not set")
	}
	exerciseLiveExplain(t, drivers.MySQL{}, liveProfile("mysql", 3306))
}
