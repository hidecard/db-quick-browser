package model

// Database Engineering Studio Phase 11 payloads: Backup & Restore
// catalogue, verification / restore-test results, manifest comparison
// and scheduled backup jobs (docs/STUDIO_SPEC.md §4.13).
//
// Honesty rules baked into these shapes:
//   - Status starts "unverified"; only a checksum + integrity check
//     (and, for SQLite, a restore test into a scratch database) may
//     move it to "verified". "failed" is a first-class state.
//   - The encryption passphrase is never part of any stored struct:
//     BackupCreateRequest carries it transiently from the UI and it is
//     never written to app.db, the manifest, or the audit log.
//   - Scheduled jobs therefore cannot encrypt (there is no stored
//     passphrase to encrypt with); the UI says so instead of faking it.

// BackupTableCount is one table's row count captured in the manifest
// at backup time; restore tests compare against these numbers.
type BackupTableCount struct {
	Name string `json:"name"`
	Rows int64  `json:"rows"`
}

// BackupManifest is the sidecar (<file>.manifest.json) and catalogue
// record of what a backup contains. SHA256 is over the final file on
// disk (after compression/encryption); PlainSHA256 is over the plain
// dump before wrapping. Neither reveals content.
type BackupManifest struct {
	Format      string             `json:"format"` // dbes-backup-manifest
	Version     int                `json:"version"`
	CreatedAt   string             `json:"createdAt"`
	ProfileName string             `json:"profileName"`
	Driver      string             `json:"driver"`
	Database    string             `json:"database"`
	Scope       string             `json:"scope"` // full | table
	Table       string             `json:"table,omitempty"`
	Kind        string             `json:"kind"` // sqlite-file | sql
	FileName    string             `json:"fileName"`
	Bytes       int64              `json:"bytes"`
	SHA256      string             `json:"sha256"`
	PlainSHA256 string             `json:"plainSha256"`
	Compressed  bool               `json:"compressed"`
	Encrypted   bool               `json:"encrypted"`
	Tables      []BackupTableCount `json:"tables"`
	TotalRows   int64              `json:"totalRows"`
	Notes       []string           `json:"notes"`
}

// BackupEntry is one catalogue row (backup history).
type BackupEntry struct {
	ID           int64              `json:"id"`
	JobID        int64              `json:"jobId"`
	ProfileID    int64              `json:"profileId"`
	ProfileName  string             `json:"profileName"`
	Driver       string             `json:"driver"`
	Scope        string             `json:"scope"`
	Table        string             `json:"table,omitempty"`
	FilePath     string             `json:"filePath"`
	Kind         string             `json:"kind"`
	Bytes        int64              `json:"bytes"`
	SHA256       string             `json:"sha256"`
	Compressed   bool               `json:"compressed"`
	Encrypted    bool               `json:"encrypted"`
	Status       string             `json:"status"` // unverified | verified | failed
	VerifyDetail string             `json:"verifyDetail"`
	Tables       []BackupTableCount `json:"tables"`
	TotalRows    int64              `json:"totalRows"`
	FileExists   bool               `json:"fileExists"`
	CreatedAt    string             `json:"createdAt"`
	VerifiedAt   string             `json:"verifiedAt,omitempty"`
}

// BackupCreateRequest creates one catalogue backup of the connected
// session into DestDir (auto filename). Passphrase is transient: it
// is used to derive the AES-256-GCM key and then dropped; it is never
// stored anywhere. Encrypt requires a passphrase of 8+ characters.
type BackupCreateRequest struct {
	Scope      string `json:"scope"` // full | table
	Table      string `json:"table"`
	DestDir    string `json:"destDir"`
	Compress   bool   `json:"compress"`
	Encrypt    bool   `json:"encrypt"`
	Passphrase string `json:"passphrase,omitempty"`
}

// BackupVerifyResult is the outcome of checksum + integrity
// verification, and optionally a restore test. Passed is only true
// when every performed check passed; Checks lists each check with its
// own pass/fail so a partial result is never dressed up as success.
type BackupVerifyResult struct {
	BackupID    int64              `json:"backupId"`
	FilePath    string             `json:"filePath"`
	Passed      bool               `json:"passed"`
	ChecksumOK  bool               `json:"checksumOk"`
	IntegrityOK bool               `json:"integrityOk"`
	RestoreTest string             `json:"restoreTest"` // pass | fail | not-run
	Checks      []string           `json:"checks"`
	Tables      []BackupTableCount `json:"tables"` // counts found by restore test
	Detail      string             `json:"detail"`
	VerifiedAt  string             `json:"verifiedAt"`
}

// BackupCompareRow is one table's manifest diff between two backups.
type BackupCompareRow struct {
	Table  string `json:"table"`
	Change string `json:"change"` // added | removed | rows-changed | same
	RowsA  int64  `json:"rowsA"`
	RowsB  int64  `json:"rowsB"`
	Delta  int64  `json:"delta"`
}

// BackupComparison diffs two backup manifests (schema-level: table
// set + row counts; it does not diff row contents).
type BackupComparison struct {
	AName   string             `json:"aName"`
	BName   string             `json:"bName"`
	Rows    []BackupCompareRow `json:"rows"`
	Added   int                `json:"added"`
	Removed int                `json:"removed"`
	Changed int                `json:"changed"`
	Same    int                `json:"same"`
	Note    string             `json:"note"`
}

// BackupJob is a scheduled backup (app-open scheduler only — no
// daemon claim). Retention: keep the newest KeepN backups from this
// job and/or those younger than KeepDays; 0 disables that rule.
// Encryption is intentionally absent: passphrases are never stored,
// so a scheduled job cannot encrypt.
type BackupJob struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	ProfileID  int64  `json:"profileId"`
	Scope      string `json:"scope"` // full | table
	Table      string `json:"table"`
	Folder     string `json:"folder"`
	Frequency  string `json:"frequency"` // hourly | daily | weekly
	TimeOfDay  string `json:"timeOfDay"` // HH:MM
	Weekday    int    `json:"weekday"`
	Compress   bool   `json:"compress"`
	KeepN      int    `json:"keepN"`
	KeepDays   int    `json:"keepDays"`
	Enabled    bool   `json:"enabled"`
	LastRunAt  string `json:"lastRunAt"`
	LastStatus string `json:"lastStatus"`
	NextRunAt  string `json:"nextRunAt"`
	CreatedAt  string `json:"createdAt"`
}

// RetentionPreview lists catalogue entries a retention policy would
// delete, before anything is removed.
type RetentionPreview struct {
	JobID    int64         `json:"jobId"`
	KeepN    int           `json:"keepN"`
	KeepDays int           `json:"keepDays"`
	Keep     []BackupEntry `json:"keep"`
	Delete   []BackupEntry `json:"delete"`
	Note     string        `json:"note"`
}
