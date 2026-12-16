package csvimport

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/export"
	"dbquickbrowser/internal/model"
)

// Phase 7: transforms + duplicate removal in a real import, plan
// preview dry-run, and Parquet export -> import round trip.
func TestImportTransformsAndDedupe(t *testing.T) {
	db := openSQLite(t)
	path := writeCSV(t, "id,name,joined\n"+
		"1,  aye chan ,02/01/2024\n"+
		"2,bo bo,03/02/2024\n"+
		"2,bo bo,03/02/2024\n"+
		"3,N/A,\n")
	req := model.CSVImportRequest{
		FilePath: path, Table: "people", CreateTable: true,
		HasHeader: true, ConflictMode: "skip", EmptyAsNull: true,
		RemoveDuplicates: true, DuplicateColumns: []string{"id"},
		Mapping: []model.CSVColumnMapping{
			{Source: "id", Target: "id", Type: "int"},
			{Source: "name", Target: "name", Type: "text", Transform: "trim|null-if:N/A|title"},
			{Source: "joined", Target: "joined", Type: "date", Transform: "date:date"},
		},
	}
	plan, err := PreviewPlan(req, "sqlite")
	if err != nil {
		t.Fatal(err)
	}
	if plan.ValidRows != 3 || plan.DuplicatesRemoved != 1 || plan.ErrorCount != 0 {
		t.Fatalf("plan = %+v", plan)
	}
	if plan.Sample[0][1] != "Aye Chan" || plan.Sample[0][2] != "2024-01-02" {
		t.Fatalf("plan sample = %v", plan.Sample)
	}
	if !plan.SampleNulls[2][1] {
		t.Fatalf("N/A should preview as NULL: sample=%v nulls=%v", plan.Sample, plan.SampleNulls)
	}
	if n := countTables(t, db); n != 0 {
		t.Fatalf("plan preview wrote %d tables", n)
	}

	result, err := Import(context.Background(), db, drivers.SQLite{}, req, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.RowsInserted != 3 || result.DuplicatesRemoved != 1 {
		t.Fatalf("import = %+v", result)
	}
	var name, joined string
	if err := db.QueryRow(`SELECT name, joined FROM people WHERE id = 1`).
		Scan(&name, &joined); err != nil {
		t.Fatal(err)
	}
	if name != "Aye Chan" || joined != "2024-01-02" {
		t.Fatalf("row1 = %q %q", name, joined)
	}
	var nullName bool
	if err := db.QueryRow(`SELECT name IS NULL FROM people WHERE id = 3`).
		Scan(&nullName); err != nil || !nullName {
		t.Fatalf("row3 name null = %v err=%v", nullName, err)
	}
}

func countTables(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRow(
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPreviewPlanRowErrors(t *testing.T) {
	path := writeCSV(t, "id,score\n1,9.5\n2,not-a-number\n3,7\n")
	plan, err := PreviewPlan(model.CSVImportRequest{
		FilePath: path, Table: "t", CreateTable: true, HasHeader: true,
		ConflictMode: "abort",
		Mapping: []model.CSVColumnMapping{
			{Source: "id", Target: "id", Type: "int"},
			{Source: "score", Target: "score", Type: "float"},
		},
	}, "sqlite")
	if err != nil {
		t.Fatal(err)
	}
	if plan.ValidRows != 2 || plan.ErrorCount != 1 ||
		len(plan.Errors) != 1 || plan.Errors[0].Row != 3 {
		t.Fatalf("plan = %+v", plan)
	}
	if len(plan.Notes) == 0 {
		t.Fatal("abort mode with errors should carry the rollback note")
	}
}

func TestParquetExportImportRoundTrip(t *testing.T) {
	columns := []model.ColumnInfo{
		{Name: "id", Type: "INTEGER", PK: true},
		{Name: "name", Type: "TEXT"},
		{Name: "score", Type: "DOUBLE"},
		{Name: "active", Type: "BOOLEAN"},
		{Name: "balance", Type: "DECIMAL(10,2)"},
	}
	var buf bytes.Buffer
	stream, err := export.New(&buf, "parquet", drivers.SQLite{}, "people", columns)
	if err != nil {
		t.Fatal(err)
	}
	rows := [][]any{
		{int64(1), "Aye Chan", 9.5, true, "1500.50"},
		{int64(2), nil, 7.0, false, "-5.25"},
	}
	for _, row := range rows {
		if err := stream.WriteRow(row); err != nil {
			t.Fatal(err)
		}
	}
	if err := stream.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "people.parquet")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	preview, err := Preview(path)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Format != "parquet" || preview.TotalRows != 2 ||
		len(preview.Headers) != 5 || preview.Headers[0] != "id" ||
		preview.Headers[4] != "balance" {
		t.Fatalf("parquet preview = %+v", preview)
	}
	if preview.Rows[0][1] != "Aye Chan" || preview.Rows[0][4] != "1500.50" {
		t.Fatalf("parquet rows = %v", preview.Rows)
	}

	db := openSQLite(t)
	result, err := Import(context.Background(), db, drivers.SQLite{},
		model.CSVImportRequest{
			FilePath: path, Table: "people", CreateTable: true,
			HasHeader: true, ConflictMode: "abort", EmptyAsNull: true,
		}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.RowsInserted != 2 {
		t.Fatalf("parquet import = %+v", result)
	}
	var name string
	var score float64
	if err := db.QueryRow(`SELECT name, score FROM people WHERE id = 1`).
		Scan(&name, &score); err != nil || name != "Aye Chan" || score != 9.5 {
		t.Fatalf("row1 = %q %v err=%v", name, score, err)
	}
	var nullName bool
	if err := db.QueryRow(`SELECT name IS NULL FROM people WHERE id = 2`).
		Scan(&nullName); err != nil || !nullName {
		t.Fatalf("parquet NULL lost: %v err=%v", nullName, err)
	}
}
