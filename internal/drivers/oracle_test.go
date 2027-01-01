package drivers

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"dbquickbrowser/internal/model"
)

func TestOracleQuotePlaceholderSearch(t *testing.T) {
	d := Oracle{Username: "app"}
	if got := d.QuoteIdent(`weird"name`); got != `"weird""name"` {
		t.Fatalf("QuoteIdent = %s", got)
	}
	if got := d.Placeholder(3); got != ":3" {
		t.Fatalf("Placeholder = %s", got)
	}
	expr := d.SearchExpr(model.ColumnInfo{Name: "NAME", Type: "VARCHAR2(50)"}, ":1")
	if expr != `UPPER("NAME") LIKE UPPER(:1) ESCAPE '\'` {
		t.Fatalf("SearchExpr = %s", expr)
	}
	if got := d.PageClause(":2", ":1", false); got !=
		" ORDER BY 1 OFFSET :1 ROWS FETCH NEXT :2 ROWS ONLY" {
		t.Fatalf("PageClause no order = %s", got)
	}
	if got := d.PageClause("20", "0", true); got !=
		" OFFSET 0 ROWS FETCH NEXT 20 ROWS ONLY" {
		t.Fatalf("PageClause with order = %s", got)
	}
	if got := LimitSuffix(d, 5, false); !strings.Contains(got, "FETCH NEXT 5") {
		t.Fatalf("LimitSuffix = %s", got)
	}
	if d.owner() != "APP" {
		t.Fatalf("owner default = %s", d.owner())
	}
	if got := (Oracle{Schema: "HR", Username: "app"}).owner(); got != "HR" {
		t.Fatalf("owner schema = %s", got)
	}
}

func TestOracleDSN(t *testing.T) {
	p := model.Profile{
		Driver: "oracle", Host: "db.example.com", Port: 1521,
		Database: "FREEPDB1", Username: "app", TLSMode: "preferred",
		ConnectTimeoutSec: 7,
	}
	dsn, err := BuildOracleDSN(p, "p@ss:word/with?chars")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme != "oracle" || u.Host != "db.example.com:1521" ||
		u.Path != "/FREEPDB1" {
		t.Fatalf("dsn = %s", u.Redacted())
	}
	if pw, _ := u.User.Password(); pw != "p@ss:word/with?chars" {
		t.Fatal("password did not round-trip")
	}
	q := u.Query()
	if q.Get("connect timeout") != "7" || q.Get("ssl") != "" {
		t.Fatalf("preferred dsn query = %v", q)
	}
	// Required = TCPS verified, wallet from TLSCAPath.
	p.TLSMode, p.TLSCAPath = "required", "/tmp/wallet"
	dsn, err = BuildOracleDSN(p, "x")
	if err != nil {
		t.Fatal(err)
	}
	u, _ = url.Parse(dsn)
	q = u.Query()
	if q.Get("ssl") != "true" || q.Get("ssl verify") != "true" ||
		q.Get("wallet") != "/tmp/wallet" {
		t.Fatalf("required dsn query = %v", q)
	}
	// SID form.
	p.TLSMode, p.Database = "disable", "sid:ORCL"
	dsn, err = BuildOracleDSN(p, "x")
	if err != nil {
		t.Fatal(err)
	}
	u, _ = url.Parse(dsn)
	if u.Query().Get("SID") != "ORCL" || u.Path != "/" {
		t.Fatalf("sid dsn = %s", u.Redacted())
	}
	p.TLSMode = "bogus"
	if _, err := BuildOracleDSN(p, "x"); err == nil {
		t.Fatal("bogus TLS mode accepted")
	}
}

