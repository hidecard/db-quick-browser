package csvimport

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"

	_ "modernc.org/sqlite"
)

func writeCSV(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data.csv")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func openSQLite(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	return db
}

func countRows(t *testing.T, db *sql.DB, table string) int64 {
	t.Helper()
	var n int64
	if err := db.QueryRow(`SELECT COUNT(*) FROM "` + table + `"`).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

const peopleCSV = "id,name,score,active,joined\n" +
	"1,Aye Chan,9.5,true,2024-01-02\n" +
	"2,Bo Bo,7,false,2024-02-03\n" +
	"3,,8.25,true,\n"

func TestPreviewInferenceAndHeaderGuess(t *testing.T) {
	preview, err := Preview(writeCSV(t, peopleCSV))
	if err != nil {
		t.Fatal(err)
	}
	if !preview.HasHeader || preview.TotalRows != 3 {
		t.Fatalf("preview = %+v", preview)
	}
	wantHeaders := []string{"id", "name", "score", "active", "joined"}
	wantTypes := []string{"int", "text", "float", "bool", "date"}
	for i := range wantHeaders {
		if preview.Headers[i] != wantHeaders[i] || preview.InferredTypes[i] != wantTypes[i] {
			t.Fatalf("col %d = %s/%s, want %s/%s",
				i, preview.Headers[i], preview.InferredTypes[i], wantHeaders[i], wantTypes[i])
		}
	}
	if len(preview.Rows) != 3 || preview.Rows[0][1] != "Aye Chan" {
		t.Fatalf("rows = %v", preview.Rows)
	}

	// No header: numeric first row.
	preview, err = Preview(writeCSV(t, "1,2.5\n3,4\n"))
	if err != nil {
		t.Fatal(err)
	}
	if preview.HasHeader || preview.TotalRows != 2 ||
		preview.Headers[0] != "column1" || preview.InferredTypes[1] != "float" {
		t.Fatalf("no-header preview = %+v", preview)
	}

	// BOM + semicolon delimiter (European Excel).
	preview, err = Preview(writeCSV(t, "\ufeffid;name\n1;Aye\n"))
	if err != nil {
		t.Fatal(err)
	}
	if preview.Headers[0] != "id" || preview.TotalRows != 1 || preview.Rows[0][1] != "Aye" {
		t.Fatalf("bom/semicolon preview = %+v", preview)
	}

	if _, err := Preview(writeCSV(t, "")); err == nil {
		t.Fatal("empty file accepted")
	}
	if _, err := Preview(filepath.Join(t.TempDir(), "missing.csv")); err == nil {
		t.Fatal("missing file accepted")
	}
}

func TestImportCreateTable(t *testing.T) {
	db := openSQLite(t)
	path := writeCSV(t, peopleCSV)
	result, err := Import(context.Background(), db, drivers.SQLite{}, model.CSVImportRequest{
		FilePath: path, Table: "people", CreateTable: true, HasHeader: true,
		ConflictMode: "abort", EmptyAsNull: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.RowsInserted != 3 || result.RowsSkipped != 0 || len(result.Errors) != 0 {
		t.Fatalf("result = %+v", result)
	}
	var name sql.NullString
	var score float64
	var active int64
	var joined sql.NullString
	err = db.QueryRow(`SELECT name, score, active, joined FROM people WHERE id = 3`).
		Scan(&name, &score, &active, &joined)
	if err != nil {
		t.Fatal(err)
	}
	if name.Valid || joined.Valid || score != 8.25 || active != 1 {
		t.Fatalf("row3 name=%v score=%v active=%v joined=%v", name, score, active, joined)
	}
	// Column types were created from inference.
	cols, err := drivers.SQLite{}.ListColumns(context.Background(), db, "people")
	if err != nil {
		t.Fatal(err)
	}
	if cols[0].Type != "INTEGER" || cols[2].Type != "REAL" {
		t.Fatalf("created columns = %+v", cols)
	}
	// Creating again over the same table is a clear error.
	_, err = Import(context.Background(), db, drivers.SQLite{}, model.CSVImportRequest{
		FilePath: path, Table: "people", CreateTable: true, HasHeader: true,
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("recreate err = %v", err)
	}
}

func TestImportMappingToExistingTable(t *testing.T) {
	db := openSQLite(t)
	if _, err := db.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, full_name TEXT, note TEXT DEFAULT 'hi')`); err != nil {
		t.Fatal(err)
	}
	path := writeCSV(t, "user_id,display,ignored\n10,Aye,x\n11,Bo,y\n")
	result, err := Import(context.Background(), db, drivers.SQLite{}, model.CSVImportRequest{
		FilePath: path, Table: "users", HasHeader: true, ConflictMode: "abort",
		Mapping: []model.CSVColumnMapping{
			{Source: "user_id", Target: "id", Type: "int"},
			{Source: "display", Target: "full_name", Type: "text"},
			{Source: "ignored", Target: "", Type: "text"},
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.RowsInserted != 2 {
		t.Fatalf("result = %+v", result)
	}
	var note string
	if err := db.QueryRow(`SELECT note FROM users WHERE id = 10`).Scan(&note); err != nil || note != "hi" {
		t.Fatalf("unmapped column default = %q err=%v", note, err)
	}
	// Unknown target column / source column are clear errors.
	_, err = Import(context.Background(), db, drivers.SQLite{}, model.CSVImportRequest{
		FilePath: path, Table: "users", HasHeader: true,
		Mapping: []model.CSVColumnMapping{{Source: "user_id", Target: "nope", Type: "int"}},
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("unknown target err = %v", err)
	}
	_, err = Import(context.Background(), db, drivers.SQLite{}, model.CSVImportRequest{
		FilePath: path, Table: "missing_table", HasHeader: true,
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("missing table err = %v", err)
	}
}

func TestImportSkipVsAbortDuplicates(t *testing.T) {
	csvText := "id,name\n1,Aye\n1,Duplicate\n2,Bo\n"
	setup := func(t *testing.T) *sql.DB {
		db := openSQLite(t)
		if _, err := db.Exec(`CREATE TABLE t (id INTEGER PRIMARY KEY, name TEXT)`); err != nil {
			t.Fatal(err)
		}
		return db
	}

	// Skip: duplicate row skipped+reported, others commit.
	db := setup(t)
	result, err := Import(context.Background(), db, drivers.SQLite{}, model.CSVImportRequest{
		FilePath: writeCSV(t, csvText), Table: "t", HasHeader: true, ConflictMode: "skip",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.RowsInserted != 2 || result.RowsSkipped != 1 || len(result.Errors) != 1 {
		t.Fatalf("skip result = %+v", result)
	}
	if result.Errors[0].Row != 3 || !strings.Contains(result.Errors[0].Message, "duplicate") {
		t.Fatalf("skip error = %+v", result.Errors[0])
	}
	if n := countRows(t, db, "t"); n != 2 {
		t.Fatalf("rows after skip = %d, want 2", n)
	}

	// Abort: whole import rolls back, result reports 0 inserted.
	db = setup(t)
	result, err = Import(context.Background(), db, drivers.SQLite{}, model.CSVImportRequest{
		FilePath: writeCSV(t, csvText), Table: "t", HasHeader: true, ConflictMode: "abort",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.RowsInserted != 0 || len(result.Errors) != 1 || result.Errors[0].Row != 3 {
		t.Fatalf("abort result = %+v", result)
	}
	if n := countRows(t, db, "t"); n != 0 {
		t.Fatalf("rows after abort = %d, want 0 (rollback)", n)
	}
}

func TestImportConversionErrorsAndEmptyAsNull(t *testing.T) {
	db := openSQLite(t)
	if _, err := db.Exec(`CREATE TABLE t (id INTEGER, label TEXT)`); err != nil {
		t.Fatal(err)
	}
	path := writeCSV(t, "id,label\nnotanint,x\n5,\n")
	result, err := Import(context.Background(), db, drivers.SQLite{}, model.CSVImportRequest{
		FilePath: path, Table: "t", HasHeader: true, ConflictMode: "skip",
		EmptyAsNull: false,
		Mapping: []model.CSVColumnMapping{
			{Source: "id", Target: "id", Type: "int"},
			{Source: "label", Target: "label", Type: "text"},
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.RowsInserted != 1 || result.RowsSkipped != 1 ||
		!strings.Contains(result.Errors[0].Message, "not an integer") {
		t.Fatalf("result = %+v", result)
	}
	var label sql.NullString
	if err := db.QueryRow(`SELECT label FROM t WHERE id = 5`).Scan(&label); err != nil {
		t.Fatal(err)
	}
	if !label.Valid || label.String != "" {
		t.Fatalf("empty text with EmptyAsNull=false = %v, want empty string", label)
	}
}

func TestImportCancelRollsBack(t *testing.T) {
	db := openSQLite(t)
	var sb strings.Builder
	sb.WriteString("id\n")
	for i := 0; i < 2000; i++ {
		sb.WriteString(strings.Repeat("7", 1) + "\n")
	}
	// Distinct ids not needed (no PK); cancel from the progress hook.
	ctx, cancel := context.WithCancel(context.Background())
	progress := func(rows int64) { cancel() }
	_, err := Import(ctx, db, drivers.SQLite{}, model.CSVImportRequest{
		FilePath: writeCSV(t, sb.String()), Table: "big", CreateTable: true,
		HasHeader: true, ConflictMode: "abort",
	}, progress)
	if err == nil {
		t.Fatal("cancelled import returned nil error")
	}
	// Transaction rolled back: the created table must not exist.
	tables, err := drivers.SQLite{}.ListTables(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range tables {
		if table.Name == "big" {
			t.Fatal("cancelled import left the table behind")
		}
	}
}

func TestImportNoHeaderOverride(t *testing.T) {
	db := openSQLite(t)
	// Preview would guess no header; user forces header=true so the
	// first data row is treated as names — and vice versa. Here the
	// file HAS a header but mapping uses generated names with
	// HasHeader=false, so the header row itself imports as data and
	// fails int conversion in skip mode.
	path := writeCSV(t, "id,name\n1,Aye\n")
	result, err := Import(context.Background(), db, drivers.SQLite{}, model.CSVImportRequest{
		FilePath: path, Table: "t", CreateTable: true, HasHeader: false,
		ConflictMode: "skip",
		Mapping: []model.CSVColumnMapping{
			{Source: "column1", Target: "id", Type: "int"},
			{Source: "column2", Target: "name", Type: "text"},
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.RowsInserted != 1 || result.RowsSkipped != 1 {
		t.Fatalf("result = %+v", result)
	}
}
