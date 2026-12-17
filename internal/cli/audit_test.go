package cli

import (
	"crypto/ed25519"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dbquickbrowser/internal/license"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/storage"
)

func seedCLIAudit(t *testing.T, f fixture) {
	t.Helper()
	store, err := storage.Open(filepath.Join(f.dataDir, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, e := range []model.AuditEntry{
		{ProfileID: 1, ProfileName: "shop", Table: "users", Kind: "update",
			Affected: 1, SQLPreview: "UPDATE users SET password = 'hunter2'"},
		{ProfileID: 1, ProfileName: "shop", Table: "orders", Kind: "delete",
			Affected: 2, SQLPreview: "DELETE FROM orders WHERE id = ?"},
	} {
		if err := store.AddAudit(e); err != nil {
			t.Fatal(err)
		}
	}
}

// installCLILicense injects a fresh TEST key via the hook and writes
// a signed licence into the fixture data dir.
func installCLILicense(t *testing.T, f fixture, features []string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	old := auditPublicKey
	auditPublicKey = func() (ed25519.PublicKey, bool) { return pub, true }
	t.Cleanup(func() { auditPublicKey = old })

	now := time.Now().UTC()
	env, err := license.Sign(priv, license.Payload{
		Version: 1, LicenseID: "test-cli-0001", Licensee: "Test Licensee (test key)",
		Edition: "professional", Seats: 1,
		IssuedAt:  now.Add(-time.Hour).Format(time.RFC3339),
		ExpiresAt: now.Add(24 * time.Hour).Format(time.RFC3339),
		Features:  features,
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.dataDir, "license.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAuditCLIGateWithoutLicense(t *testing.T) {
	f := setup(t)
	seedCLIAudit(t, f)
	outDir := filepath.Join(t.TempDir(), "evidence")

	code, out, errOut := f.run(t, "audit", "verify")
	if code != 3 || !strings.Contains(errOut, "Professional") {
		t.Fatalf("verify gate code=%d out=%s err=%s", code, out, errOut)
	}
	code, out, _ = f.run(t, "audit", "export", "--out", outDir, "--json")
	if code != 3 || !strings.Contains(out, `"code": "professional_required"`) {
		t.Fatalf("export gate code=%d out=%s", code, out)
	}
	if _, err := os.Stat(outDir); !os.IsNotExist(err) {
		t.Fatal("gated export created the output directory")
	}
	// Usage errors still exit 2 before the gate.
	if code, _, _ := f.run(t, "audit", "export"); code != 2 {
		t.Fatalf("export without --out code=%d, want 2", code)
	}
	if code, _, _ := f.run(t, "audit", "bogus"); code != 2 {
		t.Fatalf("unknown audit verb code=%d, want 2", code)
	}
}

func TestAuditCLIExportAndVerifyWithLicense(t *testing.T) {
	f := setup(t)
	seedCLIAudit(t, f)
	installCLILicense(t, f, []string{"audit-export"})
	outDir := filepath.Join(t.TempDir(), "evidence")

	code, out, errOut := f.run(t, "audit", "verify", "--json")
	if code != 0 || !strings.Contains(out, `"ok": true`) || !strings.Contains(out, `"chained": 2`) {
		t.Fatalf("verify code=%d out=%s err=%s", code, out, errOut)
	}
	code, out, errOut = f.run(t, "audit", "export", "--out", outDir,
		"--kind", "update", "--redact-literals", "--json")
	if code != 0 {
		t.Fatalf("export code=%d out=%s err=%s", code, out, errOut)
	}
	var result struct {
		OK           bool     `json:"ok"`
		Files        []string `json:"files"`
		EntryCount   int      `json:"entryCount"`
		ManifestHash string   `json:"manifestHash"`
		ChainValid   bool     `json:"chainValid"`
	}
	if err := json.Unmarshal([]byte(out), &result); err != nil ||
		!result.OK || result.EntryCount != 1 || result.ManifestHash == "" ||
		!result.ChainValid || len(result.Files) != 4 {
		t.Fatalf("export json = %s err=%v", out, err)
	}
	for _, name := range []string{"audit-report.html", "audit-entries.csv",
		"audit-entries.json", "manifest.json"} {
		data, err := os.ReadFile(filepath.Join(outDir, name))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if strings.Contains(string(data), "hunter2") {
			t.Errorf("%s leaked secret", name)
		}
	}
	// Help mentions the command.
	code, out, _ = f.run(t, "help", "audit")
	if code != 0 || !strings.Contains(out, "audit export") {
		t.Fatalf("help audit code=%d out=%s", code, out)
	}

	// Tamper with the log: verify now fails with exit 1.
	db, err := sql.Open("sqlite", "file:"+filepath.Join(f.dataDir, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(
		`UPDATE audit_log SET affected = 999 WHERE id = 1`); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()
	code, out, _ = f.run(t, "audit", "verify", "--json")
	if code != 1 || !strings.Contains(out, `"ok": false`) ||
		!strings.Contains(out, `"brokenEntryId": 1`) {
		t.Fatalf("tampered verify code=%d out=%s, want exit 1 broken 1", code, out)
	}
}
