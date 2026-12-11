package mutate

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

func usersDetail() model.TableDetail {
	return model.TableDetail{
		Table: model.TableInfo{Name: "users", Type: "table"},
		Columns: []model.ColumnInfo{
			{Name: "id", Type: "bigint", NotNull: true, PK: true, PKPosition: 1},
			{Name: "name", Type: "varchar(100)", NotNull: true},
			{Name: "password_hash", Type: "varchar(255)"},
			{Name: "balance", Type: "decimal(12,2)"},
			{Name: "active", Type: "boolean"},
			{Name: "score", Type: "double precision"},
		},
	}
}

func key(id string) []model.KeyValue {
	return []model.KeyValue{{Column: "id", Value: model.CellValue{Value: id}}}
}

func val(s string) model.CellValue { return model.CellValue{Value: s} }

func sampleChangeSet() model.ChangeSet {
	return model.ChangeSet{
		Table: "users",
		Updates: []model.CellChange{
			{Column: "name", Key: key("1"), Value: val("Arkar Yan")},
			{Column: "password_hash", Key: key("1"), Value: val("s3cret-hash")},
			{Column: "balance", Key: key("2"), Value: model.CellValue{IsNull: true}},
		},
		Inserts: []model.InsertRow{
			{Values: []model.KeyValue{
				{Column: "name", Value: val("May")},
				{Column: "active", Value: val("true")},
			}},
		},
		Deletes: []model.DeleteRow{{Key: key("3")}},
	}
}

func TestPlanGoldensPerDialect(t *testing.T) {
	cases := []struct {
		name    string
		dialect drivers.Dialect
		wantSQL []string
	}{
		{"sqlite", drivers.SQLite{}, []string{
			`INSERT INTO "users" ("name", "active") VALUES (?, ?)`,
			`UPDATE "users" SET "name" = ?, "password_hash" = ? WHERE "id" = ?`,
			`UPDATE "users" SET "balance" = ? WHERE "id" = ?`,
			`DELETE FROM "users" WHERE "id" = ?`,
		}},
		{"mysql", drivers.MySQL{}, []string{
			"INSERT INTO `users` (`name`, `active`) VALUES (?, ?)",
			"UPDATE `users` SET `name` = ?, `password_hash` = ? WHERE `id` = ?",
			"UPDATE `users` SET `balance` = ? WHERE `id` = ?",
			"DELETE FROM `users` WHERE `id` = ?",
		}},
		{"postgres", drivers.Postgres{Schema: "public"}, []string{
			`INSERT INTO "users" ("name", "active") VALUES ($1, $2)`,
			`UPDATE "users" SET "name" = $1, "password_hash" = $2 WHERE "id" = $3`,
			`UPDATE "users" SET "balance" = $1 WHERE "id" = $2`,
			`DELETE FROM "users" WHERE "id" = $1`,
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			planned, err := Plan(tc.dialect, usersDetail(), sampleChangeSet())
			if err != nil {
				t.Fatal(err)
			}
			if len(planned.Statements) != len(tc.wantSQL) {
				t.Fatalf("statements = %d, want %d (%+v)",
					len(planned.Statements), len(tc.wantSQL), planned.Statements)
			}
			for i, want := range tc.wantSQL {
				if planned.Statements[i].SQL != want {
					t.Errorf("stmt %d =\n%s\nwant\n%s", i, planned.Statements[i].SQL, want)
				}
				if planned.Statements[i].Expected != 1 {
					t.Errorf("stmt %d expected = %d", i, planned.Statements[i].Expected)
				}
			}
			if planned.TotalExpected != 4 {
				t.Errorf("totalExpected = %d", planned.TotalExpected)
			}
			// Grouped update args: name, password, key id as int64.
			args := planned.Statements[1].Args
			if len(args) != 3 || args[0] != "Arkar Yan" || args[2] != int64(1) {
				t.Errorf("update args = %#v", args)
			}
			// NULL balance binds nil.
			if planned.Statements[2].Args[0] != nil {
				t.Errorf("null arg = %#v", planned.Statements[2].Args[0])
			}
			// Boolean: pg bool, others 1/0.
			active := planned.Statements[0].Args[1]
			if tc.name == "postgres" {
				if active != true {
					t.Errorf("pg bool arg = %#v", active)
				}
			} else if active != int64(1) {
				t.Errorf("bool arg = %#v, want int64(1)", active)
			}
			// Delete warning present.
			found := false
			for _, w := range planned.Warnings {
				if strings.Contains(w, "Deleting 1 row") {
					found = true
				}
			}
			if !found {
				t.Errorf("warnings = %v", planned.Warnings)
			}
		})
	}
}

