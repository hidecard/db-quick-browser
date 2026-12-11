package storage

import (
	"encoding/json"
	"strings"

	"dbquickbrowser/internal/model"
)

// Phase 4 storage: saved-query CRUD (with pinned), history search, and
// the Settings / QueryTabs objects persisted as JSON in the settings
// table (same pattern as UIState).

// SaveSavedQuery inserts (ID == 0) or updates a saved query.
func (s *Store) SaveSavedQuery(q model.SavedQuery) (model.SavedQuery, error) {
	q.Name = strings.TrimSpace(q.Name)
	if q.Name == "" {
		return q, model.NewError("invalid_saved_query",
			"Saved query name is required", "", false)
	}
	if strings.TrimSpace(q.SQL) == "" {
		return q, model.NewError("invalid_saved_query",
			"Saved query SQL is empty", "", false)
	}
	if q.ID == 0 {
		q.CreatedAt = now()
		res, err := s.db.Exec(
			`INSERT INTO saved_queries(name, sql_text, profile_id, pinned, created_at)
			 VALUES(?,?,?,?,?)`,
			q.Name, q.SQL, q.ProfileID, boolToInt(q.Pinned), q.CreatedAt)
		if err != nil {
			return q, err
		}
		q.ID, _ = res.LastInsertId()
		return q, nil
	}
	res, err := s.db.Exec(
		`UPDATE saved_queries SET name=?, sql_text=?, profile_id=?, pinned=? WHERE id=?`,
		q.Name, q.SQL, q.ProfileID, boolToInt(q.Pinned), q.ID)
	if err != nil {
		return q, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return q, model.NewError("saved_query_not_found",
			"Saved query not found", "", false)
	}
	// Return the stored row so CreatedAt is authoritative.
	var pinned int
	err = s.db.QueryRow(
		`SELECT id, name, sql_text, profile_id, pinned, created_at
		 FROM saved_queries WHERE id = ?`, q.ID).
		Scan(&q.ID, &q.Name, &q.SQL, &q.ProfileID, &pinned, &q.CreatedAt)
	q.Pinned = pinned != 0
	return q, err
}

// DeleteSavedQuery removes one saved query; deleting a missing ID is a
// no-op.
func (s *Store) DeleteSavedQuery(id int64) error {
	_, err := s.db.Exec(`DELETE FROM saved_queries WHERE id = ?`, id)
	return err
}

// SearchHistory returns history entries whose SQL contains the search
// text (case-insensitive for ASCII; %/_/\ in the text are literal),
// newest first. An empty search returns the most recent entries.
func (s *Store) SearchHistory(search string, limit int) ([]model.HistoryEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	search = strings.TrimSpace(search)
	if search == "" {
		return s.ListHistory(limit)
	}
	pattern := "%" + escapeLikePattern(search) + "%"
	rows, err := s.db.Query(`
		SELECT id, profile_id, sql_text, kind, duration_ms, rows_returned,
			rows_affected, success, error, created_at
		FROM history WHERE sql_text LIKE ? ESCAPE '\'
		ORDER BY id DESC LIMIT ?`, pattern, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []model.HistoryEntry{}
	for rows.Next() {
		var h model.HistoryEntry
		var success int
		if err := rows.Scan(&h.ID, &h.ProfileID, &h.SQL, &h.Kind, &h.DurationMs,
			&h.RowsReturned, &h.RowsAffected, &success, &h.Error, &h.CreatedAt); err != nil {
			return nil, err
		}
		h.Success = success != 0
		entries = append(entries, h)
	}
	return entries, rows.Err()
}

func escapeLikePattern(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// --- Settings object ---

const settingsKey = "settings"

// GetSettings returns the persisted settings merged over the defaults,
// so a stored object missing newer fields (or a corrupt one) still
// yields a complete, normalized Settings.
func (s *Store) GetSettings() (model.Settings, error) {
	settings := model.DefaultSettings()
	raw := s.GetSetting(settingsKey, "")
	if raw != "" {
		// Unmarshal onto the defaults: present fields (including an
		// explicit confirmBeforeDelete=false) override, absent fields
		// keep their defaults.
		_ = json.Unmarshal([]byte(raw), &settings)
	}
	return model.NormalizeSettings(settings), nil
}

// SaveSettings normalizes and persists the settings object, returning
// the normalized value that was stored.
func (s *Store) SaveSettings(settings model.Settings) (model.Settings, error) {
	settings = model.NormalizeSettings(settings)
	raw, err := json.Marshal(settings)
	if err != nil {
		return settings, err
	}
	if err := s.SetSetting(settingsKey, string(raw)); err != nil {
		return settings, err
	}
	return settings, nil
}

// --- Query tabs ---

const queryTabsKey = "query_tabs"

// GetQueryTabs returns the persisted scratchpad tabs (empty slice when
// none were saved or the stored value is corrupt).
func (s *Store) GetQueryTabs() ([]model.QueryTab, error) {
	tabs := []model.QueryTab{}
	raw := s.GetSetting(queryTabsKey, "")
	if raw == "" {
		return tabs, nil
	}
	if err := json.Unmarshal([]byte(raw), &tabs); err != nil {
		return []model.QueryTab{}, nil
	}
	if tabs == nil {
		tabs = []model.QueryTab{}
	}
	return tabs, nil
}

// SaveQueryTabs persists the whole tab list (the frontend owns tab
// identity/order; this is a wholesale replace).
func (s *Store) SaveQueryTabs(tabs []model.QueryTab) error {
	if tabs == nil {
		tabs = []model.QueryTab{}
	}
	raw, err := json.Marshal(tabs)
	if err != nil {
		return err
	}
	return s.SetSetting(queryTabsKey, string(raw))
}
