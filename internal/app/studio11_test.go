package app

// Studio Phase 11 app tests: catalogue backup create (full SQLite
// file + table SQL dump, gzip + AES-256-GCM encryption with the
// passphrase never stored), verify + restore test, manifest compare,
// restore preview, restore into session (typed confirm, read-only
// refused), restore to a new database, scheduled job + retention,
// typed-confirm delete, audit entries.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
)

func studio11Session(t *testing.T, a *App, name string, readOnly bool) (model.Profile, string) {
	t.Helper()
	profile := studioSQLiteProfile(t, a, name, readOnly)
	session, err := a.ConnectProfile(profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !readOnly {
		for _, stmt := range []string{
			`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`,
			`INSERT INTO users (name) VALUES ('Aung'), ('May'), ('Thiri')`,
			`CREATE TABLE orders (id INTEGER PRIMARY KEY, total REAL)`,
			`INSERT INTO orders (total) VALUES (10.5), (20)`,
		} {
			if _, err := a.RunQuery(session.ID, stmt); err != nil {
				t.Fatal(err)
			}
		}
	}
	return profile, session.ID
}

func TestStudio11BackupVerifyRestore(t *testing.T) {
	a := testApp(t)
	profile, sessionID := studio11Session(t, a, "shop11", false)
	dest := t.TempDir()

	// Full backup, compressed + encrypted.
	entry, err := a.CreateBackup(sessionID, model.BackupCreateRequest{
		Scope: "full", DestDir: dest, Compress: true, Encrypt: true,
		Passphrase: "my backup passphrase",
	})
	if err != nil {
		t.Fatal(err)
	}
	if entry.Status != "unverified" || entry.Kind != "sqlite-file" ||
		!entry.Compressed || !entry.Encrypted || entry.TotalRows != 5 ||
		len(entry.Tables) != 2 {
		t.Fatalf("entry = %+v", entry)
	}
	if !strings.HasSuffix(entry.FilePath, ".db.gz.enc") {
		t.Fatalf("file path = %s", entry.FilePath)
	}
	// Passphrase never stored: not in the file, manifest or catalogue.
	for _, path := range []string{entry.FilePath, entry.FilePath + ".manifest.json"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "my backup passphrase") {
			t.Fatalf("passphrase stored in %s", path)
		}
	}
	list, err := a.ListBackups()
	if err != nil || len(list) != 1 || !list[0].FileExists {
		t.Fatalf("list = %+v err=%v", list, err)
	}

	// Verify + restore test with the right passphrase.
	result, err := a.VerifyBackup(entry.ID, "my backup passphrase", true)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Passed || result.RestoreTest != "pass" || !result.ChecksumOK {
		t.Fatalf("verify = %+v", result)
	}
	list, _ = a.ListBackups()
	if list[0].Status != "verified" {
		t.Fatalf("status after verify = %s", list[0].Status)
	}
	// Wrong passphrase marks it failed honestly.
	bad, err := a.VerifyBackup(entry.ID, "wrong passphrase xx", false)
	if err != nil {
		t.Fatal(err)
	}
	if bad.Passed {
		t.Fatalf("wrong-passphrase verify passed: %+v", bad)
	}
	list, _ = a.ListBackups()
	if list[0].Status != "failed" {
		t.Fatalf("status after bad verify = %s", list[0].Status)
	}
	// Re-verify to restore verified state for later steps.
	if _, err := a.VerifyBackup(entry.ID, "my backup passphrase", true); err != nil {
		t.Fatal(err)
	}

	// Table backup (SQL dump), then compare manifests.
	if _, err := a.RunQuery(sessionID, `INSERT INTO users (name) VALUES ('Nilar')`); err != nil {
		t.Fatal(err)
	}
	tableEntry, err := a.CreateBackup(sessionID, model.BackupCreateRequest{
		Scope: "table", Table: "users", DestDir: dest,
	})
	if err != nil {
		t.Fatal(err)
	}
	if tableEntry.Kind != "sql" || tableEntry.TotalRows != 4 {
		t.Fatalf("table entry = %+v", tableEntry)
	}
	comp, err := a.CompareBackups(entry.ID, tableEntry.ID)
	if err != nil {
		t.Fatal(err)
	}
	// users 3→4 changed, orders removed in the table backup.
	if comp.Changed != 1 || comp.Removed != 1 {
		t.Fatalf("compare = %+v", comp)
	}

	// Restore preview.
	preview, err := a.PreviewBackupRestore(sessionID, entry.ID)
	if err != nil {
		t.Fatal(err)
	}
	if preview.TargetProfile != profile.Name || len(preview.Tables) != 2 ||
		preview.DestructiveCount != 2 {
		t.Fatalf("preview = %+v", preview)
	}

	// Restore into session: typed confirm enforced.
	res, err := a.RestoreBackupIntoSession(sessionID, entry.ID,
		"my backup passphrase", "wrong-name", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Error == "" {
		t.Fatalf("restore without typed confirm succeeded: %+v", res)
	}
	res, err = a.RestoreBackupIntoSession(sessionID, entry.ID,
		"my backup passphrase", profile.Name, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Error != "" {
		t.Fatalf("restore = %+v", res)
	}
	// users back to 3 rows (Nilar insert undone by the restore).
	count, err := a.RunQuery(sessionID, `SELECT COUNT(*) FROM users`)
	if err != nil {
		t.Fatal(err)
	}
	if len(count.Rows) != 1 || count.Rows[0][0].Value != "3" {
		t.Fatalf("users after restore = %+v, want 3", count.Rows)
	}

	// Restore to a new database file (typed confirm = file name).
	newDB := filepath.Join(t.TempDir(), "restored.db")
	if _, err := a.RestoreBackupToNewDB(entry.ID, "my backup passphrase", newDB, "nope"); err == nil {
		t.Fatal("restore-to-new without typed confirm succeeded")
	}
	res, err = a.RestoreBackupToNewDB(entry.ID, "my backup passphrase", newDB, "restored.db")
	if err != nil || res.Error != "" {
		t.Fatalf("restore to new = %+v err=%v", res, err)
	}
	if _, err := os.Stat(newDB); err != nil {
		t.Fatal(err)
	}
	// Existing destination refused.
	if _, err := a.RestoreBackupToNewDB(entry.ID, "my backup passphrase", newDB, "restored.db"); err == nil {
		t.Fatal("restore over existing file succeeded")
	}
	// Table SQL dump also restores to a new DB.
	newDB2 := filepath.Join(t.TempDir(), "users-only.db")
	res, err = a.RestoreBackupToNewDB(tableEntry.ID, "", newDB2, "users-only.db")
	if err != nil || res.Error != "" {
		t.Fatalf("table restore to new = %+v err=%v", res, err)
	}

	// Delete needs typed DELETE.
	if err := a.DeleteBackup(tableEntry.ID, "yes"); err == nil {
		t.Fatal("delete without typed confirm succeeded")
	}
	if err := a.DeleteBackup(tableEntry.ID, "DELETE"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tableEntry.FilePath); !os.IsNotExist(err) {
		t.Fatal("backup file not deleted")
	}

	// Audit trail exists for backup/verify/restore/delete.
	audit, err := a.ListAudit(50)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, e := range audit {
		kinds[e.Kind] = true
		if strings.Contains(e.SQLPreview, "my backup passphrase") {
			t.Fatal("passphrase in audit log")
		}
	}
	for _, want := range []string{"backup", "backup-verify", "restore", "backup-delete"} {
		if !kinds[want] {
			t.Fatalf("audit missing kind %s (have %v)", want, kinds)
		}
	}
}

func TestStudio11ReadOnlyRestoreRefusedAndJobRetention(t *testing.T) {
	a := testApp(t)
	profile, sessionID := studio11Session(t, a, "jobs11", false)
	dest := t.TempDir()

	entry, err := a.CreateBackup(sessionID, model.BackupCreateRequest{
		Scope: "full", DestDir: dest,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Read-only profile on the same file: restore refused even with
	// typed confirm + extra confirm.
	roProfile, err := a.SaveProfile(model.Profile{
		Name: "jobs11-ro", Driver: "sqlite", Path: profile.Path, ReadOnly: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	roSession, err := a.ConnectProfile(roProfile.ID)
	if err != nil {
		t.Fatal(err)
	}
	res, err := a.RestoreBackupIntoSession(roSession.ID, entry.ID, "", roProfile.Name, true)
	if err != nil {
		t.Fatal(err)
	}
	if res.Error == "" || !strings.Contains(strings.ToLower(res.Error), "read-only") {
		t.Fatalf("read-only restore = %+v", res)
	}
	_ = a.Disconnect(roSession.ID)

	// Scheduled job: run three times, retention keepN=2.
	job, err := a.SaveBackupJob(model.BackupJob{
		Name: "nightly", ProfileID: profile.ID, Scope: "full",
		Folder: dest, Frequency: "daily", TimeOfDay: "02:00",
		Compress: true, KeepN: 2, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if job.NextRunAt == "" {
		t.Fatal("job next run not computed")
	}
	for i := 0; i < 3; i++ {
		if _, err := a.RunBackupJobNow(job.ID); err != nil {
			t.Fatal(err)
		}
	}
	jobs, err := a.ListBackupJobs()
	if err != nil || len(jobs) != 1 || !strings.HasPrefix(jobs[0].LastStatus, "ok:") {
		t.Fatalf("jobs = %+v err=%v", jobs, err)
	}
	list, _ := a.ListBackups()
	jobBackups := 0
	for _, e := range list {
		if e.JobID == job.ID {
			jobBackups++
			if !e.Compressed || e.Encrypted {
				t.Fatalf("job backup flags = %+v (scheduled jobs never encrypt)", e)
			}
		}
	}
	if jobBackups != 2 {
		t.Fatalf("job backups after retention = %d, want 2 (list %d)", jobBackups, len(list))
	}
	// Retention preview + typed apply (nothing left to delete).
	preview, err := a.PreviewRetention(job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Keep) != 2 || len(preview.Delete) != 0 {
		t.Fatalf("retention preview = keep %d delete %d", len(preview.Keep), len(preview.Delete))
	}
	if _, err := a.ApplyRetentionNow(job.ID, "yes"); err == nil {
		t.Fatal("retention apply without typed confirm succeeded")
	}
	deleted, err := a.ApplyRetentionNow(job.ID, "DELETE")
	if err != nil || deleted != 0 {
		t.Fatalf("retention apply = %d err=%v", deleted, err)
	}
	if err := a.DeleteBackupJob(job.ID); err != nil {
		t.Fatal(err)
	}
}