func TestPreviewMasksSensitiveParams(t *testing.T) {
	preview, err := Preview(drivers.SQLite{}, usersDetail(), sampleChangeSet())
	if err != nil {
		t.Fatal(err)
	}
	update := preview.Statements[1]
	if update.Params[1] != "•••" {
		t.Fatalf("password param not masked: %v", update.Params)
	}
	if strings.Contains(strings.Join(update.Params, ","), "s3cret") {
		t.Fatalf("secret leaked into preview params: %v", update.Params)
	}
	if preview.Statements[2].Params[0] != "NULL" {
		t.Fatalf("null display = %v", preview.Statements[2].Params)
	}
	if preview.TotalExpected != 4 || len(preview.Warnings) == 0 {
		t.Fatalf("preview = %+v", preview)
	}
}

func TestPlanRejections(t *testing.T) {
	d := drivers.SQLite{}
	noKey := model.TableDetail{
		Table:   model.TableInfo{Name: "logs", Type: "table"},
		Columns: []model.ColumnInfo{{Name: "msg", Type: "text"}},
	}
	view := usersDetail()
	view.Table.Type = "view"
	cases := []struct {
		name   string
		detail model.TableDetail
		cs     model.ChangeSet
		code   string
	}{
		{"pk-less", noKey, model.ChangeSet{Table: "logs",
			Inserts: []model.InsertRow{{Values: []model.KeyValue{{Column: "msg", Value: val("x")}}}}},
			"not_editable"},
		{"view", view, model.ChangeSet{Table: "users",
			Deletes: []model.DeleteRow{{Key: key("1")}}}, "not_editable"},
		{"empty", usersDetail(), model.ChangeSet{Table: "users"}, "empty_changeset"},
		{"table mismatch", usersDetail(), model.ChangeSet{Table: "orders",
			Deletes: []model.DeleteRow{{Key: key("1")}}}, "unknown_table"},
		{"unknown column", usersDetail(), model.ChangeSet{Table: "users",
			Updates: []model.CellChange{{Column: "nope", Key: key("1"), Value: val("x")}}},
			"unknown_column"},
		{"injection column", usersDetail(), model.ChangeSet{Table: "users",
			Updates: []model.CellChange{{Column: `name" = 'x`, Key: key("1"), Value: val("x")}}},
			"unknown_column"},
		{"key missing column", usersDetail(), model.ChangeSet{Table: "users",
			Deletes: []model.DeleteRow{{Key: []model.KeyValue{}}}}, "invalid_key"},
		{"key extra column", usersDetail(), model.ChangeSet{Table: "users",
			Deletes: []model.DeleteRow{{Key: []model.KeyValue{
				{Column: "id", Value: val("1")}, {Column: "name", Value: val("x")}}}}},
			"invalid_key"},
		{"duplicate cell", usersDetail(), model.ChangeSet{Table: "users",
			Updates: []model.CellChange{
				{Column: "name", Key: key("1"), Value: val("a")},
				{Column: "name", Key: key("1"), Value: val("b")},
			}}, "invalid_changeset"},
		{"insert no columns", usersDetail(), model.ChangeSet{Table: "users",
			Inserts: []model.InsertRow{{}}}, "invalid_changeset"},
		{"insert duplicate column", usersDetail(), model.ChangeSet{Table: "users",
			Inserts: []model.InsertRow{{Values: []model.KeyValue{
				{Column: "name", Value: val("a")}, {Column: "name", Value: val("b")}}}}},
			"invalid_changeset"},
		{"invalid int", usersDetail(), model.ChangeSet{Table: "users",
			Updates: []model.CellChange{{Column: "id", Key: key("1"), Value: val("abc")}}},
			"invalid_value"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Plan(d, tc.detail, tc.cs)
			ae, ok := err.(*model.AppError)
			if !ok || ae.Code != tc.code {
				t.Fatalf("err = %v, want AppError %s", err, tc.code)
			}
		})
	}
}

