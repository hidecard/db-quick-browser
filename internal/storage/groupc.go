package storage

// Hardening Group C persistence: schema snapshots (metadata JSON per
// profile, named + timestamped + hashed by the app layer) and query
// presets (bookmarks/tags/templates/parameter metadata). Prompted
// parameter values are never stored.

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/workspace"
)

// MaxSnapshotsPerProfile bounds snapshot history growth; oldest are
// pruned on insert beyond this (the timeline UI says so).
const MaxSnapshotsPerProfile = 100

const snapshotMetaCols = `id, profile_id, profile_name, name, driver,
	database_name, hash, table_count, column_count, imported_from, created_at`

func scanSnapshotMeta(rows interface{ Scan(...any) error }) (model.SchemaSnapshotMeta, error) {
	var m model.SchemaSnapshotMeta
	err := rows.Scan(&m.ID, &m.ProfileID, &m.ProfileName, &m.Name, &m.Driver,
		&m.Database, &m.Hash, &m.TableCount, &m.ColumnCount, &m.ImportedFrom, &m.CreatedAt)
	return m, err
}

// SaveSchemaSnapshot stores one snapshot and prunes the profile's
// history to MaxSnapshotsPerProfile.
func (s *Store) SaveSchemaSnapshot(snap model.SchemaSnapshot) (model.SchemaSnapshotMeta, error) {
	if strings.TrimSpace(snap.Meta.Name) == "" {
		return model.SchemaSnapshotMeta{}, model.NewError("invalid_snapshot", "Snapshot name is required", "", false)
	}
	tables := snap.Tables
	if tables == nil {
		tables = []model.TableDetail{}
	}
	encoded, err := json.Marshal(tables)
	if err != nil {
		return model.SchemaSnapshotMeta{}, err
	}
	meta := snap.Meta
	meta.TableCount = len(tables)
	meta.ColumnCount = 0
	for _, t := range tables {
		meta.ColumnCount += len(t.Columns)
	}
	if meta.CreatedAt == "" {
		meta.CreatedAt = now()
	}
	res, err := s.db.Exec(
		`INSERT INTO schema_snapshots(profile_id, profile_name, name, driver,
			database_name, hash, table_count, column_count, schema_json,
			imported_from, created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		meta.ProfileID, meta.ProfileName, meta.Name, meta.Driver, meta.Database,
		meta.Hash, meta.TableCount, meta.ColumnCount, string(encoded),
		meta.ImportedFrom, meta.CreatedAt)
	if err != nil {
		return model.SchemaSnapshotMeta{}, fmt.Errorf("save schema snapshot: %w", err)
	}
	meta.ID, _ = res.LastInsertId()
	_, err = s.db.Exec(
		`DELETE FROM schema_snapshots WHERE profile_id = ? AND id NOT IN
			(SELECT id FROM schema_snapshots WHERE profile_id = ?
			 ORDER BY id DESC LIMIT ?)`,
		meta.ProfileID, meta.ProfileID, MaxSnapshotsPerProfile)
	if err != nil {
		return meta, fmt.Errorf("prune schema snapshots: %w", err)
	}
	return meta, nil
}

// ListSchemaSnapshots returns snapshot metadata (newest first),
// optionally for one profile (0 = all profiles).
func (s *Store) ListSchemaSnapshots(profileID int64) ([]model.SchemaSnapshotMeta, error) {
	query := `SELECT ` + snapshotMetaCols + ` FROM schema_snapshots`
	args := []any{}
	if profileID != 0 {
		query += ` WHERE profile_id = ?`
		args = append(args, profileID)
	}
	query += ` ORDER BY id DESC`
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.SchemaSnapshotMeta{}
	for rows.Next() {
		meta, err := scanSnapshotMeta(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, meta)
	}
	return out, rows.Err()
}

// GetSchemaSnapshot returns the full snapshot including table details.
func (s *Store) GetSchemaSnapshot(id int64) (model.SchemaSnapshot, error) {
	var meta model.SchemaSnapshotMeta
	var encoded string
	err := s.db.QueryRow(
		`SELECT `+snapshotMetaCols+`, schema_json FROM schema_snapshots WHERE id = ?`, id).
		Scan(&meta.ID, &meta.ProfileID, &meta.ProfileName, &meta.Name, &meta.Driver,
			&meta.Database, &meta.Hash, &meta.TableCount, &meta.ColumnCount,
			&meta.ImportedFrom, &meta.CreatedAt, &encoded)
	if err == sql.ErrNoRows {
		return model.SchemaSnapshot{}, model.NewError("snapshot_not_found", "Schema snapshot not found", "", false)
	}
	if err != nil {
		return model.SchemaSnapshot{}, err
	}
	tables := []model.TableDetail{}
	if err := json.Unmarshal([]byte(encoded), &tables); err != nil {
		return model.SchemaSnapshot{}, fmt.Errorf("decode schema snapshot: %w", err)
	}
	// Normalise nil slices so the frontend never sees null arrays.
	for i := range tables {
		if tables[i].Columns == nil {
			tables[i].Columns = []model.ColumnInfo{}
		}
		if tables[i].Indexes == nil {
			tables[i].Indexes = []model.IndexInfo{}
		}
		if tables[i].ForeignKeys == nil {
			tables[i].ForeignKeys = []model.FKInfo{}
		}
		if tables[i].KeyColumns == nil {
			tables[i].KeyColumns = []string{}
		}
	}
	return model.SchemaSnapshot{Meta: meta, Tables: tables}, nil
}

func (s *Store) DeleteSchemaSnapshot(id int64) error {
	_, err := s.db.Exec(`DELETE FROM schema_snapshots WHERE id = ?`, id)
	return err
}

// RenameSchemaSnapshot updates only the display name.
func (s *Store) RenameSchemaSnapshot(id int64, name string) error {
	if strings.TrimSpace(name) == "" {
		return model.NewError("invalid_snapshot", "Snapshot name is required", "", false)
	}
	_, err := s.db.Exec(`UPDATE schema_snapshots SET name = ? WHERE id = ?`,
		strings.TrimSpace(name), id)
	return err
}

// --- Query presets ---

const presetCols = `id, name, sql_text, profile_id, tags_json, params_json,
	bookmarked, is_template, created_at, updated_at`

func scanPreset(rows interface{ Scan(...any) error }) (model.QueryPreset, error) {
	var p model.QueryPreset
	var tagsJSON, paramsJSON string
	var bookmarked, template int
	err := rows.Scan(&p.ID, &p.Name, &p.SQL, &p.ProfileID, &tagsJSON, &paramsJSON,
		&bookmarked, &template, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return p, err
	}
	p.Bookmarked = bookmarked != 0
	p.Template = template != 0
	p.Tags = []string{}
	p.Parameters = []model.QueryParameter{}
	_ = json.Unmarshal([]byte(tagsJSON), &p.Tags)
	_ = json.Unmarshal([]byte(paramsJSON), &p.Parameters)
	if p.Tags == nil {
		p.Tags = []string{}
	}
	if p.Parameters == nil {
		p.Parameters = []model.QueryParameter{}
	}
	return p, nil
}

// ListQueryPresets returns presets bookmarked-first, then newest.
func (s *Store) ListQueryPresets() ([]model.QueryPreset, error) {
	rows, err := s.db.Query(`SELECT ` + presetCols + ` FROM query_presets
		ORDER BY bookmarked DESC, updated_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.QueryPreset{}
	for rows.Next() {
		preset, err := scanPreset(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, preset)
	}
	return out, rows.Err()
}

// SaveQueryPreset inserts (ID == 0) or updates a preset. Tags are
// normalised and parameters re-detected from the SQL (declared
// type/default/label metadata is kept for parameters still present).
func (s *Store) SaveQueryPreset(p model.QueryPreset) (model.QueryPreset, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return p, model.NewError("invalid_preset", "Preset name is required", "", false)
	}
	if strings.TrimSpace(p.SQL) == "" {
		return p, model.NewError("invalid_preset", "Preset SQL is required", "", false)
	}
	p.Tags = workspace.NormalizeTags(p.Tags)
	p.Parameters = workspace.DetectParameters(p.SQL, p.Parameters)
	tagsJSON, err := json.Marshal(p.Tags)
	if err != nil {
		return p, err
	}
	paramsJSON, err := json.Marshal(p.Parameters)
	if err != nil {
		return p, err
	}
	stamp := now()
	if p.ID == 0 {
		p.CreatedAt = stamp
		p.UpdatedAt = stamp
		res, err := s.db.Exec(
			`INSERT INTO query_presets(name, sql_text, profile_id, tags_json,
				params_json, bookmarked, is_template, created_at, updated_at)
			 VALUES(?,?,?,?,?,?,?,?,?)`,
			p.Name, p.SQL, p.ProfileID, string(tagsJSON), string(paramsJSON),
			boolToInt(p.Bookmarked), boolToInt(p.Template), p.CreatedAt, p.UpdatedAt)
		if err != nil {
			return p, fmt.Errorf("save query preset: %w", err)
		}
		p.ID, _ = res.LastInsertId()
		return p, nil
	}
	p.UpdatedAt = stamp
	_, err = s.db.Exec(
		`UPDATE query_presets SET name=?, sql_text=?, profile_id=?, tags_json=?,
			params_json=?, bookmarked=?, is_template=?, updated_at=? WHERE id=?`,
		p.Name, p.SQL, p.ProfileID, string(tagsJSON), string(paramsJSON),
		boolToInt(p.Bookmarked), boolToInt(p.Template), p.UpdatedAt, p.ID)
	if err != nil {
		return p, fmt.Errorf("update query preset: %w", err)
	}
	return p, nil
}

func (s *Store) DeleteQueryPreset(id int64) error {
	_, err := s.db.Exec(`DELETE FROM query_presets WHERE id = ?`, id)
	return err
}

// HistoryForTimeline returns up to limit recent history entries,
// optionally for one profile (0 = all), newest first; the workspace
// package orders them chronologically for the chart.
func (s *Store) HistoryForTimeline(profileID int64, limit int) ([]model.HistoryEntry, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	query := `SELECT id, profile_id, sql_text, kind, duration_ms, rows_returned,
		rows_affected, success, error, created_at FROM history`
	args := []any{}
	if profileID != 0 {
		query += ` WHERE profile_id = ?`
		args = append(args, profileID)
	}
	query += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.HistoryEntry{}
	for rows.Next() {
		var e model.HistoryEntry
		var success int
		if err := rows.Scan(&e.ID, &e.ProfileID, &e.SQL, &e.Kind, &e.DurationMs,
			&e.RowsReturned, &e.RowsAffected, &success, &e.Error, &e.CreatedAt); err != nil {
			return nil, err
		}
		e.Success = success != 0
		out = append(out, e)
	}
	return out, rows.Err()
}
