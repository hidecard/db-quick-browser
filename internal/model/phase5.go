package model

// v1.5 DTOs: CSV import, read-only ERD and schema compare. Field names
// and JSON tags are the binding contract the frontend is built against;
// keep them stable. (SSH tunnel fields live on Profile in model.go.)

// --- CSV import ---

// CSVPreview is a look at a CSV file before importing: the header row
// (or generated column1..columnN names when HasHeader is false), the
// first 20 data rows, the inferred type per column
// (int|float|bool|date|text) and the total data-row count. HasHeader
// is a guess — the import request carries the user's final choice.
type CSVPreview struct {
	Headers       []string   `json:"headers"`
	Rows          [][]string `json:"rows"`
	InferredTypes []string   `json:"inferredTypes"`
	HasHeader     bool       `json:"hasHeader"`
	Format        string     `json:"format"` // csv | xlsx | json
	SheetNames    []string   `json:"sheetNames"`
	TotalRows     int64      `json:"totalRows"`
	Note          string     `json:"note,omitempty"`
}

// CSVColumnMapping maps one CSV source column (header name, or
// column1..columnN when the file has no header) onto a target table
// column. An empty Target skips the source column. Type is
// int|float|bool|date|text; empty means "use the inferred type".
type CSVColumnMapping struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Type   string `json:"type"`
	// Transform is an optional pipe-separated rule chain applied
	// before type conversion (Data Studio Phase 7), e.g.
	// "trim|upper", "null-if-empty", "date:iso". See
	// internal/datastudio for the vocabulary.
	Transform string `json:"transform,omitempty"`
}

// CSVImportRequest describes one import job. CreateTable creates Table
// from the mapping/inferred types first (the table must not exist);
// otherwise Table must exist and only mapped target columns are
// inserted (unmapped columns take their defaults). ConflictMode is
// "abort" (default: first bad row rolls the whole import back) or
// "skip" (bad/conflicting rows are skipped and reported, the rest
// commit). EmptyAsNull stores empty text cells as NULL instead of "";
// empty cells in typed (non-text) columns are always NULL. Progress
// is emitted on "import:progress"; CancelJob(JobID) aborts and rolls
// back.
type CSVImportRequest struct {
	JobID        string             `json:"jobId"`
	FilePath     string             `json:"filePath"`
	Table        string             `json:"table"`
	CreateTable  bool               `json:"createTable"`
	HasHeader    bool               `json:"hasHeader"`
	Mapping      []CSVColumnMapping `json:"mapping"`
	ConflictMode string             `json:"conflictMode"` // skip | abort
	EmptyAsNull  bool               `json:"emptyAsNull"`
	Format       string             `json:"format"`            // csv | xlsx | json (empty = infer from extension)
	Sheet        string             `json:"sheet"`             // XLSX sheet name (empty = first sheet)
	MaxRows      int64              `json:"maxRows,omitempty"` // 0 = no cap; file-query mode caps at 500000
	// RemoveDuplicates drops later rows whose mapped values repeat
	// an earlier row (after transforms/conversion). DuplicateColumns
	// names target columns forming the key; empty = all mapped.
	RemoveDuplicates bool     `json:"removeDuplicates,omitempty"`
	DuplicateColumns []string `json:"duplicateColumns,omitempty"`
}

// CSVRowError is one failed row. Row is the 1-based record number in
// the file (the header, when present, is row 1, so the first data row
// is row 2) so the user can find it in an editor.
type CSVRowError struct {
	Row     int64  `json:"row"`
	Message string `json:"message"`
}

// CSVImportResult reports a finished import. In abort mode a failed
// row rolls everything back: RowsInserted is 0, Errors holds that one
// row, and ImportCSV still returns a nil error so the result reaches
// the frontend (a non-nil error would discard it). Errors is capped
// at 100 entries; RowsSkipped counts every skipped row.
type CSVImportResult struct {
	RowsInserted      int64         `json:"rowsInserted"`
	RowsSkipped       int64         `json:"rowsSkipped"`
	Errors            []CSVRowError `json:"errors"`
	Truncated         bool          `json:"truncated"` // MaxRows cap stopped the import early
	DuplicatesRemoved int64         `json:"duplicatesRemoved,omitempty"`
}

