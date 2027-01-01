package app

// Live-server Phase 4 tests (tab runner, export, column stats,
// codegen) against PostgreSQL / MariaDB. Skipped unless the matching
// env var is set, same convention as internal/drivers/live_test.go:
//
//	DBQB_LIVE_PG=1 DBQB_LIVE_MYSQL=1 go test ./internal/app/ -run Live -v

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
)

func liveAppProfile(driver string, defaultPort int) model.Profile {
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
	// No default password: DBQB_LIVE_PASS comes from the
	// environment (CI secret DBQB_TEST_USER_PASSWORD).
	password := os.Getenv("DBQB_LIVE_PASS")
	return model.Profile{
		Name: "live-phase4-" + driver, Driver: driver,
		Host: env("DBQB_LIVE_HOST", "127.0.0.1"), Port: port,
		Database: env("DBQB_LIVE_DB", "dbqb_test"),
		Username: env("DBQB_LIVE_USER", "dbqb"),
		Password: password,
		Schema:   "public", TLSMode: "disable",
		ConnectTimeoutSec: 5, QueryTimeoutSec: 30,
	}
}

func exerciseLivePhase4(t *testing.T, profile model.Profile, ddl []string) {
	t.Helper()
	a := testApp(t)
	saved, err := a.SaveProfile(profile)
	if err != nil {
		t.Fatal(err)
	}
	info, err := a.ConnectProfile(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Disconnect(info.ID)
	sessionID := info.ID

	for _, stmt := range ddl {
		if _, err := a.RunQuery(sessionID, stmt); err != nil {
			t.Fatalf("ddl %q: %v", stmt, err)
		}
	}
	defer func() {
		_, _ = a.RunQuery(sessionID, "DROP TABLE IF EXISTS dbqb_p4_users")
		_, _ = a.RunQuery(sessionID, "DROP TABLE IF EXISTS dbqb_p4_orgs")
	}()

	// Multi-statement tab with a semicolon inside a string.
	results, err := a.RunQueryTab(sessionID, "live-tab",
		"SELECT 'a;b' AS x; SELECT COUNT(*) AS n FROM dbqb_p4_users")
	if err != nil || len(results) != 2 || results[0].Error != "" || results[1].Error != "" {
		t.Fatalf("tab results = %+v err=%v", results, err)
	}
	if results[1].Result.Rows[0][0].Value != "2" {
		t.Fatalf("count = %+v", results[1].Result.Rows)
	}

	// Filtered export to CSV.
	csvPath := filepath.Join(t.TempDir(), "users.csv")
	result, err := a.ExportData(sessionID, model.ExportRequest{
		JobID: "live-export", Format: "csv", Scope: "filtered", FilePath: csvPath,
		Page: model.PageRequest{Table: "dbqb_p4_users", SortColumn: "id"},
	})
	if err != nil || result.Rows != 2 {
		t.Fatalf("export = %+v err=%v", result, err)
	}
	content, _ := os.ReadFile(csvPath)
	if !strings.Contains(string(content), "Arkar") {
		t.Fatalf("export csv:\n%s", content)
	}

	// Query export to SQL.
	sqlPath := filepath.Join(t.TempDir(), "users.sql")
	if _, err := a.ExportData(sessionID, model.ExportRequest{
		Format: "sql", Scope: "query", Table: "dbqb_p4_users_copy",
		SQL: "SELECT id, name, balance FROM dbqb_p4_users ORDER BY id", FilePath: sqlPath,
	}); err != nil {
		t.Fatal(err)
	}
	content, _ = os.ReadFile(sqlPath)
	if !strings.Contains(string(content), "1500.50") {
		t.Fatalf("export sql:\n%s", content)
	}

	// Column stats.
	stats, err := a.ColumnStats(sessionID, "dbqb_p4_users", "org_id")
	if err != nil {
		t.Fatal(err)
	}
	if stats.TotalRows != 2 || stats.NullCount != 1 || stats.DistinctCount != 1 {
		t.Fatalf("stats = %+v", stats)
	}

	// Codegen with FK relations.
	code, err := a.GenerateCode(sessionID, "dbqb_p4_users", "laravel")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(code, "class DbqbP4User extends Model") ||
		!strings.Contains(code, "belongsTo(DbqbP4Org::class, 'org_id')") {
		t.Fatalf("laravel code:\n%s", code)
	}
	code, err = a.GenerateCode(sessionID, "dbqb_p4_orgs", "go")
	if err != nil || !strings.Contains(code, "type DbqbP4Org struct") {
		t.Fatalf("go code err=%v:\n%s", err, code)
	}
}

func TestLivePhase4Postgres(t *testing.T) {
	if os.Getenv("DBQB_LIVE_PG") == "" {
		t.Skip("DBQB_LIVE_PG not set")
	}
	exerciseLivePhase4(t, liveAppProfile("postgres", 5432), []string{
		`DROP TABLE IF EXISTS dbqb_p4_users`,
		`DROP TABLE IF EXISTS dbqb_p4_orgs`,
		`CREATE TABLE dbqb_p4_orgs (id bigint PRIMARY KEY, name text NOT NULL)`,
		`CREATE TABLE dbqb_p4_users (id bigint PRIMARY KEY, name text NOT NULL,
			balance numeric(10,2), avatar bytea,
			org_id bigint REFERENCES dbqb_p4_orgs(id),
			created_at timestamptz DEFAULT now(), updated_at timestamptz)`,
		`INSERT INTO dbqb_p4_orgs VALUES (1, 'Acme')`,
		`INSERT INTO dbqb_p4_users (id, name, balance, org_id)
		 VALUES (1, 'Arkar', 1500.50, 1), (2, 'Thiri', 0, NULL)`,
	})
}

func TestLivePhase4MySQL(t *testing.T) {
	if os.Getenv("DBQB_LIVE_MYSQL") == "" {
		t.Skip("DBQB_LIVE_MYSQL not set")
	}
	exerciseLivePhase4(t, liveAppProfile("mysql", 3306), []string{
		"DROP TABLE IF EXISTS dbqb_p4_users",
		"DROP TABLE IF EXISTS dbqb_p4_orgs",
		"CREATE TABLE dbqb_p4_orgs (id BIGINT PRIMARY KEY, name VARCHAR(100) NOT NULL)",
		`CREATE TABLE dbqb_p4_users (id BIGINT PRIMARY KEY, name VARCHAR(100) NOT NULL,
			balance DECIMAL(10,2), avatar BLOB, org_id BIGINT,
			created_at TIMESTAMP NULL, updated_at TIMESTAMP NULL,
			CONSTRAINT fk_p4_org FOREIGN KEY (org_id) REFERENCES dbqb_p4_orgs(id))`,
		"INSERT INTO dbqb_p4_orgs VALUES (1, 'Acme')",
		`INSERT INTO dbqb_p4_users (id, name, balance, org_id)
		 VALUES (1, 'Arkar', 1500.50, 1), (2, 'Thiri', 0, NULL)`,
	})
}
