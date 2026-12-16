package model

// Studio Phase 4 (Schema Designer) DTOs. A Diagram is a draft model:
// tables/columns carry OriginalName (the live name they came from, ""
// for objects created in the draft) so the backend can diff the draft
// against the live schema and generate structured DDL through the
// existing ddl package. The frontend never sends SQL text; dragging on
// the canvas never edits the live database — only ApplyDiagramDraft
// does, after preview + confirm, and never on a read-only connection.

// DiagramColumn is one draft column. The embedded DesignerColumn is the
// same structured definition the table designer uses (type allowlist,
// literal defaults only, optional inline FK reference).
type DiagramColumn struct {
	ID           string `json:"id"`
	OriginalName string `json:"originalName"` // "" = added in draft
	DesignerColumn
}

// DiagramIndex is one draft index. OriginalName "" = added in draft;
// a live index absent from the draft is dropped on apply. Single-column
// unique indexes are represented as DiagramColumn.Unique instead and do
// not appear here (see designer.FromDetails).
type DiagramIndex struct {
	ID           string   `json:"id"`
	OriginalName string   `json:"originalName"`
	Name         string   `json:"name"`
	Columns      []string `json:"columns"`
	Unique       bool     `json:"unique"`
}

// DiagramTable is one draft table (or view, shown read-only) with its
// canvas position. Deleted marks a live table staged for DROP; a new
// table (OriginalName "") marked Deleted is simply discarded.
type DiagramTable struct {
	ID           string          `json:"id"`
	OriginalName string          `json:"originalName"`
	Name         string          `json:"name"`
	Type         string          `json:"type"` // table | view
	X            float64         `json:"x"`
	Y            float64         `json:"y"`
	Deleted      bool            `json:"deleted"`
	Columns      []DiagramColumn `json:"columns"`
	Indexes      []DiagramIndex  `json:"indexes"`
}

// Diagram is a saved/working schema diagram for one connection profile.
type Diagram struct {
	ID        int64          `json:"id"`
	ProfileID int64          `json:"profileId"`
	Name      string         `json:"name"`
	Driver    string         `json:"driver"`
	Tables    []DiagramTable `json:"tables"`
	UpdatedAt string         `json:"updatedAt,omitempty"`
}

// SavedDiagram is the list-row summary of a stored diagram.
type SavedDiagram struct {
	ID         int64  `json:"id"`
	ProfileID  int64  `json:"profileId"`
	Name       string `json:"name"`
	Driver     string `json:"driver"`
	TableCount int    `json:"tableCount"`
	UpdatedAt  string `json:"updatedAt"`
}

// DiagramIssue is one validation finding. Severity "error" blocks
// apply; "warning" is shown in the inspector/changes panel only.
type DiagramIssue struct {
	Severity string `json:"severity"` // error | warning
	Table    string `json:"table,omitempty"`
	Message  string `json:"message"`
}

// DraftChange is one human-readable staged change for the Changes panel.
type DraftChange struct {
	Kind        string `json:"kind"` // create_table|drop_table|rename_table|add_column|drop_column|rename_column|add_index|drop_index|add_foreign_key
	Table       string `json:"table"`
	Detail      string `json:"detail"`
	Destructive bool   `json:"destructive"`
}

// DraftPreview is the generated DDL + validation for a draft, shown
// before apply. Statements are generated server-side from the
// structured draft; ConfirmText must be typed back when Destructive.
type DraftPreview struct {
	Statements    []string       `json:"statements"`
	Changes       []DraftChange  `json:"changes"`
	Issues        []DiagramIssue `json:"issues"`
	Warnings      []string       `json:"warnings"`
	Destructive   bool           `json:"destructive"`
	ConfirmText   string         `json:"confirmText"`
	Transactional bool           `json:"transactional"`
	ReadOnly      bool           `json:"readOnly"`
	Valid         bool           `json:"valid"`
}

// DraftApplyRequest applies a draft. SnapshotBefore captures a schema
// snapshot (existing snapshot store) before executing, as the schema
// version-history checkpoint for the change.
type DraftApplyRequest struct {
	Diagram        Diagram `json:"diagram"`
	ConfirmText    string  `json:"confirmText"`
	SnapshotBefore bool    `json:"snapshotBefore"`
}

// DraftApplyResult reports an applied draft. On a mid-apply failure in
// a non-transactional dialect, Statements is the count that completed.
type DraftApplyResult struct {
	Statements   int    `json:"statements"`
	DurationMs   int64  `json:"durationMs"`
	SnapshotID   int64  `json:"snapshotId,omitempty"`
	SnapshotName string `json:"snapshotName,omitempty"`
}

// DiagramSQL is diagram -> SQL generation for one dialect (export /
// copy; never executed by this call).
type DiagramSQL struct {
	Dialect string         `json:"dialect"`
	SQL     string         `json:"sql"`
	Issues  []DiagramIssue `json:"issues"`
}