func TestUniqueKeyFallbackAndNullableUniqueRejected(t *testing.T) {
	detail := model.TableDetail{
		Table: model.TableInfo{Name: "codes", Type: "table"},
		Columns: []model.ColumnInfo{
			{Name: "code", Type: "varchar(20)", NotNull: true},
			{Name: "label", Type: "text"},
			{Name: "phone", Type: "varchar(20)"}, // nullable
		},
		Indexes: []model.IndexInfo{
			{Name: "uq_phone", Unique: true, Columns: []string{"phone"}},
			{Name: "uq_code", Unique: true, Columns: []string{"code"}},
		},
	}
	detail.ComputeEditable()
	if !detail.Editable || len(detail.KeyColumns) != 1 || detail.KeyColumns[0] != "code" {
		t.Fatalf("editable = %+v", detail)
	}
	planned, err := Plan(drivers.SQLite{}, detail, model.ChangeSet{
		Table: "codes",
		Updates: []model.CellChange{{
			Column: "label",
			Key:    []model.KeyValue{{Column: "code", Value: val("A1")}},
			Value:  val("new"),
		}},
	})
	if err != nil || len(planned.Statements) != 1 {
		t.Fatalf("plan = %+v err=%v", planned, err)
	}
	// Only a nullable unique index: not editable.
	detail.Indexes = detail.Indexes[:1]
	detail.ComputeEditable()
	if detail.Editable || detail.EditReason == "" {
		t.Fatalf("nullable unique accepted: %+v", detail)
	}
}

