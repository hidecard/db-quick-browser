package cli

// Studio Phase 13 CLI tests: connection/schema/migration/data/
// backup/test command set, uniform --json, documented exit codes
// (0/1/2/3), explicit --yes overwrite guard, passphrase via env
// (never printed), dbqb alias parity.

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStudio13ConnectionAndSchemaJSON(t *testing.T) {
	f := setup(t)

	code, out, _ := f.run(t, "connection", "list", "--json")
	if code != 0 {
		t.Fatalf("connection list code=%d out=%s", code, out)
	}
	var profiles []map[string]any
	if err := json.Unmarshal([]byte(out), &profiles); err != nil || len(profiles) != 4 {
		t.Fatalf("connection list json = %s err=%v", out, err)
	}
	if strings.Contains(out, "deadbeefsecretref") {
		t.Fatal("secret reference printed")
	}

	code, out, _ = f.run(t, "connection", "test", "--profile", "shop", "--json")
	if code != 0 || !strings.Contains(out, `"ok": true`) {
		t.Fatalf("connection test code=%d out=%s", code, out)
	}

	code, out, _ = f.run(t, "schema", "inspect", "--profile", "shop", "--json")
	if code != 0 {
		t.Fatalf("schema inspect code=%d out=%s", code, out)
	}
	var inspect struct {
		SchemaHash string `json:"schemaHash"`
		Tables     []struct {
			Name string `json:"name"`
		} `json:"tables"`
	}
	if err := json.Unmarshal([]byte(out), &inspect); err != nil ||
		inspect.SchemaHash == "" || len(inspect.Tables) != 2 {
		t.Fatalf("inspect = %s err=%v", out, err)
	}

	code, out, _ = f.run(t, "schema", "inspect", "--profile", "shop",
		"--table", "users", "--json")
	if code != 0 || !strings.Contains(out, `"email"`) {
		t.Fatalf("inspect table code=%d out=%s", code, out)
	}

	// Diff shop (has orders) vs other: differs; --fail-on-diff exits 1.
	code, out, _ = f.run(t, "schema", "diff",
		"--profile-a", "shop", "--profile-b", "other", "--json")
	if code != 0 || !strings.Contains(out, `"differs": true`) {
		t.Fatalf("schema diff code=%d out=%s", code, out)
	}
	code, _, _ = f.run(t, "schema", "diff",
		"--profile-a", "shop", "--profile-b", "other", "--fail-on-diff")
	if code != 1 {
		t.Fatalf("schema diff --fail-on-diff code=%d, want 1", code)
	}
	// Usage error exits 2.
	code, _, _ = f.run(t, "schema", "diff", "--profile-a", "shop")
	if code != 2 {
		t.Fatalf("schema diff usage code=%d, want 2", code)
	}
}

