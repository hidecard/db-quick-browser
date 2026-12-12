package drivers

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"dbquickbrowser/internal/model"
)

func TestSQLServerQuotePlaceholderSearch(t *testing.T) {
	d := SQLServer{}
	if got := d.QuoteIdent("weird]name"); got != "[weird]]name]" {
		t.Fatalf("QuoteIdent = %s", got)
	}
	if got := d.Placeholder(3); got != "@p3" {
		t.Fatalf("Placeholder = %s", got)
	}
	expr := d.SearchExpr(model.ColumnInfo{Name: "na]me", Type: "nvarchar(50)"}, "@p1")
	if expr != `[na]]me] LIKE @p1 ESCAPE '\'` {
		t.Fatalf("SearchExpr = %s", expr)
	}
	if got := d.PageClause("@p2", "@p1", false); got !=
		" ORDER BY (SELECT NULL) OFFSET @p1 ROWS FETCH NEXT @p2 ROWS ONLY" {
		t.Fatalf("PageClause no order = %s", got)
	}
	if got := d.PageClause("20", "0", true); got !=
		" OFFSET 0 ROWS FETCH NEXT 20 ROWS ONLY" {
		t.Fatalf("PageClause with order = %s", got)
	}
	if got := LimitSuffix(d, 5, false); !strings.Contains(got, "FETCH NEXT 5") {
		t.Fatalf("LimitSuffix = %s", got)
	}
	if got := LimitSuffix(SQLite{}, 5, false); got != " LIMIT 5" {
		t.Fatalf("LimitSuffix sqlite = %s", got)
	}
}

func TestSQLServerDSN(t *testing.T) {
	p := model.Profile{
		Driver: "sqlserver", Host: "db.example.com", Port: 1433,
		Database: "shop", Username: "app", TLSMode: "required",
		TLSCAPath: "/tmp/ca.pem", ConnectTimeoutSec: 7,
	}
	dsn, err := BuildSQLServerDSN(p, "p@ss:word/with?chars")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme != "sqlserver" || u.Host != "db.example.com:1433" {
		t.Fatalf("dsn host = %s", u.Redacted())
	}
	if pw, _ := u.User.Password(); pw != "p@ss:word/with?chars" {
		t.Fatalf("password did not round-trip")
	}
	q := u.Query()
	if q.Get("database") != "shop" || q.Get("encrypt") != "true" ||
		q.Get("TrustServerCertificate") != "false" ||
		q.Get("certificate") != "/tmp/ca.pem" ||
		q.Get("connection timeout") != "7" {
		t.Fatalf("dsn query = %v", q)
	}
	if strings.Contains(u.Redacted(), "p@ss") {
		t.Fatalf("redacted DSN leaks password: %s", u.Redacted())
	}

	// Preferred = encrypted but unverified; disable = plain;
	// read-only adds ApplicationIntent only with a database.
	p.TLSMode, p.TLSCAPath, p.ReadOnly = "preferred", "", true
	dsn, err = BuildSQLServerDSN(p, "x")
	if err != nil {
		t.Fatal(err)
	}
	u, _ = url.Parse(dsn)
	if u.Query().Get("TrustServerCertificate") != "true" ||
		u.Query().Get("ApplicationIntent") != "ReadOnly" {
		t.Fatalf("preferred/read-only dsn query = %v", u.Query())
	}
	p.TLSMode, p.Database = "disable", ""
	dsn, err = BuildSQLServerDSN(p, "x")
	if err != nil {
		t.Fatal(err)
	}
	u, _ = url.Parse(dsn)
	if u.Query().Get("encrypt") != "disable" ||
		u.Query().Get("ApplicationIntent") != "" {
		t.Fatalf("disable dsn query = %v", u.Query())
	}
	p.TLSMode = "bogus"
	if _, err := BuildSQLServerDSN(p, "x"); err == nil {
		t.Fatal("bogus TLS mode accepted")
	} else if strings.Contains(err.Error(), "x") && strings.Contains(err.Error(), "password") {
		t.Fatalf("error leaks secret context: %v", err)
	}
}

func TestSQLServerClassifyAndTypes(t *testing.T) {
	d := SQLServer{}
	cases := map[string]StmtKind{
		"SELECT TOP 10 * FROM t": KindSelect,
		"MERGE INTO t USING s ON 1=1 WHEN MATCHED THEN UPDATE SET a=1": KindUpdate,
		"EXEC dbo.DoThing":         KindOther,
		"-- note\nEXECUTE sp_who":  KindOther,
		"DELETE FROM t WHERE id=1": KindDelete,
		"CREATE TABLE t (id int)":  KindDDL,
	}
	for sqlText, want := range cases {
		if got := d.Classify(sqlText); got != want {
			t.Errorf("Classify(%q) = %s, want %s", sqlText, got, want)
		}
	}
	types := []struct {
		name  string
		max   int
		prec  int
		scale int
		want  string
	}{
		{"nvarchar", 200, 0, 0, "nvarchar(100)"},
		{"varchar", -1, 0, 0, "varchar(max)"},
		{"decimal", 9, 18, 2, "decimal(18,2)"},
		{"datetime2", 8, 0, 7, "datetime2(7)"},
		{"int", 4, 10, 0, "int"},
	}
	for _, tc := range types {
		if got := sqlServerTypeName(tc.name, tc.max, tc.prec, tc.scale); got != tc.want {
			t.Errorf("type %s = %s, want %s", tc.name, got, tc.want)
		}
	}
	if got := sqlServerFKAction("SET_NULL"); got != "SET NULL" {
		t.Fatalf("fk action = %s", got)
	}
}

