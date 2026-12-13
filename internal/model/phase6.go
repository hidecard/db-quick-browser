package model

// Phase 6 DTOs: query explain plans, fake-data generation, the
// OpenAI-compatible AI assistant and the JSON validator. Field names
// and JSON tags are the binding contract the frontend is built
// against; keep them stable.

// --- Explain ---

// ExplainNode is one node of a query-plan tree. Cost/Rows are the
// planner estimates (0 when the dialect does not report them, e.g.
// SQLite); ActualMs is the measured time and is only set for
// EXPLAIN ANALYZE. Warning marks full/sequential table scans.
// Children is always non-nil.
type ExplainNode struct {
	ID       string         `json:"id"`
	Label    string         `json:"label"`
	NodeType string         `json:"nodeType"`
	Table    string         `json:"table"`
	Detail   string         `json:"detail"`
	Cost     float64        `json:"cost"`
	Rows     float64        `json:"rows"`
	ActualMs float64        `json:"actualMs"`
	Warning  bool           `json:"warning"`
	Children []*ExplainNode `json:"children"`
}

// ExplainResult is one explained statement. Analyze reports whether
// the statement was actually executed for analysis (PostgreSQL
// EXPLAIN ANALYZE / MySQL EXPLAIN ANALYZE); it is false when the
// dialect/server fell back to a plain estimated plan, which is also
// noted in Warnings. Raw is the pretty-printed JSON plan
// (PostgreSQL/MySQL) or the tabular plan text (SQLite, MySQL
// fallback). Warnings is always non-nil.
type ExplainResult struct {
	Dialect     string       `json:"dialect"`
	Analyze     bool         `json:"analyze"`
	SQL         string       `json:"sql"`
	Root        *ExplainNode `json:"root"`
	Raw         string       `json:"raw"`
	DurationMs  int64        `json:"durationMs"`
	Warnings    []string     `json:"warnings"`
	RoutedTo    string       `json:"routedTo,omitempty"`
	RoutingNote string       `json:"routingNote,omitempty"`
}

// --- Fake data ---

// FakeColumnPlan is the generator chosen for one column. Generator is
// one of name|email|phone|city|company|lorem|text|int|float|decimal|
// money|date|datetime|bool|uuid|enum|fk|skip. EnumValues supplies the
// choices for the enum generator; when empty, distinct existing values
// are sampled from the table. Plans returned by PreviewFakeRows are
// the resolved plans (inference applied, FK columns rewritten to
// "fk"), so the frontend can show and edit them.
type FakeColumnPlan struct {
	Column     string   `json:"column"`
	Generator  string   `json:"generator"`
	EnumValues []string `json:"enumValues,omitempty"`
}

// FakeRequest describes one preview/generation job. Count is capped
// at 100000 for generation; preview shows up to 10 rows and tolerates
// Count == 0. Seed makes generation deterministic: the same seed,
// plans and count always produce the same rows. Columns may be empty
// (all generators inferred) or partial (missing columns inferred).
type FakeRequest struct {
	SessionID string           `json:"sessionId"`
	Table     string           `json:"table"`
	Count     int              `json:"count"`
	Seed      int64            `json:"seed"`
	Columns   []FakeColumnPlan `json:"columns"`
	// Locale selects a faker locale: "" or "my-MM" is the built-in
	// Myanmar generator; any other value must match an enabled faker
	// plugin's locale (e.g. "th-TH"). Unknown/disabled locales are an
	// error, never a silent fallback.
	Locale string `json:"locale,omitempty"`
}

// FakePreview is up to 10 generated rows (display strings, in table
// column order; skipped columns show "") plus the resolved plans.
type FakePreview struct {
	Table   string           `json:"table"`
	Columns []string         `json:"columns"`
	Plans   []FakeColumnPlan `json:"plans"`
	Rows    [][]string       `json:"rows"`
}

// FakeResult reports a committed generation. Progress is emitted on
// "fake:progress" as {done, total}; CancelFakeGeneration aborts and
// rolls the whole insert back.
type FakeResult struct {
	Inserted   int   `json:"inserted"`
	DurationMs int64 `json:"durationMs"`
}

// --- AI assistant ---

// AISettings is the persisted AI-assistant configuration. The API key
// itself never crosses to the frontend: HasKey only says whether one
// is stored in the secrets store.
type AISettings struct {
	BaseURL string `json:"baseUrl"`
	Model   string `json:"model"`
	HasKey  bool   `json:"hasKey"`
}

// SaveAISettingsRequest saves AI settings. A blank APIKey keeps the
// existing stored key; a non-blank one replaces it. BaseURL must be
// an http/https URL (an OpenAI-compatible endpoint, e.g.
// https://api.openai.com/v1 or http://localhost:11434/v1 for Ollama).
type SaveAISettingsRequest struct {
	BaseURL string `json:"baseUrl"`
	Model   string `json:"model"`
	APIKey  string `json:"apiKey"`
}

// AIRequest asks the assistant for SQL against one session's schema.
// Only schema metadata (table/column names, types, PK/FK) is sent to
// the provider — never row data.
type AIRequest struct {
	SessionID string `json:"sessionId"`
	Question  string `json:"question"`
}

// AIResponse is the assistant's answer: one SQL statement plus a
// brief explanation. The SQL is not executed by the backend.
type AIResponse struct {
	SQL         string `json:"sql"`
	Explanation string `json:"explanation"`
	Model       string `json:"model"`
}

// --- JSON validator ---

// ValidateJSONResult is the outcome of validating one JSON text
// (capped at 1 MB). Position is the byte offset of the syntax error
// (0 when valid or when no offset is known). Formatted is the
// 2-space-indented form and Minified the compact form; both are
// empty when the text is invalid or over the size cap. Size is the
// input size in bytes.
type ValidateJSONResult struct {
	Valid     bool   `json:"valid"`
	Error     string `json:"error"`
	Position  int    `json:"position"`
	Formatted string `json:"formatted"`
	Minified  string `json:"minified"`
	Size      int    `json:"size"`
}
