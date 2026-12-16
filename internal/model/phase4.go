package model

// Phase 4 DTOs: multi-statement tabs, saved queries/settings/tabs
// persistence, streaming export, column stats and backup/dump. Field
// names and JSON tags are the binding contract the frontend is built
// against; keep them stable.

// StatementSpan is one statement carved out of a multi-statement SQL
// text by the dialect-aware splitter. Start/End are rune offsets into
// the original text (End exclusive) covering the trimmed statement
// without its terminating semicolon; SQL is that trimmed text.
type StatementSpan struct {
	SQL   string `json:"sql"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

// StatementResult is the outcome of one statement inside RunQueryTab.
// Execution stops at the first failing statement; that statement carries
// Error (the mapped AppError text) and later statements are not run and
// not present in the slice.
type StatementResult struct {
	Index  int         `json:"index"`
	SQL    string      `json:"sql"`
	Result QueryResult `json:"result"`
	Error  string      `json:"error,omitempty"`
}

// Settings is the persisted user-settings object (one JSON value in the
// settings table). PinnedTables/RecentTables hold "profileID:table"
// strings managed by the frontend; the backend only persists them.
type Settings struct {
	Theme               string   `json:"theme"` // system|dark|light|dracula|nord|solarized-*|plugin:<id>
	DefaultPageSize     int      `json:"defaultPageSize"`
	QueryTimeoutSec     int      `json:"queryTimeoutSec"`
	ResultCap           int      `json:"resultCap"`
	ConfirmBeforeDelete bool     `json:"confirmBeforeDelete"`
	GridFontSize        int      `json:"gridFontSize"`
	CheckForUpdates     bool     `json:"checkForUpdates"`
	PinnedTables        []string `json:"pinnedTables"`
	RecentTables        []string `json:"recentTables"`
	// Monitoring (hardening Group B). LongQueryThresholdSec is the
	// running-query warning threshold on the performance dashboard.
	// SizeSnapshotHours is the scheduled size-snapshot interval for
	// connected sessions while the app is open; -1 means off, 0 in a
	// stored object means "not set yet" and normalizes to 24.
	LongQueryThresholdSec int `json:"longQueryThresholdSec"`
	SizeSnapshotHours     int `json:"sizeSnapshotHours"`
	// Phase 8 power tools.
	VimMode       bool                `json:"vimMode"`
	PinnedColumns map[string][]string `json:"pinnedColumns"` // "profileId:table" -> columns
	// Data Studio Phase 7: per-table column widths (px) and display
	// order, keyed "profileId:table" like PinnedColumns.
	ColumnWidths map[string]map[string]int `json:"columnWidths"`
	ColumnOrder  map[string][]string       `json:"columnOrder"`
	GroupColors  map[string]string         `json:"groupColors"` // group name -> hex color
}

// DefaultSettings returns the settings used before anything is saved
// (and the fallback for any field missing from a stored object).
func DefaultSettings() Settings {
	return Settings{
		Theme:                 "system",
		DefaultPageSize:       100,
		QueryTimeoutSec:       30,
		ResultCap:             10000,
		ConfirmBeforeDelete:   true,
		GridFontSize:          13,
		CheckForUpdates:       true,
		LongQueryThresholdSec: 30,
		SizeSnapshotHours:     24,
		PinnedTables:          []string{},
		RecentTables:          []string{},
	}
}

// NormalizeSettings clamps a settings object into the supported ranges,
// substituting defaults for missing/invalid values. ConfirmBeforeDelete
// is left untouched: false is a legitimate saved value.
func NormalizeSettings(s Settings) Settings {
	d := DefaultSettings()
	switch s.Theme {
	case "system", "dark", "light", "dracula", "nord", "solarized-dark", "solarized-light":
	default:
		// Plugin themes persist as "plugin:<id>" (id charset mirrors
		// internal/plugin). Whether that plugin is still installed
		// and enabled is checked where the theme is applied; a
		// missing/disabled plugin theme falls back for display
		// without erasing the saved choice.
		if !validPluginTheme(s.Theme) {
			s.Theme = d.Theme
		}
	}
	if s.DefaultPageSize <= 0 {
		s.DefaultPageSize = d.DefaultPageSize
	}
	if s.DefaultPageSize > 1000 {
		s.DefaultPageSize = 1000
	}
	if s.QueryTimeoutSec <= 0 {
		s.QueryTimeoutSec = d.QueryTimeoutSec
	}
	if s.QueryTimeoutSec > 3600 {
		s.QueryTimeoutSec = 3600
	}
	if s.ResultCap <= 0 {
		s.ResultCap = d.ResultCap
	}
	if s.ResultCap > 1000000 {
		s.ResultCap = 1000000
	}
	if s.GridFontSize <= 0 {
		s.GridFontSize = d.GridFontSize
	}
	if s.GridFontSize < 10 {
		s.GridFontSize = 10
	}
	if s.GridFontSize > 24 {
		s.GridFontSize = 24
	}
	if s.LongQueryThresholdSec <= 0 {
		s.LongQueryThresholdSec = d.LongQueryThresholdSec
	}
	if s.LongQueryThresholdSec > 86400 {
		s.LongQueryThresholdSec = 86400
	}
	if s.SizeSnapshotHours == 0 {
		s.SizeSnapshotHours = d.SizeSnapshotHours
	}
	if s.SizeSnapshotHours < -1 {
		s.SizeSnapshotHours = -1
	}
	if s.SizeSnapshotHours > 720 {
		s.SizeSnapshotHours = 720
	}
	if s.PinnedTables == nil {
		s.PinnedTables = []string{}
	}
	if s.RecentTables == nil {
		s.RecentTables = []string{}
	}
	if s.PinnedColumns == nil {
		s.PinnedColumns = map[string][]string{}
	}
	if s.GroupColors == nil {
		s.GroupColors = map[string]string{}
	}
	return s
}

// QueryTab is one persisted SQL scratchpad tab, restored on startup.
// ProfileID binds the tab to exactly one connection (Studio §2.4);
// TimeoutSec is the per-tab statement timeout override (0 = profile/
// settings default, still capped by them).
type QueryTab struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	SQL        string `json:"sql"`
	ProfileID  int64  `json:"profileId"`
	TimeoutSec int    `json:"timeoutSec,omitempty"`
}

// ExportRequest describes one streaming export job. Scope is "page"
// (the PageRequest page as-is), "filtered" (every row matching the
// PageRequest search/filters/sort, streamed in chunks) or "query"
// (req.SQL, SELECT only, streamed). Format is csv|json|ndjson|sql|xlsx or
// "plugin:<id>" for an enabled exporter plugin; the SQL
// format inserts into Table (or Page.Table, or "query_result").
// FilePath may be empty in the desktop window, in which case a native
// save dialog asks for it; JobID keys progress events and CancelJob.
type ExportRequest struct {
	JobID    string      `json:"jobId"`
	Format   string      `json:"format"` // csv|json|ndjson|sql|xlsx|plugin:<id>
	Scope    string      `json:"scope"`  // page | filtered | query
	Table    string      `json:"table"`
	Page     PageRequest `json:"page"`
	SQL      string      `json:"sql"`
	FilePath string      `json:"filePath"`
}

// ExportResult reports a finished export file.
type ExportResult struct {
	FilePath    string `json:"filePath"`
	Rows        int64  `json:"rows"`
	Bytes       int64  `json:"bytes"`
	Format      string `json:"format"`
	RoutedTo    string `json:"routedTo,omitempty"`
	RoutingNote string `json:"routingNote,omitempty"`
}

// ProgressEvent is emitted on "export:progress" / "backup:progress"
// while a job streams (throttled), once more with Done=true on success,
// and with Error set on failure/cancellation. On failure the partial
// file is removed.
type ProgressEvent struct {
	JobID string `json:"jobId"`
	Rows  int64  `json:"rows"`
	Bytes int64  `json:"bytes"`
	Done  bool   `json:"done"`
	Error string `json:"error,omitempty"`
}

// ColumnStats summarises one column. Min/Max are the text form of the
// native MIN/MAX ("" when the table is empty or all values are NULL).
// MaxLength is the maximum LENGTH of the value's text form (bytes for
// MySQL LENGTH). Cached marks a result served from the in-memory cache;
// FullScanHint is set for large tables where computing stats scanned
// the whole table and may be slow on bigger data.
type ColumnStats struct {
	Table         string  `json:"table"`
	Column        string  `json:"column"`
	TotalRows     int64   `json:"totalRows"`
	NullCount     int64   `json:"nullCount"`
	DistinctCount int64   `json:"distinctCount"`
	NullPercent   float64 `json:"nullPercent"`
	Min           string  `json:"min"`
	Max           string  `json:"max"`
	MaxLength     int     `json:"maxLength"`
	Cached        bool    `json:"cached"`
	FullScanHint  bool    `json:"fullScanHint"`
}

// BackupResult reports a finished backup/dump file. Tables counts base
// tables dumped (views are not counted); Rows is the total data rows
// written (for SQLite, counted in the source before VACUUM INTO).
type BackupResult struct {
	FilePath string `json:"filePath"`
	Tables   int    `json:"tables"`
	Rows     int64  `json:"rows"`
	Bytes    int64  `json:"bytes"`
}

// validPluginTheme reports whether theme is "plugin:<id>" with a
// plugin-id-shaped suffix (lowercase letters, digits, hyphens).
func validPluginTheme(theme string) bool {
	const prefix = "plugin:"
	if len(theme) <= len(prefix)+1 || theme[:len(prefix)] != prefix {
		return false
	}
	for i, r := range theme[len(prefix):] {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
		case r == '-' && i > 0:
		default:
			return false
		}
	}
	return len(theme)-len(prefix) <= 64
}
