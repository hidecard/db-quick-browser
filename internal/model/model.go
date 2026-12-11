// Package model holds the DTOs exchanged between the Go backend and the
// React frontend over Wails bindings. Only plain, JSON-friendly types live
// here so the binding contract stays stable across drivers.
package model

import "fmt"

// AppError is the single error shape returned to the frontend:
// {code, message, detail, retryable}. Raw Go/driver errors are mapped into
// this shape in internal/app; the UI never shows a raw error string.
type AppError struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Detail    string `json:"detail,omitempty"`
	Retryable bool   `json:"retryable"`
}

func (e *AppError) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("%s: %s (%s)", e.Code, e.Message, e.Detail)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// NewError builds an AppError.
func NewError(code, message, detail string, retryable bool) *AppError {
	return &AppError{Code: code, Message: message, Detail: detail, Retryable: retryable}
}

// Profile is a saved connection profile. Phase 1 is SQLite-only, but the
// host/port/database/username fields are already present so MySQL and
// PostgreSQL profiles (Phase 2) need no schema migration. Passwords are
// never stored here; Phase 2 keeps them in the OS keyring.
type Profile struct {
	ID                int64  `json:"id"`
	Name              string `json:"name"`
	Driver            string `json:"driver"` // sqlite | mysql | postgres
	Path              string `json:"path"`   // SQLite file path
	Host              string `json:"host"`
	Port              int    `json:"port"`
	Database          string `json:"database"`
	Username          string `json:"username"`
	Group             string `json:"group"`
	Color             string `json:"color"` // local | staging | prod
	ReadOnly          bool   `json:"readOnly"`
	ConnectTimeoutSec int    `json:"connectTimeoutSec"`
	QueryTimeoutSec   int    `json:"queryTimeoutSec"`
	CreatedAt         string `json:"createdAt"`
	UpdatedAt         string `json:"updatedAt"`
}

// SessionInfo describes one live connection session.
type SessionInfo struct {
	ID            string `json:"id"`
	ProfileID     int64  `json:"profileId"`
	ProfileName   string `json:"profileName"`
	Driver        string `json:"driver"`
	ReadOnly      bool   `json:"readOnly"`
	ServerVersion string `json:"serverVersion"`
}

// TableInfo is one table or view. RowEstimate is -1 when unknown; exact
// counts are only computed on demand, never while listing tables.
type TableInfo struct {
	Name        string `json:"name"`
	Type        string `json:"type"` // table | view
	RowEstimate int64  `json:"rowEstimate"`
	SQL         string `json:"sql,omitempty"`
}

// ColumnInfo describes one column.
type ColumnInfo struct {
	Name         string `json:"name"`
	Type         string `json:"type"`
	NotNull      bool   `json:"notNull"`
	DefaultValue string `json:"defaultValue,omitempty"`
	HasDefault   bool   `json:"hasDefault"`
	PK           bool   `json:"pk"`
	PKPosition   int    `json:"pkPosition,omitempty"`
}

// IndexInfo describes one index.
type IndexInfo struct {
	Name    string   `json:"name"`
	Unique  bool     `json:"unique"`
	Columns []string `json:"columns"`
}

// FKInfo describes one foreign-key column mapping.
type FKInfo struct {
	ID         int    `json:"id"`
	FromColumn string `json:"fromColumn"`
	ToTable    string `json:"toTable"`
	ToColumn   string `json:"toColumn"`
	OnUpdate   string `json:"onUpdate"`
	OnDelete   string `json:"onDelete"`
}

// TableDetail is the full metadata for one table (lazy-loaded on open).
type TableDetail struct {
	Table       TableInfo    `json:"table"`
	Columns     []ColumnInfo `json:"columns"`
	Indexes     []IndexInfo  `json:"indexes"`
	ForeignKeys []FKInfo     `json:"foreignKeys"`
}

// Cell is a typed value transported to the frontend. NULL and empty string
// stay distinct, DECIMAL keeps its precision as a string, and BLOB/long
// text is truncated to a preview so a huge value never crosses the bridge.
type Cell struct {
	Kind    string `json:"kind"` // null|int|float|decimal|bool|text|json|bytes|date
	Value   string `json:"value"`
	Preview string `json:"preview,omitempty"`
	Size    int    `json:"size,omitempty"`
}

// Filter is one structured grid filter. Raw WHERE text is never accepted.
type Filter struct {
	Column   string `json:"column"`
	Operator string `json:"operator"` // eq|ne|gt|gte|lt|lte|like|isnull|notnull|in
	Value    string `json:"value"`
}

// PageRequest is a structured grid request.
type PageRequest struct {
	Table      string   `json:"table"`
	Page       int      `json:"page"`
	PageSize   int      `json:"pageSize"`
	SortColumn string   `json:"sortColumn"`
	SortDesc   bool     `json:"sortDesc"`
	Search     string   `json:"search"`
	Filters    []Filter `json:"filters"`
}

// Page is one page of grid data. HasMore comes from fetching pageSize+1
// rows; there is deliberately no exact total count by default.
type Page struct {
	Table      string       `json:"table"`
	Columns    []ColumnInfo `json:"columns"`
	Rows       [][]Cell     `json:"rows"`
	Page       int          `json:"page"`
	PageSize   int          `json:"pageSize"`
	HasMore    bool         `json:"hasMore"`
	DurationMs int64        `json:"durationMs"`
}

// QueryResult is the outcome of one SQL runner execution.
type QueryResult struct {
	Columns      []string `json:"columns"`
	Rows         [][]Cell `json:"rows"`
	RowsReturned int      `json:"rowsReturned"`
	RowsAffected int64    `json:"rowsAffected"`
	DurationMs   int64    `json:"durationMs"`
	Kind         string   `json:"kind"` // select|insert|update|delete|ddl|other
	Truncated    bool     `json:"truncated"`
}

// HistoryEntry is one recorded query execution.
type HistoryEntry struct {
	ID           int64  `json:"id"`
	ProfileID    int64  `json:"profileId"`
	SQL          string `json:"sql"`
	Kind         string `json:"kind"`
	DurationMs   int64  `json:"durationMs"`
	RowsReturned int    `json:"rowsReturned"`
	RowsAffected int64  `json:"rowsAffected"`
	Success      bool   `json:"success"`
	Error        string `json:"error,omitempty"`
	CreatedAt    string `json:"createdAt"`
}

// SavedQuery is a pinned query.
type SavedQuery struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	SQL       string `json:"sql"`
	ProfileID int64  `json:"profileId"`
	CreatedAt string `json:"createdAt"`
}

// TestResult is the outcome of TestConnection.
type TestResult struct {
	OK            bool   `json:"ok"`
	ServerVersion string `json:"serverVersion"`
	Database      string `json:"database"`
	ReadOnly      bool   `json:"readOnly"`
	DurationMs    int64  `json:"durationMs"`
	Message       string `json:"message"`
}
