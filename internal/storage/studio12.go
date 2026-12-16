package storage

// Studio Phase 12 storage: recent project folders (app.db v15).
// Path + display name only — project contents live in the folder.

import (
	"os"
	"path/filepath"

	"dbquickbrowser/internal/model"
)

// TouchRecentProject records a project open/create, newest first,
// capped at 20 entries.
func (s *Store) TouchRecentProject(path, name string) error {
	if _, err := s.db.Exec(`INSERT INTO recent_projects (path, name, last_opened_at)
		VALUES (?, ?, ?)
		ON CONFLICT(path) DO UPDATE SET name = excluded.name,
			last_opened_at = excluded.last_opened_at`,
		path, name, nowStr()); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM recent_projects WHERE path NOT IN
		(SELECT path FROM recent_projects ORDER BY last_opened_at DESC LIMIT 20)`)
	return err
}

func (s *Store) ListRecentProjects() ([]model.RecentProject, error) {
	rows, err := s.db.Query(`SELECT path, name, last_opened_at
		FROM recent_projects ORDER BY last_opened_at DESC LIMIT 20`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.RecentProject{}
	for rows.Next() {
		var r model.RecentProject
		if err := rows.Scan(&r.Path, &r.Name, &r.LastOpenedAt); err != nil {
			return nil, err
		}
		if _, err := os.Stat(filepath.Join(r.Path, "project.json")); err == nil {
			r.Exists = true
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) ForgetRecentProject(path string) error {
	_, err := s.db.Exec(`DELETE FROM recent_projects WHERE path = ?`, path)
	return err
}
