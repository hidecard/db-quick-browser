package storage

import (
	"database/sql"
	"encoding/json"
	"strings"

	"dbquickbrowser/internal/model"
)

// Studio Phases 5/6 storage: saved comparisons, versioned
// migrations, execution runs. Duplicate prevention: UNIQUE(version)
// plus an explicit same-checksum-for-same-target check, so saving
// the identical plan twice is refused with a clear message.

const maxMigrationJSONBytes = 10 << 20 // 10 MiB of schema metadata/SQL

func marshalOr(v any, fallback string) string {
	encoded, err := json.Marshal(v)
	if err != nil {
		return fallback
	}
	return string(encoded)
}

// --- Saved comparisons ---

func (s *Store) SaveComparison(c model.SavedComparison) (model.SavedComparison, error) {
	c.Name = strings.TrimSpace(c.Name)
	if c.Name == "" {
		return model.SavedComparison{}, model.NewError("invalid_comparison", "Comparison name is required", "", false)
	}
	if c.Ignored == nil {
		c.Ignored = []string{}
	}
	c.CreatedAt = now()
	res, err := s.db.Exec(
		`INSERT INTO saved_comparisons(name, source_label, target_label, source_env, target_env, ignored_json, diff_json, created_at)
		 VALUES(?,?,?,?,?,?,?,?)`,
		c.Name, c.SourceLabel, c.TargetLabel, c.SourceEnv, c.TargetEnv,
		marshalOr(c.Ignored, "[]"), marshalOr(c.Diff, "{}"), c.CreatedAt)
	if err != nil {
		return model.SavedComparison{}, err
	}
	c.ID, err = res.LastInsertId()
	return c, err
}

func scanComparison(rows interface{ Scan(...any) error }) (model.SavedComparison, error) {
	var c model.SavedComparison
	var ignored, diff string
	err := rows.Scan(&c.ID, &c.Name, &c.SourceLabel, &c.TargetLabel, &c.SourceEnv,
		&c.TargetEnv, &ignored, &diff, &c.CreatedAt)
	if err != nil {
		return c, err
	}
	c.Ignored = []string{}
	_ = json.Unmarshal([]byte(ignored), &c.Ignored)
	_ = json.Unmarshal([]byte(diff), &c.Diff)
	return c, nil
}

const comparisonCols = `id, name, source_label, target_label, source_env, target_env, ignored_json, diff_json, created_at`

func (s *Store) ListComparisons() ([]model.SavedComparison, error) {
	rows, err := s.db.Query(`SELECT ` + comparisonCols + ` FROM saved_comparisons ORDER BY id DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.SavedComparison{}
	for rows.Next() {
		c, err := scanComparison(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) DeleteComparison(id int64) error {
	res, err := s.db.Exec(`DELETE FROM saved_comparisons WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.NewError("comparison_not_found", "Saved comparison no longer exists", "", false)
	}
	return nil
}

// --- Migrations ---

// SaveMigration inserts a new versioned migration, refusing
// duplicates: same version, or same checksum already saved for the
// same target profile.
func (s *Store) SaveMigration(m model.SavedMigration) (model.SavedMigration, error) {
	if strings.TrimSpace(m.Version) == "" || strings.TrimSpace(m.Name) == "" {
		return model.SavedMigration{}, model.NewError("invalid_migration", "Migration version and name are required", "", false)
	}
	if len(m.PlanJSON)+len(m.SourceSchemaJSON)+len(m.TargetSchemaJSON) > maxMigrationJSONBytes {
		return model.SavedMigration{}, model.NewError("invalid_migration",
			"Migration is too large to save (over 10 MiB of schema metadata)", "", false)
	}
	var existing string
	err := s.db.QueryRow(
		`SELECT version FROM migrations WHERE checksum = ? AND target_profile_id = ? LIMIT 1`,
		m.Checksum, m.TargetProfileID).Scan(&existing)
	if err == nil {
		return model.SavedMigration{}, model.NewError("duplicate_migration",
			"An identical migration (same checksum) is already saved for this target as "+existing, "", false)
	}
	if m.Ignored == nil {
		m.Ignored = []string{}
	}
	if m.Warnings == nil {
		m.Warnings = []string{}
	}
	if m.Status == "" {
		m.Status = "pending"
	}
	m.CreatedAt = now()
	res, err := s.db.Exec(
		`INSERT INTO migrations(version, name, source_label, target_label, target_profile_id,
			target_driver, up_sql, down_sql, checksum, destructive, irreversible, status,
			ignored_json, warnings_json, plan_json, source_schema_json, target_schema_json, created_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		m.Version, m.Name, m.SourceLabel, m.TargetLabel, m.TargetProfileID, m.TargetDriver,
		m.UpSQL, m.DownSQL, m.Checksum, boolToInt(m.Destructive), boolToInt(m.Irreversible),
		m.Status, marshalOr(m.Ignored, "[]"), marshalOr(m.Warnings, "[]"),
		m.PlanJSON, m.SourceSchemaJSON, m.TargetSchemaJSON, m.CreatedAt)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return model.SavedMigration{}, model.NewError("duplicate_migration",
				"A migration with version "+m.Version+" already exists", "", false)
		}
		return model.SavedMigration{}, err
	}
	m.ID, err = res.LastInsertId()
	return m, err
}

const migrationCols = `id, version, name, source_label, target_label, target_profile_id,
	target_driver, up_sql, down_sql, checksum, destructive, irreversible, status,
	ignored_json, warnings_json, plan_json, source_schema_json, target_schema_json, created_at`

func scanMigration(rows interface{ Scan(...any) error }) (model.SavedMigration, error) {
	var m model.SavedMigration
	var destructive, irreversible int
	var ignored, warnings string
	err := rows.Scan(&m.ID, &m.Version, &m.Name, &m.SourceLabel, &m.TargetLabel,
		&m.TargetProfileID, &m.TargetDriver, &m.UpSQL, &m.DownSQL, &m.Checksum,
		&destructive, &irreversible, &m.Status, &ignored, &warnings,
		&m.PlanJSON, &m.SourceSchemaJSON, &m.TargetSchemaJSON, &m.CreatedAt)
	if err != nil {
		return m, err
	}
	m.Destructive = destructive != 0
	m.Irreversible = irreversible != 0
	m.Ignored = []string{}
	m.Warnings = []string{}
	_ = json.Unmarshal([]byte(ignored), &m.Ignored)
	_ = json.Unmarshal([]byte(warnings), &m.Warnings)
	return m, nil
}

func (s *Store) ListMigrations() ([]model.SavedMigration, error) {
	rows, err := s.db.Query(`SELECT ` + migrationCols + ` FROM migrations ORDER BY version DESC LIMIT 500`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.SavedMigration{}
	for rows.Next() {
		m, err := scanMigration(rows)
		if err != nil {
			return nil, err
		}
		// List payload stays light: schema/plan JSON only on Get.
		m.PlanJSON, m.SourceSchemaJSON, m.TargetSchemaJSON = "", "", ""
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) GetMigration(id int64) (model.SavedMigration, error) {
	m, err := scanMigration(s.db.QueryRow(`SELECT `+migrationCols+` FROM migrations WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return model.SavedMigration{}, model.NewError("migration_not_found", "Saved migration no longer exists", "", false)
	}
	return m, err
}