func TestOracleClassifyAndTypes(t *testing.T) {
	d := Oracle{}
	cases := map[string]StmtKind{
		"SELECT * FROM t FETCH FIRST 10 ROWS ONLY":                       KindSelect,
		"SELECT * FROM t FOR UPDATE":                                     KindOther,
		"BEGIN pkg.do_thing; END;":                                       KindOther,
		"DECLARE x NUMBER; BEGIN NULL; END;":                             KindOther,
		"MERGE INTO t USING s ON (1=1) WHEN MATCHED THEN UPDATE SET a=1": KindUpdate,
		"INSERT INTO t VALUES (1)":                                       KindInsert,
		"CREATE TABLE t (id NUMBER)":                                     KindDDL,
		"COMMIT":                                                         KindOther,
		"SELECT 'for update' FROM dual":                                  KindSelect,
	}
	for sqlText, want := range cases {
		if got := d.Classify(sqlText); got != want {
			t.Errorf("Classify(%q) = %s, want %s", sqlText, got, want)
		}
	}
	prec := func(n int64) sql.NullInt64 { return sql.NullInt64{Int64: n, Valid: true} }
	none := sql.NullInt64{}
	types := []struct {
		name       string
		dataLength int64
		charLength int64
		precision  sql.NullInt64
		scale      sql.NullInt64
		want       string
	}{
		{"VARCHAR2", 400, 100, none, none, "VARCHAR2(100)"},
		{"NUMBER", 22, 0, prec(10), prec(2), "NUMBER(10,2)"},
		{"NUMBER", 22, 0, prec(19), prec(0), "NUMBER(19)"},
		{"NUMBER", 22, 0, none, none, "NUMBER"},
		{"RAW", 16, 0, none, none, "RAW(16)"},
		{"TIMESTAMP(6)", 11, 0, none, none, "TIMESTAMP(6)"},
		{"CLOB", 4000, 0, none, none, "CLOB"},
		{"DATE", 7, 0, none, none, "DATE"},
	}
	for _, tc := range types {
		if got := oracleTypeName(tc.name, tc.dataLength, tc.charLength,
			tc.precision, tc.scale); got != tc.want {
			t.Errorf("type %s = %s, want %s", tc.name, got, tc.want)
		}
	}
	if got := oracleFKAction("SET NULL"); got != "SET NULL" {
		t.Fatalf("fk action = %s", got)
	}
	if got := oracleFKAction(""); got != "NO ACTION" {
		t.Fatalf("fk action empty = %s", got)
	}
}

func TestParseOracleURL(t *testing.T) {
	p, password, err := ParseConnectionURL(
		"oracle://app:s3cret@db.example.com:1521/FREEPDB1?schema=HR")
	if err != nil {
		t.Fatal(err)
	}
	if p.Driver != "oracle" || p.Port != 1521 || p.Database != "FREEPDB1" ||
		p.Schema != "HR" || p.TLSMode != "preferred" || password != "s3cret" {
		t.Fatalf("profile = %+v password set=%v", p, password != "")
	}
	p, _, err = ParseConnectionURL("oracle://app@127.0.0.1/?sid=ORCL&ssl=true&ssl+verify=true")
	if err != nil {
		t.Fatal(err)
	}
	if p.Database != "sid:ORCL" || p.TLSMode != "required" || p.Port != 1521 {
		t.Fatalf("profile = %+v", p)
	}
}

