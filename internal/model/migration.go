package model

// Studio Phase 5/6 DTOs (docs/STUDIO_SPEC.md §4.7-§4.8): schema
// comparison studio (ignore/save/report) and migration studio
// (versioned up/down plans, checksum, validation, checkpoint,
// execute/verify/rollback, history). Direction matches schema
// compare: source = desired schema, target = what changes.

// CompareSide identifies one side of a comparison: a live session or
// a stored schema snapshot. ID is the session ID for kind "session"
// and the snapshot ID (decimal) for kind "snapshot".
type CompareSide struct {
	Kind string `json:"kind"` // session | snapshot
	ID   string `json:"id"`
}

// StudioCompareRequest compares source against target. Ignored holds
// stable change keys (see migrations.ChangeKeys) the user chose to
// ignore; ignored changes are excluded from the generated plan and
// from the verify re-diff.
type StudioCompareRequest struct {
	Source  CompareSide `json:"source"`
	Target  CompareSide `json:"target"`
	Ignored []string    `json:"ignored"`
}

// StudioCompareResult is the comparison-studio payload: the diff
// (routines included where introspectable), both sides labelled with
// environment, and the planned changes with ignore keys so the UI
// can offer per-change ignore before generating a migration.
type StudioCompareResult struct {
	Diff           SchemaDiff      `json:"diff"`
	SourceLabel    string          `json:"sourceLabel"`
	TargetLabel    string          `json:"targetLabel"`
	SourceEnv      string          `json:"sourceEnv"` // local | staging | prod | snapshot
	TargetEnv      string          `json:"targetEnv"`
	SourceDriver   string          `json:"sourceDriver"`
	TargetDriver   string          `json:"targetDriver"`
	TargetReadOnly bool            `json:"targetReadOnly"`
	RoutinesNote   string          `json:"routinesNote"`
	Changes        []PlannedChange `json:"changes"`
	Ignored        []string        `json:"ignored"`
}

// PlannedChange is one schema change in dependency order with its
// up/down statements. Manual changes have no statements: the change
// is real but cannot be generated safely for the target dialect
// (e.g. SQLite column type change, routine body not introspected)
// and IrreversibleReason says why. Destructive changes drop data
// (table/column) and are gated by typed confirmation.
type PlannedChange struct {
	Key                string   `json:"key"`
	Kind               string   `json:"kind"` // table-added|table-removed|column-added|column-removed|column-changed|index-added|index-removed|fk-added|fk-removed|view-changed|pk-changed|routine-added|routine-removed
	Table              string   `json:"table,omitempty"`
	Summary            string   `json:"summary"`
	Up                 []string `json:"up"`
	Down               []string `json:"down"`
	Destructive        bool     `json:"destructive"`
	Reversible         bool     `json:"reversible"`
	Manual             bool     `json:"manual"`
	IrreversibleReason string   `json:"irreversibleReason,omitempty"`
	Warnings           []string `json:"warnings"`
}

// MigrationPlan is a generated (not yet saved) migration: ordered
// changes, rendered up/down SQL, validation warnings and the
// SHA-256 checksum of its canonical content.
type MigrationPlan struct {
	Name         string          `json:"name"`
	Version      string          `json:"version"`
	SourceLabel  string          `json:"sourceLabel"`
	TargetLabel  string          `json:"targetLabel"`
	TargetDriver string          `json:"targetDriver"`
	Changes      []PlannedChange `json:"changes"`
	UpSQL        string          `json:"upSql"`
	DownSQL      string          `json:"downSql"`
	Checksum     string          `json:"checksum"`
	Destructive  bool            `json:"destructive"`
	Irreversible bool            `json:"irreversible"`
	Warnings     []string        `json:"warnings"`
	Ignored      []string        `json:"ignored"`
}

// GeneratePlanRequest asks for a migration plan from a comparison.
type GeneratePlanRequest struct {
	Source  CompareSide `json:"source"`
	Target  CompareSide `json:"target"`
	Ignored []string    `json:"ignored"`
	Name    string      `json:"name"`
}

