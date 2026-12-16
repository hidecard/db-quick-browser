package storage

import (
	"database/sql"
	"encoding/json"
	"strings"

	"dbquickbrowser/internal/model"
)

// Studio Phase 4: saved schema diagrams (layout + draft) per profile.
// The diagram JSON holds schema metadata and canvas positions only —
// never row data, never secrets. Size-capped so a corrupt/huge draft
// cannot bloat app.db.

const maxDiagramJSONBytes = 5 << 20 // 5 MiB

// SaveDiagram inserts (ID 0) or updates a diagram and returns it with
// ID/UpdatedAt filled in.
func (s *Store) SaveDiagram(diagram model.Diagram) (model.Diagram, error) {
	diagram.Name = strings.TrimSpace(diagram.Name)
	if diagram.Name == "" {
		return model.Diagram{}, model.NewError("invalid_diagram", "Diagram name is required", "", false)
	}
	if diagram.Tables == nil {
		diagram.Tables = []model.DiagramTable{}
	}
	encoded, err := json.Marshal(diagram)
	if err != nil {
		return model.Diagram{}, err
	}
	if len(encoded) > maxDiagramJSONBytes {
		return model.Diagram{}, model.NewError("invalid_diagram",
			"Diagram is too large to save (over 5 MiB of schema metadata)", "", false)
	}
	diagram.UpdatedAt = now()
	encoded, err = json.Marshal(diagram)
	if err != nil {
		return model.Diagram{}, err
	}
	if diagram.ID == 0 {
		res, err := s.db.Exec(
			`INSERT INTO diagrams(profile_id, name, driver, table_count, diagram_json, created_at, updated_at)
			 VALUES(?,?,?,?,?,?,?)`,
			diagram.ProfileID, diagram.Name, diagram.Driver, len(diagram.Tables),
			string(encoded), diagram.UpdatedAt, diagram.UpdatedAt)
		if err != nil {
			return model.Diagram{}, err
		}
		diagram.ID, err = res.LastInsertId()
		if err != nil {
			return model.Diagram{}, err
		}
		// Re-store with the assigned ID embedded.
		encoded, _ = json.Marshal(diagram)
		_, err = s.db.Exec(`UPDATE diagrams SET diagram_json = ? WHERE id = ?`, string(encoded), diagram.ID)
		return diagram, err
	}
	res, err := s.db.Exec(
		`UPDATE diagrams SET profile_id = ?, name = ?, driver = ?, table_count = ?,
		 diagram_json = ?, updated_at = ? WHERE id = ?`,
		diagram.ProfileID, diagram.Name, diagram.Driver, len(diagram.Tables),
		string(encoded), diagram.UpdatedAt, diagram.ID)
	if err != nil {
		return model.Diagram{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.Diagram{}, model.NewError("diagram_not_found", "Saved diagram no longer exists", "", false)
	}
	return diagram, nil
}

// ListDiagrams returns saved-diagram summaries for one profile
// (profileID 0 = all profiles), newest first.
func (s *Store) ListDiagrams(profileID int64) ([]model.SavedDiagram, error) {
	query := `SELECT id, profile_id, name, driver, table_count, updated_at FROM diagrams`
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
	out := []model.SavedDiagram{}
	for rows.Next() {
		var d model.SavedDiagram
		if err := rows.Scan(&d.ID, &d.ProfileID, &d.Name, &d.Driver, &d.TableCount, &d.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// GetDiagram loads one saved diagram by ID.
func (s *Store) GetDiagram(id int64) (model.Diagram, error) {
	var encoded string
	err := s.db.QueryRow(`SELECT diagram_json FROM diagrams WHERE id = ?`, id).Scan(&encoded)
	if err == sql.ErrNoRows {
		return model.Diagram{}, model.NewError("diagram_not_found", "Saved diagram no longer exists", "", false)
	}
	if err != nil {
		return model.Diagram{}, err
	}
	var diagram model.Diagram
	if err := json.Unmarshal([]byte(encoded), &diagram); err != nil {
		return model.Diagram{}, model.NewError("invalid_diagram", "Saved diagram data is corrupt", err.Error(), false)
	}
	if diagram.Tables == nil {
		diagram.Tables = []model.DiagramTable{}
	}
	return diagram, nil
}

// DeleteDiagram removes one saved diagram.
func (s *Store) DeleteDiagram(id int64) error {
	res, err := s.db.Exec(`DELETE FROM diagrams WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.NewError("diagram_not_found", "Saved diagram no longer exists", "", false)
	}
	return nil
}
