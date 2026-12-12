package storage

import (
	"encoding/json"
	"fmt"
	"time"

	"dbquickbrowser/internal/model"
)

// Size snapshots (hardening Group B): database/table sizes recorded
// in app.db when the performance dashboard is viewed (throttled by
// the app layer) and on the configured schedule for connected
// sessions while the app is open. Only sizes are stored — never row
// data. At most sizeSnapshotKeep points per profile are retained.

const sizeSnapshotKeep = 200

// AddSizeSnapshot stores one point for a profile and prunes older
// points beyond the retention cap.
func (s *Store) AddSizeSnapshot(profileID int64, driver, database string,
	point model.PerfSizePoint) error {
	if point.CapturedAt == "" {
		point.CapturedAt = now()
	}
	tables := point.Tables
	if tables == nil {
		tables = []model.PerfTableSize{}
	}
	encoded, err := json.Marshal(tables)
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(
		`INSERT INTO size_snapshots(profile_id, driver, database_name,
			captured_at, database_size_bytes, tables_json)
		 VALUES(?,?,?,?,?,?)`,
		profileID, driver, database, point.CapturedAt,
		point.DatabaseSizeBytes, string(encoded)); err != nil {
		return fmt.Errorf("add size snapshot: %w", err)
	}
	_, err = s.db.Exec(
		`DELETE FROM size_snapshots WHERE profile_id = ? AND id NOT IN
			(SELECT id FROM size_snapshots WHERE profile_id = ?
			 ORDER BY id DESC LIMIT ?)`,
		profileID, profileID, sizeSnapshotKeep)
	return err
}

// ListSizeSnapshots returns up to limit points for a profile,
// oldest first (chart order).
func (s *Store) ListSizeSnapshots(profileID int64, limit int) ([]model.PerfSizePoint, error) {
	if limit <= 0 || limit > sizeSnapshotKeep {
		limit = sizeSnapshotKeep
	}
	rows, err := s.db.Query(
		`SELECT captured_at, database_size_bytes, tables_json FROM (
			SELECT id, captured_at, database_size_bytes, tables_json
			FROM size_snapshots WHERE profile_id = ?
			ORDER BY id DESC LIMIT ?)
		 ORDER BY id ASC`, profileID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	points := []model.PerfSizePoint{}
	for rows.Next() {
		var point model.PerfSizePoint
		var encoded string
		if err := rows.Scan(&point.CapturedAt, &point.DatabaseSizeBytes, &encoded); err != nil {
			return nil, err
		}
		point.Tables = []model.PerfTableSize{}
		_ = json.Unmarshal([]byte(encoded), &point.Tables)
		points = append(points, point)
	}
	return points, rows.Err()
}

// LastSizeSnapshotAt returns when the newest point for a profile
// was captured (zero time when none exists).
func (s *Store) LastSizeSnapshotAt(profileID int64) (time.Time, error) {
	var captured string
	err := s.db.QueryRow(
		`SELECT captured_at FROM size_snapshots WHERE profile_id = ?
		 ORDER BY id DESC LIMIT 1`, profileID).Scan(&captured)
	if err != nil {
		// No rows is the normal first-run case, not a failure.
		return time.Time{}, nil
	}
	parsed, perr := time.Parse(time.RFC3339, captured)
	if perr != nil {
		return time.Time{}, nil
	}
	return parsed, nil
}
