package teststudio

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/fakedata"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/schema"

	_ "modernc.org/sqlite"
)

func openDB(t *testing.T) (*sql.DB, drivers.Dialect) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	d, err := drivers.For(model.Profile{Driver: "sqlite"})
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`CREATE TABLE authors (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`,
		`CREATE TABLE books (id INTEGER PRIMARY KEY, title TEXT, author_id INTEGER REFERENCES authors(id))`,
		`INSERT INTO authors VALUES (1,'Aung'),(2,'Thiri')`,
		`INSERT INTO books VALUES (1,'Go',1),(2,'Orphan',99),(3,NULL,2),(4,'Go',1)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	return db, d
}

func TestRunSuiteCountsAndKinds(t *testing.T) {
	db, d := openDB(t)
	suite := model.TestSuite{Name: "quality", Tests: []model.TestCase{
		{Name: "authors schema", Kind: "schema", Enabled: true, Table: "authors", Columns: []string{"id:INT", "name"}},
		{Name: "missing column", Kind: "schema", Enabled: true, Table: "authors", Columns: []string{"email"}},
		{Name: "books FK", Kind: "constraint", Enabled: true, Table: "books"},
		{Name: "duplicate titles", Kind: "duplicates", Enabled: true, Table: "books", Columns: []string{"title"}},
		{Name: "title nulls", Kind: "nulls", Enabled: true, Table: "books", Columns: []string{"title"}},
		{Name: "authors integrity", Kind: "integrity", Enabled: true, Table: "authors", MinRows: 1, MaxRows: 10},
		{Name: "count assertion", Kind: "sql", Enabled: true, SQL: "SELECT COUNT(*) = 2 FROM authors", Expect: "truthy"},
		{Name: "disabled", Kind: "sql", Enabled: false, SQL: "SELECT 1"},
		{Name: "migration up/down", Kind: "migration", Enabled: true,
			SQL: "CREATE TABLE t (id INTEGER PRIMARY KEY);", DownSQL: "DROP TABLE t;"},
	}}
	report := RunSuite(context.Background(), suite, db, d, "local")
	if report.Passed != 4 || report.Failed != 4 || report.Skipped != 1 || report.Errors != 0 {
		t.Fatalf("counts pass=%d fail=%d skip=%d err=%d results=%+v",
			report.Passed, report.Failed, report.Skipped, report.Errors, report.Results)
	}
	for _, r := range report.Results {
		if r.Detail == "" {
			t.Fatalf("result %s has no detail", r.Name)
		}
	}
	htmlReport := ReportHTML(report)
	if !strings.Contains(htmlReport, "quality") || !strings.Contains(htmlReport, "FAIL") {
		t.Fatal("HTML report missing suite/status")
	}
	jsonReport, err := ReportJSON(report)
	if err != nil || !strings.Contains(jsonReport, `"passed": 4`) {
		t.Fatalf("JSON report = %s err=%v", jsonReport, err)
	}
}

func TestSQLAssertionReadOnlyRefusal(t *testing.T) {
	db, d := openDB(t)
	for _, sqlText := range []string{
		"DELETE FROM authors",
		"UPDATE authors SET name='x'",
		"INSERT INTO authors VALUES (3,'x')",
		"DROP TABLE authors",
		"SELECT 1; DELETE FROM authors",
		"WITH x AS (DELETE FROM authors RETURNING id) SELECT * FROM x",
		"SELECT * INTO backup FROM authors",
	} {
		if err := AssertReadOnly(d, sqlText); err == nil {
			t.Errorf("assertion %q must be refused", sqlText)
		}
	}
	suite := model.TestSuite{Name: "guard", Tests: []model.TestCase{
		{Name: "evil", Kind: "sql", Enabled: true, SQL: "DELETE FROM authors"},
	}}
	report := RunSuite(context.Background(), suite, db, d, "local")
	if report.Errors != 1 {
		t.Fatalf("refused assertion should report error: %+v", report)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM authors`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("authors rows = %d err=%v (assertion must never execute)", n, err)
	}
}

