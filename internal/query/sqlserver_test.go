package query

import (
	"strings"
	"testing"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

func TestBuildPageQuerySQLServerGolden(t *testing.T) {
	detail := model.TableDetail{
		Table: model.TableInfo{Name: "users", Type: "table"},
		Columns: []model.ColumnInfo{
			{Name: "id", Type: "int", PK: true, PKPosition: 1},
			{Name: "name", Type: "nvarchar(100)"},
			{Name: "balance", Type: "decimal(10,2)"},
		},
	}
	sqlText, args, err := BuildPageQuery(drivers.SQLServer{Schema: "dbo"}, detail,
		model.PageRequest{Table: "users", Page: 2, PageSize: 5, Search: "[a]"})
	if err != nil {
		t.Fatal(err)
	}
	want := `SELECT [id], [name], [balance] FROM [users] ` +
		`WHERE ([name] LIKE @p1 ESCAPE '\') ` +
		`ORDER BY [id] ASC OFFSET @p2 ROWS FETCH NEXT @p3 ROWS ONLY`
	if sqlText != want {
		t.Fatalf("sql =\n%s\nwant\n%s", sqlText, want)
	}
	if len(args) != 3 || args[0] != `%\[a\]%` || args[1] != 5 || args[2] != 6 {
		t.Fatalf("args = %v", args)
	}
	if strings.Contains(sqlText, "LIMIT") {
		t.Fatalf("T-SQL must not contain LIMIT: %s", sqlText)
	}
	// No PK and no sort: OFFSET/FETCH still needs an ORDER BY.
	detail.Columns[0].PK = false
	sqlText, _, err = BuildPageQuery(drivers.SQLServer{}, detail,
		model.PageRequest{Table: "users", Page: 1, PageSize: 5})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sqlText, "ORDER BY (SELECT NULL) OFFSET") {
		t.Fatalf("sql = %s", sqlText)
	}
}
