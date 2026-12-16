package model

// Database Engineering Studio Phases 7+8 payloads: import plan preview
// (Data Studio) and performance analysis (Performance Analyzer).

// ImportPlanPreview is the dry-run of an import mapping: the file is
// scanned with transforms, type conversion and duplicate detection
// applied, but nothing is written. Errors are capped; ErrorCount is
// the true total over the scanned rows. Sample holds the first
// transformed rows (target column order in Columns; NULL renders as
// the literal string "NULL" only in SampleNulls positions — Sample
// itself keeps "" and SampleNulls marks which cells are NULL).
type ImportPlanPreview struct {
	Format            string        `json:"format"`
	Columns           []string      `json:"columns"` // target columns, mapping order
	Sample            [][]string    `json:"sample"`
	SampleNulls       [][]bool      `json:"sampleNulls"`
	TotalRows         int64         `json:"totalRows"`   // rows in file (preview count)
	ScannedRows       int64         `json:"scannedRows"` // rows actually dry-run
	ValidRows         int64         `json:"validRows"`
	ErrorCount        int64         `json:"errorCount"`
	Errors            []CSVRowError `json:"errors"`
	DuplicatesRemoved int64         `json:"duplicatesRemoved"`
	Truncated         bool          `json:"truncated"` // scan cap reached; counts cover scanned rows only
	Notes             []string      `json:"notes"`
}

// PerfBottleneck is one evidence-ranked performance finding. Evidence
// always cites the measured numbers behind it; SQL, when present, is
// a recommendation for the user to review and copy — the app never
// executes it automatically (spec §4.10).
type PerfBottleneck struct {
	ID             string  `json:"id"`
	Kind           string  `json:"kind"` // slow-query|running-query|seq-scan|cache|connections|deadlocks|table-size|index|health
	Title          string  `json:"title"`
	Severity       string  `json:"severity"` // high|medium|low
	Score          float64 `json:"score"`    // ranking weight, higher first
	Evidence       string  `json:"evidence"`
	Recommendation string  `json:"recommendation"`
	SQL            string  `json:"sql,omitempty"` // copy-only, never auto-run
	Table          string  `json:"table,omitempty"`
}

// PerfQueryStats summarises this app's local query history (the only
// execution-time source available on every driver, including SQLite).
type PerfQueryStats struct {
	Source     string  `json:"source"`
	Count      int     `json:"count"`
	Errors     int     `json:"errors"`
	AvgMs      float64 `json:"avgMs"`
	P95Ms      float64 `json:"p95Ms"`
	MaxMs      float64 `json:"maxMs"`
	SlowestSQL string  `json:"slowestSql"`
	Note       string  `json:"note"`
}

// PerfAnalysis is the Phase 8 analyzer payload: the existing
// PerfStats plus ranked bottlenecks, local query-time statistics and
// an honest per-driver capability subset.
type PerfAnalysis struct {
	Stats       PerfStats        `json:"stats"`
	Bottlenecks []PerfBottleneck `json:"bottlenecks"`
	QueryStats  PerfQueryStats   `json:"queryStats"`
	// Capabilities states, per area, what this driver/server actually
	// reports ("available: …" / "n/a: …") so the UI never implies
	// coverage it does not have.
	Capabilities []string `json:"capabilities"`
}

// SeqScan is one sequential/full scan found in an explain plan.
type SeqScan struct {
	Table    string  `json:"table"`
	NodeType string  `json:"nodeType"`
	Rows     float64 `json:"rows"`
	Cost     float64 `json:"cost"`
	ActualMs float64 `json:"actualMs"`
	Detail   string  `json:"detail"`
}

// PlanAnalysis summarises one explain plan (Phase 8).
type PlanAnalysis struct {
	NodeCount     int              `json:"nodeCount"`
	SeqScans      []SeqScan        `json:"seqScans"`
	Costliest     string           `json:"costliest"` // label of highest-cost node
	MaxCost       float64          `json:"maxCost"`
	TotalActualMs float64          `json:"totalActualMs"` // root actual time, 0 when not analyzed
	Bottlenecks   []PerfBottleneck `json:"bottlenecks"`
	Notes         []string         `json:"notes"`
}
