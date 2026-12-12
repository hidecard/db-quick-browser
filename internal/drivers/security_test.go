package drivers

import (
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
)

// Security regression tests (hardening Group A): identifier quoting
// must neutralise injection-shaped names in every dialect, and the
// classifier must not let a mutation masquerade as a SELECT.

func TestQuoteIdentInjectionAllDialects(t *testing.T) {
	cases := []struct {
		dialect Dialect
		in      string
		want    string
	}{
		{SQLite{}, `users"; DROP TABLE users; --`, `"users""; DROP TABLE users; --"`},
		{Postgres{}, `a"b`, `"a""b"`},
		{MySQL{}, "a`b`; DROP TABLE users; --", "`a``b``; DROP TABLE users; --`"},
		{SQLServer{}, `a]b]; DROP TABLE users; --`, `[a]]b]]; DROP TABLE users; --]`},
		{SQLite{}, "", `""`},
		{MySQL{}, "", "``"},
		{SQLServer{}, "", `[]`},
	}
	for _, tc := range cases {
		if got := tc.dialect.QuoteIdent(tc.in); got != tc.want {
			t.Errorf("%s QuoteIdent(%q) = %q, want %q",
				tc.dialect.Name(), tc.in, got, tc.want)
		}
	}
}

func TestClassifyBypassAttempts(t *testing.T) {
	cases := map[string]StmtKind{
		// Nested block comments (PG/T-SQL): the SELECT is inside the
		// outer comment, the DELETE is the real statement.
		"/* /* */ SELECT 1 */ DELETE FROM users":                 KindDelete,
		"/* outer /* inner */ still comment */ UPDATE t SET x=1": KindUpdate,
		// Comment / paren / BOM / hash-comment prefixes.
		"-- note\nDELETE FROM users":        KindDelete,
		"# note\nDELETE FROM users":         KindDelete,
		"(DELETE FROM users)":               KindDelete,
		"((INSERT INTO t VALUES (1)))":      KindInsert,
		"\ufeffDELETE FROM users":           KindDelete,
		"/*c*/ /*d*/ DROP TABLE users":      KindDDL,
		"/*!50000 DELETE FROM users */":     KindOther, // MySQL conditional comment: never a SELECT
		"/* unterminated DELETE FROM users": KindOther,
		// PRAGMA writers must not pass as reads.
		"PRAGMA writable_schema=ON":     KindDDL,
		"PRAGMA journal_mode=DELETE":    KindDDL,
		"PRAGMA query_only=OFF":         KindDDL,
		"PRAGMA foreign_keys(ON)":       KindDDL,
		"PRAGMA optimize":               KindDDL, // writes even with no argument
		"PRAGMA wal_checkpoint":         KindDDL,
		"PRAGMA foreign_keys":           KindSelect,
		"PRAGMA table_info(users)":      KindSelect,
		"PRAGMA main.table_info(users)": KindSelect,
		"PRAGMA integrity_check":        KindSelect,
		// EXPLAIN ANALYZE executes.
		"EXPLAIN ANALYZE DELETE FROM users":           KindDelete,
		"EXPLAIN (ANALYZE, BUFFERS) UPDATE t SET x=1": KindUpdate,
		"EXPLAIN ANALYZE SELECT * FROM users":         KindSelect,
		"EXPLAIN DELETE FROM users":                   KindSelect, // plain EXPLAIN does not execute
		// CTE-wrapped mutations, incl. MERGE and data-modifying CTEs.
		"WITH a AS (SELECT 1) MERGE INTO t USING a ON 1=1 WHEN MATCHED THEN UPDATE SET x=1": KindUpdate,
		"WITH d AS (DELETE FROM t RETURNING id) SELECT * FROM d":                            KindDelete,
		"WITH a AS (SELECT 'delete') SELECT * FROM a":                                       KindSelect,
		"WITH a AS (SELECT $$update$$) SELECT * FROM a":                                     KindSelect,
		// SELECT ... INTO variants; words inside literals/idents are not keywords.
		"SELECT * INTO new_t FROM users":            KindDDL,
		"SELECT * INTO OUTFILE '/tmp/x' FROM users": KindDDL,
		"SELECT \"into\" FROM users":                KindSelect,
		"SELECT [into] FROM users":                  KindSelect,
		"SELECT 'into' FROM users":                  KindSelect,
		"SELECT $$into$$ FROM users":                KindSelect,
		"SELECT E'\\'; DELETE' FROM users":          KindSelect,
		// Session / procedure / attach escapes.
		"ATTACH DATABASE 'x.db' AS x": KindDDL,
		"DETACH DATABASE x":           KindDDL,
		"EXEC dbo.DoThing":            KindOther,
		"EXECUTE sp_who":              KindOther,
		"SAVEPOINT s1":                KindOther,
		"ROLLBACK":                    KindOther,
		"MERGE INTO t USING s ON 1=1 WHEN MATCHED THEN DELETE": KindUpdate,
	}
	for sqlText, want := range cases {
		if got := Classify(sqlText); got != want {
			t.Errorf("Classify(%q) = %s, want %s", sqlText, got, want)
		}
		// SQL Server dialect must agree (it delegates, incl. MERGE/EXEC).
		if got := (SQLServer{}).Classify(sqlText); got != want {
			t.Errorf("SQLServer.Classify(%q) = %s, want %s", sqlText, got, want)
		}
	}
}

// SQL Server read-only honesty: there is no session read-only switch,
// so the DSN only adds best-effort ApplicationIntent=ReadOnly (and
// only with a database). The hard guarantee is a SELECT-only login —
// documented in README/user guides; this test pins the behaviour so
// nobody "fixes" it into a false claim.
func TestSQLServerReadOnlyIsBestEffortOnly(t *testing.T) {
	dsn, err := BuildSQLServerDSN(model.Profile{
		Host: "db.example.com", Database: "shop", Username: "app",
		ReadOnly: true,
	}, "s3cret")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(dsn, "ApplicationIntent=ReadOnly") {
		t.Errorf("read-only DSN missing ApplicationIntent: %s", dsn)
	}
	dsn, err = BuildSQLServerDSN(model.Profile{
		Host: "db.example.com", Username: "app", ReadOnly: true,
	}, "s3cret")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(dsn, "ApplicationIntent") {
		t.Errorf("ApplicationIntent without database breaks the driver: %s", dsn)
	}
}
