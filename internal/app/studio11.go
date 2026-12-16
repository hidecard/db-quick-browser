package app

// Database Engineering Studio Phase 11 bound methods: Backup &
// Restore studio (docs/STUDIO_SPEC.md §4.13) — catalogue/history,
// gzip compression, AES-256-GCM passphrase encryption (passphrase
// never stored), checksum + integrity verification, restore test
// into scratch SQLite, manifest comparison, restore preview /
// restore into session (typed confirm, read-only refused by
// internal/restore) / restore to a new SQLite database, scheduled
// backup jobs (app-open only) and retention policies.

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dbquickbrowser/internal/backup"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/power"
	"dbquickbrowser/internal/restore"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// PickBackupFolder opens the native folder picker for backup output.
func (a *App) PickBackupFolder() (string, error) {
	if a.ctx == nil {
		return "", model.NewError("no_window", "Folder dialog unavailable", "", true)
	}
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Choose backup folder",
	})
}

func backupNotes(driver, scope string) []string {
	notes := []string{}
	switch driver {
	case "sqlite":
		if scope == "full" {
			notes = append(notes, "SQLite full backup is a consistent database-file copy (VACUUM INTO).")
		} else {
			notes = append(notes, "SQLite table backup is a SQL dump (original CREATE TABLE + INSERT batches).")
		}
	case "mysql":
		notes = append(notes, "MySQL SQL dump: SHOW CREATE TABLE + INSERT batches. Triggers, routines, events and grants are not included — use mysqldump for production-grade backups.")
	case "postgres":
		notes = append(notes, "PostgreSQL SQL dump reconstructed from column metadata. Sequences, check constraints, triggers, RLS and view definitions are not included — use pg_dump for production-grade backups.")
	case "oracle":
		notes = append(notes, "Oracle SQL dump reconstructed from column metadata. Sequences, triggers, PL/SQL and grants are not included — use Data Pump for production-grade backups.")
	default:
		notes = append(notes, "SQL dump backup.")
	}
	return notes
}

