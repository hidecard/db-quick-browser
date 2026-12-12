package storage

import (
	"encoding/json"
	"time"

	"dbquickbrowser/internal/model"
)

func nowStr() string { return time.Now().UTC().Format(time.RFC3339) }

func scanSchedule(row interface{ Scan(...any) error }) (model.ExportSchedule, error) {
	var s model.ExportSchedule
	var enabled int
	err := row.Scan(&s.ID, &s.Name, &s.ProfileID, &s.Table, &s.Query, &s.Format, &s.Folder,
		&s.Frequency, &s.TimeOfDay, &s.Weekday, &enabled, &s.LastRunAt, &s.LastStatus, &s.CreatedAt)
	s.Enabled = enabled != 0
	return s, err
}

const scheduleCols = `id, name, profile_id, table_name, query_text, format, folder, frequency, time_of_day, weekday, enabled, last_run_at, last_status, created_at`

func (s *Store) ListSchedules() ([]model.ExportSchedule, error) {
	rows, err := s.db.Query(`SELECT ` + scheduleCols + ` FROM export_schedules ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.ExportSchedule{}
	for rows.Next() {
		sc, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sc)
	}
	return out, rows.Err()
}

func (s *Store) SaveSchedule(sc model.ExportSchedule) (model.ExportSchedule, error) {
	enabled := 0
	if sc.Enabled {
		enabled = 1
	}
	if sc.ID == 0 {
		sc.CreatedAt = nowStr()
		res, err := s.db.Exec(`INSERT INTO export_schedules
			(name, profile_id, table_name, query_text, format, folder, frequency, time_of_day, weekday, enabled, last_run_at, last_status, created_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			sc.Name, sc.ProfileID, sc.Table, sc.Query, sc.Format, sc.Folder, sc.Frequency,
			sc.TimeOfDay, sc.Weekday, enabled, sc.LastRunAt, sc.LastStatus, sc.CreatedAt)
		if err != nil {
			return sc, err
		}
		sc.ID, _ = res.LastInsertId()
		return sc, nil
	}
	_, err := s.db.Exec(`UPDATE export_schedules SET name=?, profile_id=?, table_name=?, query_text=?,
		format=?, folder=?, frequency=?, time_of_day=?, weekday=?, enabled=? WHERE id=?`,
		sc.Name, sc.ProfileID, sc.Table, sc.Query, sc.Format, sc.Folder, sc.Frequency,
		sc.TimeOfDay, sc.Weekday, enabled, sc.ID)
	return sc, err
}

func (s *Store) DeleteSchedule(id int64) error {
	if _, err := s.db.Exec(`DELETE FROM schedule_runs WHERE schedule_id=?`, id); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM export_schedules WHERE id=?`, id)
	return err
}

func (s *Store) RecordScheduleRun(r model.ScheduleRun) error {
	if r.StartedAt == "" {
		r.StartedAt = nowStr()
	}
	if _, err := s.db.Exec(`INSERT INTO schedule_runs (schedule_id, started_at, status, detail, path) VALUES (?,?,?,?,?)`,
		r.ScheduleID, r.StartedAt, r.Status, r.Detail, r.Path); err != nil {
		return err
	}
	_, err := s.db.Exec(`UPDATE export_schedules SET last_run_at=?, last_status=? WHERE id=?`,
		r.StartedAt, r.Status, r.ScheduleID)
	return err
}

func (s *Store) ListScheduleRuns(scheduleID int64, limit int) ([]model.ScheduleRun, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.Query(`SELECT id, schedule_id, started_at, status, detail, path
		FROM schedule_runs WHERE schedule_id=? ORDER BY id DESC LIMIT ?`, scheduleID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.ScheduleRun{}
	for rows.Next() {
		var r model.ScheduleRun
		if err := rows.Scan(&r.ID, &r.ScheduleID, &r.StartedAt, &r.Status, &r.Detail, &r.Path); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// --- Row bookmarks ---

func (s *Store) ListBookmarks(profileID int64) ([]model.RowBookmark, error) {
	rows, err := s.db.Query(`SELECT id, profile_id, table_name, key_json, label, created_at
		FROM row_bookmarks WHERE profile_id=? ORDER BY id DESC`, profileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.RowBookmark{}
	for rows.Next() {
		var b model.RowBookmark
		var keyJSON string
		if err := rows.Scan(&b.ID, &b.ProfileID, &b.Table, &keyJSON, &b.Label, &b.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(keyJSON), &b.Key)
		if b.Key == nil {
			b.Key = []model.KeyValue{}
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) AddBookmark(b model.RowBookmark) (model.RowBookmark, error) {
	keyJSON, _ := json.Marshal(b.Key)
	b.CreatedAt = nowStr()
	res, err := s.db.Exec(`INSERT INTO row_bookmarks (profile_id, table_name, key_json, label, created_at)
		VALUES (?,?,?,?,?)`, b.ProfileID, b.Table, string(keyJSON), b.Label, b.CreatedAt)
	if err != nil {
		return b, err
	}
	b.ID, _ = res.LastInsertId()
	return b, nil
}

func (s *Store) DeleteBookmark(id int64) error {
	_, err := s.db.Exec(`DELETE FROM row_bookmarks WHERE id=?`, id)
	return err
}

func (s *Store) ClearHistory() error {
	_, err := s.db.Exec(`DELETE FROM history`)
	return err
}
