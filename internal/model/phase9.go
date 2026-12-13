package model

// Phase 9 Group A DTOs: global search, data quality, schema docs,
// SQL notebooks, formatter/linter, geo preview, pgvector similarity
// and saved-query Git sync. Backend only in this group; the frontend
// wires these bindings in a later group.

// --- Global search ---

// GlobalSearchRequest searches text-like columns across tables.
// LimitPerTable <= 0 means 20 (hard cap 100). JobID, when set, can be
// cancelled through the existing CancelJob binding.
type GlobalSearchRequest struct {
	SessionID     string `json:"sessionId"`
	Term          string `json:"term"`
	LimitPerTable int    `json:"limitPerTable"`
	JobID         string `json:"jobId"`
}

// GlobalSearchHit is one matched cell. RowKey holds the primary/unique
// key values identifying the row (empty when the table has no usable
// key). Value is a preview of the matched cell, truncated to 200 runes.
type GlobalSearchHit struct {
	Table  string     `json:"table"`
	Column string     `json:"column"`
	RowKey []KeyValue `json:"rowKey"`
	Value  string     `json:"value"`
}

// GlobalSearchTable groups hits for one table. Truncated means the
// per-table hit cap stopped the scan of this table early.
type GlobalSearchTable struct {
	Table     string            `json:"table"`
	Hits      []GlobalSearchHit `json:"hits"`
	Truncated bool              `json:"truncated"`
}

// GlobalSearchResult: tables only — views are skipped (Note says so).
// TablesScanned/TablesSkipped report the caps honestly: at most 200
// tables and 50 text columns per table are scanned, at most 500 hits
// are returned in total.
type GlobalSearchResult struct {
	Term           string              `json:"term"`
	Tables         []GlobalSearchTable `json:"tables"`
	TotalHits      int                 `json:"totalHits"`
	TablesScanned  int                 `json:"tablesScanned"`
	TablesSkipped  int                 `json:"tablesSkipped"`
	ColumnsScanned int                 `json:"columnsScanned"`
	Truncated      bool                `json:"truncated"`
	Note           string              `json:"note"`
	DurationMs     int64               `json:"durationMs"`
	RoutedTo       string              `json:"routedTo,omitempty"`
	RoutingNote    string              `json:"routingNote,omitempty"`
}

// --- Data quality ---

// QualityColumn is the per-column quality summary. NullPct is 0-100.
// Flags: "high-null" (>50% NULL), "all-null", "empty-strings".
type QualityColumn struct {
	Column       string   `json:"column"`
	Type         string   `json:"type"`
	NotNull      bool     `json:"notNull"`
	NullCount    int64    `json:"nullCount"`
	NullPct      float64  `json:"nullPct"`
	EmptyCount   int64    `json:"emptyCount"`   // '' values, text columns only
	InvalidCount int64    `json:"invalidCount"` // email/phone pattern failures in the sample, -1 = not checked
	PatternKind  string   `json:"patternKind"`  // "" | email | phone
	SampledCount int64    `json:"sampledCount"` // values pattern-checked (capped sample)
	Flags        []string `json:"flags"`
}

// QualityOrphan counts child rows whose FK value has no parent row.
type QualityOrphan struct {
	FromColumn string `json:"fromColumn"`
	ToTable    string `json:"toTable"`
	ToColumn   string `json:"toColumn"`
	Orphans    int64  `json:"orphans"`
	Checked    int64  `json:"checked"` // non-NULL FK values
}

// QualityReport is the full read-only quality scan of one table.
// DuplicateGroups/DuplicateRows count rows that repeat on all non-key
// columns (or all columns when there is no key). Method describes how
// each check was computed so the UI can show it honestly.
type QualityReport struct {
	Table           string          `json:"table"`
	RowCount        int64           `json:"rowCount"`
	Columns         []QualityColumn `json:"columns"`
	Orphans         []QualityOrphan `json:"orphans"`
	DuplicateGroups int64           `json:"duplicateGroups"`
	DuplicateRows   int64           `json:"duplicateRows"` // extra rows beyond the first in each group
	Method          string          `json:"method"`
	DurationMs      int64           `json:"durationMs"`
}

// --- Schema documentation ---

// SchemaDoc is generated documentation content; the frontend saves it
// (SaveTextFile). Format is "md" or "html" (self-contained, ERD SVG
// embedded).
type SchemaDoc struct {
	Format     string `json:"format"`
	Filename   string `json:"filename"`
	Content    string `json:"content"`
	TableCount int    `json:"tableCount"`
}

// --- SQL notebook ---

// NotebookCell is one notebook cell. Kind: sql | markdown | chart.
// Chart cells hold SQL in Source and render it as ChartType
// (bar | line | pie) in the frontend.
type NotebookCell struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Source    string `json:"source"`
	ChartType string `json:"chartType,omitempty"`
}

// Notebook is the .dbqnb file format (JSON). Version is the format
// version (1).
type Notebook struct {
	Version int            `json:"version"`
	Title   string         `json:"title"`
	Cells   []NotebookCell `json:"cells"`
}

