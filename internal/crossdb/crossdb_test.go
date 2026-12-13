package crossdb

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/model"

	_ "modernc.org/sqlite"
)

func makeDB(t *testing.T, path string, stmts ...string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAttachAndCrossQuery(t *testing.T) {
	dir := t.TempDir()
	mainPath := filepath.Join(dir, "main.db")
	auxPath := filepath.Join(dir, "aux.db")
	makeDB(t, mainPath,
		`CREATE TABLE orders (id INTEGER PRIMARY KEY, user_id INTEGER, total REAL)`,
		`INSERT INTO orders VALUES (1, 10, 50), (2, 20, 70)`)
	makeDB(t, auxPath,
		`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT)`,
		`INSERT INTO users VALUES (10, 'Aye'), (20, 'Bo')`)

	manager, err := Open(mainPath, false)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	ctx := context.Background()
	list, err := manager.Attach(ctx, auxPath, "aux")
	if err != nil || len(list) != 1 || list[0].Alias != "aux" {
		t.Fatalf("attach = %+v %v", list, err)
	}
	if _, err := manager.Attach(ctx, auxPath, "aux"); err == nil {
		t.Fatal("duplicate alias accepted")
	}
	if _, err := manager.Attach(ctx, auxPath, "main"); err == nil {
		t.Fatal("main alias accepted")
	}
	if _, err := manager.Attach(ctx, filepath.Join(dir, "nope.db"), "x"); err == nil {
		t.Fatal("missing file accepted")
	}
	tables, err := manager.Tables(ctx, "aux")
	if err != nil || len(tables) != 1 || tables[0].Name != "users" {
		t.Fatalf("aux tables = %+v %v", tables, err)
	}
	result, err := manager.RunQuery(ctx,
		`SELECT o.id, u.name FROM main.orders o
		 JOIN aux.users u ON u.id = o.user_id ORDER BY o.id`, 100)
	if err != nil || len(result.Rows) != 2 ||
		result.Rows[0][1].Value != "Aye" || result.Rows[1][1].Value != "Bo" {
		t.Fatalf("cross query = %+v %v", result, err)
	}
	// Attached files are read-only; mutations rejected outright.
	if _, err := manager.RunQuery(ctx,
		"UPDATE aux.users SET name = 'x'", 100); err == nil {
		t.Fatal("cross UPDATE accepted")
	}
	if _, err := manager.RunQuery(ctx,
		"ATTACH DATABASE 'x.db' AS evil", 100); err == nil {
		t.Fatal("raw ATTACH accepted")
	}
	list, err = manager.Detach(ctx, "aux")
	if err != nil || len(list) != 0 {
		t.Fatalf("detach = %+v %v", list, err)
	}
	if _, err := manager.RunQuery(ctx, "SELECT * FROM aux.users", 100); err == nil {
		t.Fatal("query after detach succeeded")
	}
}

func cell(kind, value string) model.Cell { return model.Cell{Kind: kind, Value: value} }

func TestFederatedJoin(t *testing.T) {
	leftCols := []string{"id", "name"}
	leftRows := [][]model.Cell{
		{cell("int", "1"), cell("text", "Aye")},
		{cell("int", "2"), cell("text", "Bo")},
		{cell("null", ""), cell("text", "NoKey")},
	}
	rightCols := []string{"user_id", "total"}
	rightRows := [][]model.Cell{
		{cell("decimal", "1.0"), cell("decimal", "50.00")},
		{cell("int", "1"), cell("decimal", "70.00")},
		{cell("null", ""), cell("decimal", "9.00")},
	}
	inner, err := Join(leftCols, leftRows, rightCols, rightRows,
		"id", "user_id", "inner", 100)
	if err != nil || len(inner.Rows) != 2 ||
		inner.Columns[0] != "left.id" || inner.Columns[2] != "right.user_id" {
		t.Fatalf("inner = %+v %v", inner, err)
	}
	left, err := Join(leftCols, leftRows, rightCols, rightRows,
		"id", "user_id", "left", 100)
	if err != nil || len(left.Rows) != 4 {
		t.Fatalf("left join rows = %d %v", len(left.Rows), err)
	}
	// Output cap truncates honestly.
	capped, err := Join(leftCols, leftRows, rightCols, rightRows,
		"id", "user_id", "left", 2)
	if err != nil || len(capped.Rows) != 2 || !capped.Truncated ||
		!strings.Contains(capped.Note, "truncated") {
		t.Fatalf("capped = %+v %v", capped, err)
	}
	if _, err := Join(leftCols, leftRows, rightCols, rightRows,
		"nope", "user_id", "inner", 100); err == nil {
		t.Fatal("bad key accepted")
	}
	if _, err := Join(leftCols, leftRows, rightCols, rightRows,
		"id", "user_id", "right", 100); err == nil {
		t.Fatal("bad join type accepted")
	}
	csvText, err := RenderExport(inner, "csv")
	if err != nil || !strings.Contains(csvText, "left.id,left.name") ||
		!strings.Contains(csvText, "Aye") {
		t.Fatalf("csv = %q %v", csvText, err)
	}
	jsonText, err := RenderExport(inner, "json")
	if err != nil || !strings.Contains(jsonText, `"left.name": "Aye"`) {
		t.Fatalf("json = %q %v", jsonText, err)
	}
}