func TestConvertValue(t *testing.T) {
	pg := drivers.Postgres{}
	my := drivers.MySQL{}
	cases := []struct {
		dialect drivers.Dialect
		col     model.ColumnInfo
		value   string
		want    any
		wantErr bool
	}{
		{pg, model.ColumnInfo{Name: "id", Type: "bigint"}, "42", int64(42), false},
		{pg, model.ColumnInfo{Name: "id", Type: "integer"}, "4.5", nil, true},
		{pg, model.ColumnInfo{Name: "id", Type: "integer"}, "abc", nil, true},
		{pg, model.ColumnInfo{Name: "score", Type: "double precision"}, "1.5e3", 1500.0, false},
		{pg, model.ColumnInfo{Name: "score", Type: "real"}, "NaN", nil, true},
		{pg, model.ColumnInfo{Name: "balance", Type: "numeric(12,2)"}, "1500.50", "1500.50", false},
		{pg, model.ColumnInfo{Name: "balance", Type: "numeric(12,2)"}, "1,500", nil, true},
		{pg, model.ColumnInfo{Name: "active", Type: "boolean"}, "t", true, false},
		{pg, model.ColumnInfo{Name: "active", Type: "boolean"}, "maybe", nil, true},
		{my, model.ColumnInfo{Name: "active", Type: "tinyint(1)"}, "false", int64(0), false},
		{my, model.ColumnInfo{Name: "active", Type: "tinyint(4)"}, "7", int64(7), false},
		{my, model.ColumnInfo{Name: "name", Type: "varchar(10)"}, "007", "007", false},
		{pg, model.ColumnInfo{Name: "uid", Type: "uuid"}, "550e8400-e29b-41d4-a716-446655440000",
			"550e8400-e29b-41d4-a716-446655440000", false},
		// "point" contains "int" but is not an integer type.
		{pg, model.ColumnInfo{Name: "loc", Type: "point"}, "(1,2)", "(1,2)", false},
	}
	for _, tc := range cases {
		got, err := ConvertValue(tc.dialect, tc.col, val(tc.value))
		if tc.wantErr {
			ae, ok := err.(*model.AppError)
			if !ok || ae.Code != "invalid_value" || !strings.Contains(ae.Message, tc.col.Name) {
				t.Errorf("ConvertValue(%s,%q) err = %v, want invalid_value naming column",
					tc.col.Type, tc.value, err)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("ConvertValue(%s,%q) = %#v err=%v, want %#v",
				tc.col.Type, tc.value, got, err, tc.want)
		}
	}
	if got, err := ConvertValue(pg, model.ColumnInfo{Name: "x", Type: "text"},
		model.CellValue{IsNull: true, Value: "ignored"}); err != nil || got != nil {
		t.Errorf("null convert = %#v err=%v", got, err)
	}
}

// --- SQLite round-trip ---

func sqliteFixture(t *testing.T) (*sql.DB, drivers.Dialect, model.TableDetail) {
	t.Helper()
	d := drivers.SQLite{}
	db, err := d.Open(model.Profile{Path: filepath.Join(t.TempDir(), "m.db")}, "")
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL,
			password_hash TEXT, balance DECIMAL(12,2), active BOOLEAN DEFAULT 1)`,
		`INSERT INTO users VALUES (1,'Arkar','h1',1500.50,1),(2,'Thiri',NULL,0,0),(3,'Zaw','h3',99,1)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	cols, err := d.ListColumns(context.Background(), db, "users")
	if err != nil {
		t.Fatal(err)
	}
	detail := model.TableDetail{
		Table: model.TableInfo{Name: "users", Type: "table"}, Columns: cols,
	}
	detail.ComputeEditable()
	if !detail.Editable {
		t.Fatalf("fixture not editable: %+v", detail)
	}
	return db, d, detail
}

