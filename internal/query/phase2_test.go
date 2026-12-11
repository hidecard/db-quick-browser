package query

import (
	"math/big"
	"strings"
	"testing"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"

	"github.com/jackc/pgx/v5/pgtype"
)

func phase2Detail() model.TableDetail {
	return model.TableDetail{
		Table: model.TableInfo{Name: "users", Type: "table"},
		Columns: []model.ColumnInfo{
			{Name: "id", Type: "uuid", PK: true, PKPosition: 1},
			{Name: "name", Type: "character varying(255)"},
			{Name: "email", Type: "citext"},
			{Name: "meta", Type: "jsonb"},
			{Name: "balance", Type: "numeric(10,2)"},
		},
	}
}

func TestBuildPageQueryPostgresGolden(t *testing.T) {
	sqlText, args, err := BuildPageQuery(drivers.Postgres{Schema: "public"}, phase2Detail(),
		model.PageRequest{Table: "users", Page: 1, PageSize: 10, Search: "ark",
			Filters: []model.Filter{{Column: "name", Operator: "eq", Value: "Arkar"}}})
	if err != nil {
		t.Fatal(err)
	}
	want := `SELECT "id", "name", "email", "meta", "balance" FROM "users" WHERE "name" = $1 AND ` +
		`("id"::text ILIKE $2 ESCAPE '\' OR "name" ILIKE $3 ESCAPE '\' OR ` +
		`"email" ILIKE $4 ESCAPE '\' OR "meta"::text ILIKE $5 ESCAPE '\') ` +
		`ORDER BY "id" ASC LIMIT $6 OFFSET $7`
	if sqlText != want {
		t.Fatalf("sql =\n%s\nwant\n%s", sqlText, want)
	}
	if len(args) != 7 || args[0] != "Arkar" || args[1] != "%ark%" || args[5] != 11 || args[6] != 0 {
		t.Fatalf("args = %v", args)
	}
}

func TestBuildPageQueryMySQLGolden(t *testing.T) {
	detail := model.TableDetail{
		Table: model.TableInfo{Name: "users", Type: "table"},
		Columns: []model.ColumnInfo{
			{Name: "id", Type: "bigint", PK: true, PKPosition: 1},
			{Name: "name", Type: "varchar(255)"},
			{Name: "bio", Type: "text"},
			{Name: "balance", Type: "decimal(10,2)"},
		},
	}
	sqlText, args, err := BuildPageQuery(drivers.MySQL{}, detail,
		model.PageRequest{Table: "users", Page: 2, PageSize: 5, Search: "a_b"})
	if err != nil {
		t.Fatal(err)
	}
	want := "SELECT `id`, `name`, `bio`, `balance` FROM `users` WHERE " +
		"(`name` LIKE ? ESCAPE '\\\\' OR `bio` LIKE ? ESCAPE '\\\\') " +
		"ORDER BY `id` ASC LIMIT ? OFFSET ?"
	if sqlText != want {
		t.Fatalf("sql =\n%s\nwant\n%s", sqlText, want)
	}
	if len(args) != 4 || args[0] != `%a\_b%` || args[2] != 6 || args[3] != 5 {
		t.Fatalf("args = %v", args)
	}
}

func TestToCellPhase2Types(t *testing.T) {
	uuidBytes := [16]byte{0x55, 0x0e, 0x84, 0x00, 0xe2, 0x9b, 0x41, 0xd4,
		0xa7, 0x16, 0x44, 0x66, 0x55, 0x44, 0x00, 0x00}
	cases := []struct {
		value    any
		declared string
		kind     string
		want     string
	}{
		// PostgreSQL uuid as [16]byte.
		{uuidBytes, "uuid", "uuid", "550e8400-e29b-41d4-a716-446655440000"},
		{uuidBytes[:], "uuid", "uuid", "550e8400-e29b-41d4-a716-446655440000"},
		{"550e8400-e29b-41d4-a716-446655440000", "uuid", "uuid", "550e8400-e29b-41d4-a716-446655440000"},
		// MySQL DECIMAL / JSON / text arrive as []byte.
		{[]byte("1500.50"), "decimal(10,2)", "decimal", "1500.50"},
		{[]byte(`{"tier":"gold"}`), "json", "json", `{"tier":"gold"}`},
		{[]byte("Arkar"), "varchar(255)", "text", "Arkar"},
		{[]byte("hello"), "char(10)", "text", "hello"},
		// MySQL BIT(8).
		{[]byte{0x05}, "bit(8)", "int", "5"},
		{[]byte{0x01, 0x00}, "bit(16)", "int", "256"},
		// String-typed declared kinds.
		{"99.99", "numeric(10,2)", "decimal", "99.99"},
		{"t", "boolean", "bool", "true"},
		{"f", "boolean", "bool", "false"},
		{true, "boolean", "bool", "true"},
		{int32(7), "integer", "int", "7"},
	}
	for _, tc := range cases {
		cell := ToCell(tc.value, tc.declared)
		if cell.Kind != tc.kind || cell.Value != tc.want {
			t.Errorf("ToCell(%#v, %q) = %+v, want kind=%s value=%s",
				tc.value, tc.declared, cell, tc.kind, tc.want)
		}
	}

	// pgtype.Numeric via driver.Valuer unwrap, with and without metadata.
	numeric := pgtype.Numeric{Int: big.NewInt(150050), Exp: -2, Valid: true}
	for _, declared := range []string{"numeric(10,2)", ""} {
		cell := ToCell(numeric, declared)
		if cell.Kind != "decimal" || cell.Value != "1500.50" {
			t.Errorf("ToCell(pgtype.Numeric, %q) = %+v", declared, cell)
		}
	}
	if cell := ToCell(pgtype.Numeric{Valid: false}, "numeric"); cell.Kind != "null" {
		t.Errorf("invalid numeric = %+v, want null", cell)
	}
	pgUUID := pgtype.UUID{Bytes: uuidBytes, Valid: true}
	if cell := ToCell(pgUUID, ""); cell.Kind != "uuid" ||
		cell.Value != "550e8400-e29b-41d4-a716-446655440000" {
		t.Errorf("pgtype.UUID = %+v", cell)
	}

	// Blob bytes still preview-only.
	blob := ToCell([]byte{0x01, 0x02}, "blob")
	if blob.Kind != "bytes" || !strings.HasPrefix(blob.Preview, "0x") {
		t.Errorf("blob = %+v", blob)
	}
}
