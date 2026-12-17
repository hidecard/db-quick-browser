package app

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dbquickbrowser/internal/license"
	"dbquickbrowser/internal/model"
)

// installTestLicense generates a fresh TEST key pair, points the
// embedded public key at it (restored after the test), and writes a
// signed Professional licence next to app.db.
func installTestLicense(t *testing.T, a *App, features []string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	old := license.PublicKeyBase64
	license.PublicKeyBase64 = base64.StdEncoding.EncodeToString(pub)
	t.Cleanup(func() { license.PublicKeyBase64 = old })

	now := time.Now().UTC()
	env, err := license.Sign(priv, license.Payload{
		Version: 1, LicenseID: "test-audit-0001", Licensee: "Test Licensee (test key)",
		Edition: "professional", Seats: 2,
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
	path := filepath.Join(filepath.Dir(a.store.Path()), "license.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func seedAudit(t *testing.T, a *App) {
	t.Helper()
	for _, e := range []model.AuditEntry{
		{ProfileID: 1, ProfileName: "shop", Table: "users", Kind: "update",
			Affected: 1, SQLPreview: "UPDATE users SET password = 'hunter2'"},
		{ProfileID: 1, ProfileName: "shop", Table: "orders", Kind: "delete",
			Affected: 2, SQLPreview: "DELETE FROM orders WHERE id = ?"},
	} {
		if err := a.store.AddAudit(e); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAuditExportGateWithoutLicense(t *testing.T) {
	a := testApp(t)
	seedAudit(t, a)

	// Community audit log still fully works.
	entries, err := a.ListAudit(10)
	if err != nil || len(entries) != 2 || entries[0].EntryHash == "" {
		t.Fatalf("ListAudit = %+v err=%v", entries, err)
	}
	// Status + preview counts are licence-free.
	status, err := a.GetAuditExportStatus()
	if err != nil || status.Entitled || status.TotalEntries != 2 ||
		status.ChainedEntries != 2 || !status.ChainValid {
		t.Fatalf("status = %+v err=%v", status, err)
	}
	preview, err := a.PreviewAuditExport(model.AuditExportFilter{Kind: "delete"})
	if err != nil || preview.MatchingEntries != 1 || preview.Entitled {
		t.Fatalf("preview = %+v err=%v", preview, err)
	}
	// Export + verify are Professional-gated with a clear code.
	for _, call := range []func() error{
		func() error { _, err := a.ExportAuditCompliance(model.AuditExportFilter{}, false); return err },
		func() error { _, err := a.VerifyAuditChain(); return err },
	} {
		err := call()
		var ae *model.AppError
		if !errors.As(err, &ae) || ae.Code != "professional_required" {
			t.Fatalf("gate error = %v, want professional_required", err)
		}
	}
}

func TestAuditExportWithLicense(t *testing.T) {
	a := testApp(t)
	seedAudit(t, a)
	installTestLicense(t, a, []string{"audit-export"})

	status, err := a.GetAuditExportStatus()
	if err != nil || !status.Entitled || status.Edition != "professional" {
		t.Fatalf("status = %+v err=%v", status, err)
	}
	chain, err := a.VerifyAuditChain()
	if err != nil || !chain.Valid || chain.Chained != 2 {
		t.Fatalf("chain = %+v err=%v", chain, err)
	}
	result, err := a.ExportAuditCompliance(model.AuditExportFilter{}, true)
	if err != nil {
		t.Fatal(err)
	}
	if result.EntryCount != 2 || result.ManifestHash == "" || !result.ChainValid ||
		len(result.Files) != 4 {
		t.Fatalf("result = %+v", result)
	}
	for _, f := range result.Files {
		if strings.Contains(f.Content, "hunter2") {
			t.Errorf("%s leaked secret", f.Name)
		}
	}

	// A licence without the audit-export feature does not entitle it.
	b := testApp(t)
	seedAudit(t, b)
	installTestLicense(t, b, []string{"priority-support"})
	if _, err := b.VerifyAuditChain(); err == nil {
		t.Fatal("licence without audit-export feature entitled verify")
	}
}

func TestAuditExportPolicyAndRunDue(t *testing.T) {
	a := testApp(t)
	seedAudit(t, a)

	// Defaults + validation.
	policy, err := a.GetAuditExportPolicy()
	if err != nil || policy.Enabled || policy.Frequency != "daily" || policy.RetentionDays != 365 {
		t.Fatalf("default policy = %+v err=%v", policy, err)
	}
	if _, err := a.SetAuditExportPolicy(model.AuditExportPolicy{Frequency: "hourly"}); err == nil {
		t.Fatal("hourly frequency accepted")
	}
	if _, err := a.SetAuditExportPolicy(model.AuditExportPolicy{
		Frequency: "daily", RetentionDays: -1,
	}); err == nil {
		t.Fatal("negative retention accepted")
	}

	// Enabled but unlicensed: does not run, not an error.
	if _, err := a.SetAuditExportPolicy(model.AuditExportPolicy{
		Enabled: true, Frequency: "daily", RetentionDays: 30, RedactLiterals: true,
	}); err != nil {
		t.Fatal(err)
	}
	run, err := a.RunDueAuditExport()
	if err != nil || run.Ran || !strings.Contains(run.Reason, "Professional") {
		t.Fatalf("unlicensed run = %+v err=%v", run, err)
	}

	// Licensed: runs, writes 0600 files under audit-exports/<date>/,
	// prunes an expired folder, records LastRunAt; second check not due.
	installTestLicense(t, a, []string{"audit-export"})
	base := filepath.Join(filepath.Dir(a.store.Path()), "audit-exports")
	oldDir := filepath.Join(base, "2020-01-01")
	if err := os.MkdirAll(oldDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldDir, "manifest.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	keepDir := filepath.Join(base, "notes") // non-date folder: untouched
	if err := os.MkdirAll(keepDir, 0o750); err != nil {
		t.Fatal(err)
	}
	run, err = a.RunDueAuditExport()
	if err != nil || !run.Ran || run.EntryCount != 2 || run.Pruned != 1 || run.Directory == "" {
		t.Fatalf("licensed run = %+v err=%v", run, err)
	}
	if _, err := os.Stat(oldDir); !os.IsNotExist(err) {
		t.Fatal("expired export folder not pruned")
	}
	if _, err := os.Stat(keepDir); err != nil {
		t.Fatal("non-date folder was pruned")
	}
	for _, name := range []string{"audit-report.html", "audit-entries.csv",
		"audit-entries.json", "manifest.json"} {
		info, err := os.Stat(filepath.Join(run.Directory, name))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("%s mode = %o, want 600", name, info.Mode().Perm())
		}
	}
	policy, _ = a.GetAuditExportPolicy()
	if policy.LastRunAt == "" {
		t.Fatal("LastRunAt not recorded")
	}
	run, err = a.RunDueAuditExport()
	if err != nil || run.Ran || !strings.Contains(run.Reason, "not due") {
		t.Fatalf("second run = %+v err=%v", run, err)
	}
	// Set preserves runner-owned LastRunAt.
	updated, err := a.SetAuditExportPolicy(model.AuditExportPolicy{
		Enabled: true, Frequency: "weekly", RetentionDays: 30,
	})
	if err != nil || updated.LastRunAt != policy.LastRunAt {
		t.Fatalf("updated policy = %+v err=%v", updated, err)
	}
}