// createCatalogueBackup is the shared create path (UI + jobs).
// jobID 0 = manual backup.
func (a *App) createCatalogueBackup(s *session, req model.BackupCreateRequest, jobID int64) (model.BackupEntry, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.BackupEntry{}, err
	}
	scope := strings.ToLower(strings.TrimSpace(req.Scope))
	if scope == "" {
		scope = "full"
	}
	if scope != "full" && scope != "table" {
		return model.BackupEntry{}, model.NewError("validation",
			"Backup scope must be full or table", "", false)
	}
	if scope == "table" && strings.TrimSpace(req.Table) == "" {
		return model.BackupEntry{}, model.NewError("validation",
			"Choose a table for a table backup", "", false)
	}
	if strings.TrimSpace(req.DestDir) == "" {
		return model.BackupEntry{}, model.NewError("validation",
			"Choose a backup folder", "", false)
	}
	if req.Encrypt && len(req.Passphrase) < 8 {
		return model.BackupEntry{}, model.NewError("validation",
			"Encryption passphrase must be at least 8 characters", "", false)
	}
	if err := os.MkdirAll(req.DestDir, 0o750); err != nil {
		return model.BackupEntry{}, mapError(err)
	}

	driver := s.dialect.Name()
	kind := "sql"
	ext := "sql"
	if driver == "sqlite" && scope == "full" {
		kind = "sqlite-file"
		ext = "db"
	}
	base := backupDefaultFilename(s.profile, ext)
	base = strings.TrimSuffix(base, "."+ext)
	if scope == "table" {
		base += "-" + sanitizeFilename(req.Table)
	}
	finalName := base + "." + ext
	if req.Compress {
		finalName += ".gz"
	}
	if req.Encrypt {
		finalName += ".enc"
	}
	// Same-second runs (scheduled jobs, quick repeats) get a -2/-3
	// suffix instead of failing or overwriting an earlier backup.
	finalPath := filepath.Join(req.DestDir, finalName)
	for n := 2; ; n++ {
		if _, err := os.Stat(finalPath); os.IsNotExist(err) {
			break
		}
		exts := "." + ext
		if req.Compress {
			exts += ".gz"
		}
		if req.Encrypt {
			exts += ".enc"
		}
		finalName = fmt.Sprintf("%s-%d%s", base, n, exts)
		finalPath = filepath.Join(req.DestDir, finalName)
	}

	ctx, unregister := a.registerCancel(fmt.Sprintf("backup-studio-%d", a.counter.Add(1)))
	defer unregister()

	// Manifest row counts are captured from the source before dumping.
	var countNames []string
	if scope == "table" {
		countNames = []string{req.Table}
	}
	counts, err := backup.TableCounts(ctx, s.db, s.dialect, s.schema, countNames)
	if err != nil {
		return model.BackupEntry{}, mapError(err)
	}
	if scope == "table" && len(counts) == 0 {
		return model.BackupEntry{}, model.NewError("unknown_table",
			"Table not found: "+req.Table, "", false)
	}

	plainTmp, err := os.CreateTemp(req.DestDir, ".dbes-backup-plain-*")
	if err != nil {
		return model.BackupEntry{}, mapError(err)
	}
	plainPath := plainTmp.Name()
	plainTmp.Close()
	_ = os.Remove(plainPath) // dump creates it (VACUUM INTO refuses existing)
	defer os.Remove(plainPath)

	if scope == "table" {
		_, err = backup.DumpTable(ctx, s.db, s.dialect, s.schema, req.Table, plainPath, nil)
	} else {
		_, err = backup.Dump(ctx, s.db, s.dialect, s.schema, s.profile.Path, plainPath, nil)
	}
	if err != nil {
		return model.BackupEntry{}, jobError(ctx, err)
	}
	plainSHA, err := backup.SHA256File(plainPath)
	if err != nil {
		return model.BackupEntry{}, mapError(err)
	}

	// Wrap: gzip first, then encrypt (decrypt → gunzip on restore).
	current := plainPath
	var wrapTemps []string
	defer func() {
		for _, t := range wrapTemps {
			_ = os.Remove(t)
		}
	}()
	if req.Compress {
		gzPath := plainPath + ".gz"
		wrapTemps = append(wrapTemps, gzPath)
		if err := backup.GzipFile(current, gzPath); err != nil {
			return model.BackupEntry{}, mapError(err)
		}
		current = gzPath
	}
	if req.Encrypt {
		encPath := plainPath + ".enc"
		wrapTemps = append(wrapTemps, encPath)
		if err := backup.EncryptFile(current, encPath, req.Passphrase); err != nil {
			return model.BackupEntry{}, mapError(err)
		}
		current = encPath
	}
	if err := os.Rename(current, finalPath); err != nil {
		// Cross-device fallback.
		if copyErr := copyFile(current, finalPath); copyErr != nil {
			return model.BackupEntry{}, mapError(copyErr)
		}
	}
	_ = os.Chmod(finalPath, 0o600)

	finalSHA, err := backup.SHA256File(finalPath)
	if err != nil {
		_ = os.Remove(finalPath)
		return model.BackupEntry{}, mapError(err)
	}
	info, _ := os.Stat(finalPath)
	var totalRows int64
	for _, c := range counts {
		totalRows += c.Rows
	}
	database := s.profile.Database
	if database == "" {
		database = filepath.Base(s.profile.Path)
	}
	manifest := model.BackupManifest{
		Format: "dbes-backup-manifest", Version: 1,
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
		ProfileName: s.profile.Name, Driver: driver, Database: database,
		Scope: scope, Table: req.Table, Kind: kind, FileName: finalName,
		Bytes: info.Size(), SHA256: finalSHA, PlainSHA256: plainSHA,
		Compressed: req.Compress, Encrypted: req.Encrypt,
		Tables: counts, TotalRows: totalRows,
		Notes: backupNotes(driver, scope),
	}
	if err := backup.WriteManifest(finalPath, manifest); err != nil {
		_ = os.Remove(finalPath)
		return model.BackupEntry{}, mapError(err)
	}
	entry, err := store.AddBackup(model.BackupEntry{
		JobID: jobID, ProfileID: s.profile.ID, ProfileName: s.profile.Name,
		Driver: driver, Scope: scope, Table: req.Table, FilePath: finalPath,
		Kind: kind, Bytes: info.Size(), SHA256: finalSHA,
		Compressed: req.Compress, Encrypted: req.Encrypt, Status: "unverified",
		CreatedAt: manifest.CreatedAt,
	}, manifest)
	if err != nil {
		return model.BackupEntry{}, mapError(err)
	}
	_ = store.AddAudit(model.AuditEntry{
		ProfileID: s.profile.ID, ProfileName: s.profile.Name,
		Table: "(backup)", Kind: "backup", Affected: totalRows,
		SQLPreview: fmt.Sprintf("Backup %s (%s, %d tables, %d rows, compressed=%v encrypted=%v)",
			finalName, scope, len(counts), totalRows, req.Compress, req.Encrypt),
	})
	return entry, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(dst)
		return err
	}
	return out.Close()
}