func TestMigrationTestScratchOnly(t *testing.T) {
	db, d := openDB(t)
	suite := model.TestSuite{Name: "mig", Tests: []model.TestCase{
		{Name: "bad down", Kind: "migration", Enabled: true,
			SQL: "CREATE TABLE x (id INTEGER);", DownSQL: "CREATE TABLE y (id INTEGER);"},
		{Name: "bad up", Kind: "migration", Enabled: true, SQL: "CREATE TABLEx broken;"},
	}}
	report := RunSuite(context.Background(), suite, db, d, "local")
	if report.Failed != 2 {
		t.Fatalf("migration failures = %+v", report.Results)
	}
	// Connected DB untouched by scratch migration tests.
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name IN ('x','y')`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("scratch tables leaked into connected DB: %d %v", n, err)
	}
}

func TestSeedDeterminismAndMyanmarNames(t *testing.T) {
	db, d := openDB(t)
	if _, err := db.Exec(`CREATE TABLE people (id INTEGER PRIMARY KEY, name TEXT, email TEXT)`); err != nil {
		t.Fatal(err)
	}
	svc := schema.New(d, db)
	detail, err := svc.Describe(context.Background(), "people")
	if err != nil {
		t.Fatal(err)
	}
	req := model.FakeRequest{Table: "people", Count: 5, Seed: 42}
	first, err := fakedata.Preview(context.Background(), db, d, detail, req)
	if err != nil {
		t.Fatal(err)
	}
	second, err := fakedata.Preview(context.Background(), db, d, detail, req)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Rows) != 5 {
		t.Fatalf("preview rows = %d", len(first.Rows))
	}
	for i := range first.Rows {
		for j := range first.Rows[i] {
			if first.Rows[i][j] != second.Rows[i][j] {
				t.Fatalf("seed not deterministic at %d,%d: %q vs %q", i, j, first.Rows[i][j], second.Rows[i][j])
			}
		}
	}
	// Different seed produces different data (name or email differs).
	req.Seed = 43
	other, err := fakedata.Preview(context.Background(), db, d, detail, req)
	if err != nil {
		t.Fatal(err)
	}
	same := true
	for i := range first.Rows {
		for j := range first.Rows[i] {
			if first.Rows[i][j] != other.Rows[i][j] {
				same = false
			}
		}
	}
	if same {
		t.Fatal("different seeds produced identical rows")
	}
	// Insert path (confirm-gated at the app layer) + read-only refusal.
	if _, err := fakedata.Generate(context.Background(), db, d, detail, req, true, nil); err == nil {
		t.Fatal("read-only seed insert must be refused")
	}
	result, err := fakedata.Generate(context.Background(), db, d, detail, req, false, nil)
	if err != nil || result.Inserted != 5 {
		t.Fatalf("seed insert = %+v err=%v", result, err)
	}
}

func TestSuiteJSONRoundTripAndLegacyShape(t *testing.T) {
	suite, err := ParseJSON(`{"name":"s","tests":[{"name":"a","kind":"sql","enabled":true,"sql":"SELECT 1","expect":"truthy"}]}`)
	if err != nil || suite.Tests[0].Kind != "sql" {
		t.Fatalf("suite = %+v err=%v", suite, err)
	}
	legacy, err := ParseJSON(`{"tests":[{"name":"old","sql":"SELECT 1","expect":"no-error"}]}`)
	if err != nil || legacy.Tests[0].Kind != "sql" || !legacy.Tests[0].Enabled {
		t.Fatalf("legacy suite = %+v err=%v", legacy, err)
	}
	if err := ValidateSuite(model.TestSuite{Name: "x", Tests: []model.TestCase{{Name: "t", Kind: "nope"}}}); err == nil {
		t.Fatal("unknown kind must fail validation")
	}
}
