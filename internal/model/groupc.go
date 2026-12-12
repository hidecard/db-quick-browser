package model

// Hardening Group C DTOs: schema snapshot/versioning and the advanced
// query workspace (presets/bookmarks/templates, parameterized runs,
// plan comparison, execution timeline).

// --- Schema snapshots ---

// SchemaSnapshotMeta is one captured schema version for a profile.
// Hash is the SHA-256 of the canonical schema JSON (see
// compare.HashDetails): identical schemas hash identically regardless
// of capture order, so the timeline can mark "no change" captures.
type SchemaSnapshotMeta struct {
	ID           int64  `json:"id"`
	ProfileID    int64  `json:"profileId"`
	ProfileName  string `json:"profileName"`
	Name         string `json:"name"`
	Driver       string `json:"driver"`
	Database     string `json:"database"`
	Hash         string `json:"hash"`
	TableCount   int    `json:"tableCount"`
	ColumnCount  int    `json:"columnCount"`
	CreatedAt    string `json:"createdAt"`
	ImportedFrom string `json:"importedFrom,omitempty"` // export file/app version note
}

// SchemaSnapshot is a full snapshot: metadata plus every table's
// detail (columns, indexes, foreign keys). Metadata only — never row
// data. This is also the export/import JSON shape.
type SchemaSnapshot struct {
	Meta   SchemaSnapshotMeta `json:"meta"`
	Tables []TableDetail      `json:"tables"`
}

// SnapshotExport is the portable JSON file format for one snapshot.
type SnapshotExport struct {
	Format     string         `json:"format"` // "dbqb-schema-snapshot"
	Version    int            `json:"version"`
	ExportedAt string         `json:"exportedAt"`
	Snapshot   SchemaSnapshot `json:"snapshot"`
}

// SnapshotMigrationRequest asks for a migration preview between two
// stored snapshots. Direction matches schema compare: SourceID is the
// desired schema (A), TargetID is what would change (B). The result is
// preview-only, exactly like GenerateMigration.
type SnapshotMigrationRequest struct {
	SourceID int64  `json:"sourceId"`
	TargetID int64  `json:"targetId"`
	Format   string `json:"format"` // sql | laravel | goose | golang-migrate
	Name     string `json:"name"`
}

// --- Query workspace presets ---

// QueryParameter is one named parameter of a preset. SQL references it
// as :name. Type is text|number|bool|date; it only guides the prompt
// and literal rendering (values are always rendered as escaped SQL
// literals, never spliced raw).
type QueryParameter struct {
	Name         string `json:"name"`
	Type         string `json:"type"`
	DefaultValue string `json:"defaultValue"`
	Label        string `json:"label,omitempty"`
}

// QueryPreset is a saved, reusable query in the advanced workspace:
// bookmarked presets pin to the top, templates are starting points the
// user instantiates into a tab, tags group/filter, and parameters are
// prompted for before a run.
type QueryPreset struct {
	ID         int64            `json:"id"`
	Name       string           `json:"name"`
	SQL        string           `json:"sql"`
	ProfileID  int64            `json:"profileId"`
	Tags       []string         `json:"tags"`
	Parameters []QueryParameter `json:"parameters"`
	Bookmarked bool             `json:"bookmarked"`
	Template   bool             `json:"template"`
	CreatedAt  string           `json:"createdAt"`
	UpdatedAt  string           `json:"updatedAt"`
}

// RenderPresetRequest renders parameterized SQL with prompted values.
type RenderPresetRequest struct {
	SQL        string            `json:"sql"`
	Parameters []QueryParameter  `json:"parameters"`
	Values     map[string]string `json:"values"`
}

// RenderedQuery is parameterized SQL with literals substituted, ready
// to show for review and run through the normal guarded runner.
type RenderedQuery struct {
	SQL        string           `json:"sql"`
	Parameters []QueryParameter `json:"parameters"` // detected, in order
}

// --- Plan comparison ---

// PlanLine is one flattened explain node for side-by-side comparison.
// Status is same|only-a|only-b|changed (changed = same node identity,
// different cost/rows/detail).
type PlanLine struct {
	Depth   int     `json:"depth"`
	Label   string  `json:"label"`
	Detail  string  `json:"detail"`
	Cost    float64 `json:"cost"`
	Rows    float64 `json:"rows"`
	Warning bool    `json:"warning"`
	Status  string  `json:"status"`
}

// PlanComparison is two EXPLAIN results plus aligned diff lines.
type PlanComparison struct {
	A          ExplainResult `json:"a"`
	B          ExplainResult `json:"b"`
	LinesA     []PlanLine    `json:"linesA"`
	LinesB     []PlanLine    `json:"linesB"`
	TotalCostA float64       `json:"totalCostA"`
	TotalCostB float64       `json:"totalCostB"`
	Summary    string        `json:"summary"`
}

// --- Execution timeline ---

// ExecutionTimeline is recent history in chronological order with the
// duration summary the chart needs. Sourced from local history only.
type ExecutionTimeline struct {
	Entries   []HistoryEntry `json:"entries"` // oldest first
	TotalRuns int            `json:"totalRuns"`
	Errors    int            `json:"errors"`
	AvgMs     int64          `json:"avgMs"`
	MaxMs     int64          `json:"maxMs"`
	P95Ms     int64          `json:"p95Ms"`
}