// SavedMigration is one versioned migration record in app.db.
// Status is the last known state for its target profile:
// pending | applied | failed | rolled-back. SourceSchemaJSON /
// TargetSchemaJSON hold schema metadata only (never row data) so
// execute can verify by re-diffing after applying.
type SavedMigration struct {
	ID               int64    `json:"id"`
	Version          string   `json:"version"`
	Name             string   `json:"name"`
	SourceLabel      string   `json:"sourceLabel"`
	TargetLabel      string   `json:"targetLabel"`
	TargetProfileID  int64    `json:"targetProfileId"`
	TargetDriver     string   `json:"targetDriver"`
	UpSQL            string   `json:"upSql"`
	DownSQL          string   `json:"downSql"`
	Checksum         string   `json:"checksum"`
	Destructive      bool     `json:"destructive"`
	Irreversible     bool     `json:"irreversible"`
	Status           string   `json:"status"`
	Ignored          []string `json:"ignored"`
	Warnings         []string `json:"warnings"`
	CreatedAt        string   `json:"createdAt"`
	SourceSchemaJSON string   `json:"-"`
	TargetSchemaJSON string   `json:"-"`
	PlanJSON         string   `json:"-"`
}

// MigrationValidation is the pre-execute check result.
type MigrationValidation struct {
	OK           bool     `json:"ok"`
	Errors       []string `json:"errors"`
	Warnings     []string `json:"warnings"`
	Destructive  bool     `json:"destructive"`
	Irreversible bool     `json:"irreversible"`
	ChecksumOK   bool     `json:"checksumOk"`
	ReadOnly     bool     `json:"readOnly"`
	ProdTarget   bool     `json:"prodTarget"`
	Support      string   `json:"support"` // transactional | implicit-commit | partial
	SupportNote  string   `json:"supportNote"`
}

// ExecuteMigrationRequest runs (Direction "up") or rolls back
// ("down") a saved migration on a live target session. ConfirmText
// must be the target profile name (typed confirmation; production
// targets are refused without it, and the backend requires it for
// every target). Checkpoint captures a schema snapshot first and,
// for SQLite file targets, a file copy backup.
type ExecuteMigrationRequest struct {
	MigrationID int64  `json:"migrationId"`
	SessionID   string `json:"sessionId"`
	Direction   string `json:"direction"` // up | down
	ConfirmText string `json:"confirmText"`
	Checkpoint  bool   `json:"checkpoint"`
}

// MigrationLogEntry is one executed statement's outcome.
type MigrationLogEntry struct {
	Index      int    `json:"index"`
	SQL        string `json:"sql"`
	Status     string `json:"status"` // ok | failed | skipped
	Error      string `json:"error,omitempty"`
	DurationMs int64  `json:"durationMs"`
}

// MigrationRun is one execute/rollback attempt in history, with the
// full statement log, verify re-diff summary and recovery guidance
// when it failed part-way.
type MigrationRun struct {
	ID            int64               `json:"id"`
	MigrationID   int64               `json:"migrationId"`
	Version       string              `json:"version"`
	Name          string              `json:"name"`
	ProfileID     int64               `json:"profileId"`
	ProfileName   string              `json:"profileName"`
	Direction     string              `json:"direction"`
	Status        string              `json:"status"` // applied | failed | rolled-back
	Log           []MigrationLogEntry `json:"log"`
	Verify        string              `json:"verify"`
	Checkpoint    string              `json:"checkpoint,omitempty"`
	Recovery      string              `json:"recovery,omitempty"`
	Error         string              `json:"error,omitempty"`
	StartedAt     string              `json:"startedAt"`
	FinishedAt    string              `json:"finishedAt"`
	Remaining     int                 `json:"remaining"` // verify: changes still differing
	Transactional bool                `json:"transactional"`
}

// DriverSupport is one row of the DDL-transaction support matrix
// shown in the UI. Rollback promises match this matrix.
type DriverSupport struct {
	Driver string `json:"driver"`
	Label  string `json:"label"`
	Mode   string `json:"mode"` // transactional | implicit-commit | partial
	Note   string `json:"note"`
}

// SavedComparison is a stored comparison (labels, ignored keys and
// the diff JSON) the user can reopen from the comparison studio.
type SavedComparison struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	SourceLabel string     `json:"sourceLabel"`
	TargetLabel string     `json:"targetLabel"`
	SourceEnv   string     `json:"sourceEnv"`
	TargetEnv   string     `json:"targetEnv"`
	Ignored     []string   `json:"ignored"`
	Diff        SchemaDiff `json:"diff"`
	CreatedAt   string     `json:"createdAt"`
}

// ComparisonReport is the exported HTML diff report. PDF is via the
// browser/OS print dialog on this HTML — stated in the report
// itself, never claimed as native PDF generation.
type ComparisonReport struct {
	Filename string `json:"filename"`
	HTML     string `json:"html"`
}

// MigrationExportResult lists files written to an export folder.
type MigrationExportResult struct {
	Folder string   `json:"folder"`
	Files  []string `json:"files"`
}