// --- ERD (read-only) ---

// ERDTable is one table/view in the ERD: its columns and outgoing
// foreign keys (the edges to other tables).
type ERDTable struct {
	Name        string       `json:"name"`
	Type        string       `json:"type"` // table | view
	Columns     []ColumnInfo `json:"columns"`
	ForeignKeys []FKInfo     `json:"foreignKeys"`
}

// ERDData is the whole-schema ERD payload. Tables is capped (500) so a
// huge schema cannot flood the bridge; TotalTables is the uncapped
// count and Truncated says the cap cut the list.
type ERDData struct {
	Tables      []ERDTable `json:"tables"`
	TotalTables int        `json:"totalTables"`
	Truncated   bool       `json:"truncated"`
}

// --- Schema compare ---

// ColumnChange is one column present in both schemas whose type,
// nullability or default differs. Source is session A, Target is
// session B (see SchemaDiff for the direction definition).
type ColumnChange struct {
	Name          string `json:"name"`
	SourceType    string `json:"sourceType"`
	TargetType    string `json:"targetType"`
	SourceNotNull bool   `json:"sourceNotNull"`
	TargetNotNull bool   `json:"targetNotNull"`
	SourceDefault string `json:"sourceDefault,omitempty"`
	TargetDefault string `json:"targetDefault,omitempty"`
	HasSourceDflt bool   `json:"hasSourceDefault"`
	HasTargetDflt bool   `json:"hasTargetDefault"`
}

// TableDiff is the per-table difference for a table present in both
// schemas. Added = present in source A, missing in target B;
// Removed = present in B, not in A.
type TableDiff struct {
	Name               string         `json:"name"`
	ColumnsAdded       []ColumnInfo   `json:"columnsAdded"`
	ColumnsRemoved     []ColumnInfo   `json:"columnsRemoved"`
	ColumnsChanged     []ColumnChange `json:"columnsChanged"`
	IndexesAdded       []IndexInfo    `json:"indexesAdded"`
	IndexesRemoved     []IndexInfo    `json:"indexesRemoved"`
	ForeignKeysAdded   []FKInfo       `json:"foreignKeysAdded"`
	ForeignKeysRemoved []FKInfo       `json:"foreignKeysRemoved"`
	// Studio Phase 5: view definition / object type change and
	// primary-key change, where introspectable. Check constraints
	// are not in the metadata and are not compared (stated in UI).
	ViewChanged bool     `json:"viewChanged,omitempty"`
	SourceType  string   `json:"sourceType,omitempty"` // table | view
	TargetType  string   `json:"targetType,omitempty"`
	SourceSQL   string   `json:"sourceSql,omitempty"`
	TargetSQL   string   `json:"targetSql,omitempty"`
	PKChanged   bool     `json:"pkChanged,omitempty"`
	SourcePK    []string `json:"sourcePk,omitempty"`
	TargetPK    []string `json:"targetPk,omitempty"`
}

// SchemaDiff compares session A (source) with session B (target).
// Direction: the diff describes what target B needs to match source
// A, and MigrationSQL is a preview of statements that would transform
// B into A. TablesAdded are in A but missing from B (migration
// creates them); TablesRemoved are in B but not A (migration drops
// are emitted as comments only — destructive changes are never
// generated as runnable SQL). MigrationSQL is preview-only: the app
// never executes it.
type SchemaDiff struct {
	SourceTables  int         `json:"sourceTables"`
	TargetTables  int         `json:"targetTables"`
	TablesAdded   []string    `json:"tablesAdded"`
	TablesRemoved []string    `json:"tablesRemoved"`
	TablesChanged []TableDiff `json:"tablesChanged"`
	MigrationSQL  string      `json:"migrationSql"`
	// Studio Phase 5: routines (functions/procedures/triggers)
	// present on one side only, where the driver introspects them.
	// Bodies are not introspected, so a changed body with the same
	// name/kind is not detected — stated in the UI.
	RoutinesAdded   []RoutineInfo `json:"routinesAdded"`
	RoutinesRemoved []RoutineInfo `json:"routinesRemoved"`
}
