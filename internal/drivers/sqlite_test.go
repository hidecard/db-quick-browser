package drivers

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"dbquickbrowser/internal/model"
)

// fixtureDB creates a small SQLite database in a temp dir.
func fixtureDB(t *testing.T, readOnly bool) (*sql.DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fixture.db")
	d := SQLite{}
	rw, err := d.Open(model.Profile{Path: path}, "")
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL,
			phone TEXT, balance DECIMAL(10,2) DEFAULT 0, avatar BLOB)`,
		`CREATE TABLE orders (id INTEGER PRIMARY KEY,
			user_id INTEGER NOT NULL REFERENCES users(id),
			total INTEGER NOT NULL, status TEXT DEFAULT 'pending')`,
		`CREATE INDEX idx_orders_user ON orders(user_id)`,
		`CREATE UNIQUE INDEX idx_users_phone ON users(phone)`,
		`CREATE VIEW user_names AS SELECT id, name FROM users`,
		`INSERT INTO users(id, name, phone, balance, avatar) VALUES
			(1, 'Arkar Yan', '09-777', 1500.50, x'01020304'),
			(2, 'Thiri', NULL, 0, NULL),
			(3, '', '', 99.99, NULL)`,
		`INSERT INTO orders(id, user_id, total, status) VALUES
			(10, 1, 45000, 'completed'), (11, 1, 12000, 'pending'), (12, 2, 8000, 'completed')`,
	}
	for _, s := range stmts {
		if _, err := rw.Exec(s); err != nil {
			t.Fatalf("fixture %q: %v", s, err)
		}
	}
	if !readOnly {
		return rw, path
	}
	rw.Close()
	ro, err := d.Open(model.Profile{Path: path, ReadOnly: true}, "")
	if err != nil {
		t.Fatal(err)
	}
	return ro, path
}

func TestQuoteIdent(t *testing.T) {
	d := SQLite{}
	if got := d.QuoteIdent(`we"ird`); got != `"we""ird"` {
		t.Fatalf("QuoteIdent = %s", got)
	}
	if got := d.Placeholder(3); got != "?" {
		t.Fatalf("Placeholder = %s", got)
	}
}

func TestClassify(t *testing.T) {
	cases := map[string]StmtKind{
		"SELECT * FROM users":                    KindSelect,
		"  -- comment\n select 1":                KindSelect,
		"/* x */ PRAGMA table_info(users)":       KindSelect,
		"WITH a AS (SELECT 1) SELECT * FROM a":   KindSelect,
		"WITH a AS (SELECT 1) DELETE FROM users": KindDelete,
		"INSERT INTO users VALUES (1)":           KindInsert,
		"REPLACE INTO users VALUES (1)":          KindInsert,
		"UPDATE users SET name='x'":              KindUpdate,
		"DELETE FROM users WHERE id=1":           KindDelete,
		"DROP TABLE users":                       KindDDL,
		"CREATE TABLE t (id INTEGER)":            KindDDL,
		"BEGIN":                                  KindOther,
		"":                                       KindOther,
	}
	for sqlText, want := range cases {
		if got := Classify(sqlText); got != want {
			t.Errorf("Classify(%q) = %s, want %s", sqlText, got, want)
		}
	}
	if !KindUpdate.IsMutation() || KindSelect.IsMutation() {
		t.Error("IsMutation wrong")
	}
}

func TestSQLiteIntrospection(t *testing.T) {
	db, _ := fixtureDB(t, false)
	defer db.Close()
	d := SQLite{}
	ctx := context.Background()

	tables, err := d.ListTables(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, tb := range tables {
		names[tb.Name] = tb.Type
	}
	if names["users"] != "table" || names["orders"] != "table" || names["user_names"] != "view" {
		t.Fatalf("tables = %+v", tables)
	}

	cols, err := d.ListColumns(ctx, db, "users")
	if err != nil {
		t.Fatal(err)
	}
	if len(cols) != 5 || !cols[0].PK || cols[0].Name != "id" {
		t.Fatalf("columns = %+v", cols)
	}
	if !cols[1].NotNull {
		t.Error("name should be NOT NULL")
	}
	if !cols[3].HasDefault {
		t.Error("balance should have a default")
	}

	indexes, err := d.ListIndexes(ctx, db, "orders")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, ix := range indexes {
		if ix.Name == "idx_orders_user" && len(ix.Columns) == 1 && ix.Columns[0] == "user_id" {
			found = true
		}
	}
	if !found {
		t.Fatalf("indexes = %+v", indexes)
	}

	fks, err := d.ListForeignKeys(ctx, db, "orders")
	if err != nil {
		t.Fatal(err)
	}
	if len(fks) != 1 || fks[0].FromColumn != "user_id" || fks[0].ToTable != "users" || fks[0].ToColumn != "id" {
		t.Fatalf("fks = %+v", fks)
	}

	version, err := d.ServerVersion(ctx, db)
	if err != nil || version == "" {
		t.Fatalf("version = %q err=%v", version, err)
	}
}

func TestSQLiteReadOnlyModeRejectsWrites(t *testing.T) {
	db, _ := fixtureDB(t, true)
	defer db.Close()
	if _, err := db.Exec(`UPDATE users SET name='x' WHERE id=1`); err == nil {
		t.Fatal("mode=ro connection accepted an UPDATE")
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n); err != nil || n != 3 {
		t.Fatalf("count = %d err=%v", n, err)
	}
}

func TestApplyReadOnlyQueryOnly(t *testing.T) {
	db, _ := fixtureDB(t, false)
	defer db.Close()
	d := SQLite{}
	if err := d.ApplyReadOnly(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM users WHERE id=1`); err == nil {
		t.Fatal("query_only connection accepted a DELETE")
	}
}
