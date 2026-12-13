package querybuilder

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/model"

	_ "modernc.org/sqlite"
)

func sampleRequest(dialect string) model.QueryBuilderRequest {
	return model.QueryBuilderRequest{
		Dialect: dialect, Table: "users", TableAlias: "u",
		Columns: []model.QBColumn{
			{Table: "u", Column: "id"},
			{Table: "u", Column: "name", Alias: "user name"},
			{Table: "o", Column: "id", Aggregate: "count", Alias: "orders"},
		},
		Joins: []model.QBJoin{{
			Type: "left", Table: "orders", Alias: "o",
			LeftTable: "o", LeftColumn: "user_id",
			RightTable: "u", RightColumn: "id",
		}},
		Where: []model.QBCondition{
			{Table: "u", Column: "name", Operator: "contains",
				Value: model.QBValue{Kind: "text", Value: "Aye"}},
			{Table: "u", Column: "balance", Operator: "gte",
				Value: model.QBValue{Kind: "number", Value: "10.5"}, Connector: "and"},
		},
		GroupBy: []model.QBColumn{{Table: "u", Column: "id"}, {Table: "u", Column: "name"}},
		Having: []model.QBCondition{{
			Table: "o", Column: "id", Aggregate: "count", Operator: "gt",
			Value: model.QBValue{Kind: "number", Value: "1"},
		}},
		OrderBy: []model.QBOrder{{Table: "u", Column: "name"}},
		Limit:   20, Offset: 40,
	}
}