// CreateBackup creates a catalogue backup of the connected session.
// The passphrase (when encrypting) is used once and never stored.
func (a *App) CreateBackup(sessionID string, req model.BackupCreateRequest) (model.BackupEntry, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.BackupEntry{}, err
	}
	return a.createCatalogueBackup(s, req, 0)
}

// ListBackups returns backup history, newest first.
func (a *App) ListBackups() ([]model.BackupEntry, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	list, err := store.ListBackups(200)
	if err != nil {
		return nil, mapError(err)
	}
	if list == nil {
		list = []model.BackupEntry{}
	}
	return list, nil
}

// VerifyBackup runs checksum + integrity verification and, when
// restoreTest is set, a restore test into scratch SQLite (SQLite
// backups). The catalogue status becomes verified/failed honestly.
func (a *App) VerifyBackup(id int64, passphrase string, restoreTest bool) (model.BackupVerifyResult, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.BackupVerifyResult{}, err
	}
	entry, manifest, err := store.GetBackup(id)
	if err != nil {
		return model.BackupVerifyResult{}, mapError(err)
	}
	result := backup.VerifyFile(entry.FilePath, &manifest, backup.VerifyOptions{
		Passphrase: passphrase, RestoreTest: restoreTest,
	})
	result.BackupID = id
	status := "failed"
	if result.Passed {
		status = "verified"
	}
	detail := result.Detail
	if result.RestoreTest != "not-run" {
		detail += " Restore test: " + result.RestoreTest + "."
	}
	_ = store.SetBackupStatus(id, status, detail, result.VerifiedAt)
	_ = store.AddAudit(model.AuditEntry{
		ProfileID: entry.ProfileID, ProfileName: entry.ProfileName,
		Table: "(backup)", Kind: "backup-verify",
		SQLPreview: fmt.Sprintf("Verify %s: %s (restore test %s)",
			filepath.Base(entry.FilePath), status, result.RestoreTest),
	})
	return result, nil
}

// CompareBackups diffs two catalogue backups by manifest.
func (a *App) CompareBackups(idA, idB int64) (model.BackupComparison, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.BackupComparison{}, err
	}
	_, manifestA, err := store.GetBackup(idA)
	if err != nil {
		return model.BackupComparison{}, mapError(err)
	}
	_, manifestB, err := store.GetBackup(idB)
	if err != nil {
		return model.BackupComparison{}, mapError(err)
	}
	return backup.CompareManifests(manifestA, manifestB), nil
}

// DeleteBackup removes the backup file, its manifest sidecar and the
// catalogue row. Typed confirm: the user must type DELETE.
func (a *App) DeleteBackup(id int64, confirmText string) error {
	if strings.TrimSpace(confirmText) != "DELETE" {
		return model.NewError("confirm_required",
			"Type DELETE to confirm deleting this backup file", "", false)
	}
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	entry, _, err := store.GetBackup(id)
	if err != nil {
		return mapError(err)
	}
	_ = os.Remove(entry.FilePath)
	_ = os.Remove(backup.ManifestPath(entry.FilePath))
	if err := store.DeleteBackup(id); err != nil {
		return mapError(err)
	}
	_ = store.AddAudit(model.AuditEntry{
		ProfileID: entry.ProfileID, ProfileName: entry.ProfileName,
		Table: "(backup)", Kind: "backup-delete",
		SQLPreview: "Deleted backup " + filepath.Base(entry.FilePath),
	})
	return nil
}

