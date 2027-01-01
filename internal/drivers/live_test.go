package drivers_test

// Live-server integration tests. Skipped unless the matching env var is
// set, e.g.:
//
//	DBQB_LIVE_PG=1 DBQB_LIVE_MYSQL=1 go test ./internal/drivers/ -run Live -v
//
// Connection settings come from DBQB_LIVE_HOST/PORT/USER/PASS/DB with
// local defaults (user dbqb, database dbqb_test). The test creates and
// drops its own tables; point it at a throwaway database.

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/query"
	"dbquickbrowser/internal/schema"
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

func exerciseLive(t *testing.T, d drivers.Dialect, p model.Profile, ddl []string) {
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
	version, err := d.ServerVersion(ctx, db)
	if err != nil || version == "" {
		t.Fatalf("version: %q %v", version, err)
	}
	t.Logf("%s server version: %s", d.Name(), version)

	for _, stmt := range ddl {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("ddl %q: %v", stmt, err)
		}
	}
	defer func() {
		_, _ = db.ExecContext(context.Background(), "DROP TABLE IF EXISTS dbqb_orders")
		_, _ = db.ExecContext(context.Background(), "DROP TABLE IF EXISTS dbqb_users")
	}()

	svc := schema.New(d, db)
	tables, err := svc.Tables(ctx)
	if err != nil {
		t.Fatalf("list tables: %v", err)
	}
	found := map[string]bool{}
	for _, tb := range tables {
		found[tb.Name] = true
	}
	if !found["dbqb_users"] || !found["dbqb_orders"] {
		t.Fatalf("tables missing: %+v", tables)
	}

	detail, err := svc.Describe(ctx, "dbqb_orders")
	if err != nil {
		t.Fatalf("describe: %v", err)
	}
	if len(detail.Columns) < 4 {
		t.Fatalf("columns: %+v", detail.Columns)
	}
	pkSeen := false
	for _, c := range detail.Columns {
		if c.Name == "id" && c.PK {
			pkSeen = true
		}
	}
	if !pkSeen {
		t.Fatalf("id PK not detected: %+v", detail.Columns)
	}
	if len(detail.ForeignKeys) == 0 || detail.ForeignKeys[0].ToTable != "dbqb_users" {
		t.Fatalf("FK not detected: %+v", detail.ForeignKeys)
	}
	if len(detail.Indexes) == 0 {
		t.Fatalf("indexes not detected")
	}

	page, err := query.FetchPage(ctx, db, d, detail, model.PageRequest{
		Table: "dbqb_orders", Page: 1, PageSize: 2, Search: "paid",
		SortColumn: "total", SortDesc: true,
	})
	if err != nil {
		t.Fatalf("fetch page: %v", err)
	}
	if len(page.Rows) == 0 {
		t.Fatalf("search returned no rows")
	}
	t.Logf("page rows=%d hasMore=%v first=%+v", len(page.Rows), page.HasMore, page.Rows[0])

	res, err := query.RunQuery(ctx, db, d,
		"SELECT COUNT(*) AS n FROM dbqb_users", false, 10*time.Second)
	if err != nil || res.RowsReturned != 1 {
		t.Fatalf("run query: %+v %v", res, err)
	}

	// Read-only profile: backend guard + DB session lock must both refuse.
	ro := p
	ro.ReadOnly = true
	roDB, err := d.Open(ro, livePassword())
	if err != nil {
		t.Fatalf("open read-only: %v", err)
	}
	defer roDB.Close()
	if err := roDB.PingContext(ctx); err != nil {
		t.Fatalf("ping read-only: %v", err)
	}
	if err := d.ApplyReadOnly(ctx, roDB); err != nil {
		t.Fatalf("apply read-only: %v", err)
	}
	if _, err := query.RunQuery(ctx, roDB, d,
		"UPDATE dbqb_users SET name = 'x'", true, 10*time.Second); err == nil {
		t.Fatalf("read-only runner allowed UPDATE")
	}
	// Bypass the runner: the DB session itself must refuse the write.
	if _, err := roDB.ExecContext(ctx,
		"UPDATE dbqb_users SET name = 'x' WHERE id = 1"); err == nil {
		t.Fatalf("read-only DB session allowed UPDATE (layer 3 failed)")
	} else {
		t.Logf("layer-3 refusal: %v", err)
	}
	// Reads still work on the read-only connection.
	var n int
	if err := roDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM dbqb_users").Scan(&n); err != nil {
		t.Fatalf("read-only select: %v", err)
	}
}

