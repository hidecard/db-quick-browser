package app

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/model"

	_ "modernc.org/sqlite"
)

// phase3App builds an app with a connected SQLite session over a
// users/orders fixture.
func phase3App(t *testing.T, readOnly bool) (*App, string) {
	t.Helper()
	a := testApp(t)
	path := filepath.Join(t.TempDir(), "shop.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL,
			password TEXT, balance DECIMAL(12,2))`,
		`CREATE TABLE orders (id INTEGER PRIMARY KEY,
			user_id INTEGER NOT NULL REFERENCES users(id), total INTEGER)`,
		`CREATE TABLE logs (msg TEXT)`,
		`INSERT INTO users VALUES (1,'Arkar','pw1',1500.50),(2,'Thiri','pw2',0)`,
		`INSERT INTO orders VALUES (10,1,45000),(11,1,12000),(12,2,8000)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	saved, err := a.SaveProfile(model.Profile{
		Name: "shop", Driver: "sqlite", Path: path, ReadOnly: readOnly,
	})
	if err != nil {
		t.Fatal(err)
	}
	info, err := a.ConnectProfile(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Disconnect(info.ID) })
	return a, info.ID
}

func idKey(id string) []model.KeyValue {
	return []model.KeyValue{{Column: "id", Value: model.CellValue{Value: id}}}
}

func TestPhase3BoundMethods(t *testing.T) {
	a, sessionID := phase3App(t, false)

	// Describe exposes editability.
	detail, err := a.DescribeTable(sessionID, "users")
	if err != nil {
		t.Fatal(err)
	}
	if !detail.Editable || len(detail.KeyColumns) != 1 || detail.KeyColumns[0] != "id" {
		t.Fatalf("users detail = %+v", detail)
	}
	logs, err := a.DescribeTable(sessionID, "logs")
	if err != nil {
		t.Fatal(err)
	}
	if logs.Editable || logs.EditReason == "" || logs.KeyColumns == nil {
		t.Fatalf("logs detail = %+v", logs)
	}

	cs := model.ChangeSet{
		Table: "users",
		Updates: []model.CellChange{
			{Column: "name", Key: idKey("1"), Value: model.CellValue{Value: "Arkar Yan"}},
			{Column: "password", Key: idKey("1"), Value: model.CellValue{Value: "new-pw"}},
		},
		Inserts: []model.InsertRow{{Values: []model.KeyValue{
			{Column: "name", Value: model.CellValue{Value: "May"}},
		}}},
	}
	preview, err := a.PreviewChanges(sessionID, cs)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Statements) != 2 || preview.TotalExpected != 2 {
		t.Fatalf("preview = %+v", preview)
	}
	joined := preview.Statements[0].SQL + strings.Join(preview.Statements[1].Params, ",")
	if strings.Contains(joined, "new-pw") || !strings.Contains(joined, "•••") {
		t.Fatalf("preview leaked/missing mask: %+v", preview.Statements)
	}

	result, err := a.ApplyChanges(sessionID, cs)
	if err != nil {
		t.Fatal(err)
	}
	if result.Affected != 2 || result.Statements != 2 {
		t.Fatalf("apply result = %+v", result)
	}

	// Audit: one mixed entry, masked preview, no raw password.
	audit, err := a.ListAudit(10)
	if err != nil || len(audit) != 1 {
		t.Fatalf("audit = %+v err=%v", audit, err)
	}
	if audit[0].Kind != "mixed" || audit[0].Table != "users" ||
		audit[0].ProfileName != "shop" || audit[0].Affected != 2 {
		t.Fatalf("audit entry = %+v", audit[0])
	}
	if strings.Contains(audit[0].SQLPreview, "new-pw") ||
		!strings.Contains(audit[0].SQLPreview, "•••") {
		t.Fatalf("audit preview = %s", audit[0].SQLPreview)
	}

	// Row detail + copy-as-INSERT.
	row, err := a.FetchRowDetail(sessionID, "users", idKey("1"))
	if err != nil {
		t.Fatal(err)
	}
	if row.Row[1].Value != "Arkar Yan" || !strings.Contains(row.InsertSQL, "'Arkar Yan'") {
		t.Fatalf("row detail = %+v", row)
	}
	insertSQL, err := a.InsertSQLForRow(sessionID, "users", []model.KeyValue{
		{Column: "name", Value: model.CellValue{Value: "O'Brien"}},
		{Column: "balance", Value: model.CellValue{Value: "10.50"}},
	})
	if err != nil || insertSQL != `INSERT INTO "users" ("name", "balance") VALUES ('O''Brien', 10.50);` {
		t.Fatalf("insertSQL = %s err=%v", insertSQL, err)
	}

	// Referenced-by counts.
	refs, err := a.ReferencedBy(sessionID, "users", idKey("1"))
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 1 || refs[0].FromTable != "orders" ||
		refs[0].FromColumn != "user_id" || refs[0].ToColumn != "id" || refs[0].Count != 2 {
		t.Fatalf("referencedBy = %+v", refs)
	}

	// Classify guard.
	classified, err := a.ClassifyQuery(sessionID, "DELETE FROM users")
	if err != nil {
		t.Fatal(err)
	}
	if classified.Kind != "delete" || classified.HasWhere ||
		classified.TargetTable != "users" || classified.NeedsConfirm != "where" {
		t.Fatalf("classify = %+v", classified)
	}
	classified, err = a.ClassifyQuery(sessionID, "DROP TABLE orders")
	if err != nil || classified.NeedsConfirm != "type-name" || classified.TargetTable != "orders" {
		t.Fatalf("classify drop = %+v err=%v", classified, err)
	}
}

func TestPhase3ReadOnlySessionCannotApply(t *testing.T) {
	a, sessionID := phase3App(t, true)
	cs := model.ChangeSet{
		Table:   "users",
		Deletes: []model.DeleteRow{{Key: idKey("1")}},
	}
	// Preview still renders (read-only operation)...
	if _, err := a.PreviewChanges(sessionID, cs); err != nil {
		t.Fatalf("preview on read-only: %v", err)
	}
	// ...but apply is rejected and nothing is audited.
	_, err := a.ApplyChanges(sessionID, cs)
	ae, ok := err.(*model.AppError)
	if !ok || ae.Code != "read_only" {
		t.Fatalf("apply err = %v, want read_only", err)
	}
	if audit, err := a.ListAudit(10); err != nil || len(audit) != 0 {
		t.Fatalf("audit after rejected apply = %+v err=%v", audit, err)
	}
	// Row still there.
	row, err := a.FetchRowDetail(sessionID, "users", idKey("1"))
	if err != nil || row.Row[1].Value != "Arkar" {
		t.Fatalf("row after rejected delete = %+v err=%v", row, err)
	}
}