// PreviewBackupRestore summarises a catalogue backup against the
// target session without executing anything (restore preview).
func (a *App) PreviewBackupRestore(sessionID string, id int64) (model.RestorePreview, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.RestorePreview{}, err
	}
	store, err := a.requireStore()
	if err != nil {
		return model.RestorePreview{}, err
	}
	entry, manifest, err := store.GetBackup(id)
	if err != nil {
		return model.RestorePreview{}, mapError(err)
	}
	tables := []string{}
	destructive := []string{}
	for _, t := range manifest.Tables {
		tables = append(tables, t.Name)
		if len(destructive) < 10 {
			destructive = append(destructive,
				fmt.Sprintf("Replace table %s (%d rows in backup)", t.Name, t.Rows))
		}
	}
	warnings := append([]string{}, manifest.Notes...)
	if entry.Encrypted {
		warnings = append(warnings, "Encrypted backup — the passphrase is required to restore and is never stored.")
	}
	if entry.Status != "verified" {
		warnings = append(warnings, "This backup is "+entry.Status+" — run Verify (with restore test for SQLite) before relying on it.")
	}
	if !entry.FileExists {
		warnings = append(warnings, "The backup file is missing from disk.")
	}
	if manifest.Driver != s.dialect.Name() {
		warnings = append(warnings, fmt.Sprintf(
			"Backup was taken from %s but the target session is %s — SQL dialect may not restore cleanly.",
			manifest.Driver, s.dialect.Name()))
	}
	return model.RestorePreview{
		FilePath: entry.FilePath, Bytes: entry.Bytes,
		StatementCount: len(manifest.Tables), Tables: tables,
		DestructiveCount: len(manifest.Tables), DestructivePreview: destructive,
		Kinds:    []string{entry.Kind + ": " + entry.Scope},
		Warnings: warnings, TargetProfile: s.profile.Name,
		TargetReadOnly:       s.profile.ReadOnly,
		TargetProduction:     strings.EqualFold(s.profile.Color, "prod"),
		RequiresExtraConfirm: s.profile.ReadOnly || strings.EqualFold(s.profile.Color, "prod"),
	}, nil
}

// RestoreBackupIntoSession restores a catalogue backup into the
// connected session. Confirmation is re-checked by internal/restore:
// confirmText must equal the profile name, production/read-only
// targets need extraConfirm, and read-only targets are then still
// refused (the read-only model is never bypassed).
func (a *App) RestoreBackupIntoSession(sessionID string, id int64, passphrase, confirmText string, extraConfirm bool) (model.RestoreResult, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.RestoreResult{}, err
	}
	store, err := a.requireStore()
	if err != nil {
		return model.RestoreResult{}, err
	}
	entry, _, err := store.GetBackup(id)
	if err != nil {
		return model.RestoreResult{}, mapError(err)
	}
	plain, cleanup, err := backup.UnwrapToTemp(entry.FilePath, passphrase)
	if err != nil {
		return model.RestoreResult{}, mapError(err)
	}
	defer cleanup()
	ctx, unregister := a.registerCancel(fmt.Sprintf("restore-studio-%d", a.counter.Add(1)))
	defer unregister()
	result, applyErr := restore.Apply(ctx, s.db, s.dialect, s.profile, model.RestoreRequest{
		FilePath: plain, ConfirmText: confirmText, ExtraConfirm: extraConfirm,
	}, nil)
	s.schema.Invalidate()
	a.clearStatsCache(sessionID)
	result.FilePath = entry.FilePath
	if applyErr != nil {
		mapped := jobError(ctx, applyErr)
		result.Error = mapped.Error()
		if result.Executed > 0 {
			_ = store.AddAudit(model.AuditEntry{
				ProfileID: s.profile.ID, ProfileName: s.profile.Name,
				Table: "(restore)", Kind: "restore", Affected: int64(result.Executed),
				SQLPreview: fmt.Sprintf("Restore from %s stopped after %d/%d: %s",
					filepath.Base(entry.FilePath), result.Executed, result.Total, mapped.Error()),
			})
		}
		return result, nil
	}
	_ = store.AddAudit(model.AuditEntry{
		ProfileID: s.profile.ID, ProfileName: s.profile.Name,
		Table: "(restore)", Kind: "restore", Affected: int64(result.Executed),
		SQLPreview: fmt.Sprintf("Restored backup %s (%d statements/tables)",
			filepath.Base(entry.FilePath), result.Executed),
	})
	return result, nil
}

