package model

// Phase 7 DTOs: table designer/DDL, generic file import, restore,
// index advisor and update checks. All mutation requests are structured;
// the backend generates SQL and never executes frontend-supplied DDL text.

// DesignerColumn is one column definition in the table designer.
// DefaultValue is a literal value (or CURRENT_TIMESTAMP/CURRENT_DATE/
// TRUE/FALSE/NULL), never a raw SQL expression.
type DesignerColumn struct {
	Name          string `json:"name"`
	Type          string `json:"type"`
	Length        int    `json:"length"`
	Precision     int    `json:"precision"`
	Scale         int    `json:"scale"`
	Nullable      bool   `json:"nullable"`
	DefaultValue  string `json:"defaultValue"`
	HasDefault    bool   `json:"hasDefault"`
	PrimaryKey    bool   `json:"primaryKey"`
	AutoIncrement bool   `json:"autoIncrement"`
	Unique        bool   `json:"unique"`
	RefTable      string `json:"refTable"`
	RefColumn     string `json:"refColumn"`
	OnDelete      string `json:"onDelete"`
	OnUpdate      string `json:"onUpdate"`
}

// DesignerForeignKey describes adding one FK constraint.
type DesignerForeignKey struct {
	Name      string `json:"name"`
	Column    string `json:"column"`
	RefTable  string `json:"refTable"`
	RefColumn string `json:"refColumn"`
	OnDelete  string `json:"onDelete"`
	OnUpdate  string `json:"onUpdate"`
}

// DDLRequest is one structured designer operation.
type DDLRequest struct {
	Action       string             `json:"action"` // create_table|drop_table|add_column|drop_column|rename_column|rename_table|add_index|drop_index|add_foreign_key
	Table        string             `json:"table"`
	NewName      string             `json:"newName"`
	Columns      []DesignerColumn   `json:"columns"`
	Column       DesignerColumn     `json:"column"`
	IndexName    string             `json:"indexName"`
	IndexColumns []string           `json:"indexColumns"`
	Unique       bool               `json:"unique"`
	ForeignKey   DesignerForeignKey `json:"foreignKey"`
	ConfirmText  string             `json:"confirmText"`
}

// DDLPreview is generated DDL shown before applying.
type DDLPreview struct {
	Statements    []string `json:"statements"`
	Warnings      []string `json:"warnings"`
	Destructive   bool     `json:"destructive"`
	ConfirmText   string   `json:"confirmText"`
	Transactional bool     `json:"transactional"`
	Table         string   `json:"table"`
}

// DDLResult reports an applied designer operation.
type DDLResult struct {
	Table      string `json:"table"`
	Statements int    `json:"statements"`
	DurationMs int64  `json:"durationMs"`
}

// RestorePreview summarises a SQL dump without executing it.
type RestorePreview struct {
	FilePath             string   `json:"filePath"`
	Bytes                int64    `json:"bytes"`
	StatementCount       int      `json:"statementCount"`
	Tables               []string `json:"tables"`
	DestructiveCount     int      `json:"destructiveCount"`
	DestructivePreview   []string `json:"destructivePreview"`
	Kinds                []string `json:"kinds"`
	Warnings             []string `json:"warnings"`
	TargetProfile        string   `json:"targetProfile"`
	TargetReadOnly       bool     `json:"targetReadOnly"`
	TargetProduction     bool     `json:"targetProduction"`
	RequiresExtraConfirm bool     `json:"requiresExtraConfirm"`
}

// RestoreRequest is a confirmed restore job. ConfirmText must equal the
// target profile name. ExtraConfirm is additionally required for a
// read-only or production-labelled target; read-only still cannot write
// unless the profile itself is changed outside this flow, so the backend
// rejects it after the explicit acknowledgement is checked.
type RestoreRequest struct {
	JobID        string `json:"jobId"`
	FilePath     string `json:"filePath"`
	ConfirmText  string `json:"confirmText"`
	ExtraConfirm bool   `json:"extraConfirm"`
}

// RestoreResult reports executed statements. On error, Executed is the
// count completed before stop-on-error.
type RestoreResult struct {
	FilePath   string `json:"filePath"`
	Executed   int    `json:"executed"`
	Total      int    `json:"total"`
	DurationMs int64  `json:"durationMs"`
	Error      string `json:"error,omitempty"`
}

// IndexSuggestion is one advisor recommendation. Benefit is qualitative
// and evidence-based; no fabricated speedup percentage is reported.
type IndexSuggestion struct {
	Table       string   `json:"table"`
	Columns     []string `json:"columns"`
	IndexName   string   `json:"indexName"`
	Reason      string   `json:"reason"`
	Benefit     string   `json:"benefit"`
	SQL         string   `json:"sql"`
	Existing    bool     `json:"existing"`
	ScanRows    float64  `json:"scanRows"`
	PlanWarning bool     `json:"planWarning"`
}

// IndexUsage is best-effort usage metadata for an existing index.
type IndexUsage struct {
	Name      string   `json:"name"`
	Unique    bool     `json:"unique"`
	Columns   []string `json:"columns"`
	Scans     int64    `json:"scans"`
	HasScans  bool     `json:"hasScans"`
	Unused    bool     `json:"unused"`
	Duplicate bool     `json:"duplicate"`
	Note      string   `json:"note"`
}

// IndexAnalysis is the standalone per-table advisor result.
type IndexAnalysis struct {
	Table       string            `json:"table"`
	Indexes     []IndexUsage      `json:"indexes"`
	Suggestions []IndexSuggestion `json:"suggestions"`
	Notes       []string          `json:"notes"`
}

// ExplainAdvice combines a plan with index suggestions extracted from it.
type ExplainAdvice struct {
	Explain     ExplainResult     `json:"explain"`
	Suggestions []IndexSuggestion `json:"suggestions"`
	// Analysis is the Phase 8 plan summary: sequential/full scans,
	// costliest node and evidence-ranked bottlenecks. Recommendation
	// SQL is copy-only; nothing is ever created automatically.
	Analysis PlanAnalysis `json:"analysis"`
}

// UpdateInfo is the result of checking GitHub Releases. Checked=false
// means the automatic check was throttled/disabled and no request ran.
type UpdateInfo struct {
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion"`
	UpdateAvailable bool   `json:"updateAvailable"`
	ReleaseURL      string `json:"releaseUrl"`
	DownloadURL     string `json:"downloadUrl"`
	ReleaseName     string `json:"releaseName"`
	PublishedAt     string `json:"publishedAt"`
	Checked         bool   `json:"checked"`
	Message         string `json:"message"`
}
