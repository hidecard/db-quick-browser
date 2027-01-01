package mutate_test

// Live-server mutation tests (Phase 3). Skipped unless the matching env
// var is set, same convention as internal/drivers/live_test.go:
//
//	DBQB_LIVE_MYSQL=1 go test ./internal/mutate/ -run Live -v
//	DBQB_LIVE_PG=1    go test ./internal/mutate/ -run Live -v
//
// Connection settings come from DBQB_LIVE_HOST/PORT/USER/PASS/DB with
// local defaults (user dbqb, database dbqb_test). The test creates and
// drops its own dbqb_p3_* tables; point it at a throwaway database.

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/mutate"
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

func exerciseLiveMutate(t *testing.T, d drivers.Dialect, p model.Profile, ddl []string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	db, err := d.Open(p, livePassword())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("ping: %v", err)
	}
	version, _ := d.ServerVersion(ctx, db)
	t.Logf("%s server version: %s", d.Name(), version)

	for _, stmt := range ddl {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("ddl %q: %v", stmt, err)
		}
	}
	defer func() {
		_, _ = db.ExecContext(context.Background(), "DROP TABLE IF EXISTS dbqb_p3_orders")
		_, _ = db.ExecContext(context.Background(), "DROP TABLE IF EXISTS dbqb_p3_users")
	}()

	svc := schema.New(d, db)
	detail, err := svc.Describe(ctx, "dbqb_p3_users")
	if err != nil {
		t.Fatalf("describe: %v", err)
	}
	if !detail.Editable || len(detail.KeyColumns) != 1 || detail.KeyColumns[0] != "id" {
		t.Fatalf("detail not editable by id: %+v", detail)
	}
	t.Logf("columns: %+v", detail.Columns)

	idKey := func(id string) []model.KeyValue {
		return []model.KeyValue{{Column: "id", Value: model.CellValue{Value: id}}}
	}
	val := func(s string) model.CellValue { return model.CellValue{Value: s} }

	// Preview: placeholders + masked password param.
	cs := model.ChangeSet{
		Table: "dbqb_p3_users",
		Updates: []model.CellChange{
			{Column: "name", Key: idKey("1"), Value: val("Arkar Yan")},
			{Column: "password", Key: idKey("1"), Value: val("new-secret")},
			{Column: "name", Key: idKey("2"), Value: val("Thiri")}, // no-op
		},
		Inserts: []model.InsertRow{{Values: []model.KeyValue{
			{Column: "name", Value: val("May")},
			{Column: "balance", Value: val("250.75")},
			{Column: "active", Value: val("false")},
		}}},
		Deletes: []model.DeleteRow{{Key: idKey("3")}},
	}
	preview, err := mutate.Preview(d, detail, cs)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	for _, stmt := range preview.Statements {
		t.Logf("preview %s: %s params=%v", stmt.Kind, stmt.SQL, stmt.Params)
		for _, param := range stmt.Params {
			if param == "new-secret" {
				t.Fatal("password leaked into preview params")
			}
		}
	}

	// Apply: insert + 2 updates (incl. no-op — MySQL needs
	// ClientFoundRows for this to count 1) + delete.
	result, err := mutate.Apply(ctx, db, d, detail, cs, false)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if result.Affected != 4 || result.Statements != 4 {
		t.Fatalf("apply result = %+v", result)
	}
	var name string
	if err := db.QueryRowContext(ctx,
		"SELECT name FROM dbqb_p3_users WHERE id = 1").Scan(&name); err != nil || name != "Arkar Yan" {
		t.Fatalf("row1 name = %q err=%v", name, err)
	}
	var count int
	if err := db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM dbqb_p3_users").Scan(&count); err != nil || count != 3 {
		t.Fatalf("count = %d err=%v (3 seeded +1 insert -1 delete)", count, err)
	}

	// Affected mismatch rolls the whole batch back.
	_, err = mutate.Apply(ctx, db, d, detail, model.ChangeSet{
		Table: "dbqb_p3_users",
		Inserts: []model.InsertRow{{Values: []model.KeyValue{
			{Column: "name", Value: val("Ghost")},
		}}},
		Updates: []model.CellChange{
			{Column: "name", Key: idKey("99999"), Value: val("Nobody")},
		},
	}, false)
	if ae, ok := err.(*model.AppError); !ok || ae.Code != "affected_mismatch" {
		t.Fatalf("mismatch err = %v", err)
	}
	if err := db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM dbqb_p3_users WHERE name = 'Ghost'").Scan(&count); err != nil || count != 0 {
		t.Fatalf("ghost rows = %d err=%v (insert must roll back)", count, err)
	}

	// Read-only rejection before SQL.
	if _, err := mutate.Apply(ctx, db, d, detail, model.ChangeSet{
		Table:   "dbqb_p3_users",
		Deletes: []model.DeleteRow{{Key: idKey("1")}},
	}, true); err == nil {
		t.Fatal("read-only apply accepted")
	} else if ae, ok := err.(*model.AppError); !ok || ae.Code != "read_only" {
		t.Fatalf("read-only err = %v", err)
	}

	// Incoming FKs ("referenced by").
	incoming, err := d.ListIncomingForeignKeys(ctx, db, "dbqb_p3_users")
	if err != nil {
		t.Fatalf("incoming FKs: %v", err)
	}
	found := false
	for _, fk := range incoming {
		t.Logf("incoming FK: %+v", fk)
		if fk.FromTable == "dbqb_p3_orders" && fk.FromColumn == "user_id" && fk.ToColumn == "id" {
			found = true
		}
	}
	if !found {
		t.Fatalf("incoming FK from dbqb_p3_orders not found: %+v", incoming)
	}
}