// NotebookCellResult carries one executed cell's output for HTML
// export: Columns/Rows for sql/chart cells, Error when it failed.
type NotebookCellResult struct {
	CellID  string   `json:"cellId"`
	Columns []string `json:"columns"`
	Rows    [][]Cell `json:"rows"`
	Error   string   `json:"error,omitempty"`
}

// --- SQL formatter + linter ---

// LintWarning is one linter finding. Severity: error | warning | info.
// Position is the rune offset of the finding, or -1 when unknown.
type LintWarning struct {
	Rule     string `json:"rule"`
	Message  string `json:"message"`
	Severity string `json:"severity"`
	Position int    `json:"position"`
}

// FormatLintResult pairs the formatted SQL with lint warnings for the
// original text.
type FormatLintResult struct {
	Formatted string        `json:"formatted"`
	Warnings  []LintWarning `json:"warnings"`
}

// --- Geo (PostGIS / WKT / GeoJSON) ---

// GeoPoint is one [x, y] coordinate (longitude, latitude for SRID 4326).
type GeoPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// GeoGeometry is one parsed geometry. Rings holds point sequences:
// one ring for LineString, outer+inner rings for Polygon, flattened
// parts for Multi* (Parts records how many sub-geometries were
// flattened). Point geometries have a single one-point ring.
type GeoGeometry struct {
	Type  string       `json:"type"` // Point|LineString|Polygon|MultiPoint|MultiLineString|MultiPolygon|GeometryCollection
	Rings [][]GeoPoint `json:"rings"`
	Parts int          `json:"parts"`
}

// GeoRow is one row's geometry plus its key for jumping back.
type GeoRow struct {
	RowKey   []KeyValue  `json:"rowKey"`
	Geometry GeoGeometry `json:"geometry"`
	Raw      string      `json:"raw"` // source text preview, truncated
}

// GeoBBox is the bounding box over all returned geometries.
type GeoBBox struct {
	MinX float64 `json:"minX"`
	MinY float64 `json:"minY"`
	MaxX float64 `json:"maxX"`
	MaxY float64 `json:"maxY"`
}

// GeoPreview is the offline-map payload: parsed geometries + bbox.
// Skipped counts non-NULL values that did not parse as WKT/GeoJSON.
type GeoPreview struct {
	Table   string   `json:"table"`
	Column  string   `json:"column"`
	Rows    []GeoRow `json:"rows"`
	BBox    *GeoBBox `json:"bbox,omitempty"`
	Scanned int      `json:"scanned"`
	Skipped int      `json:"skipped"`
	Method  string   `json:"method"`
}

// --- pgvector similarity ---

// VectorSimilarityRequest ranks rows by distance to a query vector.
// Give QueryVector ("[0.1, 0.2, ...]") or ReferenceKey (key values of
// a row whose vector is the query). Metric: cosine | l2. Limit <= 0
// means 20 (hard cap 200). At most 5000 rows are scanned in Go.
type VectorSimilarityRequest struct {
	SessionID    string     `json:"sessionId"`
	Table        string     `json:"table"`
	Column       string     `json:"column"`
	QueryVector  string     `json:"queryVector"`
	ReferenceKey []KeyValue `json:"referenceKey"`
	Metric       string     `json:"metric"`
	Limit        int        `json:"limit"`
}

// VectorMatch is one ranked row. Distance is cosine distance
// (1 - similarity, lower is closer) or Euclidean distance.
// Preview is a truncated text preview of the vector.
type VectorMatch struct {
	RowKey   []KeyValue `json:"rowKey"`
	Distance float64    `json:"distance"`
	Preview  string     `json:"preview"`
}

// VectorSimilarityResult reports the scan honestly: RowsScanned is
// capped, Skipped counts values that did not parse as vectors of the
// query dimension, Truncated means more rows existed than the cap.
type VectorSimilarityResult struct {
	Table       string        `json:"table"`
	Column      string        `json:"column"`
	Metric      string        `json:"metric"`
	Dimensions  int           `json:"dimensions"`
	Matches     []VectorMatch `json:"matches"`
	RowsScanned int           `json:"rowsScanned"`
	Skipped     int           `json:"skipped"`
	Truncated   bool          `json:"truncated"`
	Method      string        `json:"method"`
	DurationMs  int64         `json:"durationMs"`
}

// --- Saved-query Git sync ---

// GitSyncStatus describes a saved-query sync folder.
type GitSyncStatus struct {
	Dir          string   `json:"dir"`
	IsRepo       bool     `json:"isRepo"`
	Branch       string   `json:"branch"`
	Remote       string   `json:"remote"`
	Dirty        bool     `json:"dirty"`
	ChangedFiles []string `json:"changedFiles"`
	Ahead        int      `json:"ahead"`
	Behind       int      `json:"behind"`
	SQLFiles     int      `json:"sqlFiles"`
	Detail       string   `json:"detail"`
}

// GitSyncResult reports one init/pull/push/export/import operation.
type GitSyncResult struct {
	OK      bool     `json:"ok"`
	Message string   `json:"message"`
	Files   []string `json:"files"`
	Count   int      `json:"count"`
}
