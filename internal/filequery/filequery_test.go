package filequery

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/model"

	"github.com/parquet-go/parquet-go"
	_ "modernc.org/sqlite"
)

type sampleRow struct {
	ID     int64   `parquet:"id"`
	Name   string  `parquet:"name"`
	Score  float64 `parquet:"score"`
	Active bool    `parquet:"active"`
	Note   *string `parquet:"note,optional"`
}

func writeParquet(t *testing.T, path string, rows []sampleRow) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := parquet.NewGenericWriter[sampleRow](file)
	if _, err := writer.Write(rows); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func queryTemp(t *testing.T, result model.DataFileResult, query string) [][]any {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+result.TempDbPath+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	var out [][]any
	for rows.Next() {
		values := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		out = append(out, values)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestOpenParquetFile(t *testing.T) {
	dir := t.TempDir()
	note := "hello"
	path := filepath.Join(dir, "My Sales-2026.parquet")
	writeParquet(t, path, []sampleRow{
		{ID: 1, Name: "Aye", Score: 9.5, Active: true, Note: &note},
		{ID: 2, Name: "Bo", Score: 7.25, Active: false, Note: nil},
	})
	result, err := Open(context.Background(), path, filepath.Join(dir, "tmp"))
	if err != nil {
		t.Fatal(err)
	}
	if result.Format != "parquet" || result.Table != "my_sales_2026" ||
		result.RowCount != 2 || result.Truncated {
		t.Fatalf("result = %+v", result)
	}
	if !strings.Contains(result.Note, "DuckDB needs CGO") {
		t.Fatalf("note = %q", result.Note)
	}
	if len(result.Columns) != 5 {
		t.Fatalf("columns = %+v", result.Columns)
	}
	rows := queryTemp(t, result,
		"SELECT id, name, score, active, note FROM my_sales_2026 ORDER BY id")
	if len(rows) != 2 || rows[0][1] != "Aye" || rows[1][4] != nil {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestOpenParquetCap(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "many.parquet")
	rows := make([]sampleRow, 10)
	for i := range rows {
		rows[i] = sampleRow{ID: int64(i + 1), Name: "n", Score: 1}
	}
	writeParquet(t, path, rows)
	result, err := OpenWithCap(context.Background(), path,
		filepath.Join(dir, "tmp"), 3)
	if err != nil {
		t.Fatal(err)
	}
	if result.RowCount != 3 || !result.Truncated ||
		!strings.Contains(result.Note, "first 3 rows") {
		t.Fatalf("result = %+v", result)
	}
}

func TestOpenCSVAndJSONFiles(t *testing.T) {
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "people.csv")
	if err := os.WriteFile(csvPath,
		[]byte("id,name,score\n1,Aye,9.5\n2,Bo,7.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := Open(context.Background(), csvPath, filepath.Join(dir, "tmp"))
	if err != nil {
		t.Fatal(err)
	}
	if result.Format != "csv" || result.Table != "people" || result.RowCount != 2 {
		t.Fatalf("csv result = %+v", result)
	}
	rows := queryTemp(t, result, "SELECT name FROM people ORDER BY id")
	if len(rows) != 2 || rows[0][0] != "Aye" {
		t.Fatalf("csv rows = %+v", rows)
	}

	jsonPath := filepath.Join(dir, "events.ndjson")
	if err := os.WriteFile(jsonPath, []byte(
		"{\"id\":1,\"kind\":\"click\",\"meta\":{\"x\":1}}\n"+
			"{\"id\":2,\"kind\":\"view\",\"meta\":null}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err = Open(context.Background(), jsonPath, filepath.Join(dir, "tmp"))
	if err != nil {
		t.Fatal(err)
	}
	if result.Format != "json" || result.Table != "events" || result.RowCount != 2 {
		t.Fatalf("json result = %+v", result)
	}
	rows = queryTemp(t, result, "SELECT kind FROM events ORDER BY id")
	if len(rows) != 2 || rows[1][0] != "view" {
		t.Fatalf("json rows = %+v", rows)
	}
}

func TestOpenDataFileRejects(t *testing.T) {
	dir := t.TempDir()
	if _, err := Open(context.Background(),
		filepath.Join(dir, "x.xlsx"), dir); err == nil {
		t.Fatal("xlsx accepted by file-query")
	}
	if _, err := Open(context.Background(),
		filepath.Join(dir, "missing.parquet"), dir); err == nil {
		t.Fatal("missing file accepted")
	}
	if got := TableNameFor("/tmp/123 data.csv"); got != "t_123_data" {
		t.Fatalf("TableNameFor = %s", got)
	}
	if got := FormatOf("a.PQ"); got != "parquet" {
		t.Fatalf("FormatOf = %s", got)
	}
}