func TestApplyRoundTripSQLite(t *testing.T) {
	db, d, detail := sqliteFixture(t)
	defer db.Close()
	ctx := context.Background()
	result, err := Apply(ctx, db, d, detail, model.ChangeSet{
		Table: "users",
		Updates: []model.CellChange{
			{Column: "name", Key: key("1"), Value: val("Arkar Yan")},
			{Column: "balance", Key: key("1"), Value: val("2000.00")},
			{Column: "name", Key: key("2"), Value: val("Thiri")}, // no-op still counts 1
		},
		Inserts: []model.InsertRow{{Values: []model.KeyValue{
			{Column: "name", Value: val("May")},
			{Column: "active", Value: val("false")},
		}}},
		Deletes: []model.DeleteRow{{Key: key("3")}},
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if result.Affected != 4 || result.Statements != 4 {
		t.Fatalf("result = %+v", result)
	}
	var name string
	var balance float64
	if err := db.QueryRow(`SELECT name, balance FROM users WHERE id=1`).Scan(&name, &balance); err != nil {
		t.Fatal(err)
	}
	if name != "Arkar Yan" || balance != 2000 {
		t.Fatalf("row1 = %s %v", name, balance)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count); err != nil || count != 3 {
		t.Fatalf("count = %d err=%v (insert+delete net 3)", count, err)
	}
	var active int
	if err := db.QueryRow(`SELECT active FROM users WHERE name='May'`).Scan(&active); err != nil || active != 0 {
		t.Fatalf("May active = %d err=%v", active, err)
	}
}

func TestApplyReadOnlyRejectedBeforeSQL(t *testing.T) {
	db, d, detail := sqliteFixture(t)
	defer db.Close()
	_, err := Apply(context.Background(), db, d, detail, model.ChangeSet{
		Table:   "users",
		Deletes: []model.DeleteRow{{Key: key("1")}},
	}, true)
	ae, ok := err.(*model.AppError)
	if !ok || ae.Code != "read_only" {
		t.Fatalf("err = %v, want read_only", err)
	}
	var count int
	db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count)
	if count != 3 {
		t.Fatalf("read-only apply changed rows: %d", count)
	}
}

func TestApplyAffectedMismatchRollsBack(t *testing.T) {
	db, d, detail := sqliteFixture(t)
	defer db.Close()
	// Insert runs first and succeeds; the update targets a nonexistent PK
	// (affected 0 != 1) so the insert must roll back too.
	_, err := Apply(context.Background(), db, d, detail, model.ChangeSet{
		Table: "users",
		Inserts: []model.InsertRow{{Values: []model.KeyValue{
			{Column: "name", Value: val("Ghost")},
		}}},
		Updates: []model.CellChange{
			{Column: "name", Key: key("999"), Value: val("Nobody")},
		},
	}, false)
	ae, ok := err.(*model.AppError)
	if !ok || ae.Code != "affected_mismatch" {
		t.Fatalf("err = %v, want affected_mismatch", err)
	}
	var count int
	db.QueryRow(`SELECT COUNT(*) FROM users WHERE name='Ghost'`).Scan(&count)
	if count != 0 {
		t.Fatal("insert was not rolled back")
	}
}

func TestInsertSQLLiteralEscaping(t *testing.T) {
	detail := model.TableDetail{
		Table: model.TableInfo{Name: "t", Type: "table"},
		Columns: []model.ColumnInfo{
			{Name: "id", Type: "bigint", PK: true, PKPosition: 1},
			{Name: "name", Type: "text"},
			{Name: "balance", Type: "decimal(12,2)"},
			{Name: "active", Type: "boolean"},
			{Name: "data", Type: "blob"},
			{Name: "note", Type: "text"},
		},
	}
	values := []model.KeyValue{
		{Column: "id", Value: val("7")},
		{Column: "name", Value: val("O'Brien \\ path\nမြန်မာ")},
		{Column: "balance", Value: val("1500.50")},
		{Column: "active", Value: val("true")},
		{Column: "data", Value: val("0xdeadBEEF")},
		{Column: "note", Value: model.CellValue{IsNull: true}},
	}
	sqliteSQL, err := InsertSQL(drivers.SQLite{}, detail, values)
	if err != nil {
		t.Fatal(err)
	}
	wantSQLite := "INSERT INTO \"t\" (\"id\", \"name\", \"balance\", \"active\", \"data\", \"note\") " +
		"VALUES (7, 'O''Brien \\ path\nမြန်မာ', 1500.50, 1, X'deadbeef', NULL);"
	if sqliteSQL != wantSQLite {
		t.Fatalf("sqlite insert =\n%s\nwant\n%s", sqliteSQL, wantSQLite)
	}
	mysqlSQL, err := InsertSQL(drivers.MySQL{}, detail, values)
	if err != nil {
		t.Fatal(err)
	}
	// MySQL: backtick idents and doubled backslash inside the string.
	wantMySQL := "INSERT INTO `t` (`id`, `name`, `balance`, `active`, `data`, `note`) " +
		"VALUES (7, 'O''Brien \\\\ path\nမြန်မာ', 1500.50, 1, X'deadbeef', NULL);"
	if mysqlSQL != wantMySQL {
		t.Fatalf("mysql insert = %s", mysqlSQL)
	}
	pgDetail := detail
	pgDetail.Columns = append([]model.ColumnInfo{}, detail.Columns...)
	pgDetail.Columns[4].Type = "bytea"
	pgSQL, err := InsertSQL(drivers.Postgres{}, pgDetail, values)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pgSQL, "TRUE") || !strings.Contains(pgSQL, `'\xdeadbeef'`) {
		t.Fatalf("pg insert = %s", pgSQL)
	}
	// Invalid number for a numeric column is rejected, not quoted through.
	if _, err := InsertSQL(drivers.SQLite{}, detail, []model.KeyValue{
		{Column: "balance", Value: val("1; DROP TABLE t")},
	}); err == nil {
		t.Fatal("invalid decimal literal accepted")
	}
}
