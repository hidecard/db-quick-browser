package query

import (
	"context"
	"strings"
	"testing"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

// Security regression tests (hardening Group A).

// A batch must never execute through the single-statement runner:
// "SELECT 1; DELETE ..." classifies as SELECT, and batch-executing
// drivers would run the DELETE — including on read-only profiles.
func TestRunQueryMultiStatementRejected(t *testing.T) {
	db, d, _ := fixture(t)
	defer db.Close()
	ctx := context.Background()
	for _, readOnly := range []bool{true, false} {
		for _, sqlText := range []string{
			"SELECT 1; DELETE FROM users",
			"SELECT * FROM users; DROP TABLE users",
			"UPDATE users SET name='x'; DELETE FROM users",
			"SELECT ';' ; DELETE FROM users",
		} {
			_, err := RunQuery(ctx, db, d, sqlText, readOnly, 5*time.Second)
			if err == nil {
				t.Errorf("readOnly=%v accepted batch %q", readOnly, sqlText)
				continue
			}
			if ae, ok := err.(*model.AppError); !ok || ae.Code != "multi_statement" {
				t.Errorf("readOnly=%v batch %q error = %v, want multi_statement", readOnly, sqlText, err)
			}
		}
	}
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM users").Scan(&n); err != nil || n != 5 {
		t.Fatalf("users after rejected batches = %d err=%v, want 5", n, err)
	}
	// Semicolons inside literals/identifiers are not boundaries, and
	// a trailing semicolon is still one statement.
	for _, sqlText := range []string{
		"SELECT ';' AS s",
		"SELECT * FROM users;",
		"SELECT * FROM users -- ; DELETE FROM users\n",
	} {
		if _, err := RunQuery(ctx, db, d, sqlText, true, 5*time.Second); err != nil {
			t.Errorf("single statement %q rejected: %v", sqlText, err)
		}
	}
	// DDL bodies may contain semicolons (CREATE TRIGGER) on writable
	// profiles; read-only still rejects them as DDL.
	trigger := `CREATE TRIGGER trg AFTER INSERT ON users BEGIN
		UPDATE users SET phone = phone WHERE id = NEW.id;
		SELECT 1;
	END`
	if _, err := RunQuery(ctx, db, d, trigger, false, 5*time.Second); err != nil {
		t.Errorf("CREATE TRIGGER with body rejected: %v", err)
	}
	if _, err := RunQuery(ctx, db, d, trigger, true, 5*time.Second); err == nil {
		t.Error("read-only accepted CREATE TRIGGER")
	}
}

// Read-only bypass attempts against a live SQLite database: every
// one must be refused before execution and leave data untouched.
func TestRunQueryReadOnlyBypassAttempts(t *testing.T) {
	db, d, _ := fixture(t)
	defer db.Close()
	ctx := context.Background()
	attempts := []string{
		"PRAGMA writable_schema=ON",
		"PRAGMA query_only=OFF",
		"EXPLAIN ANALYZE DELETE FROM users",
		"/* /* */ SELECT 1 */ DELETE FROM users",
		"WITH d AS (DELETE FROM users RETURNING id) SELECT * FROM d",
		"SELECT * INTO stolen FROM users",
		"ATTACH DATABASE 'evil.db' AS evil",
		"REPLACE INTO users VALUES (1,'x',NULL,0,NULL,NULL)",
		"(DELETE FROM users)",
		"-- harmless\nDELETE FROM users",
		"EXEC do_evil",
		"BEGIN",
	}
	for _, sqlText := range attempts {
		if _, err := RunQuery(ctx, db, d, sqlText, true, 5*time.Second); err == nil {
			t.Errorf("read-only accepted bypass attempt %q", sqlText)
		}
	}
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM users").Scan(&n); err != nil || n != 5 {
		t.Fatalf("users after bypass attempts = %d err=%v, want 5", n, err)
	}
}

// Structured grid queries: unknown/injection-shaped identifiers are
// rejected by the whitelist, and filter/search values are always
// bound parameters, never spliced into the SQL text.
func TestBuildPageQueryInjectionRejected(t *testing.T) {
	_, d, detail := fixture(t)
	bad := []model.PageRequest{
		{Table: "users", SortColumn: `name"; DROP TABLE users; --`},
		{Table: "users", Filters: []model.Filter{{Column: "name OR 1=1", Operator: "eq", Value: "x"}}},
		{Table: "users", Filters: []model.Filter{{Column: "name", Operator: "eq; DROP TABLE users", Value: "x"}}},
	}
	for _, req := range bad {
		if _, _, err := BuildPageQuery(d, detail, req); err == nil {
			t.Errorf("injection-shaped request accepted: %+v", req)
		}
	}
	evil := `x'; DROP TABLE users; --`
	sqlText, args, err := BuildPageQuery(d, detail, model.PageRequest{
		Table:   "users",
		Filters: []model.Filter{{Column: "name", Operator: "eq", Value: evil}},
		Search:  evil,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sqlText, "DROP") || strings.Contains(sqlText, evil) {
		t.Fatalf("value spliced into SQL: %s", sqlText)
	}
	found := false
	for _, a := range args {
		if a == evil {
			found = true
		}
	}
	if !found {
		t.Fatalf("filter value not bound as parameter: %v", args)
	}
	// Every dialect quotes the whitelisted identifiers it emits.
	for _, dialect := range []drivers.Dialect{
		drivers.SQLite{}, drivers.Postgres{}, drivers.MySQL{}, drivers.SQLServer{},
	} {
		sqlText, _, err := BuildPageQuery(dialect, detail, model.PageRequest{Table: "users"})
		if err != nil {
			t.Fatalf("%s: %v", dialect.Name(), err)
		}
		if !strings.Contains(sqlText, dialect.QuoteIdent("users")) {
			t.Errorf("%s grid SQL missing quoted table: %s", dialect.Name(), sqlText)
		}
	}
}

// Splitter: escaped closers inside quoted identifiers/strings must
// not create (or hide) statement boundaries.
func TestSplitStatementsEscapedClosers(t *testing.T) {
	cases := []struct {
		dialect string
		sql     string
		want    int
	}{
		{"sqlserver", "SELECT [a]];b] FROM t; DELETE FROM t", 2},
		{"sqlserver", "SELECT [a]];b] FROM t", 1},
		{"postgres", "SELECT $$a; DELETE FROM t$$; SELECT 2", 2},
		{"postgres", "SELECT $x$a;$x$ FROM t", 1},
		{"mysql", `SELECT 'a\'; DELETE FROM t'; SELECT 2`, 2},
		{"mysql", "# comment ; DELETE\nSELECT 1", 1},
		{"sqlite", "SELECT 'a'';b'; SELECT 2", 2},
		{"postgres", "SELECT E'a\\';b'; SELECT 2", 2},
	}
	for _, tc := range cases {
		got := SplitStatements(tc.dialect, tc.sql)
		if len(got) != tc.want {
			t.Errorf("SplitStatements(%s, %q) = %d statements %v, want %d",
				tc.dialect, tc.sql, len(got), got, tc.want)
		}
	}
}
