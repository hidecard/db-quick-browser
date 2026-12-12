package csvimport

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/export"
	"dbquickbrowser/internal/model"
)

func TestXLSXExportImportRoundTrip(t *testing.T) {
	dir := t.TempDir()
	xlsxPath := filepath.Join(dir, "people.xlsx")
	file, err := os.Create(xlsxPath)
	if err != nil {
		t.Fatal(err)
	}
	cols := []model.ColumnInfo{
		{Name: "id", Type: "INTEGER"}, {Name: "name", Type: "TEXT"},
		{Name: "balance", Type: "DECIMAL(10,2)"}, {Name: "active", Type: "BOOLEAN"},
		{Name: "joined", Type: "TIMESTAMP"},
	}
	stream, err := export.New(file, "xlsx", drivers.SQLite{}, "people", cols)
	if err != nil {
		t.Fatal(err)
	}
	rows := [][]any{
		{int64(1), "May Thu", "12.50", true, time.Date(2026, 1, 5, 9, 30, 0, 0, time.UTC)},
		{int64(2), "Ko Zaw", "-3.25", false, nil},
	}
	for _, row := range rows {
		if err := stream.WriteRow(row); err != nil {
			t.Fatal(err)
		}
	}
	if err := stream.Close(); err != nil {
		t.Fatal(err)
	}
	file.Close()

	preview, err := PreviewWithOptions(xlsxPath, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if preview.Format != "xlsx" || !preview.HasHeader || preview.TotalRows != 2 ||
		len(preview.SheetNames) != 1 || preview.Headers[0] != "id" {
		t.Fatalf("preview = %+v", preview)
	}
	db, err := drivers.SQLite{}.Open(model.Profile{Path: filepath.Join(dir, "app.db")}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	result, err := Import(context.Background(), db, drivers.SQLite{}, model.CSVImportRequest{
		FilePath: xlsxPath, Table: "people", CreateTable: true, HasHeader: true,
		ConflictMode: "abort",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.RowsInserted != 2 {
		t.Fatalf("result = %+v", result)
	}
	var name string
	var balance float64
	if err := db.QueryRow(`SELECT name, balance FROM people WHERE id = 1`).Scan(&name, &balance); err != nil {
		t.Fatal(err)
	}
	if name != "May Thu" || balance != 12.5 {
		t.Fatalf("row = %q %v", name, balance)
	}
}

func TestJSONImportNestedNullAndNDJSON(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "users.json")
	content := `[
		{"id": 1, "name": "May", "meta": {"role": "admin"}, "phone": null, "active": true},
		{"id": 2, "name": "Ko", "meta": {"role": "user"}, "active": false, "city": "Yangon"}
	]`
	if err := os.WriteFile(jsonPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	preview, err := PreviewWithOptions(jsonPath, "", "")
	if err != nil {
		t.Fatal(err)
	}
	// Union of keys in first-seen order, city appears only in row 2.
	want := []string{"id", "name", "meta", "phone", "active", "city"}
	if len(preview.Headers) != len(want) {
		t.Fatalf("headers = %v", preview.Headers)
	}
	for i := range want {
		if preview.Headers[i] != want[i] {
			t.Fatalf("headers = %v want %v", preview.Headers, want)
		}
	}
	db, err := drivers.SQLite{}.Open(model.Profile{Path: filepath.Join(dir, "app.db")}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	result, err := Import(context.Background(), db, drivers.SQLite{}, model.CSVImportRequest{
		FilePath: jsonPath, Table: "users", CreateTable: true, HasHeader: true,
		ConflictMode: "skip",
	}, nil)
	if err != nil || result.RowsInserted != 2 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	var meta string
	var phone any
	if err := db.QueryRow(`SELECT meta, phone FROM users WHERE id = 1`).Scan(&meta, &phone); err != nil {
		t.Fatal(err)
	}
	if meta != `{"role":"admin"}` || phone != nil {
		t.Fatalf("meta=%q phone=%v (JSON null must stay NULL)", meta, phone)
	}
	// NDJSON also imports.
	ndPath := filepath.Join(dir, "rows.ndjson")
	if err := os.WriteFile(ndPath, []byte("{\"id\":1,\"name\":\"A\"}\n{\"id\":2,\"name\":\"B\"}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	preview, err = PreviewWithOptions(ndPath, "", "")
	if err != nil || preview.TotalRows != 2 || preview.Format != "json" {
		t.Fatalf("ndjson preview=%+v err=%v", preview, err)
	}
}
