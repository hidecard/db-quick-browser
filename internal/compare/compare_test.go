package compare

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/schema"

	_ "modernc.org/sqlite"
)

func fixture(t *testing.T, ddl ...string) *schema.Service {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	for _, stmt := range ddl {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("ddl %q: %v", stmt, err)
		}
	}
	return schema.New(drivers.SQLite{}, db)
}

func TestERD(t *testing.T) {
	svc := fixture(t,
		`CREATE TABLE authors (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`,
		`CREATE TABLE books (id INTEGER PRIMARY KEY, author_id INTEGER REFERENCES authors(id), title TEXT)`,
		`CREATE VIEW book_titles AS SELECT title FROM books`,
	)
	data, err := ERD(context.Background(), svc)
	if err != nil {
		t.Fatal(err)
	}
	if data.TotalTables != 3 || data.Truncated || len(data.Tables) != 3 {
		t.Fatalf("erd = %+v", data)
	}
	byName := map[string]int{}
	for i, table := range data.Tables {
		byName[table.Name] = i
		if table.Columns == nil || table.ForeignKeys == nil {
			t.Fatalf("nil slices for %s", table.Name)
		}
	}
	books := data.Tables[byName["books"]]
	if len(books.ForeignKeys) != 1 || books.ForeignKeys[0].ToTable != "authors" ||
		books.ForeignKeys[0].FromColumn != "author_id" {
		t.Fatalf("books FKs = %+v", books.ForeignKeys)
	}
	if data.Tables[byName["book_titles"]].Type != "view" {
		t.Fatalf("view type = %+v", data.Tables[byName["book_titles"]])
	}
}

var sourceDDL = []string{
	`CREATE TABLE authors (id INTEGER PRIMARY KEY, name TEXT NOT NULL, email TEXT)`,
	`CREATE INDEX idx_authors_email ON authors(email)`,
	`CREATE TABLE books (id INTEGER PRIMARY KEY, author_id INTEGER REFERENCES authors(id), title TEXT, price REAL)`,
	`CREATE TABLE only_source (id INTEGER PRIMARY KEY)`,
}

var targetDDL = []string{
	`CREATE TABLE authors (id INTEGER PRIMARY KEY, name TEXT, legacy TEXT)`,
	`CREATE TABLE books (id INTEGER PRIMARY KEY, author_id INTEGER, title TEXT, price TEXT)`,
	`CREATE TABLE only_target (id INTEGER PRIMARY KEY)`,
}

