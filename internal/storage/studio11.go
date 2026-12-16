package storage

// Studio Phase 11 storage: backup catalogue/history + scheduled
// backup jobs (app.db v14). Manifest metadata only — no row data and
// never an encryption passphrase.

import (
	"encoding/json"
	"os"

	"dbquickbrowser/internal/model"
)

const backupCols = `id, job_id, profile_id, profile_name, driver, scope, table_name,
	file_path, kind, bytes, sha256, compressed, encrypted, status, verify_detail,
	manifest_json, created_at, verified_at`

func scanBackup(row interface{ Scan(...any) error }) (model.BackupEntry, model.BackupManifest, error) {
	var e model.BackupEntry
	var compressed, encrypted int
	var manifestJSON string
	err := row.Scan(&e.ID, &e.JobID, &e.ProfileID, &e.ProfileName, &e.Driver,
		&e.Scope, &e.Table, &e.FilePath, &e.Kind, &e.Bytes, &e.SHA256,
		&compressed, &encrypted, &e.Status, &e.VerifyDetail, &manifestJSON,
		&e.CreatedAt, &e.VerifiedAt)
	if err != nil {
		return e, model.BackupManifest{}, err
	}
	e.Compressed = compressed != 0
	e.Encrypted = encrypted != 0
	var manifest model.BackupManifest
	_ = json.Unmarshal([]byte(manifestJSON), &manifest)
	e.Tables = manifest.Tables
	if e.Tables == nil {
		e.Tables = []model.BackupTableCount{}
	}
	e.TotalRows = manifest.TotalRows
	if _, statErr := os.Stat(e.FilePath); statErr == nil {
		e.FileExists = true
	}
	return e, manifest, nil
}