// Live Oracle test: set DBQB_TEST_ORACLE_HOST (plus PORT/USER/
// PASS/SERVICE) for a throwaway schema, e.g. the gvenzl
// oracle-free CI container (app user in FREEPDB1).
func TestLiveOracle(t *testing.T) {
	host := os.Getenv("DBQB_TEST_ORACLE_HOST")
	if host == "" {
		t.Skip("DBQB_TEST_ORACLE_HOST not set")
	}
	port, _ := strconv.Atoi(os.Getenv("DBQB_TEST_ORACLE_PORT"))
	if port == 0 {
		port = 1521
	}
	envOr := func(key, fallback string) string {
		if v := os.Getenv(key); v != "" {
			return v
		}
		return fallback
	}
	profile := model.Profile{
		Name: "live-oracle", Driver: "oracle", Host: host, Port: port,
		Database:          envOr("DBQB_TEST_ORACLE_SERVICE", "FREEPDB1"),
		Username:          envOr("DBQB_TEST_ORACLE_USER", "dbqb"),
		TLSMode:           "disable",
		ConnectTimeoutSec: 10, QueryTimeoutSec: 30,
	}
	password := os.Getenv("DBQB_TEST_ORACLE_PASS")
	if password == "" {
		t.Skip("DBQB_TEST_ORACLE_PASS not set (no default password; see SECURITY.md)")
	}
	d := Oracle{Username: profile.Username}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	db, err := d.Open(profile, password)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("ping: %v", err)
	}
	version, err := d.ServerVersion(ctx, db)
	if err != nil || version == "" {
		t.Fatalf("version = %q %v", version, err)
	}
	t.Logf("server version: %s", version)
	drop := func() {
		_, _ = db.ExecContext(context.Background(),
			"DROP TABLE dbqb_orders CASCADE CONSTRAINTS")
		_, _ = db.ExecContext(context.Background(),
			"DROP TABLE dbqb_users CASCADE CONSTRAINTS")
	}
	drop()
	defer drop()
	ddl := []string{
		`CREATE TABLE dbqb_users (
			id NUMBER GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
			name VARCHAR2(100) NOT NULL,
			email VARCHAR2(200) NULL,
			balance NUMBER(10,2) DEFAULT 0 NOT NULL)`,
		`CREATE TABLE dbqb_orders (
			id NUMBER GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
			user_id NUMBER NOT NULL REFERENCES dbqb_users(id) ON DELETE CASCADE,
			total NUMBER(10,2) DEFAULT 0 NOT NULL)`,
		"CREATE INDEX ix_orders_user ON dbqb_orders(user_id)",
		"INSERT INTO dbqb_users(name, email, balance) VALUES ('Aye', 'aye@example.com', 12.50)",
		"INSERT INTO dbqb_users(name, email) VALUES ('Bo', NULL)",
	}
	for _, stmt := range ddl {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("ddl %q: %v", stmt, err)
		}
	}
	tables, err := d.ListTables(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, table := range tables {
		if table.Name == "DBQB_USERS" {
			found = true
		}
	}
	if !found {
		t.Fatalf("DBQB_USERS not in tables %+v", tables)
	}
	cols, err := d.ListColumns(ctx, db, "DBQB_USERS")
	if err != nil || len(cols) != 4 || !cols[0].PK ||
		cols[1].Type != "VARCHAR2(100)" || cols[3].Type != "NUMBER(10,2)" {
		t.Fatalf("columns = %+v err=%v", cols, err)
	}
	indexes, err := d.ListIndexes(ctx, db, "DBQB_ORDERS")
	if err != nil || len(indexes) == 0 {
		t.Fatalf("indexes = %+v err=%v", indexes, err)
	}
	fks, err := d.ListForeignKeys(ctx, db, "DBQB_ORDERS")
	if err != nil || len(fks) != 1 || fks[0].ToTable != "DBQB_USERS" ||
		fks[0].OnDelete != "CASCADE" {
		t.Fatalf("fks = %+v err=%v", fks, err)
	}
	incoming, err := d.ListIncomingForeignKeys(ctx, db, "DBQB_USERS")
	if err != nil || len(incoming) != 1 || incoming[0].FromTable != "DBQB_ORDERS" {
		t.Fatalf("incoming = %+v err=%v", incoming, err)
	}
	// OFFSET/FETCH paging with :N binds.
	var name string
	err = db.QueryRowContext(ctx,
		`SELECT "NAME" FROM "DBQB_USERS" ORDER BY "ID" OFFSET :1 ROWS FETCH NEXT :2 ROWS ONLY`,
		1, 1).Scan(&name)
	if err != nil || name != "Bo" {
		t.Fatalf("paging = %q %v", name, err)
	}
	// Read-only: single-connection pool + SET TRANSACTION READ
	// ONLY must make the database itself refuse DML.
	roProfile := profile
	roProfile.ReadOnly = true
	roDB, err := d.Open(roProfile, password)
	if err != nil {
		t.Fatal(err)
	}
	defer roDB.Close()
	if err := roDB.PingContext(ctx); err != nil {
		t.Fatalf("ro ping: %v", err)
	}
	if err := d.ApplyReadOnly(ctx, roDB); err != nil {
		t.Fatalf("ApplyReadOnly: %v", err)
	}
	var count int64
	if err := roDB.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM dbqb_users").Scan(&count); err != nil || count != 2 {
		t.Fatalf("ro count = %d %v", count, err)
	}
	if _, err := roDB.ExecContext(ctx,
		"UPDATE dbqb_users SET name = 'x' WHERE id = 1"); err == nil {
		t.Fatal("read-only Oracle transaction allowed UPDATE")
	} else {
		t.Logf("read-only UPDATE refused as expected: %v", err)
	}
}
