package model

// Studio Phases 9+10: Data Engineering pipelines and Testing Studio
// suites (docs/STUDIO_SPEC.md §4.11/§4.12). Definitions are plain
// JSON so they save identically in app.db and in a project folder
// (pipelines/*.json, tests/*.json). They carry connection references
// by profile id/name only — never secrets.

// --- Phase 9: pipelines ---

// PipelineEndpoint is one side of a pipeline: a connection table or
// a data file (csv/json/parquet/sql dump as source; csv/json as
// target file).
type PipelineEndpoint struct {
	Kind       string `json:"kind"` // table | file
	ProfileID  int64  `json:"profileId,omitempty"`
	Profile    string `json:"profile,omitempty"` // profile name (reference)
	Table      string `json:"table,omitempty"`
	FilePath   string `json:"filePath,omitempty"`
	FileFormat string `json:"fileFormat,omitempty"` // csv|json|parquet|sql
}

// PipelineMapping maps one source column to one target column with
// an optional datastudio transform chain and target type.
type PipelineMapping struct {
	Source    string `json:"source"`
	Target    string `json:"target"`
	Transform string `json:"transform,omitempty"` // datastudio chain, e.g. "trim | upper"
	Type      string `json:"type,omitempty"`      // text|int|real|bool|date (empty = text)
}

// ValidationRule checks one target column after transforms.
// Kinds: required | unique | regex | range | length | enum | type.
// Params: regex pattern / "min..max" / comma list / type name.
type ValidationRule struct {
	Column string `json:"column"`
	Kind   string `json:"kind"`
	Param  string `json:"param,omitempty"`
}

// PipelineCleaning is the data-cleaning step applied before mapping
// transforms: trim, collapse inner whitespace, fill NULL/empty with
// a value, and duplicate removal keyed on the named target columns
// (empty = whole mapped row).
type PipelineCleaning struct {
	Trim          bool     `json:"trim"`
	CollapseSpace bool     `json:"collapseSpace"`
	NullFill      string   `json:"nullFill,omitempty"`
	Dedupe        bool     `json:"dedupe"`
	DedupeColumns []string `json:"dedupeColumns,omitempty"`
}

// Pipeline is a saved source -> mapping/transform/validate -> target
// definition.
type Pipeline struct {
	ID                int64             `json:"id,omitempty"`
	Name              string            `json:"name"`
	Description       string            `json:"description,omitempty"`
	Source            PipelineEndpoint  `json:"source"`
	Target            PipelineEndpoint  `json:"target"`
	Mappings          []PipelineMapping `json:"mappings"`
	Validations       []ValidationRule  `json:"validations,omitempty"`
	Cleaning          PipelineCleaning  `json:"cleaning"`
	BatchSize         int               `json:"batchSize"`         // rows per transaction batch
	OnValidationError string            `json:"onValidationError"` // skip | fail
	CreatedAt         string            `json:"createdAt,omitempty"`
	UpdatedAt         string            `json:"updatedAt,omitempty"`
}

// PipelineRowError is one validation/conversion failure.
type PipelineRowError struct {
	Row     int    `json:"row"` // 1-based source row
	Column  string `json:"column,omitempty"`
	Message string `json:"message"`
}

// TypeMappingRow is one row of the dialect type-mapping table shown
// in preview (source type -> canonical -> target type).
type TypeMappingRow struct {
	SourceColumn string `json:"sourceColumn"`
	SourceType   string `json:"sourceType"`
	TargetColumn string `json:"targetColumn"`
	TargetType   string `json:"targetType"`
	Note         string `json:"note,omitempty"`
}

// PipelinePreview is the dry-run result: nothing is written.
type PipelinePreview struct {
	SourceColumns []string           `json:"sourceColumns"`
	TargetColumns []string           `json:"targetColumns"`
	Rows          [][]string         `json:"rows"` // mapped sample (NULL shown as "NULL")
	Scanned       int                `json:"scanned"`
	Valid         int                `json:"valid"`
	Invalid       int                `json:"invalid"`
	Duplicates    int                `json:"duplicates"`
	Errors        []PipelineRowError `json:"errors"`
	TypeMapping   []TypeMappingRow   `json:"typeMapping"`
	InsertSQL     string             `json:"insertSql"` // parameterised preview, values masked
	Note          string             `json:"note,omitempty"`
}