func (s *Store) SetMigrationStatus(id int64, status string) error {
	_, err := s.db.Exec(`UPDATE migrations SET status = ? WHERE id = ?`, status, id)
	return err
}

func (s *Store) DeleteMigration(id int64) error {
	res, err := s.db.Exec(`DELETE FROM migrations WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.NewError("migration_not_found", "Saved migration no longer exists", "", false)
	}
	_, _ = s.db.Exec(`DELETE FROM migration_runs WHERE migration_id = ?`, id)
	return nil
}

// --- Migration runs ---

func (s *Store) AddMigrationRun(r model.MigrationRun) (model.MigrationRun, error) {
	if r.Log == nil {
		r.Log = []model.MigrationLogEntry{}
	}
	res, err := s.db.Exec(
		`INSERT INTO migration_runs(migration_id, profile_id, profile_name, direction, status,
			log_json, verify_text, checkpoint, recovery, error_text, remaining, transactional,
			started_at, finished_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.MigrationID, r.ProfileID, r.ProfileName, r.Direction, r.Status,
		marshalOr(r.Log, "[]"), r.Verify, r.Checkpoint, r.Recovery, r.Error,
		r.Remaining, boolToInt(r.Transactional), r.StartedAt, r.FinishedAt)
	if err != nil {
		return model.MigrationRun{}, err
	}
	r.ID, err = res.LastInsertId()
	return r, err
}

// ListMigrationRuns returns runs newest first; migrationID 0 = all.
func (s *Store) ListMigrationRuns(migrationID int64) ([]model.MigrationRun, error) {
	query := `SELECT r.id, r.migration_id, COALESCE(m.version,''), COALESCE(m.name,''),
		r.profile_id, r.profile_name, r.direction, r.status, r.log_json, r.verify_text,
		r.checkpoint, r.recovery, r.error_text, r.remaining, r.transactional,
		r.started_at, r.finished_at
		FROM migration_runs r LEFT JOIN migrations m ON m.id = r.migration_id`
	args := []any{}
	if migrationID != 0 {
		query += ` WHERE r.migration_id = ?`
		args = append(args, migrationID)
	}
	query += ` ORDER BY r.id DESC LIMIT 200`
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.MigrationRun{}
	for rows.Next() {
		var r model.MigrationRun
		var logJSON string
		var transactional int
		if err := rows.Scan(&r.ID, &r.MigrationID, &r.Version, &r.Name, &r.ProfileID,
			&r.ProfileName, &r.Direction, &r.Status, &logJSON, &r.Verify, &r.Checkpoint,
			&r.Recovery, &r.Error, &r.Remaining, &transactional, &r.StartedAt, &r.FinishedAt); err != nil {
			return nil, err
		}
		r.Transactional = transactional != 0
		r.Log = []model.MigrationLogEntry{}
		_ = json.Unmarshal([]byte(logJSON), &r.Log)
		out = append(out, r)
	}
	return out, rows.Err()
}