func TestStudio13MigrationGenerateStatusValidate(t *testing.T) {
	f := setup(t)
	outDir := filepath.Join(t.TempDir(), "migrations")

	code, out, errOut := f.run(t, "migration", "generate",
		"--source", "shop", "--target", "other",
		"--name", "add orders", "--out", outDir, "--json")
	if code != 0 {
		t.Fatalf("generate code=%d out=%s err=%s", code, out, errOut)
	}
	var generated struct {
		Files []string `json:"files"`
		Plan  struct {
			Checksum string `json:"checksum"`
			UpSQL    string `json:"upSql"`
		} `json:"plan"`
	}
	if err := json.Unmarshal([]byte(out), &generated); err != nil ||
		len(generated.Files) != 2 || generated.Plan.Checksum == "" {
		t.Fatalf("generate = %s err=%v", out, err)
	}
	for _, file := range generated.Files {
		if _, err := os.Stat(file); err != nil {
			t.Fatal(err)
		}
	}
	// Regenerating over the same version files without --yes: the
	// version is timestamped, so instead assert validate passes and
	// a tampered file fails with exit 1.
	code, out, _ = f.run(t, "migration", "validate", "--dir", outDir, "--json")
	if code != 0 || !strings.Contains(out, `"ok": true`) {
		t.Fatalf("validate dir code=%d out=%s", code, out)
	}
	upFile := generated.Files[1] // sorted: down before up
	if !strings.HasSuffix(upFile, ".up.sql") {
		upFile = generated.Files[0]
	}
	raw, _ := os.ReadFile(upFile)
	if err := os.WriteFile(upFile, append(raw, []byte("\n-- tampered\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ = f.run(t, "migration", "validate", "--dir", outDir, "--json")
	if code != 1 || !strings.Contains(out, `"ok": false`) {
		t.Fatalf("validate tampered code=%d out=%s, want 1", code, out)
	}

	// status + validate over app.db (no saved migrations in fixture).
	code, out, _ = f.run(t, "migration", "status", "--json")
	if code != 0 || strings.TrimSpace(out) != "[]" {
		t.Fatalf("status code=%d out=%s", code, out)
	}
	code, out, _ = f.run(t, "migration", "validate", "--json")
	if code != 0 || !strings.Contains(out, `"ok": true`) {
		t.Fatalf("validate code=%d out=%s", code, out)
	}
	// Unknown subcommand is a usage error.
	code, _, _ = f.run(t, "migration", "apply")
	if code != 2 {
		t.Fatalf("migration apply code=%d, want 2", code)
	}
}

func TestStudio13BackupCreateVerifyAndGuards(t *testing.T) {
	f := setup(t)
	dir := t.TempDir()
	out := filepath.Join(dir, "shop.db.gz.enc")
	t.Setenv("DBES_TEST_PASSPHRASE", "cli backup passphrase")

	code, stdout, errOut := f.run(t, "backup", "create",
		"--profile", "shop", "--out", out,
		"--compress", "--passphrase-env", "DBES_TEST_PASSPHRASE", "--json")
	if code != 0 {
		t.Fatalf("backup create code=%d out=%s err=%s", code, stdout, errOut)
	}
	if strings.Contains(stdout+errOut, "cli backup passphrase") {
		t.Fatal("passphrase printed")
	}
	var entry struct {
		Status    string `json:"status"`
		Encrypted bool   `json:"encrypted"`
		TotalRows int64  `json:"totalRows"`
	}
	if err := json.Unmarshal([]byte(stdout), &entry); err != nil ||
		entry.Status != "unverified" || !entry.Encrypted || entry.TotalRows != 5 {
		t.Fatalf("entry = %s err=%v", stdout, err)
	}
	if _, err := os.Stat(out + ".manifest.json"); err != nil {
		t.Fatal(err)
	}

	// Overwrite without --yes is a guard refusal (exit 3).
	code, _, _ = f.run(t, "backup", "create",
		"--profile", "shop", "--out", out,
		"--compress", "--passphrase-env", "DBES_TEST_PASSPHRASE")
	if code != 3 {
		t.Fatalf("overwrite guard code=%d, want 3", code)
	}

	// Verify + restore test passes (exit 0), JSON shape stable.
	code, stdout, _ = f.run(t, "backup", "verify", "--file", out,
		"--passphrase-env", "DBES_TEST_PASSPHRASE", "--restore-test", "--json")
	if code != 0 || !strings.Contains(stdout, `"passed": true`) ||
		!strings.Contains(stdout, `"restoreTest": "pass"`) {
		t.Fatalf("verify code=%d out=%s", code, stdout)
	}
	// Wrong passphrase fails verification with exit 1, never echoes it.
	t.Setenv("DBES_TEST_PASSPHRASE", "wrong passphrase value")
	code, stdout, errOut = f.run(t, "backup", "verify", "--file", out,
		"--passphrase-env", "DBES_TEST_PASSPHRASE", "--json")
	if code != 1 || !strings.Contains(stdout, `"passed": false`) {
		t.Fatalf("verify wrong pass code=%d out=%s, want 1", code, stdout)
	}
	if strings.Contains(stdout+errOut, "wrong passphrase value") {
		t.Fatal("passphrase echoed")
	}
	// Missing env var is a usage error.
	code, _, _ = f.run(t, "backup", "verify", "--file", out,
		"--passphrase-env", "DBES_UNSET_VAR_XYZ")
	if code != 2 {
		t.Fatalf("verify unset env code=%d, want 2", code)
	}
}

func TestStudio13TestRunAndDataExport(t *testing.T) {
	f := setup(t)
	testsFile := filepath.Join(t.TempDir(), "tests.json")
	content := `{"tests":[
		{"name":"users exist","sql":"SELECT COUNT(*) FROM users","expect":"scalar>=3"},
		{"name":"orders join","sql":"SELECT COUNT(*) FROM orders","expect":"scalar==2"},
		{"name":"write refused","sql":"DELETE FROM users","expect":"no-error"}
	]}`
	if err := os.WriteFile(testsFile, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	// One refused write test -> exit 1, others pass.
	code, out, _ := f.run(t, "test", "run", "--profile", "shop",
		"--file", testsFile, "--json")
	if code != 1 {
		t.Fatalf("test run code=%d out=%s, want 1", code, out)
	}
	var report struct {
		Passed int `json:"passed"`
		Failed int `json:"failed"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil ||
		report.Passed != 2 || report.Failed != 1 {
		t.Fatalf("report = %s err=%v", out, err)
	}
	if !strings.Contains(out, "refused: tests run read-only") {
		t.Fatalf("write test not refused: %s", out)
	}
	// All-pass file exits 0.
	content = `[{"name":"users","sql":"SELECT id FROM users","expect":"rows==3"}]`
	if err := os.WriteFile(testsFile, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ = f.run(t, "test", "run", "--profile", "shop-ro",
		"--file", testsFile)
	if code != 0 || !strings.Contains(out, "1/1 tests passed") {
		t.Fatalf("test run pass code=%d out=%s", code, out)
	}
	// Quality tests on orders: orphan user_id 99 -> fail exit 1.
	code, out, _ = f.run(t, "test", "run", "--profile", "shop",
		"--table", "orders", "--json")
	if code != 1 || !strings.Contains(out, "orphan") {
		t.Fatalf("quality test code=%d out=%s, want 1", code, out)
	}

	// data export alias with --json data output.
	code, out, _ = f.run(t, "data", "export", "--profile", "shop",
		"--table", "users", "--json")
	if code != 0 || !strings.Contains(out, "Aye Chan") {
		t.Fatalf("data export code=%d out=%s", code, out)
	}
}

func TestStudio13HelpAndAlias(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := RunAs("dbes", []string{"help"}, &out, &errOut); code != 0 {
		t.Fatalf("help code=%d", code)
	}
	for _, want := range []string{
		"connection list|test", "schema inspect|diff",
		"migration generate|status|validate", "backup create|verify",
		"test run", "Exit codes: 0 success",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("help missing %q", want)
		}
	}
	// dbqb alias: same commands, own name in help.
	out.Reset()
	if code := RunAs("dbqb", []string{"help", "backup"}, &out, &errOut); code != 0 {
		t.Fatalf("dbqb help backup code=%d", code)
	}
	if !strings.Contains(out.String(), "dbqb backup create") {
		t.Fatalf("dbqb alias help = %s", out.String())
	}
	out.Reset()
	if code := RunAs("dbes", []string{"help", "backup"}, &out, &errOut); code != 0 ||
		!strings.Contains(out.String(), "dbes backup create") {
		t.Fatalf("dbes help backup code=%d out=%s", code, out.String())
	}
	// Unknown command usage exit 2.
	if code := RunAs("dbes", []string{"frobnicate"}, &out, &errOut); code != 2 {
		t.Fatalf("unknown command code=%d, want 2", code)
	}
}

func TestStudio10TestRunSuiteFile(t *testing.T) {
	f := setup(t)
	suite := filepath.Join(t.TempDir(), "suite.json")
	body := `{"name":"ci suite","tests":[
		{"name":"users schema","kind":"schema","enabled":true,"table":"users","columns":["id","name"]},
		{"name":"has users","kind":"sql","enabled":true,"sql":"SELECT COUNT(*) > 0 FROM users","expect":"truthy"},
		{"name":"evil","kind":"sql","enabled":true,"sql":"DELETE FROM users"}
	]}`
	if err := os.WriteFile(suite, []byte(body), 0o640); err != nil {
		t.Fatal(err)
	}
	report := filepath.Join(t.TempDir(), "report.html")
	code, out, _ := f.run(t, "test", "run", "--profile", "shop", "--suite", suite, "--report", report)
	if code != 1 || !strings.Contains(out, "2 passed") || !strings.Contains(out, "1 errors") {
		t.Fatalf("suite run code=%d out=%s", code, out)
	}
	data, err := os.ReadFile(report)
	if err != nil || !strings.Contains(string(data), "ci suite") {
		t.Fatalf("report file err=%v", err)
	}
	// Passing suite exits 0 with JSON report shape.
	good := filepath.Join(t.TempDir(), "good.json")
	if err := os.WriteFile(good, []byte(`{"name":"good","tests":[{"name":"ok","kind":"sql","enabled":true,"sql":"SELECT 1","expect":"truthy"}]}`), 0o640); err != nil {
		t.Fatal(err)
	}
	code, out, _ = f.run(t, "test", "run", "--profile", "shop", "--suite", good, "--json")
	if code != 0 || !strings.Contains(out, `"passed": 1`) {
		t.Fatalf("good suite code=%d out=%s", code, out)
	}
}