// PipelineBatch is one transaction batch of a run. Failed batches
// keep their converted rows (PayloadJSON) so an explicit user retry
// can re-insert exactly that batch — writes are never auto-retried.
type PipelineBatch struct {
	Index       int                `json:"index"`
	Status      string             `json:"status"` // ok | failed | skipped
	Rows        int                `json:"rows"`
	Inserted    int                `json:"inserted"`
	Error       string             `json:"error,omitempty"`
	Errors      []PipelineRowError `json:"errors,omitempty"`
	PayloadJSON string             `json:"-"` // converted rows for explicit retry; not sent to UI
	StartedAt   string             `json:"startedAt,omitempty"`
	FinishedAt  string             `json:"finishedAt,omitempty"`
}

// PipelineRun is one execution (history record).
type PipelineRun struct {
	ID         int64           `json:"id,omitempty"`
	PipelineID int64           `json:"pipelineId"`
	Pipeline   string          `json:"pipeline"`
	Status     string          `json:"status"` // running|ok|failed|cancelled|partial
	Scanned    int             `json:"scanned"`
	Inserted   int             `json:"inserted"`
	Skipped    int             `json:"skipped"` // invalid + duplicate rows skipped
	Duplicates int             `json:"duplicates"`
	Error      string          `json:"error,omitempty"`
	Batches    []PipelineBatch `json:"batches"`
	StartedAt  string          `json:"startedAt"`
	FinishedAt string          `json:"finishedAt,omitempty"`
	DurationMs int64           `json:"durationMs"`
}

// --- Phase 10: testing ---

// TestCase is one check in a suite. Kinds:
// schema (table/columns/PK), constraint (FK orphans + unique),
// duplicates, nulls, integrity (row-count bounds + FK), sql
// (read-only assertion), migration (up/down on scratch SQLite).
type TestCase struct {
	ID      string   `json:"id,omitempty"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Enabled bool     `json:"enabled"`
	Table   string   `json:"table,omitempty"`
	Columns []string `json:"columns,omitempty"`
	SQL     string   `json:"sql,omitempty"`     // sql assertion / migration up
	DownSQL string   `json:"downSql,omitempty"` // migration down
	Expect  string   `json:"expect,omitempty"`  // sql: truthy|rows=N|rows>=N|scalar=value|no-error
	MinRows int64    `json:"minRows,omitempty"`
	MaxRows int64    `json:"maxRows,omitempty"` // 0 = unbounded
}

// SeedProfile is a saved fake-data generation profile (deterministic
// seed, Myanmar names by default via internal/fakedata).
type SeedProfile struct {
	Name  string `json:"name"`
	Table string `json:"table"`
	Count int    `json:"count"`
	Seed  int64  `json:"seed"`
}

// TestSuite is a saved set of tests (+ seed profiles), stored in
// app.db and exportable to a project tests/*.json file.
type TestSuite struct {
	ID          int64         `json:"id,omitempty"`
	Name        string        `json:"name"`
	Description string        `json:"description,omitempty"`
	ProfileID   int64         `json:"profileId,omitempty"`
	Profile     string        `json:"profile,omitempty"`
	Tests       []TestCase    `json:"tests"`
	Seeds       []SeedProfile `json:"seeds,omitempty"`
	CreatedAt   string        `json:"createdAt,omitempty"`
	UpdatedAt   string        `json:"updatedAt,omitempty"`
}

// TestCaseResult is one executed test outcome.
type TestCaseResult struct {
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Status     string `json:"status"` // pass | fail | skip | error
	Detail     string `json:"detail"`
	DurationMs int64  `json:"durationMs"`
}

// TestReport is one suite run (history record + export shape).
type TestReport struct {
	ID         int64            `json:"id,omitempty"`
	SuiteID    int64            `json:"suiteId"`
	Suite      string           `json:"suite"`
	Profile    string           `json:"profile,omitempty"`
	Passed     int              `json:"passed"`
	Failed     int              `json:"failed"`
	Skipped    int              `json:"skipped"`
	Errors     int              `json:"errors"`
	Results    []TestCaseResult `json:"results"`
	StartedAt  string           `json:"startedAt"`
	FinishedAt string           `json:"finishedAt,omitempty"`
	DurationMs int64            `json:"durationMs"`
}