// AddBackup records one finished backup in the catalogue. Status
// starts "unverified" unless the caller already verified it.
func (s *Store) AddBackup(e model.BackupEntry, manifest model.BackupManifest) (model.BackupEntry, error) {
	if e.CreatedAt == "" {
		e.CreatedAt = nowStr()
	}
	if e.Status == "" {
		e.Status = "unverified"
	}
	manifestJSON, _ := json.Marshal(manifest)
	res, err := s.db.Exec(`INSERT INTO backup_catalogue
		(job_id, profile_id, profile_name, driver, scope, table_name, file_path,
		 kind, bytes, sha256, compressed, encrypted, status, verify_detail,
		 manifest_json, created_at, verified_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.JobID, e.ProfileID, e.ProfileName, e.Driver, e.Scope, e.Table,
		e.FilePath, e.Kind, e.Bytes, e.SHA256, boolInt(e.Compressed),
		boolInt(e.Encrypted), e.Status, e.VerifyDetail, string(manifestJSON),
		e.CreatedAt, e.VerifiedAt)
	if err != nil {
		return e, err
	}
	e.ID, _ = res.LastInsertId()
	e.Tables = manifest.Tables
	if e.Tables == nil {
		e.Tables = []model.BackupTableCount{}
	}
	e.TotalRows = manifest.TotalRows
	e.FileExists = true
	return e, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ListBackups returns the catalogue, newest first (backup history).
func (s *Store) ListBackups(limit int) ([]model.BackupEntry, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := s.db.Query(`SELECT `+backupCols+`
		FROM backup_catalogue ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.BackupEntry{}
	for rows.Next() {
		e, _, err := scanBackup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// GetBackup returns one catalogue entry plus its stored manifest.
func (s *Store) GetBackup(id int64) (model.BackupEntry, model.BackupManifest, error) {
	row := s.db.QueryRow(`SELECT `+backupCols+` FROM backup_catalogue WHERE id = ?`, id)
	e, manifest, err := scanBackup(row)
	if err != nil {
		return model.BackupEntry{}, model.BackupManifest{},
			model.NewError("not_found", "Backup not found in the catalogue", "", false)
	}
	return e, manifest, nil
}

// SetBackupStatus records a verification outcome.
func (s *Store) SetBackupStatus(id int64, status, detail, verifiedAt string) error {
	_, err := s.db.Exec(`UPDATE backup_catalogue
		SET status = ?, verify_detail = ?, verified_at = ? WHERE id = ?`,
		status, detail, verifiedAt, id)
	return err
}

// DeleteBackup removes the catalogue row (the caller removes files).
func (s *Store) DeleteBackup(id int64) error {
	_, err := s.db.Exec(`DELETE FROM backup_catalogue WHERE id = ?`, id)
	return err
}

// BackupsForJob lists one job's backups, newest first (retention).
func (s *Store) BackupsForJob(jobID int64) ([]model.BackupEntry, error) {
	rows, err := s.db.Query(`SELECT `+backupCols+`
		FROM backup_catalogue WHERE job_id = ? ORDER BY id DESC`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.BackupEntry{}
	for rows.Next() {
		e, _, err := scanBackup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// --- Scheduled backup jobs ---

const backupJobCols = `id, name, profile_id, scope, table_name, folder, frequency,
	time_of_day, weekday, compress, keep_n, keep_days, enabled, last_run_at,
	last_status, created_at`

func scanBackupJob(row interface{ Scan(...any) error }) (model.BackupJob, error) {
	var j model.BackupJob
	var compress, enabled int
	err := row.Scan(&j.ID, &j.Name, &j.ProfileID, &j.Scope, &j.Table, &j.Folder,
		&j.Frequency, &j.TimeOfDay, &j.Weekday, &compress, &j.KeepN, &j.KeepDays,
		&enabled, &j.LastRunAt, &j.LastStatus, &j.CreatedAt)
	j.Compress = compress != 0
	j.Enabled = enabled != 0
	return j, err
}

func (s *Store) ListBackupJobs() ([]model.BackupJob, error) {
	rows, err := s.db.Query(`SELECT ` + backupJobCols + ` FROM backup_jobs ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.BackupJob{}
	for rows.Next() {
		j, err := scanBackupJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (s *Store) SaveBackupJob(j model.BackupJob) (model.BackupJob, error) {
	if j.ID == 0 {
		if j.CreatedAt == "" {
			j.CreatedAt = nowStr()
		}
		res, err := s.db.Exec(`INSERT INTO backup_jobs
			(name, profile_id, scope, table_name, folder, frequency, time_of_day,
			 weekday, compress, keep_n, keep_days, enabled, last_run_at, last_status, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			j.Name, j.ProfileID, j.Scope, j.Table, j.Folder, j.Frequency,
			j.TimeOfDay, j.Weekday, boolInt(j.Compress), j.KeepN, j.KeepDays,
			boolInt(j.Enabled), j.LastRunAt, j.LastStatus, j.CreatedAt)
		if err != nil {
			return j, err
		}
		j.ID, _ = res.LastInsertId()
		return j, nil
	}
	_, err := s.db.Exec(`UPDATE backup_jobs SET name=?, profile_id=?, scope=?,
		table_name=?, folder=?, frequency=?, time_of_day=?, weekday=?, compress=?,
		keep_n=?, keep_days=?, enabled=? WHERE id=?`,
		j.Name, j.ProfileID, j.Scope, j.Table, j.Folder, j.Frequency,
		j.TimeOfDay, j.Weekday, boolInt(j.Compress), j.KeepN, j.KeepDays,
		boolInt(j.Enabled), j.ID)
	return j, err
}

func (s *Store) DeleteBackupJob(id int64) error {
	_, err := s.db.Exec(`DELETE FROM backup_jobs WHERE id = ?`, id)
	return err
}

func (s *Store) RecordBackupJobRun(id int64, status string) error {
	_, err := s.db.Exec(`UPDATE backup_jobs SET last_run_at = ?, last_status = ?
		WHERE id = ?`, nowStr(), status, id)
	return err
}