func TestLiveMutateMySQL(t *testing.T) {
	if os.Getenv("DBQB_LIVE_MYSQL") == "" {
		t.Skip("DBQB_LIVE_MYSQL not set")
	}
	exerciseLiveMutate(t, drivers.MySQL{}, liveProfile("mysql", 3306), []string{
		"DROP TABLE IF EXISTS dbqb_p3_orders",
		"DROP TABLE IF EXISTS dbqb_p3_users",
		`CREATE TABLE dbqb_p3_users (
			id BIGINT AUTO_INCREMENT PRIMARY KEY,
			name VARCHAR(100) NOT NULL,
			password VARCHAR(255) NULL,
			balance DECIMAL(12,2) NOT NULL DEFAULT 0,
			active TINYINT(1) NOT NULL DEFAULT 1) ENGINE=InnoDB`,
		`CREATE TABLE dbqb_p3_orders (
			id BIGINT AUTO_INCREMENT PRIMARY KEY,
			user_id BIGINT NOT NULL,
			total DECIMAL(12,2) NOT NULL,
			CONSTRAINT dbqb_p3_orders_user_fk FOREIGN KEY (user_id)
				REFERENCES dbqb_p3_users(id) ON DELETE CASCADE) ENGINE=InnoDB`,
		"INSERT INTO dbqb_p3_users(id, name, password, balance) VALUES (1,'Arkar','pw1',1500.50),(2,'Thiri','pw2',0),(3,'Zaw','pw3',99)",
		"INSERT INTO dbqb_p3_orders(user_id, total) VALUES (1,45000),(1,12000),(2,8000)",
		// MariaDB/MySQL AUTO_INCREMENT advances past explicit seed ids,
		// so no sequence fix-up is needed here (unlike PostgreSQL below).
	})
}

func TestLiveMutatePostgres(t *testing.T) {
	if os.Getenv("DBQB_LIVE_PG") == "" {
		t.Skip("DBQB_LIVE_PG not set")
	}
	exerciseLiveMutate(t, drivers.Postgres{Schema: "public"}, liveProfile("postgres", 5432), []string{
		"DROP TABLE IF EXISTS dbqb_p3_orders",
		"DROP TABLE IF EXISTS dbqb_p3_users",
		`CREATE TABLE dbqb_p3_users (
			id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
			name TEXT NOT NULL,
			password TEXT,
			balance NUMERIC(12,2) NOT NULL DEFAULT 0,
			active BOOLEAN NOT NULL DEFAULT true)`,
		`CREATE TABLE dbqb_p3_orders (
			id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
			user_id BIGINT NOT NULL REFERENCES dbqb_p3_users(id) ON DELETE CASCADE,
			total NUMERIC(12,2) NOT NULL)`,
		"INSERT INTO dbqb_p3_users(id, name, password, balance) VALUES (1,'Arkar','pw1',1500.50),(2,'Thiri','pw2',0),(3,'Zaw','pw3',99)",
		"INSERT INTO dbqb_p3_orders(user_id, total) VALUES (1,45000),(1,12000),(2,8000)",
		// Explicit seed ids do not advance the identity sequence.
		"SELECT setval(pg_get_serial_sequence('dbqb_p3_users', 'id'), 100)",
		"SELECT setval(pg_get_serial_sequence('dbqb_p3_orders', 'id'), 100)",
	})
}
