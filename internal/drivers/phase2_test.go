package drivers

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dbquickbrowser/internal/model"

	"github.com/go-sql-driver/mysql"
)

func TestBuildMySQLConfig(t *testing.T) {
	cfg, err := BuildMySQLConfig(model.Profile{
		Host: "db.example.com", Port: 3307, Database: "shop", Username: "app",
		TLSMode: "preferred", ConnectTimeoutSec: 3, QueryTimeoutSec: 9,
	}, "s3cret")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Net != "tcp" || cfg.Addr != "db.example.com:3307" || cfg.DBName != "shop" ||
		cfg.User != "app" || cfg.Passwd != "s3cret" {
		t.Fatalf("cfg = %+v", cfg)
	}
	if !cfg.ParseTime || !cfg.AllowNativePasswords {
		t.Error("ParseTime/AllowNativePasswords must be on")
	}
	if cfg.Timeout != 3*time.Second || cfg.ReadTimeout != 9*time.Second || cfg.WriteTimeout != 9*time.Second {
		t.Errorf("timeouts = %v/%v/%v", cfg.Timeout, cfg.ReadTimeout, cfg.WriteTimeout)
	}
	if cfg.TLSConfig != "preferred" {
		t.Errorf("TLSConfig = %q, want preferred", cfg.TLSConfig)
	}
	if dsn := cfg.FormatDSN(); !strings.Contains(dsn, "charset=utf8mb4") {
		t.Errorf("DSN missing charset=utf8mb4: %s", dsn)
	}

	// Defaults: host/port/timeouts.
	cfg, err = BuildMySQLConfig(model.Profile{TLSMode: "disable"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != "127.0.0.1:3306" || cfg.TLSConfig != "" || cfg.Timeout != 5*time.Second {
		t.Fatalf("defaults cfg = %+v", cfg)
	}

	// required without CA -> "true" (verify against system roots).
	cfg, err = BuildMySQLConfig(model.Profile{TLSMode: "required"}, "")
	if err != nil || cfg.TLSConfig != "true" {
		t.Fatalf("required cfg TLS = %q err=%v", cfg.TLSConfig, err)
	}

	if _, err := BuildMySQLConfig(model.Profile{TLSMode: "bogus"}, ""); err == nil {
		t.Fatal("bogus TLS mode accepted")
	}
}

func TestBuildMySQLConfigSpecialCharPasswordRoundTrip(t *testing.T) {
	password := `p@ss:w/rd?#[]!$&'()*+,;= %`
	cfg, err := BuildMySQLConfig(model.Profile{
		Host: "127.0.0.1", Database: "shop", Username: "app", TLSMode: "disable",
	}, password)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := mysql.ParseDSN(cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Passwd != password {
		t.Fatalf("password round-trip = %q, want %q", parsed.Passwd, password)
	}
}

func TestBuildMySQLConfigCustomCA(t *testing.T) {
	caPath := writeTestCA(t)
	cfg, err := BuildMySQLConfig(model.Profile{
		Host: "db.example.com", TLSMode: "required", TLSCAPath: caPath,
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TLSConfig == "" || cfg.TLSConfig == "true" || cfg.TLSConfig == "preferred" {
		t.Fatalf("custom CA should register a named TLS config, got %q", cfg.TLSConfig)
	}
	// A second profile with the same CA gets a distinct registration.
	cfg2, err := BuildMySQLConfig(model.Profile{
		Host: "db.example.com", TLSMode: "required", TLSCAPath: caPath,
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if cfg2.TLSConfig == cfg.TLSConfig {
		t.Fatal("TLS config names must be unique per profile")
	}
	if _, err := BuildMySQLConfig(model.Profile{
		TLSMode: "required", TLSCAPath: filepath.Join(t.TempDir(), "missing.pem"),
	}, ""); err == nil {
		t.Fatal("missing CA file accepted")
	}
	bad := filepath.Join(t.TempDir(), "bad.pem")
	if err := os.WriteFile(bad, []byte("not a pem"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildMySQLConfig(model.Profile{TLSMode: "required", TLSCAPath: bad}, ""); err == nil {
		t.Fatal("invalid CA file accepted")
	}
}

// writeTestCA creates a self-signed CA cert PEM in a temp dir.
func writeTestCA(t *testing.T) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "dbqb test CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "ca.pem")
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	if err := os.WriteFile(path, pemBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestBuildPostgresDSN(t *testing.T) {
	dsn, err := BuildPostgresDSN(model.Profile{
		Host: "db.example.com", Port: 5433, Database: "shop", Username: "app",
		Schema: "tenant1", TLSMode: "preferred", ConnectTimeoutSec: 4, ReadOnly: true,
	}, "s3cret")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"postgres://app:s3cret@db.example.com:5433/shop",
		"sslmode=prefer", "connect_timeout=4", "application_name=db-quick-browser",
		"search_path=tenant1%2Cpublic", "default_transaction_read_only=on",
	} {
		if !strings.Contains(dsn, want) {
			t.Errorf("DSN %s missing %q", dsn, want)
		}
	}

	cases := []struct {
		profile model.Profile
		want    []string
		absent  []string
	}{
		{model.Profile{TLSMode: "disable"}, []string{"sslmode=disable", "search_path=public%2Cpublic"}, []string{"default_transaction_read_only"}},
		{model.Profile{TLSMode: "required"}, []string{"sslmode=require"}, nil},
		{model.Profile{TLSMode: "required", TLSCAPath: "/etc/ssl/ca.pem"},
			[]string{"sslmode=verify-ca", "sslrootcert=%2Fetc%2Fssl%2Fca.pem"}, nil},
		{model.Profile{}, []string{"sslmode=prefer", "connect_timeout=5"}, nil},
	}
	for _, tc := range cases {
		dsn, err := BuildPostgresDSN(tc.profile, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range tc.want {
			if !strings.Contains(dsn, want) {
				t.Errorf("profile %+v: DSN %s missing %q", tc.profile, dsn, want)
			}
		}
		for _, absent := range tc.absent {
			if strings.Contains(dsn, absent) {
				t.Errorf("profile %+v: DSN %s should not contain %q", tc.profile, dsn, absent)
			}
		}
	}
	if _, err := BuildPostgresDSN(model.Profile{TLSMode: "bogus"}, ""); err == nil {
		t.Fatal("bogus TLS mode accepted")
	}
}

func TestBuildPostgresDSNEscaping(t *testing.T) {
	dsn, err := BuildPostgresDSN(model.Profile{
		Host: "127.0.0.1", Database: "my db", Username: "user@corp", TLSMode: "disable",
	}, `p@ss:w/rd?#`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(dsn, "p@ss") || strings.Contains(dsn, "user@corp@") {
		t.Fatalf("credentials not escaped: %s", dsn)
	}
	// Round-trip through the URL parser pgx uses.
	profile, password, err := ParseConnectionURL(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if password != `p@ss:w/rd?#` || profile.Username != "user@corp" || profile.Database != "my db" {
		t.Fatalf("round-trip profile=%+v password=%q", profile, password)
	}
}

func TestParseConnectionURL(t *testing.T) {
	cases := []struct {
		raw      string
		driver   string
		host     string
		port     int
		database string
		username string
		password string
		tlsMode  string
		schema   string
		color    string
		readOnly bool
	}{
		{"postgres://app:secret@db.example.com:5433/shop?sslmode=require",
			"postgres", "db.example.com", 5433, "shop", "app", "secret", "required", "public", "local", false},
		{"postgresql://app@127.0.0.1/shop",
			"postgres", "127.0.0.1", 5432, "shop", "app", "", "preferred", "public", "local", false},
		{"postgres://app:secret@prod-db.example.com/shop?sslmode=verify-full&search_path=tenant1,public",
			"postgres", "prod-db.example.com", 5432, "shop", "app", "secret", "required", "tenant1", "prod", true},
		{"postgres://app:secret@staging.example.com/shop?schema=app2&sslmode=disable",
			"postgres", "staging.example.com", 5432, "shop", "app", "secret", "disable", "app2", "staging", false},
		{"mysql://root:pw@mysql.internal:3307/easyzay?tls=skip-verify",
			"mysql", "mysql.internal", 3307, "easyzay", "root", "pw", "preferred", "", "local", false},
		{"mysql://root@stage-mysql/easyzay",
			"mysql", "stage-mysql", 3306, "easyzay", "root", "", "preferred", "", "staging", false},
		{"mysql://root:pw@prod-mysql/easyzay?tls=true",
			"mysql", "prod-mysql", 3306, "easyzay", "root", "pw", "required", "", "prod", true},
	}
	for _, tc := range cases {
		p, password, err := ParseConnectionURL(tc.raw)
		if err != nil {
			t.Errorf("%s: %v", tc.raw, err)
			continue
		}
		if p.Driver != tc.driver || p.Host != tc.host || p.Port != tc.port ||
			p.Database != tc.database || p.Username != tc.username || password != tc.password ||
			p.TLSMode != tc.tlsMode || p.Schema != tc.schema || p.Color != tc.color ||
			p.ReadOnly != tc.readOnly {
			t.Errorf("%s:\n got %+v password=%q\nwant driver=%s host=%s port=%d db=%s user=%s tls=%s schema=%s color=%s ro=%v",
				tc.raw, p, password, tc.driver, tc.host, tc.port, tc.database, tc.username,
				tc.tlsMode, tc.schema, tc.color, tc.readOnly)
		}
		if p.Name == "" || p.ConnectTimeoutSec != 5 || p.QueryTimeoutSec != 30 {
			t.Errorf("%s: name/timeouts not set: %+v", tc.raw, p)
		}
		if p.Password != "" {
			t.Errorf("%s: password leaked into profile", tc.raw)
		}
	}

	for _, raw := range []string{
		"", "not a url", "sqlite:///tmp/x.db", "postgres://", "mysql://:3306/db",
		"postgres://host:notaport/db",
	} {
		if _, _, err := ParseConnectionURL(raw); err == nil {
			t.Errorf("ParseConnectionURL(%q) accepted", raw)
		} else if strings.Contains(err.Error(), "secret") {
			t.Errorf("error leaks input: %v", err)
		}
	}
}

func TestMySQLPostgresQuotingPlaceholderSearch(t *testing.T) {
	my := MySQL{}
	if got := my.QuoteIdent("we`ird"); got != "`we``ird`" {
		t.Errorf("mysql QuoteIdent = %s", got)
	}
	if got := my.Placeholder(3); got != "?" {
		t.Errorf("mysql Placeholder = %s", got)
	}
	if got := my.SearchExpr(model.ColumnInfo{Name: "name", Type: "varchar(255)"}, "?"); got != "`name` LIKE ? ESCAPE '\\\\'" {
		t.Errorf("mysql SearchExpr = %s", got)
	}

	pg := Postgres{Schema: "tenant1"}
	if got := pg.QuoteIdent(`we"ird`); got != `"we""ird"` {
		t.Errorf("pg QuoteIdent = %s", got)
	}
	if got := pg.Placeholder(3); got != "$3" {
		t.Errorf("pg Placeholder = %s", got)
	}
	if got := pg.SearchExpr(model.ColumnInfo{Name: "name", Type: "character varying(255)"}, "$1"); got != `"name" ILIKE $1 ESCAPE '\'` {
		t.Errorf("pg SearchExpr = %s", got)
	}
	if got := pg.SearchExpr(model.ColumnInfo{Name: "meta", Type: "jsonb"}, "$2"); got != `"meta"::text ILIKE $2 ESCAPE '\'` {
		t.Errorf("pg jsonb SearchExpr = %s", got)
	}
	if got := pg.SearchExpr(model.ColumnInfo{Name: "id", Type: "uuid"}, "$1"); got != `"id"::text ILIKE $1 ESCAPE '\'` {
		t.Errorf("pg uuid SearchExpr = %s", got)
	}

	sq := SQLite{}
	if got := sq.SearchExpr(model.ColumnInfo{Name: "name", Type: "TEXT"}, "?"); got != `"name" LIKE ? ESCAPE '\'` {
		t.Errorf("sqlite SearchExpr = %s", got)
	}
}

func TestClassifyPhase2(t *testing.T) {
	cases := map[string]StmtKind{
		"SHOW TABLES":                           KindSelect,
		"SHOW CREATE TABLE users":               KindSelect,
		"DESCRIBE users":                        KindSelect,
		"DESC users":                            KindSelect,
		"TABLE users":                           KindSelect,
		"SELECT * INTO OUTFILE '/tmp/x' FROM t": KindDDL,
		"SELECT * INTO new_table FROM t":        KindDDL,
		"GRANT SELECT ON t TO app":              KindDDL,
		"REVOKE SELECT ON t FROM app":           KindDDL,
		"COMMENT ON TABLE t IS 'hi'":            KindDDL,
		"REFRESH MATERIALIZED VIEW mv":          KindDDL,
		"SET SESSION TRANSACTION READ ONLY":     KindOther,
		"USE shop":                              KindOther,
		"CALL do_something()":                   KindOther,
		"LOCK TABLES users READ":                KindOther,
		"COPY users TO STDOUT":                  KindOther,
		"BEGIN":                                 KindOther,
		"COMMIT":                                KindOther,
		"WITH a AS (SELECT 1) UPDATE t SET x=1": KindUpdate,
		"WITH a AS (SELECT 1) SELECT * FROM a":  KindSelect,
		"SELECT * FROM users WHERE name='into'": KindSelect,
		"SELECT into_col FROM t":                KindSelect,
	}
	for sqlText, want := range cases {
		if got := Classify(sqlText); got != want {
			t.Errorf("Classify(%q) = %s, want %s", sqlText, got, want)
		}
	}
}

// TestBuildMySQLConfigTLSServerNameOverTunnel: when the app rewrites
// Host to 127.0.0.1 for an SSH tunnel it sets TLSServerName to the
// original host; required TLS must then use a named config verifying
// against that name, not the driver's "true" (loopback) check.
func TestBuildMySQLConfigTLSServerNameOverTunnel(t *testing.T) {
	cfg, err := BuildMySQLConfig(model.Profile{
		Host: "127.0.0.1", Port: 41000, TLSMode: "required",
		TLSServerName: "db.example.com",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TLSConfig == "" || cfg.TLSConfig == "true" || cfg.TLSConfig == "preferred" {
		t.Fatalf("tunnel TLS should register a named config, got %q", cfg.TLSConfig)
	}
	if cfg.Addr != "127.0.0.1:41000" {
		t.Fatalf("Addr = %q", cfg.Addr)
	}
}
