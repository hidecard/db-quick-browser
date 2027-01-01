package backup_test

// Live-server backup smoke tests. Skipped unless the matching env var
// is set, same convention as internal/drivers/live_test.go:
//
//	DBQB_LIVE_PG=1 DBQB_LIVE_MYSQL=1 go test ./internal/backup/ -run Live -v
//
// Each test creates its own tables in the throwaway database, dumps
// the whole database (which may contain other tables), and checks the
// dump contains its tables' DDL + data. It does not restore into the
// live server.

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"dbquickbrowser/internal/backup"
	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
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
		Name: "live-backup-" + driver, Driver: driver,
		Host: env("DBQB_LIVE_HOST", "127.0.0.1"), Port: port,
		Database: env("DBQB_LIVE_DB", "dbqb_test"),
		Username: env("DBQB_LIVE_USER", "dbqb"),
		Schema:   "public", TLSMode: "disable",
		ConnectTimeoutSec: 5, QueryTimeoutSec: 30,
	}
}

// livePassword has no built-in default: the throwaway CI/local
// container password comes from the environment (repository
// secret DBQB_TEST_USER_PASSWORD in CI; see SECURITY.md).
func livePassword() string {
	return os.Getenv("DBQB_LIVE_PASS")
}

func exerciseLiveBackup(t *testing.T, d drivers.Dialect, p model.Profile, ddl []string, wantSubstrings []string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	db, err := d.Open(p, livePassword())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range ddl {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("ddl %q: %v", stmt, err)
		}
	}
	defer func() {
		_, _ = db.ExecContext(context.Background(), "DROP TABLE IF EXISTS dbqb_bk_users")
		_, _ = db.ExecContext(context.Background(), "DROP TABLE IF EXISTS dbqb_bk_orgs")
	}()

	dest := filepath.Join(t.TempDir(), "dump.sql")
	result, err := backup.Dump(ctx, db, d, schema.New(d, db), "", dest, nil)
	if err != nil {
		t.Fatalf("dump: %v", err)
	}
	if result.Tables < 2 || result.Rows < 3 || result.Bytes == 0 {
		t.Fatalf("result = %+v", result)
	}
	content, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	dump := string(content)
	for _, want := range wantSubstrings {
		if !strings.Contains(dump, want) {
			t.Errorf("dump missing %q", want)
		}
	}
	t.Logf("%s dump: %d tables, %d rows, %d bytes", d.Name(),
		result.Tables, result.Rows, result.Bytes)
}

func TestLiveBackupPostgres(t *testing.T) {
	if os.Getenv("DBQB_LIVE_PG") == "" {
		t.Skip("DBQB_LIVE_PG not set")
	}
	exerciseLiveBackup(t, drivers.Postgres{Schema: "public"},
		liveProfile("postgres", 5432),
		[]string{
			`DROP TABLE IF EXISTS dbqb_bk_users`,
			`DROP TABLE IF EXISTS dbqb_bk_orgs`,
			`CREATE TABLE dbqb_bk_orgs (id bigint PRIMARY KEY, name text NOT NULL)`,
			`CREATE TABLE dbqb_bk_users (
				id bigint PRIMARY KEY, name text, balance numeric(10,2),
				avatar bytea, active boolean NOT NULL DEFAULT true,
				org_id bigint REFERENCES dbqb_bk_orgs(id),
				created_at timestamp with time zone DEFAULT now())`,
			`CREATE INDEX dbqb_bk_users_name_idx ON dbqb_bk_users(name)`,
			`INSERT INTO dbqb_bk_orgs VALUES (1, 'Acme')`,
			`INSERT INTO dbqb_bk_users (id, name, balance, avatar, org_id)
			 VALUES (1, 'O''Brien', 1500.50, '\xdead'::bytea, 1),
			        (2, 'Thiri', 0, NULL, NULL)`,
		},
		[]string{
			`CREATE TABLE "dbqb_bk_users"`,
			`"balance" numeric(10,2)`,
			`PRIMARY KEY ("id")`,
			`CREATE INDEX "dbqb_bk_users_name_idx"`,
			`INSERT INTO "dbqb_bk_users"`,
			`'O''Brien'`,
			`'\xdead'::bytea`,
			`ALTER TABLE "dbqb_bk_users" ADD CONSTRAINT`,
			`REFERENCES "dbqb_bk_orgs" ("id")`,
		})
}

func TestLiveBackupMySQL(t *testing.T) {
	if os.Getenv("DBQB_LIVE_MYSQL") == "" {
		t.Skip("DBQB_LIVE_MYSQL not set")
	}
	exerciseLiveBackup(t, drivers.MySQL{},
		liveProfile("mysql", 3306),
		[]string{
			"DROP TABLE IF EXISTS dbqb_bk_users",
			"DROP TABLE IF EXISTS dbqb_bk_orgs",
			"CREATE TABLE dbqb_bk_orgs (id BIGINT PRIMARY KEY, name VARCHAR(100) NOT NULL)",
			`CREATE TABLE dbqb_bk_users (
				id BIGINT PRIMARY KEY, name VARCHAR(100), balance DECIMAL(10,2),
				avatar BLOB, org_id BIGINT,
				CONSTRAINT fk_bk_org FOREIGN KEY (org_id) REFERENCES dbqb_bk_orgs(id))`,
			"INSERT INTO dbqb_bk_orgs VALUES (1, 'Acme')",
			`INSERT INTO dbqb_bk_users VALUES (1, 'O''Brien', 1500.50, X'dead', 1),
				(2, 'Thiri', 0, NULL, NULL)`,
		},
		[]string{
			"CREATE TABLE `dbqb_bk_users`",
			"INSERT INTO `dbqb_bk_users`",
			`'O''Brien'`,
			"X'dead'",
			"SET FOREIGN_KEY_CHECKS=0",
		})
}
