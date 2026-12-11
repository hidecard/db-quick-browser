package query

import (
	"context"
	"strings"
	"testing"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

func TestBuildPageQueryBetweenAndNullOps(t *testing.T) {
	_, d, detail := fixture(t)
	sqlText, args, err := BuildPageQuery(d, detail, model.PageRequest{
		Table: "users", Page: 1, PageSize: 10,
		Filters: []model.Filter{
			{Column: "balance", Operator: "between", Value: "10", Value2: "100"},
			{Column: "phone", Operator: "notnull"},
			{Column: "id", Operator: "in", Value: "1, 2"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `WHERE "balance" BETWEEN ? AND ? AND "phone" IS NOT NULL AND "id" IN (?, ?)`
	if !strings.Contains(sqlText, want) {
		t.Fatalf("sql = %s\nwant containing %s", sqlText, want)
	}
	if len(args) != 6 || args[0] != "10" || args[1] != "100" || args[2] != "1" || args[3] != "2" {
		t.Fatalf("args = %v", args)
	}
	// PostgreSQL placeholder numbering across BETWEEN bounds.
	pgSQL, _, err := BuildPageQuery(drivers.Postgres{}, phase2Detail(), model.PageRequest{
		Table: "users", Page: 1, PageSize: 10,
		Filters: []model.Filter{
			{Column: "balance", Operator: "between", Value: "10", Value2: "100"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pgSQL, `"balance" BETWEEN $1 AND $2`) ||
		!strings.Contains(pgSQL, "LIMIT $3 OFFSET $4") {
		t.Fatalf("pg sql = %s", pgSQL)
	}
	// Both bounds required.
	for _, f := range []model.Filter{
		{Column: "balance", Operator: "between", Value: "10"},
		{Column: "balance", Operator: "between", Value2: "100"},
		{Column: "balance", Operator: "between"},
		{Column: "id", Operator: "in", Value: ""},
	} {
		if _, _, err := BuildPageQuery(d, detail, model.PageRequest{
			Table: "users", Filters: []model.Filter{f},
		}); err == nil {
			t.Errorf("filter %+v accepted", f)
		}
	}
}

func TestFetchRowDetail(t *testing.T) {
	db, d, detail := fixture(t)
	defer db.Close()
	ctx := context.Background()
	detail.ComputeEditable()

	row, err := FetchRowDetail(ctx, db, d, detail, []model.KeyValue{
		{Column: "id", Value: model.CellValue{Value: "1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if row.Table != "users" || len(row.Row) != len(detail.Columns) {
		t.Fatalf("row = %+v", row)
	}
	if row.Row[1].Value != "Arkar" {
		t.Fatalf("name cell = %+v", row.Row[1])
	}
	// Blob bytes survive in the INSERT literal (full hex, not preview).
	if !strings.Contains(row.InsertSQL, "X'010203'") ||
		!strings.Contains(row.InsertSQL, "'Arkar'") ||
		!strings.HasPrefix(row.InsertSQL, `INSERT INTO "users"`) {
		t.Fatalf("insertSql = %s", row.InsertSQL)
	}
	// Missing row and bad key are AppErrors.
	if _, err := FetchRowDetail(ctx, db, d, detail, []model.KeyValue{
		{Column: "id", Value: model.CellValue{Value: "999"}},
	}); err == nil {
		t.Fatal("missing row accepted")
	} else if ae, ok := err.(*model.AppError); !ok || ae.Code != "row_not_found" {
		t.Fatalf("err = %v, want row_not_found", err)
	}
	if _, err := FetchRowDetail(ctx, db, d, detail, []model.KeyValue{
		{Column: "name", Value: model.CellValue{Value: "Arkar"}},
	}); err == nil {
		t.Fatal("non-key lookup accepted")
	}
}