func TestParseSQLServerURL(t *testing.T) {
	p, password, err := ParseConnectionURL(
		"sqlserver://app:s3cret@db.example.com:1433?database=shop&encrypt=true&TrustServerCertificate=false")
	if err != nil {
		t.Fatal(err)
	}
	if p.Driver != "sqlserver" || p.Port != 1433 || p.Database != "shop" ||
		p.Schema != "dbo" || p.TLSMode != "required" || password != "s3cret" {
		t.Fatalf("profile = %+v password set=%v", p, password != "")
	}
	p, _, err = ParseConnectionURL("mssql://app@127.0.0.1/shop2?encrypt=disable")
	if err != nil {
		t.Fatal(err)
	}
	if p.Database != "shop2" || p.TLSMode != "disable" || p.Port != 1433 {
		t.Fatalf("profile = %+v", p)
	}
}

// Live SQL Server test: set DBQB_TEST_MSSQL_DSN to a go-mssqldb
// DSN for a throwaway database, e.g.
// sqlserver://sa:pass@127.0.0.1:1433?database=dbqb_test&encrypt=disable
func TestLiveSQLServer(t *testing.T) {
	dsn := os.Getenv("DBQB_TEST_MSSQL_DSN")
	if dsn == "" {
		t.Skip("DBQB_TEST_MSSQL_DSN not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	db, err := sql.Open("sqlserver", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("ping: %v", err)
	}
	d := SQLServer{Schema: "dbo"}
	version, err := d.ServerVersion(ctx, db)
	if err != nil || version == "" {
		t.Fatalf("version = %q %v", version, err)
	}
	t.Logf("server version: %s", version)
	ddl := []string{
		"DROP TABLE IF EXISTS dbo.dbqb_orders",
		"DROP TABLE IF EXISTS dbo.dbqb_users",
		`CREATE TABLE dbo.dbqb_users (
			id int IDENTITY(1,1) PRIMARY KEY,
			name nvarchar(100) NOT NULL,
			email nvarchar(200) NULL)`,
		`CREATE TABLE dbo.dbqb_orders (
			id int IDENTITY(1,1) PRIMARY KEY,
			user_id int NOT NULL REFERENCES dbo.dbqb_users(id),
			total decimal(10,2) NOT NULL DEFAULT 0)`,
		"CREATE INDEX ix_orders_user ON dbo.dbqb_orders(user_id)",
		"INSERT INTO dbo.dbqb_users(name, email) VALUES (N'Aye', N'aye@example.com'), (N'Bo', NULL)",
	}
	for _, stmt := range ddl {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("ddl %q: %v", stmt, err)
		}
	}
	defer func() {
		_, _ = db.ExecContext(context.Background(), "DROP TABLE IF EXISTS dbo.dbqb_orders")
		_, _ = db.ExecContext(context.Background(), "DROP TABLE IF EXISTS dbo.dbqb_users")
	}()
	tables, err := d.ListTables(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, table := range tables {
		if table.Name == "dbqb_users" {
			found = true
		}
	}
	if !found {
		t.Fatalf("dbqb_users not in tables %+v", tables)
	}
	cols, err := d.ListColumns(ctx, db, "dbqb_users")
	if err != nil || len(cols) != 3 || !cols[0].PK || cols[1].Type != "nvarchar(100)" {
		t.Fatalf("columns = %+v err=%v", cols, err)
	}
	indexes, err := d.ListIndexes(ctx, db, "dbqb_orders")
	if err != nil || len(indexes) == 0 {
		t.Fatalf("indexes = %+v err=%v", indexes, err)
	}
	fks, err := d.ListForeignKeys(ctx, db, "dbqb_orders")
	if err != nil || len(fks) != 1 || fks[0].ToTable != "dbqb_users" {
		t.Fatalf("fks = %+v err=%v", fks, err)
	}
	incoming, err := d.ListIncomingForeignKeys(ctx, db, "dbqb_users")
	if err != nil || len(incoming) != 1 || incoming[0].FromTable != "dbqb_orders" {
		t.Fatalf("incoming = %+v err=%v", incoming, err)
	}
	if err := d.ApplyReadOnly(ctx, db); err != nil {
		t.Fatalf("ApplyReadOnly: %v", err)
	}
}