func TestCompareDirectionAndDiff(t *testing.T) {
	source := fixture(t, sourceDDL...)
	target := fixture(t, targetDDL...)
	diff, err := Compare(context.Background(), source, target, drivers.SQLite{})
	if err != nil {
		t.Fatal(err)
	}
	// A -> B: added = in A missing from B; removed = in B not A.
	if len(diff.TablesAdded) != 1 || diff.TablesAdded[0] != "only_source" {
		t.Fatalf("added = %v", diff.TablesAdded)
	}
	if len(diff.TablesRemoved) != 1 || diff.TablesRemoved[0] != "only_target" {
		t.Fatalf("removed = %v", diff.TablesRemoved)
	}
	if diff.SourceTables != 3 || diff.TargetTables != 3 {
		t.Fatalf("counts = %d/%d", diff.SourceTables, diff.TargetTables)
	}
	changed := map[string]int{}
	for i, td := range diff.TablesChanged {
		changed[td.Name] = i
	}
	authors := diff.TablesChanged[changed["authors"]]
	if len(authors.ColumnsAdded) != 1 || authors.ColumnsAdded[0].Name != "email" {
		t.Fatalf("authors columnsAdded = %+v", authors.ColumnsAdded)
	}
	if len(authors.ColumnsRemoved) != 1 || authors.ColumnsRemoved[0].Name != "legacy" {
		t.Fatalf("authors columnsRemoved = %+v", authors.ColumnsRemoved)
	}
	// name: NOT NULL in source, nullable in target.
	if len(authors.ColumnsChanged) != 1 || authors.ColumnsChanged[0].Name != "name" ||
		!authors.ColumnsChanged[0].SourceNotNull || authors.ColumnsChanged[0].TargetNotNull {
		t.Fatalf("authors columnsChanged = %+v", authors.ColumnsChanged)
	}
	if len(authors.IndexesAdded) != 1 || authors.IndexesAdded[0].Name != "idx_authors_email" {
		t.Fatalf("authors indexesAdded = %+v", authors.IndexesAdded)
	}
	books := diff.TablesChanged[changed["books"]]
	if len(books.ForeignKeysAdded) != 1 || books.ForeignKeysAdded[0].ToTable != "authors" {
		t.Fatalf("books FKsAdded = %+v", books.ForeignKeysAdded)
	}
	// price REAL vs TEXT is a type change.
	foundPrice := false
	for _, change := range books.ColumnsChanged {
		if change.Name == "price" {
			foundPrice = true
		}
	}
	if !foundPrice {
		t.Fatalf("books columnsChanged = %+v, want price", books.ColumnsChanged)
	}

	sqlText := diff.MigrationSQL
	for _, want := range []string{
		"PREVIEW", "never executed",
		`CREATE TABLE "only_source"`,
		`ALTER TABLE "authors" ADD COLUMN "email" TEXT;`,
		`CREATE INDEX "idx_authors_email" ON "authors" ("email");`,
		"-- Column authors.legacy exists in target but not source",
		"-- Table only_target exists in target but not source",
		"SQLite cannot add foreign keys",
	} {
		if !strings.Contains(sqlText, want) {
			t.Errorf("migration SQL missing %q\n---\n%s", want, sqlText)
		}
	}
	// Destructive statements must only appear inside comments.
	for _, line := range strings.Split(sqlText, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "DROP ") {
			t.Errorf("runnable DROP generated: %q", line)
		}
	}
}

func TestCompareReverseDirection(t *testing.T) {
	source := fixture(t, sourceDDL...)
	target := fixture(t, targetDDL...)
	diff, err := Compare(context.Background(), target, source, drivers.SQLite{})
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.TablesAdded) != 1 || diff.TablesAdded[0] != "only_target" ||
		len(diff.TablesRemoved) != 1 || diff.TablesRemoved[0] != "only_source" {
		t.Fatalf("reverse added=%v removed=%v", diff.TablesAdded, diff.TablesRemoved)
	}
	if !strings.Contains(diff.MigrationSQL, `CREATE TABLE "only_target"`) {
		t.Fatalf("reverse migration:\n%s", diff.MigrationSQL)
	}
}

func TestCompareIdenticalSchemas(t *testing.T) {
	a := fixture(t, sourceDDL...)
	b := fixture(t, sourceDDL...)
	diff, err := Compare(context.Background(), a, b, drivers.SQLite{})
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.TablesAdded) != 0 || len(diff.TablesRemoved) != 0 || len(diff.TablesChanged) != 0 {
		t.Fatalf("identical diff = %+v", diff)
	}
	if !strings.Contains(diff.MigrationSQL, "No differences") {
		t.Fatalf("migration = %s", diff.MigrationSQL)
	}
}

func TestNormalizeType(t *testing.T) {
	cases := map[string]string{
		"INTEGER":                     "int",
		"int(11)":                     "int",
		"character varying(255)":      "varchar(255)",
		"DOUBLE PRECISION":            "double",
		"boolean":                     "bool",
		"timestamp without time zone": "timestamp",
	}
	for in, want := range cases {
		if got := normalizeType(in); got != want {
			t.Errorf("normalizeType(%q) = %q, want %q", in, got, want)
		}
	}
	if normalizeType("varchar(100)") == normalizeType("varchar(255)") {
		t.Error("varchar lengths must stay distinct")
	}
}