// RestoreBackupToNewDB restores a SQLite catalogue backup into a new
// database file (which must not exist). Typed confirm: type the new
// file's base name. Server-driver dumps honestly refuse — they need
// a server target (restore into a session instead).
func (a *App) RestoreBackupToNewDB(id int64, passphrase, destPath, confirmText string) (model.RestoreResult, error) {
	if strings.TrimSpace(destPath) == "" {
		return model.RestoreResult{}, model.NewError("validation",
			"Choose the new database file path", "", false)
	}
	if strings.TrimSpace(confirmText) != filepath.Base(destPath) {
		return model.RestoreResult{}, model.NewError("confirm_required",
			"Type the new database file name ("+filepath.Base(destPath)+") to confirm", "", false)
	}
	store, err := a.requireStore()
	if err != nil {
		return model.RestoreResult{}, err
	}
	entry, manifest, err := store.GetBackup(id)
	if err != nil {
		return model.RestoreResult{}, mapError(err)
	}
	if manifest.Driver != "sqlite" {
		return model.RestoreResult{}, model.NewError("unsupported_driver",
			"Restore to a new database file is SQLite-only — "+manifest.Driver+
				" dumps restore into a connected session (or the server's own tools)", "", false)
	}
	if _, err := os.Stat(destPath); err == nil {
		return model.RestoreResult{}, model.NewError("validation",
			"Destination already exists — restore to a new file, or delete it first", "", false)
	}
	if dir := filepath.Dir(destPath); dir != "" {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return model.RestoreResult{}, mapError(err)
		}
	}
	plain, cleanup, err := backup.UnwrapToTemp(entry.FilePath, passphrase)
	if err != nil {
		return model.RestoreResult{}, mapError(err)
	}
	defer cleanup()

	start := time.Now()
	if entry.Kind == "sqlite-file" {
		if err := copyFile(plain, destPath); err != nil {
			return model.RestoreResult{}, mapError(err)
		}
		result := model.RestoreResult{
			FilePath: destPath, Executed: len(manifest.Tables),
			Total: len(manifest.Tables), DurationMs: time.Since(start).Milliseconds(),
		}
		a.auditRestoreNew(entry, destPath, result.Executed)
		return result, nil
	}
	// SQLite SQL dump: create the new file and apply the dump.
	db, err := sql.Open("sqlite", "file:"+destPath+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return model.RestoreResult{}, mapError(err)
	}
	db.SetMaxOpenConns(1)
	dialect, err := dialectFor(model.Profile{Driver: "sqlite"})
	if err != nil {
		db.Close()
		_ = os.Remove(destPath)
		return model.RestoreResult{}, mapError(err)
	}
	profile := model.Profile{Name: filepath.Base(destPath), Driver: "sqlite"}
	result, applyErr := restore.Apply(context.Background(), db, dialect, profile,
		model.RestoreRequest{FilePath: plain, ConfirmText: profile.Name}, nil)
	db.Close()
	if applyErr != nil {
		_ = os.Remove(destPath)
		result.FilePath = destPath
		result.Error = mapError(applyErr).Error()
		return result, nil
	}
	result.FilePath = destPath
	a.auditRestoreNew(entry, destPath, result.Executed)
	return result, nil
}

func (a *App) auditRestoreNew(entry model.BackupEntry, destPath string, executed int) {
	if store, err := a.requireStore(); err == nil {
		_ = store.AddAudit(model.AuditEntry{
			ProfileID: entry.ProfileID, ProfileName: entry.ProfileName,
			Table: "(restore)", Kind: "restore", Affected: int64(executed),
			SQLPreview: fmt.Sprintf("Restored backup %s to new database %s",
				filepath.Base(entry.FilePath), destPath),
		})
	}
}

