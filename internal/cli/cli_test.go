package cli

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/storage"

	_ "modernc.org/sqlite"
)

// fixture builds a temp app data dir with profiles pointing at real
// SQLite files: shop (writable), shop-ro (read-only, same file),
// other (diff target) and cache (Redis, for guard tests).
type fixture struct {
	dataDir string
	shopDB  string
}

func makeDB(t *testing.T, path string, stmts ...string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
}

func setup(t *testing.T) fixture {
	t.Helper()
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	shopDB := filepath.Join(dir, "shop.db")
	otherDB := filepath.Join(dir, "other.db")
	makeDB(t, shopDB,
		`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT)`,
		`INSERT INTO users VALUES (1, 'Aye Chan', 'aye@example.com'),
			(2, 'Bo Bo', 'not-an-email'), (3, NULL, NULL)`,
		`CREATE TABLE orders (id INTEGER PRIMARY KEY,
			user_id INTEGER REFERENCES users(id), total REAL)`,
		`INSERT INTO orders VALUES (1, 1, 9.5), (2, 99, 3.0)`,
	)
	makeDB(t, otherDB,
		`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT)`,
		`INSERT INTO users VALUES (1, 'Aye Chan', 'aye@example.com'),
			(2, 'Bo Changed', 'not-an-email'), (4, 'New User', 'new@example.com')`,
	)
	store, err := storage.Open(filepath.Join(dataDir, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	profiles := []model.Profile{
		{Name: "shop", Driver: "sqlite", Path: shopDB, Group: "Local",
			SecretRef: "profile-deadbeefsecretref"},
		{Name: "shop-ro", Driver: "sqlite", Path: shopDB, Group: "Prod", ReadOnly: true},
		{Name: "other", Driver: "sqlite", Path: otherDB},
		{Name: "cache", Driver: "redis", Host: "127.0.0.1", Port: 6379,
			Database: "not-a-number", ConnectTimeoutSec: 1},
	}
	for _, p := range profiles {
		if _, err := store.SaveProfile(p); err != nil {
			t.Fatal(err)
		}
	}
	return fixture{dataDir: dataDir, shopDB: shopDB}
}

func (f fixture) run(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Run(append([]string{"--data-dir", f.dataDir}, args...), &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestProfilesList(t *testing.T) {
	f := setup(t)
	code, out, _ := f.run(t, "profiles", "list")
	if code != 0 {
		t.Fatalf("code=%d out=%s", code, out)
	}
	for _, want := range []string{"shop", "shop-ro", "sqlite", "redis", "READ-ONLY", "Prod"} {
		if !strings.Contains(out, want) {
			t.Errorf("profiles list missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "deadbeefsecretref") {
		t.Errorf("profiles list leaked secret ref:\n%s", out)
	}
	code, out, _ = f.run(t, "profiles", "list", "--format", "json")
	if code != 0 {
		t.Fatalf("json code=%d", code)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	if len(rows) != 4 {
		t.Fatalf("rows=%d", len(rows))
	}
}

func TestQueryFormatsAndLimit(t *testing.T) {
	f := setup(t)
	code, out, _ := f.run(t, "query", "--profile", "shop",
		"SELECT id, name FROM users ORDER BY id")
	if code != 0 || !strings.Contains(out, "Aye Chan") || !strings.Contains(out, "NULL") ||
		!strings.Contains(out, "(3 rows") {
		t.Fatalf("table code=%d out=%s", code, out)
	}
	// By numeric id + csv + limit truncation note on stderr.
	code, out, errOut := f.run(t, "query", "--profile", "1", "--format", "csv",
		"--limit", "2", "SELECT id, name FROM users ORDER BY id")
	if code != 0 || !strings.HasPrefix(out, "id,name\n1,Aye Chan\n") ||
		strings.Count(out, "\n") != 3 || !strings.Contains(errOut, "truncated") {
		t.Fatalf("csv code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, _ = f.run(t, "query", "--profile", "SHOP", "--format", "json",
		"SELECT id, total FROM orders ORDER BY id")
	if code != 0 {
		t.Fatalf("json code=%d out=%s", code, out)
	}
	var res struct {
		Columns []string `json:"columns"`
		Rows    [][]any  `json:"rows"`
		Kind    string   `json:"kind"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatal(err)
	}
	if res.Kind != "select" || len(res.Rows) != 2 || res.Rows[0][0] != float64(1) {
		t.Fatalf("json result = %+v", res)
	}
}

func TestQueryFileAndHistory(t *testing.T) {
	f := setup(t)
	file := filepath.Join(t.TempDir(), "q.sql")
	if err := os.WriteFile(file, []byte(
		"SELECT COUNT(*) AS n FROM users;\nSELECT name FROM users WHERE id = 2;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ := f.run(t, "query", "--profile", "shop", "--file", file)
	if code != 0 || !strings.Contains(out, "Bo Bo") {
		t.Fatalf("code=%d out=%s", code, out)
	}
	store, err := storage.Open(filepath.Join(f.dataDir, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	history, err := store.ListHistory(10)
	if err != nil || len(history) != 2 {
		t.Fatalf("history=%v err=%v", history, err)
	}
}

func TestReadOnlyGuard(t *testing.T) {
	f := setup(t)
	code, _, errOut := f.run(t, "query", "--profile", "shop-ro",
		"INSERT INTO users VALUES (9, 'X', 'x@example.com')")
	if code != exitGuard || !strings.Contains(errOut, "read-only") {
		t.Fatalf("code=%d err=%s", code, errOut)
	}
	code, out, _ := f.run(t, "query", "--profile", "shop",
		"SELECT COUNT(*) AS n FROM users")
	if code != 0 || !strings.Contains(out, "3") {
		t.Fatalf("count after rejected insert: code=%d out=%s", code, out)
	}
}

func TestDestructiveNeedsYes(t *testing.T) {
	f := setup(t)
	code, _, errOut := f.run(t, "query", "--profile", "shop", "DELETE FROM orders")
	if code != exitGuard || !strings.Contains(errOut, "--yes") {
		t.Fatalf("delete-all code=%d err=%s", code, errOut)
	}
	code, _, errOut = f.run(t, "query", "--profile", "shop", "DROP TABLE orders")
	if code != exitGuard || !strings.Contains(errOut, "--yes") {
		t.Fatalf("drop code=%d err=%s", code, errOut)
	}
	// UPDATE with WHERE runs without --yes.
	code, out, _ := f.run(t, "query", "--profile", "shop",
		"UPDATE users SET name = 'Bo Updated' WHERE id = 2")
	if code != 0 || !strings.Contains(out, "1 rows affected") {
		t.Fatalf("update code=%d out=%s", code, out)
	}
	// With --yes the destructive statement runs.
	code, out, _ = f.run(t, "query", "--profile", "shop", "--yes", "DELETE FROM orders")
	if code != 0 || !strings.Contains(out, "2 rows affected") {
		t.Fatalf("delete --yes code=%d out=%s", code, out)
	}
}

func TestGuardPrechecksWholeFile(t *testing.T) {
	f := setup(t)
	// INSERT followed by unconfirmed DROP: nothing may execute.
	code, _, _ := f.run(t, "query", "--profile", "shop",
		"INSERT INTO users VALUES (9, 'X', 'x@example.com'); DROP TABLE users;")
	if code != exitGuard {
		t.Fatalf("code=%d", code)
	}
	code, out, _ := f.run(t, "query", "--profile", "shop",
		"SELECT COUNT(*) AS n FROM users WHERE id = 9")
	if code != 0 || strings.Contains(out, "\n1") && !strings.Contains(out, "0") {
		t.Fatalf("insert ran despite guard: code=%d out=%s", code, out)
	}
}

func TestExportSchemaDocSearchQualityDiffPing(t *testing.T) {
	f := setup(t)
	dir := t.TempDir()

	csvOut := filepath.Join(dir, "users.csv")
	code, out, _ := f.run(t, "export", "--profile", "shop", "--table", "users",
		"--format", "csv", "--out", csvOut)
	if code != 0 || !strings.Contains(out, "Exported 3 rows") {
		t.Fatalf("export csv code=%d out=%s", code, out)
	}
	data, err := os.ReadFile(csvOut)
	if err != nil || !strings.Contains(string(data), "1,Aye Chan,aye@example.com") {
		t.Fatalf("csv file: %v\n%s", err, data)
	}
	code, out, errOut := f.run(t, "export", "--profile", "shop", "--table", "users",
		"--format", "json")
	if code != 0 || !strings.Contains(out, `"Aye Chan"`) || !strings.Contains(errOut, "Exported 3 rows") {
		t.Fatalf("export json stdout code=%d out=%s err=%s", code, out, errOut)
	}

	mdOut := filepath.Join(dir, "schema.md")
	code, out, _ = f.run(t, "schema-doc", "--profile", "shop", "--format", "md", "--out", mdOut)
	if code != 0 {
		t.Fatalf("schema-doc code=%d out=%s", code, out)
	}
	data, err = os.ReadFile(mdOut)
	if err != nil || !strings.Contains(string(data), "users") ||
		!strings.Contains(string(data), "orders") {
		t.Fatalf("schema md: %v\n%s", err, data)
	}
	code, out, _ = f.run(t, "schema-doc", "--profile", "shop", "--format", "html")
	if code != 0 || !strings.Contains(out, "<html") || !strings.Contains(out, "users") {
		t.Fatalf("schema html code=%d out=%.200s", code, out)
	}

	code, out, _ = f.run(t, "search", "--profile", "shop", "aye")
	if code != 0 || !strings.Contains(out, "hits") || !strings.Contains(out, "users") {
		t.Fatalf("search code=%d out=%s", code, out)
	}

	code, out, _ = f.run(t, "quality", "--profile", "shop", "--table", "users")
	if code != 0 || !strings.Contains(out, "Quality: users") || !strings.Contains(out, "email") {
		t.Fatalf("quality code=%d out=%s", code, out)
	}
	code, out, _ = f.run(t, "quality", "--profile", "shop", "--table", "orders",
		"--format", "json")
	if code != 0 || !strings.Contains(out, `"orphans": 1`) {
		t.Fatalf("quality json code=%d out=%s", code, out)
	}

	code, out, _ = f.run(t, "diff", "--profile-a", "shop", "--profile-b", "other",
		"--table", "users")
	if code != 0 || !strings.Contains(out, "only in A") {
		t.Fatalf("diff code=%d out=%s", code, out)
	}
	code, out, _ = f.run(t, "diff", "--profile-a", "shop", "--profile-b", "other",
		"--table", "users", "--format", "json")
	if code != 0 {
		t.Fatalf("diff json code=%d out=%s", code, out)
	}
	var diff map[string]any
	if err := json.Unmarshal([]byte(out), &diff); err != nil {
		t.Fatal(err)
	}
	if diff["onlyInA"] != float64(1) || diff["onlyInB"] != float64(1) ||
		diff["changed"] != float64(1) || diff["unchanged"] != float64(1) {
		t.Fatalf("diff = %v", diff)
	}

	code, out, _ = f.run(t, "ping", "--profile", "shop-ro")
	if code != 0 || !strings.Contains(out, "OK shop-ro (sqlite)") ||
		!strings.Contains(out, "read-only") {
		t.Fatalf("ping code=%d out=%s", code, out)
	}
}

func TestNoSQLGuardAndPingError(t *testing.T) {
	f := setup(t)
	code, _, errOut := f.run(t, "query", "--profile", "cache", "SELECT 1")
	if code != exitGuard || !strings.Contains(errOut, "Redis/MongoDB") {
		t.Fatalf("redis query code=%d err=%s", code, errOut)
	}
	// Invalid Redis DB index fails fast without a server.
	code, _, _ = f.run(t, "ping", "--profile", "cache")
	if code != exitError {
		t.Fatalf("redis ping code=%d", code)
	}
}

func TestUsageVersionHelpAndEnvDir(t *testing.T) {
	f := setup(t)
	if code, out, _ := f.run(t, "version"); code != 0 || !strings.HasPrefix(out, "dbes ") {
		t.Fatalf("version code=%d out=%s", code, out)
	}
	if code, out, _ := f.run(t, "help", "query"); code != 0 ||
		!strings.Contains(out, "--yes") {
		t.Fatalf("help query code=%d out=%s", code, out)
	}
	if code, _, _ := f.run(t, "bogus"); code != exitUsage {
		t.Fatalf("unknown command code=%d", code)
	}
	if code, _, _ := f.run(t, "query", "SELECT 1"); code != exitUsage {
		t.Fatalf("missing profile code=%d", code)
	}
	if code, _, errOut := f.run(t, "query", "--profile", "nope", "SELECT 1"); code != exitError ||
		!strings.Contains(errOut, "not found") {
		t.Fatalf("unknown profile code=%d err=%s", code, errOut)
	}
	if code, out, _ := f.run(t, "query", "--help"); code != 0 ||
		!strings.Contains(out, "Usage: dbes query") {
		t.Fatalf("query --help code=%d out=%s", code, out)
	}
	// DBQB_DATA_DIR override (no --data-dir flag) and flag after command.
	t.Setenv("DBQB_DATA_DIR", f.dataDir)
	var out, errOut bytes.Buffer
	if code := Run([]string{"profiles", "list"}, &out, &errOut); code != 0 ||
		!strings.Contains(out.String(), "shop") {
		t.Fatalf("env data dir code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	out.Reset()
	errOut.Reset()
	if code := Run([]string{"profiles", "list", "--data-dir", f.dataDir}, &out, &errOut); code != 0 {
		t.Fatalf("late --data-dir code=%d err=%s", code, errOut.String())
	}
}

// The deprecated dbqb alias keeps its own name in version/help output.
func TestDbqbAliasName(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := RunAs("dbqb", []string{"version"}, &out, &errOut); code != 0 ||
		!strings.HasPrefix(out.String(), "dbqb ") {
		t.Fatalf("alias version code=%d out=%s", code, out.String())
	}
	out.Reset()
	if code := RunAs("dbqb", []string{"help"}, &out, &errOut); code != 0 ||
		!strings.Contains(out.String(), "dbqb [--data-dir DIR]") {
		t.Fatalf("alias help code=%d out=%s", code, out.String())
	}
	out.Reset()
	if code := RunAs("whatever", []string{"version"}, &out, &errOut); code != 0 ||
		!strings.HasPrefix(out.String(), "dbes ") {
		t.Fatalf("normalised version code=%d out=%s", code, out.String())
	}
}
