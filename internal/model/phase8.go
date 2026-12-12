package model

// Phase 8 power-user DTOs.

// --- Data diff ---
type DataDiffRequest struct {
	SourceSession string `json:"sourceSession"`
	SourceTable   string `json:"sourceTable"`
	TargetSession string `json:"targetSession"`
	TargetTable   string `json:"targetTable"`
	Limit         int    `json:"limit"` // max rows scanned per side (0 = 50000)
}
type DiffColumnChange struct {
	Column string `json:"column"`
	Old    Cell   `json:"old"`
	New    Cell   `json:"new"`
}
type DiffRow struct {
	Kind    string             `json:"kind"` // added|removed|changed (added = in source, missing in target)
	Key     []KeyValue         `json:"key"`
	Changes []DiffColumnChange `json:"changes,omitempty"`
	Row     []Cell             `json:"row,omitempty"` // full source row for added, target row for removed
}
type DataDiffResult struct {
	Columns       []string  `json:"columns"`
	KeyColumns    []string  `json:"keyColumns"`
	Added         int       `json:"added"`
	Removed       int       `json:"removed"`
	Changed       int       `json:"changed"`
	Unchanged     int       `json:"unchanged"`
	SourceScanned int       `json:"sourceScanned"`
	TargetScanned int       `json:"targetScanned"`
	Truncated     bool      `json:"truncated"`
	Rows          []DiffRow `json:"rows"`
	DurationMs    int64     `json:"durationMs"`
}
type SyncPreview struct {
	Token      string   `json:"token"`
	Statements []string `json:"statements"`
	Inserts    int      `json:"inserts"`
	Updates    int      `json:"updates"`
	Deletes    int      `json:"deletes"`
}
type SyncResult struct {
	Applied int `json:"applied"`
}

// --- Migration generator ---
type MigrationRequest struct {
	SessionA string `json:"sessionA"` // source (desired)
	SessionB string `json:"sessionB"` // target (current)
	Format   string `json:"format"`   // sql | laravel | goose | golang-migrate
	Name     string `json:"name"`
}
type MigrationFile struct {
	Filename string `json:"filename"`
	Content  string `json:"content"`
}
type MigrationResult struct {
	Files []MigrationFile `json:"files"`
	Notes []string        `json:"notes"`
}

// --- ERD export ---
type ERDExport struct {
	SVG      string `json:"svg"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Filename string `json:"filename"`
}

// --- Anonymize copy ---
type MaskRule struct {
	Column string `json:"column"`
	Rule   string `json:"rule"` // keep|name|email|phone|address|hash|null|fake-text
}
type AnonymizeRequest struct {
	SourceSession string     `json:"sourceSession"`
	SourceTable   string     `json:"sourceTable"`
	TargetSession string     `json:"targetSession"`
	TargetTable   string     `json:"targetTable"`
	CreateTable   bool       `json:"createTable"`
	Rules         []MaskRule `json:"rules"`
	Seed          int64      `json:"seed"`
	Limit         int        `json:"limit"`
	JobID         string     `json:"jobId"`
}
type AnonymizePreview struct {
	Columns []string   `json:"columns"`
	Before  [][]Cell   `json:"before"`
	After   [][]string `json:"after"`
	Rules   []MaskRule `json:"rules"`
}
type AnonymizeResult struct {
	Copied int `json:"copied"`
}

// --- Scheduled export ---
type ExportSchedule struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	ProfileID  int64  `json:"profileId"`
	Table      string `json:"table"`
	Query      string `json:"query"`
	Format     string `json:"format"` // csv|json|xlsx|sql
	Folder     string `json:"folder"`
	Frequency  string `json:"frequency"` // hourly|daily|weekly
	TimeOfDay  string `json:"timeOfDay"` // HH:MM
	Weekday    int    `json:"weekday"`   // 0=Sunday
	Enabled    bool   `json:"enabled"`
	LastRunAt  string `json:"lastRunAt"`
	LastStatus string `json:"lastStatus"`
	NextRunAt  string `json:"nextRunAt"`
	CreatedAt  string `json:"createdAt"`
}
type ScheduleRun struct {
	ID         int64  `json:"id"`
	ScheduleID int64  `json:"scheduleId"`
	StartedAt  string `json:"startedAt"`
	Status     string `json:"status"` // ok|error
	Detail     string `json:"detail"`
	Path       string `json:"path"`
}

// --- History analytics ---
type QueryStat struct {
	SQL       string `json:"sql"`
	Runs      int    `json:"runs"`
	AvgMs     int64  `json:"avgMs"`
	MaxMs     int64  `json:"maxMs"`
	LastRunAt string `json:"lastRunAt"`
	ProfileID int64  `json:"profileId"`
}
type DayStat struct {
	Day  string `json:"day"`
	Runs int    `json:"runs"`
}
type ProfileStat struct {
	ProfileID int64 `json:"profileId"`
	Runs      int   `json:"runs"`
	AvgMs     int64 `json:"avgMs"`
	Errors    int   `json:"errors"`
}
type HistoryAnalytics struct {
	TotalRuns   int           `json:"totalRuns"`
	TotalErrors int           `json:"totalErrors"`
	MostRun     []QueryStat   `json:"mostRun"`
	Slowest     []QueryStat   `json:"slowest"`
	PerDay      []DayStat     `json:"perDay"`
	PerProfile  []ProfileStat `json:"perProfile"`
}

// --- Bookmarks + pinned columns ---
type RowBookmark struct {
	ID        int64      `json:"id"`
	ProfileID int64      `json:"profileId"`
	Table     string     `json:"table"`
	Key       []KeyValue `json:"key"`
	Label     string     `json:"label"`
	CreatedAt string     `json:"createdAt"`
}