// --- Scheduled backup jobs + retention ---

func backupJobNextRun(j model.BackupJob, from time.Time) string {
	return power.NextRun(model.ExportSchedule{
		Frequency: j.Frequency, TimeOfDay: j.TimeOfDay, Weekday: j.Weekday,
	}, from).Format(time.RFC3339)
}

func (a *App) ListBackupJobs() ([]model.BackupJob, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	jobs, err := store.ListBackupJobs()
	if err != nil {
		return nil, mapError(err)
	}
	now := time.Now()
	for i := range jobs {
		jobs[i].NextRunAt = backupJobNextRun(jobs[i], now)
	}
	if jobs == nil {
		jobs = []model.BackupJob{}
	}
	return jobs, nil
}

func (a *App) SaveBackupJob(job model.BackupJob) (model.BackupJob, error) {
	store, err := a.requireStore()
	if err != nil {
		return job, err
	}
	if strings.TrimSpace(job.Folder) == "" {
		return job, model.NewError("validation", "Choose a backup folder for the job", "", false)
	}
	if job.ProfileID == 0 {
		return job, model.NewError("validation", "Choose a connection profile for the job", "", false)
	}
	if job.Scope != "table" {
		job.Scope = "full"
		job.Table = ""
	}
	if job.Scope == "table" && strings.TrimSpace(job.Table) == "" {
		return job, model.NewError("validation", "Choose a table for a table backup job", "", false)
	}
	if job.Frequency != "hourly" && job.Frequency != "weekly" {
		job.Frequency = "daily"
	}
	if job.TimeOfDay == "" {
		job.TimeOfDay = "02:00"
	}
	if job.KeepN < 0 || job.KeepDays < 0 {
		return job, model.NewError("validation", "Retention values cannot be negative", "", false)
	}
	saved, err := store.SaveBackupJob(job)
	if err != nil {
		return job, mapError(err)
	}
	saved.NextRunAt = backupJobNextRun(saved, time.Now())
	return saved, nil
}

func (a *App) DeleteBackupJob(id int64) error {
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	return mapError(store.DeleteBackupJob(id))
}

// runBackupJob executes one job now and applies its retention policy.
func (a *App) runBackupJob(job model.BackupJob) (model.BackupEntry, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.BackupEntry{}, err
	}
	fail := func(err error) (model.BackupEntry, error) {
		_ = store.RecordBackupJobRun(job.ID, "error: "+err.Error())
		return model.BackupEntry{}, err
	}
	sessionID := ""
	temporary := false
	a.mu.Lock()
	for id, s := range a.sessions {
		if s.profile.ID == job.ProfileID {
			sessionID = id
			break
		}
	}
	a.mu.Unlock()
	if sessionID == "" {
		info, err := a.ConnectProfile(job.ProfileID)
		if err != nil {
			return fail(err)
		}
		sessionID, temporary = info.ID, true
	}
	if temporary {
		defer a.Disconnect(sessionID)
	}
	s, err := a.getSession(sessionID)
	if err != nil {
		return fail(err)
	}
	entry, err := a.createCatalogueBackup(s, model.BackupCreateRequest{
		Scope: job.Scope, Table: job.Table, DestDir: job.Folder,
		Compress: job.Compress,
		// No encryption: passphrases are never stored, so a scheduled
		// job has nothing to encrypt with. The UI states this.
	}, job.ID)
	if err != nil {
		return fail(err)
	}
	deleted := a.applyRetention(job)
	status := "ok: " + filepath.Base(entry.FilePath)
	if deleted > 0 {
		status += fmt.Sprintf(" (retention deleted %d)", deleted)
	}
	_ = store.RecordBackupJobRun(job.ID, status)
	return entry, nil
}

func (a *App) RunBackupJobNow(id int64) (model.BackupEntry, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.BackupEntry{}, err
	}
	jobs, err := store.ListBackupJobs()
	if err != nil {
		return model.BackupEntry{}, mapError(err)
	}
	for _, job := range jobs {
		if job.ID == id {
			return a.runBackupJob(job)
		}
	}
	return model.BackupEntry{}, model.NewError("not_found", "Backup job not found", "", false)
}