func TestBuildPerDialect(t *testing.T) {
	cases := map[string][]string{
		"sqlite": {
			`SELECT "u"."id", "u"."name" AS "user name", COUNT("o"."id") AS "orders"`,
			`FROM "users" AS "u" LEFT JOIN "orders" AS "o" ON "o"."user_id" = "u"."id"`,
			`WHERE (("u"."name" LIKE '%Aye%' ESCAPE '\') AND ("u"."balance" >= 10.5))`,
			`GROUP BY "u"."id", "u"."name" HAVING (COUNT("o"."id") > 1)`,
			`ORDER BY "u"."name" ASC LIMIT 20 OFFSET 40`,
		},
		"mysql": {
			"SELECT `u`.`id`, `u`.`name` AS `user name`, COUNT(`o`.`id`) AS `orders`",
			"FROM `users` AS `u` LEFT JOIN `orders` AS `o` ON `o`.`user_id` = `u`.`id`",
			`WHERE ((` + "`u`.`name`" + ` LIKE '%Aye%' ESCAPE '\\') AND (` + "`u`.`balance`" + ` >= 10.5))`,
			"ORDER BY `u`.`name` ASC LIMIT 20 OFFSET 40",
		},
		"postgres": {
			`SELECT "u"."id", "u"."name" AS "user name", COUNT("o"."id") AS "orders"`,
			`FROM "users" AS "u" LEFT JOIN "orders" AS "o" ON "o"."user_id" = "u"."id"`,
			`ORDER BY "u"."name" ASC LIMIT 20 OFFSET 40`,
		},
		"sqlserver": {
			`SELECT [u].[id], [u].[name] AS [user name], COUNT([o].[id]) AS [orders]`,
			`FROM [users] AS [u] LEFT JOIN [orders] AS [o] ON [o].[user_id] = [u].[id]`,
			`ORDER BY [u].[name] ASC OFFSET 40 ROWS FETCH NEXT 20 ROWS ONLY`,
		},
	}
	for dialect, wants := range cases {
		result, err := Build(sampleRequest(dialect))
		if err != nil {
			t.Fatalf("%s: %v", dialect, err)
		}
		if result.Dialect != dialect {
			t.Fatalf("%s dialect = %s", dialect, result.Dialect)
		}
		for _, want := range wants {
			if !strings.Contains(result.SQL, want) {
				t.Errorf("%s SQL missing %q:\n%s", dialect, want, result.SQL)
			}
		}
	}
	// Parameterized placeholders per dialect + param order.
	pg, err := Build(sampleRequest("postgres"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pg.ParameterizedSQL, "LIKE $1") ||
		!strings.Contains(pg.ParameterizedSQL, ">= $2") ||
		!strings.Contains(pg.ParameterizedSQL, "> $3") {
		t.Fatalf("pg parameterized = %s", pg.ParameterizedSQL)
	}
	if len(pg.Params) != 3 || pg.Params[0].Value != "%Aye%" ||
		pg.Params[1].Value != "10.5" || pg.Params[2].Value != "1" {
		t.Fatalf("pg params = %+v", pg.Params)
	}
	ms, err := Build(sampleRequest("sqlserver"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ms.ParameterizedSQL, "LIKE @p1") {
		t.Fatalf("sqlserver parameterized = %s", ms.ParameterizedSQL)
	}
	my, err := Build(sampleRequest("mysql"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(my.ParameterizedSQL, "LIKE ?") {
		t.Fatalf("mysql parameterized = %s", my.ParameterizedSQL)
	}
}

func TestBuildDefaultsAndOperators(t *testing.T) {
	result, err := Build(model.QueryBuilderRequest{
		Dialect: "sqlite", Table: "users", Distinct: true,
		Where: []model.QBCondition{
			{Column: "id", Operator: "in", Values: []model.QBValue{
				{Kind: "number", Value: "1"}, {Kind: "number", Value: "2"}}},
			{Column: "name", Operator: "isnull", Connector: "or"},
			{Column: "balance", Operator: "between",
				Value:  model.QBValue{Kind: "number", Value: "1"},
				Value2: model.QBValue{Kind: "number", Value: "9"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `SELECT DISTINCT * FROM "users" WHERE ((("id" IN (1, 2)) OR ("name" IS NULL)) AND ("balance" BETWEEN 1 AND 9))`
	if result.SQL != want {
		t.Fatalf("sql = %s\nwant %s", result.SQL, want)
	}
	// SQL Server limit without order gets ORDER BY (SELECT NULL).
	ms, err := Build(model.QueryBuilderRequest{
		Dialect: "sqlserver", Schema: "dbo", Table: "users", Limit: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if ms.SQL != `SELECT * FROM [dbo].[users] ORDER BY (SELECT NULL) OFFSET 0 ROWS FETCH NEXT 5 ROWS ONLY` {
		t.Fatalf("sqlserver sql = %s", ms.SQL)
	}
	// Bool + count-distinct + cross join.
	pg, err := Build(model.QueryBuilderRequest{
		Dialect: "postgres", Table: "users",
		Columns: []model.QBColumn{{Column: "org_id", Aggregate: "count-distinct"}},
		Joins:   []model.QBJoin{{Type: "cross", Table: "orgs"}},
		Where: []model.QBCondition{{Column: "active", Operator: "eq",
			Value: model.QBValue{Kind: "bool", Value: "true"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pg.SQL, `COUNT(DISTINCT "org_id")`) ||
		!strings.Contains(pg.SQL, `CROSS JOIN "orgs"`) ||
		!strings.Contains(pg.SQL, `"active" = TRUE`) {
		t.Fatalf("pg sql = %s", pg.SQL)
	}
}

func TestBuildEscapingAndValidation(t *testing.T) {
	// Injection attempt in a text value stays inert data.
	result, err := Build(model.QueryBuilderRequest{
		Dialect: "sqlite", Table: "users",
		Where: []model.QBCondition{{Column: "name", Operator: "eq",
			Value: model.QBValue{Kind: "text", Value: "x'; DROP TABLE users; --"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.SQL, `'x''; DROP TABLE users; --'`) {
		t.Fatalf("escaped sql = %s", result.SQL)
	}
	// Identifier quoting escapes embedded quotes.
	result, err = Build(model.QueryBuilderRequest{
		Dialect: "mysql", Table: "we`ird",
		Columns: []model.QBColumn{{Column: "a`b"}},
	})
	if err != nil || !strings.Contains(result.SQL, "`we``ird`") ||
		!strings.Contains(result.SQL, "`a``b`") {
		t.Fatalf("ident sql = %s err=%v", result.SQL, err)
	}
	oracleRes, err := Build(model.QueryBuilderRequest{
		Dialect: "oracle", Table: "USERS", Limit: 10, Offset: 20,
		Where: []model.QBCondition{{Column: "NAME", Operator: "eq",
			Value: model.QBValue{Value: "Aye"}}},
	})
	if err != nil {
		t.Fatalf("oracle build: %v", err)
	}
	if oracleRes.SQL != `SELECT * FROM "USERS" WHERE ("NAME" = 'Aye') ORDER BY 1 OFFSET 20 ROWS FETCH NEXT 10 ROWS ONLY` {
		t.Fatalf("oracle sql = %s", oracleRes.SQL)
	}
	bad := []model.QueryBuilderRequest{
		{Dialect: "duckdb", Table: "users"},
		{Dialect: "sqlite"},
		{Dialect: "sqlite", Table: "users", Limit: -1},
		{Dialect: "sqlite", Table: "users", Offset: 5},
		{Dialect: "sqlite", Table: "users", Columns: []model.QBColumn{
			{Column: "id", Aggregate: "median"}}},
		{Dialect: "sqlite", Table: "users", Where: []model.QBCondition{
			{Column: "id", Operator: "regex", Value: model.QBValue{Value: "x"}}}},
		{Dialect: "sqlite", Table: "users", Where: []model.QBCondition{
			{Column: "id", Operator: "eq", Value: model.QBValue{Kind: "number", Value: "1; DROP"}}}},
		{Dialect: "sqlite", Table: "users", Where: []model.QBCondition{
			{Column: "name", Operator: "ilike", Value: model.QBValue{Value: "%a%"}}}},
		{Dialect: "sqlite", Table: "users", Joins: []model.QBJoin{
			{Type: "outer", Table: "orgs"}}},
		{Dialect: "sqlite", Table: "users", Where: []model.QBCondition{
			{Column: "id", Operator: "in"}}},
	}
	for i, req := range bad {
		if _, err := Build(req); err == nil {
			t.Errorf("bad case %d accepted: %+v", i, req)
		}
	}
}

// Generated SQLite SQL actually runs.
func TestBuildSQLiteExecutes(t *testing.T) {
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "qb.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, stmt := range []string{
		`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, balance REAL)`,
		`INSERT INTO users VALUES (1, 'Aye Chan', 20), (2, 'Bo Bo', 5), (3, 'Aye May', 30)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	result, err := Build(model.QueryBuilderRequest{
		Dialect: "sqlite", Table: "users",
		Columns: []model.QBColumn{{Column: "name"}},
		Where: []model.QBCondition{
			{Column: "name", Operator: "contains", Value: model.QBValue{Value: "Aye"}},
			{Column: "balance", Operator: "gte", Value: model.QBValue{Kind: "number", Value: "25"}},
		},
		OrderBy: []model.QBOrder{{Column: "name"}}, Limit: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query(result.SQL)
	if err != nil {
		t.Fatalf("generated SQL failed: %v\n%s", err, result.SQL)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	if len(names) != 1 || names[0] != "Aye May" {
		t.Fatalf("names = %v (sql %s)", names, result.SQL)
	}
}
