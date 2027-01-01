package perfstats_test

// Live monitoring tests for the compatibility matrix core subset:
// the per-driver catalog queries behind long-running queries, pool
// limits, deadlocks and health must work on every supported server
// version, not just the primary one. Env-gated like the other live
// tests (DBQB_LIVE_PG / DBQB_LIVE_MYSQL / DBQB_TEST_MSSQL_DSN).

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/perfstats"
)

func livePerfProfile(driver string, defaultPort int) model.Profile {
	port := defaultPort
	portEnv := map[string]string{
		"postgres": "DBQB_LIVE_PG_PORT", "mysql": "DBQB_LIVE_MYSQL_PORT",
	}[driver]
	if v := os.Getenv(portEnv); v != "" {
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
		Name: "live-perf-" + driver, Driver: driver,
		Host: env("DBQB_LIVE_HOST", "127.0.0.1"), Port: port,
		Database: env("DBQB_LIVE_DB", "dbqb_test"),
		Username: env("DBQB_LIVE_USER", "dbqb"),
		Schema:   "public", TLSMode: "disable",
		ConnectTimeoutSec: 5, QueryTimeoutSec: 10,
	}
}

func exerciseLivePerf(t *testing.T, d drivers.Dialect, p model.Profile, ddl []string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	// No default password: DBQB_LIVE_PASS comes from the
	// environment (CI secret DBQB_TEST_USER_PASSWORD).
	password := os.Getenv("DBQB_LIVE_PASS")
	db, err := d.Open(p, password)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("ping: %v", err)
	}
	for _, stmt := range ddl {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("ddl %q: %v", stmt, err)
		}
	}
	version, _ := d.ServerVersion(ctx, db)
	stats := perfstats.Collect(ctx, db, d, p, version, nil,
		perfstats.Options{LongQueryThresholdSec: 5})
	t.Logf("%s %s: size=%d conns=%d maxConns=%d long=%d deadlocks=%+v health=%d",
		stats.Driver, version, stats.DatabaseSizeBytes,
		stats.ActiveConnections, stats.Pool.ServerMaxConns,
		len(stats.LongRunning), stats.Deadlocks, stats.Health.Score)
	if stats.DatabaseSizeBytes <= 0 {
		t.Fatalf("database size = %d (notes %v)", stats.DatabaseSizeBytes, stats.Notes)
	}
	if stats.LongRunning == nil {
		t.Fatal("longRunning is nil; want a list (possibly empty)")
	}
	if stats.LongQueryThresholdSec != 5 {
		t.Fatalf("threshold = %d", stats.LongQueryThresholdSec)
	}
	if len(stats.Health.Categories) != 5 || stats.Health.Formula == "" {
		t.Fatalf("health = %+v", stats.Health)
	}
	for _, c := range stats.Health.Categories {
		if len(c.Evidence) == 0 {
			t.Fatalf("health category %s has no evidence", c.ID)
		}
	}
	// Index + data-quality categories must be measured on a real
	// server with tables and a foreign key.
	byID := map[string]model.PerfHealthCategory{}
	for _, c := range stats.Health.Categories {
		byID[c.ID] = c
	}
	if byID["index"].Score < 0 {
		t.Fatalf("index category unmeasured: %+v", byID["index"])
	}
	if byID["dataQuality"].Score < 0 {
		t.Fatalf("data quality category unmeasured: %+v", byID["dataQuality"])
	}
	if stats.Pool.Open <= 0 {
		t.Fatalf("pool = %+v", stats.Pool)
	}
}

func TestLivePerfPostgres(t *testing.T) {
	if os.Getenv("DBQB_LIVE_PG") == "" {
		t.Skip("DBQB_LIVE_PG not set")
	}
	exerciseLivePerf(t, drivers.Postgres{Schema: "public"},
		livePerfProfile("postgres", 5432), []string{
			"DROP TABLE IF EXISTS dbqb_perf_orders",
			"DROP TABLE IF EXISTS dbqb_perf_users",
			`CREATE TABLE dbqb_perf_users (id BIGINT PRIMARY KEY, name TEXT)`,
			`CREATE TABLE dbqb_perf_orders (id BIGINT PRIMARY KEY,
				user_id BIGINT REFERENCES dbqb_perf_users(id))`,
			"INSERT INTO dbqb_perf_users VALUES (1, 'Aye')",
			"INSERT INTO dbqb_perf_orders VALUES (1, 1)",
		})
}