// applyRetention deletes this job's backups outside its policy.
// Returns how many were deleted. Files and catalogue rows go together.
func (a *App) applyRetention(job model.BackupJob) int {
	if job.KeepN <= 0 && job.KeepDays <= 0 {
		return 0
	}
	store, err := a.requireStore()
	if err != nil {
		return 0
	}
	entries, err := store.BackupsForJob(job.ID)
	if err != nil {
		return 0
	}
	_, del := backup.SelectRetention(entries, job.KeepN, job.KeepDays, time.Now().UTC())
	deleted := 0
	for _, e := range del {
		_ = os.Remove(e.FilePath)
		_ = os.Remove(backup.ManifestPath(e.FilePath))
		if err := store.DeleteBackup(e.ID); err == nil {
			deleted++
		}
	}
	if deleted > 0 {
		_ = store.AddAudit(model.AuditEntry{
			ProfileID: job.ProfileID, Table: "(backup)", Kind: "backup-retention",
			Affected:   int64(deleted),
			SQLPreview: fmt.Sprintf("Retention for job %q deleted %d backup(s)", job.Name, deleted),
		})
	}
	return deleted
}

// PreviewRetention shows what a job's retention policy would delete.
func (a *App) PreviewRetention(jobID int64) (model.RetentionPreview, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.RetentionPreview{}, err
	}
	jobs, err := store.ListBackupJobs()
	if err != nil {
		return model.RetentionPreview{}, mapError(err)
	}
	for _, job := range jobs {
		if job.ID == jobID {
			entries, err := store.BackupsForJob(jobID)
			if err != nil {
				return model.RetentionPreview{}, mapError(err)
			}
			keep, del := backup.SelectRetention(entries, job.KeepN, job.KeepDays, time.Now().UTC())
			return model.RetentionPreview{
				JobID: jobID, KeepN: job.KeepN, KeepDays: job.KeepDays,
				Keep: keep, Delete: del,
				Note: "Kept when among the newest KeepN OR younger than KeepDays (0 disables a rule). Only backups created by this job are considered.",
			}, nil
		}
	}
	return model.RetentionPreview{}, model.NewError("not_found", "Backup job not found", "", false)
}

// ApplyRetentionNow applies retention immediately. Typed confirm:
// the user must type DELETE.
func (a *App) ApplyRetentionNow(jobID int64, confirmText string) (int, error) {
	if strings.TrimSpace(confirmText) != "DELETE" {
		return 0, model.NewError("confirm_required",
			"Type DELETE to confirm applying retention (files are removed)", "", false)
	}
	store, err := a.requireStore()
	if err != nil {
		return 0, err
	}
	jobs, err := store.ListBackupJobs()
	if err != nil {
		return 0, mapError(err)
	}
	for _, job := range jobs {
		if job.ID == jobID {
			return a.applyRetention(job), nil
		}
	}
	return 0, model.NewError("not_found", "Backup job not found", "", false)
}

// maybeBackupJobs runs due backup jobs from the app-open scheduler
// tick. Honest scope: no daemon — jobs do not run while the app is
// closed; a missed run fires once on next launch.
func (a *App) maybeBackupJobs() {
	store, err := a.requireStore()
	if err != nil {
		return
	}
	jobs, err := store.ListBackupJobs()
	if err != nil {
		return
	}
	now := time.Now()
	for _, job := range jobs {
		if !job.Enabled {
			continue
		}
		last := job.CreatedAt
		if job.LastRunAt != "" {
			last = job.LastRunAt
		}
		lastTime, perr := time.Parse(time.RFC3339, last)
		if perr != nil {
			lastTime = now.Add(-time.Hour)
		}
		next := power.NextRun(model.ExportSchedule{
			Frequency: job.Frequency, TimeOfDay: job.TimeOfDay, Weekday: job.Weekday,
		}, lastTime)
		if !next.After(now) {
			_, _ = a.runBackupJob(job)
		}
	}
}