func TestLivePostgres(t *testing.T) {
	if os.Getenv("DBQB_LIVE_PG") == "" {
		t.Skip("DBQB_LIVE_PG not set")
	}
	p := liveProfile("postgres", 5432)
	exerciseLive(t, drivers.Postgres{Schema: "public"}, p, []string{
		"DROP TABLE IF EXISTS dbqb_orders",
		"DROP TABLE IF EXISTS dbqb_users",
		`CREATE TABLE dbqb_users (
			id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
			name TEXT NOT NULL,
			uid UUID NOT NULL DEFAULT gen_random_uuid(),
			balance NUMERIC(12,2) NOT NULL DEFAULT 0,
			meta JSONB,
			active BOOLEAN NOT NULL DEFAULT true,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now())`,
		`CREATE TABLE dbqb_orders (
			id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
			user_id BIGINT NOT NULL REFERENCES dbqb_users(id) ON DELETE CASCADE,
			total NUMERIC(12,2) NOT NULL,
			status TEXT NOT NULL DEFAULT 'pending')`,
		"CREATE INDEX dbqb_orders_status_idx ON dbqb_orders(status)",
		"INSERT INTO dbqb_users(name, balance, meta) VALUES ('Arkar', 1500.50, '{\"tier\":\"gold\"}'), ('Thiri', 200.00, NULL)",
		"INSERT INTO dbqb_orders(user_id, total, status) VALUES (1, 45000, 'paid'), (1, 12000, 'paid'), (2, 9900, 'pending')",
	})
}

func TestLiveMySQL(t *testing.T) {
	if os.Getenv("DBQB_LIVE_MYSQL") == "" {
		t.Skip("DBQB_LIVE_MYSQL not set")
	}
	p := liveProfile("mysql", 3306)
	exerciseLive(t, drivers.MySQL{}, p, []string{
		"DROP TABLE IF EXISTS dbqb_orders",
		"DROP TABLE IF EXISTS dbqb_users",
		`CREATE TABLE dbqb_users (
			id BIGINT AUTO_INCREMENT PRIMARY KEY,
			name VARCHAR(100) NOT NULL,
			balance DECIMAL(12,2) NOT NULL DEFAULT 0,
			meta JSON NULL,
			active TINYINT(1) NOT NULL DEFAULT 1,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP) ENGINE=InnoDB`,
		`CREATE TABLE dbqb_orders (
			id BIGINT AUTO_INCREMENT PRIMARY KEY,
			user_id BIGINT NOT NULL,
			total DECIMAL(12,2) NOT NULL,
			status VARCHAR(20) NOT NULL DEFAULT 'pending',
			INDEX dbqb_orders_status_idx (status),
			CONSTRAINT dbqb_orders_user_fk FOREIGN KEY (user_id)
				REFERENCES dbqb_users(id) ON DELETE CASCADE) ENGINE=InnoDB`,
		"INSERT INTO dbqb_users(name, balance, meta) VALUES ('Arkar', 1500.50, '{\"tier\":\"gold\"}'), ('Thiri', 200.00, NULL)",
		"INSERT INTO dbqb_orders(user_id, total, status) VALUES (1, 45000, 'paid'), (1, 12000, 'paid'), (2, 9900, 'pending')",
	})
}