func TestLivePerfMySQL(t *testing.T) {
	if os.Getenv("DBQB_LIVE_MYSQL") == "" {
		t.Skip("DBQB_LIVE_MYSQL not set")
	}
	exerciseLivePerf(t, drivers.MySQL{},
		livePerfProfile("mysql", 3306), []string{
			"DROP TABLE IF EXISTS dbqb_perf_orders",
			"DROP TABLE IF EXISTS dbqb_perf_users",
			`CREATE TABLE dbqb_perf_users (id BIGINT PRIMARY KEY, name VARCHAR(50)) ENGINE=InnoDB`,
			`CREATE TABLE dbqb_perf_orders (id BIGINT PRIMARY KEY, user_id BIGINT,
				CONSTRAINT dbqb_perf_fk FOREIGN KEY (user_id)
				REFERENCES dbqb_perf_users(id)) ENGINE=InnoDB`,
			"INSERT INTO dbqb_perf_users VALUES (1, 'Aye')",
			"INSERT INTO dbqb_perf_orders VALUES (1, 1)",
		})
}

func TestLivePerfSQLServer(t *testing.T) {
	dsn := os.Getenv("DBQB_TEST_MSSQL_DSN")
	if dsn == "" {
		t.Skip("DBQB_TEST_MSSQL_DSN not set")
	}
	profile, password, err := drivers.ParseConnectionURL(dsn)
	if err != nil {
		t.Fatalf("parse DSN: %v", err)
	}
	profile.Driver = "sqlserver"
	profile.Schema = "dbo"
	profile.TLSMode = "disable"
	if password == "" {
		password = os.Getenv("DBQB_TEST_MSSQL_PASS")
	}
	// exerciseLivePerf reads DBQB_LIVE_PASS; pass the DSN password
	// through it for this call.
	t.Setenv("DBQB_LIVE_PASS", password)
	exerciseLivePerf(t, drivers.SQLServer{Schema: "dbo"}, profile, []string{
		"DROP TABLE IF EXISTS dbo.dbqb_perf_orders",
		"DROP TABLE IF EXISTS dbo.dbqb_perf_users",
		`CREATE TABLE dbo.dbqb_perf_users (id bigint PRIMARY KEY, name nvarchar(50))`,
		`CREATE TABLE dbo.dbqb_perf_orders (id bigint PRIMARY KEY,
			user_id bigint REFERENCES dbo.dbqb_perf_users(id))`,
		"INSERT INTO dbo.dbqb_perf_users VALUES (1, N'Aye')",
		"INSERT INTO dbo.dbqb_perf_orders VALUES (1, 1)",
	})
}

func TestLivePerfOracle(t *testing.T) {
	host := os.Getenv("DBQB_TEST_ORACLE_HOST")
	if host == "" {
		t.Skip("DBQB_TEST_ORACLE_HOST not set")
	}
	port, _ := strconv.Atoi(os.Getenv("DBQB_TEST_ORACLE_PORT"))
	if port == 0 {
		port = 1521
	}
	envOr := func(key, fallback string) string {
		if v := os.Getenv(key); v != "" {
			return v
		}
		return fallback
	}
	profile := model.Profile{
		Name: "live-perf-oracle", Driver: "oracle", Host: host, Port: port,
		Database:          envOr("DBQB_TEST_ORACLE_SERVICE", "FREEPDB1"),
		Username:          envOr("DBQB_TEST_ORACLE_USER", "dbqb"),
		TLSMode:           "disable",
		ConnectTimeoutSec: 10, QueryTimeoutSec: 30,
	}
	t.Setenv("DBQB_LIVE_PASS", os.Getenv("DBQB_TEST_ORACLE_PASS"))
	exerciseLivePerf(t, drivers.Oracle{Username: profile.Username}, profile, []string{
		"DROP TABLE IF EXISTS dbqb_perf_orders CASCADE CONSTRAINTS",
		"DROP TABLE IF EXISTS dbqb_perf_users CASCADE CONSTRAINTS",
		`CREATE TABLE dbqb_perf_users (id NUMBER PRIMARY KEY, name VARCHAR2(50))`,
		`CREATE TABLE dbqb_perf_orders (id NUMBER PRIMARY KEY,
			user_id NUMBER REFERENCES dbqb_perf_users(id))`,
		"INSERT INTO dbqb_perf_users VALUES (1, 'Aye')",
		"INSERT INTO dbqb_perf_orders VALUES (1, 1)",
	})
}
