// Package model holds the DTOs exchanged between the Go backend and the
// React frontend over Wails bindings. Only plain, JSON-friendly types live
// here so the binding contract stays stable across drivers.
package model

import (
	"fmt"
	"sort"
)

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

// Profile is a saved connection profile. Passwords are never persisted
// here (or in app.db): they live in the OS keyring / encrypted fallback,
// referenced by SecretRef. Password and DraftToken are transient input
// only — they are never stored and never returned by ListProfiles.
type Profile struct {
	ID                int64  `json:"id"`
	Name              string `json:"name"`
	Driver            string `json:"driver"` // sqlite | mysql | postgres | sqlserver | oracle | redis | mongodb
	Path              string `json:"path"`   // SQLite file path
	Host              string `json:"host"`
	Port              int    `json:"port"`
	Database          string `json:"database"` // Oracle: service name, or "sid:<SID>"
	Username          string `json:"username"`
	Group             string `json:"group"`
	Color             string `json:"color"` // local | staging | prod
	ReadOnly          bool   `json:"readOnly"`
	ConnectTimeoutSec int    `json:"connectTimeoutSec"`
	QueryTimeoutSec   int    `json:"queryTimeoutSec"`
	Schema            string `json:"schema"`    // PostgreSQL schema (public) / SQL Server schema (dbo) / Oracle owner (default: login user)
	TLSMode           string `json:"tlsMode"`   // disable | preferred | required
	TLSCAPath         string `json:"tlsCaPath"` // optional CA bundle for required TLS
	SecretRef         string `json:"secretRef"` // keyring reference, never the password
	HasPassword       bool   `json:"hasPassword"`
	Password          string `json:"password,omitempty"`   // transient input only
	DraftToken        string `json:"draftToken,omitempty"` // transient input only
	// v1.5 SSH tunnel (MySQL/PostgreSQL only). Non-secret fields persist
	// in app.db; SSHPassword is transient input only and the stored SSH
	// password lives in the secrets store under SSHSecretRef, exactly
	// like the database password. ListProfiles never returns it.
	SSHEnabled       bool   `json:"sshEnabled"`
	SSHHost          string `json:"sshHost"`
	SSHPort          int    `json:"sshPort"`
	SSHUser          string `json:"sshUser"`
	SSHKeyPath       string `json:"sshKeyPath"`
	SSHHostKeyPolicy string `json:"sshHostKeyPolicy"`      // strict | accept-new
	SSHPassword      string `json:"sshPassword,omitempty"` // transient input only
	SSHHasPassword   bool   `json:"sshHasPassword"`
	SSHSecretRef     string `json:"-"` // keyring reference, never sent to the frontend
	// v0.8.0 passphrase-protected SSH keys. SSHKeyPassphrase is
	// transient input only; the stored passphrase lives in the
	// secrets store under SSHKeyPassphraseRef, exactly like the
	// passwords above. SSHClearKeyPassphrase (transient) asks
	// SaveProfile to delete the stored passphrase; an explicit
	// ClearSSHKeyPassphrase binding does the same for a saved
	// profile. ListProfiles never returns the passphrase.
	SSHKeyPassphrase      string `json:"sshKeyPassphrase,omitempty"` // transient input only
	SSHHasKeyPassphrase   bool   `json:"sshHasKeyPassphrase"`
	SSHKeyPassphraseRef   string `json:"-"`                               // keyring reference, never sent to the frontend
	SSHClearKeyPassphrase bool   `json:"sshClearKeyPassphrase,omitempty"` // transient input only
	// TLSServerName is a transient connect-time override (never persisted
	// or sent to the frontend): when an SSH tunnel rewrites Host to
	// 127.0.0.1, TLS certificate verification must still use the
	// original database host name.
	TLSServerName string `json:"-"`
	// ReplicaProfileIDs links read-replica profiles (same driver)
	// for read/write routing: reads go to the first reachable
	// replica, writes/DDL/import/restore always to this profile
	// (the primary). Empty = no routing, everything local.
	ReplicaProfileIDs []int64 `json:"replicaProfileIds"`
	// Studio Phase 2: favourite flag + last connection-test outcome,
	// persisted in app.db. LastTestError is a short mapped message
	// (never a secret); LastTestAt is "" until first test/connect.
	Favourite     bool   `json:"favourite"`
	LastTestAt    string `json:"lastTestAt"`
	LastTestOK    bool   `json:"lastTestOk"`
	LastTestError string `json:"lastTestError,omitempty"`
	LastUsedAt    string `json:"lastUsedAt"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
}

// ProfileDraft is the result of parsing a connection URL: the filled-in
// profile (without the password) plus whether a password was present and
// a short-lived token the backend uses to retrieve that password on
// TestConnection/SaveProfile. The password itself never crosses back to
// the frontend.
type ProfileDraft struct {
	Profile     Profile `json:"profile"`
	PasswordSet bool    `json:"passwordSet"`
	DraftToken  string  `json:"draftToken"`
}

// UIState is the last-open profile/table/tab, restored on startup.
// Auto-connect policy (SQLite only) is a frontend decision.
type UIState struct {
	ProfileID int64  `json:"profileId"`
	Table     string `json:"table"`
	Tab       string `json:"tab"`
	// ExploreSection restores the Explore tab's open section.
	ExploreSection string `json:"exploreSection,omitempty"`
	// SideCollapsed restores the sidebar state.
	SideCollapsed bool `json:"sideCollapsed,omitempty"`
}

// SecretStoreInfo reports which secret backend is active so the UI can
// warn when passwords fall back to the encrypted file instead of the OS
// keyring.
type SecretStoreInfo struct {
	Backend string `json:"backend"` // keyring | encrypted-file
	Warning string `json:"warning,omitempty"`
}

// SessionInfo describes one live connection session.
type SessionInfo struct {
	ID            string `json:"id"`
	ProfileID     int64  `json:"profileId"`
	ProfileName   string `json:"profileName"`
	Driver        string `json:"driver"`
	ReadOnly      bool   `json:"readOnly"`
	ServerVersion string `json:"serverVersion"`
	// ReplicaName is the connected read replica reads route to
	// ("" = no replica connected). RoutingNote explains a
	// fallback (replica configured but unreachable at connect).
	ReplicaName string `json:"replicaName,omitempty"`
	RoutingNote string `json:"routingNote,omitempty"`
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
// Editable/KeyColumns are computed by schema.Describe (see ComputeEditable):
// a table is editable only when a primary key or a usable unique key
// identifies exactly one row.
type TableDetail struct {
	Table       TableInfo    `json:"table"`
	Columns     []ColumnInfo `json:"columns"`
	Indexes     []IndexInfo  `json:"indexes"`
	ForeignKeys []FKInfo     `json:"foreignKeys"`
	Editable    bool         `json:"editable"`
	EditReason  string       `json:"editReason,omitempty"`
	KeyColumns  []string     `json:"keyColumns"`
}

// Cell is a typed value transported to the frontend. NULL and empty string
// stay distinct, DECIMAL keeps its precision as a string, and BLOB/long
// text is truncated to a preview so a huge value never crosses the bridge.
type Cell struct {
	Kind    string `json:"kind"` // null|int|float|decimal|bool|text|json|bytes|date|uuid
	Value   string `json:"value"`
	Preview string `json:"preview,omitempty"`
	Size    int    `json:"size,omitempty"`
}

// Filter is one structured grid filter. Raw WHERE text is never accepted.
// Value2 is the upper bound for the "between" operator.
type Filter struct {
	Column   string `json:"column"`
	Operator string `json:"operator"` // eq|ne|gt|gte|lt|lte|like|isnull|notnull|in|between
	Value    string `json:"value"`
	Value2   string `json:"value2"`
}

// SortSpec is one key of a multi-column grid sort.
type SortSpec struct {
	Column string `json:"column"`
	Desc   bool   `json:"desc"`
}

// PageRequest is a structured grid request.
type PageRequest struct {
	Table      string `json:"table"`
	Page       int    `json:"page"`
	PageSize   int    `json:"pageSize"`
	SortColumn string `json:"sortColumn"`
	SortDesc   bool   `json:"sortDesc"`
	// Sorts is the multi-column sort (Data Studio Phase 7); when
	// non-empty it wins over SortColumn/SortDesc.
	Sorts   []SortSpec `json:"sorts,omitempty"`
	Search  string     `json:"search"`
	Filters []Filter   `json:"filters"`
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
	// RoutedTo names where the read ran: "primary" or
	// "replica:<profile name>". RoutingNote is set on fallback.
	RoutedTo    string `json:"routedTo,omitempty"`
	RoutingNote string `json:"routingNote,omitempty"`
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
	RoutedTo     string   `json:"routedTo,omitempty"`
	RoutingNote  string   `json:"routingNote,omitempty"`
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

// SavedQuery is a named, reusable query. Pinned queries sort first in
// ListSavedQueries.
type SavedQuery struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	SQL       string `json:"sql"`
	ProfileID int64  `json:"profileId"`
	Pinned    bool   `json:"pinned"`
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

// --- Phase 3: safe editing ---

// CellValue is one editable value from the frontend. IsNull distinguishes
// SQL NULL from the empty string; Value is the text form, converted to a
// typed bind parameter by internal/mutate using the column type.
type CellValue struct {
	IsNull bool   `json:"isNull"`
	Value  string `json:"value"`
}

// KeyValue names one column value: a key column identifying a row, or one
// column of an inserted row.
type KeyValue struct {
	Column string    `json:"column"`
	Value  CellValue `json:"value"`
}

// CellChange is one pending cell edit. Key identifies the row (exactly the
// table's key columns); changes sharing a key are grouped into one UPDATE.
type CellChange struct {
	Column string     `json:"column"`
	Key    []KeyValue `json:"key"`
	Value  CellValue  `json:"value"`
}

// InsertRow is one row to insert; only the provided columns are set, the
// rest take their database defaults.
type InsertRow struct {
	Values []KeyValue `json:"values"`
}

// DeleteRow identifies one row to delete by its key columns.
type DeleteRow struct {
	Key []KeyValue `json:"key"`
}

// ChangeSet is one batch of pending edits for a single table, previewed
// and then applied in one transaction.
type ChangeSet struct {
	Table   string       `json:"table"`
	Updates []CellChange `json:"updates"`
	Inserts []InsertRow  `json:"inserts"`
	Deletes []DeleteRow  `json:"deletes"`
}

// PreviewStatement is one planned statement with bind placeholders; Params
// are display strings (password-like columns masked, NULL shown as NULL),
// never the values actually bound.
type PreviewStatement struct {
	Kind   string   `json:"kind"` // update | insert | delete
	SQL    string   `json:"sql"`
	Params []string `json:"params"`
	Table  string   `json:"table"`
}

// ChangePreview is the dry-run of a ChangeSet shown before confirming.
type ChangePreview struct {
	Statements    []PreviewStatement `json:"statements"`
	TotalExpected int64              `json:"totalExpected"`
	Warnings      []string           `json:"warnings"`
}

// ApplyResult reports a committed ChangeSet.
type ApplyResult struct {
	Affected   int64 `json:"affected"`
	Statements int   `json:"statements"`
	DurationMs int64 `json:"durationMs"`
}

// ClassifyResult is the safety-guard analysis of one SQL-runner statement.
// NeedsConfirm is "" (run freely), "where" (UPDATE/DELETE without a
// top-level WHERE) or "type-name" (DROP/TRUNCATE/ALTER: the user must
// type TargetTable, or a generic confirmation when it is empty).
type ClassifyResult struct {
	Kind         string `json:"kind"` // select|insert|update|delete|ddl|other
	HasWhere     bool   `json:"hasWhere"`
	TargetTable  string `json:"targetTable"`
	NeedsConfirm string `json:"needsConfirm"` // "" | "where" | "type-name"
	Message      string `json:"message"`
}

// IncomingFK is one foreign key in another table pointing at this table
// (the reverse of FKInfo).
type IncomingFK struct {
	FromTable  string `json:"fromTable"`
	FromColumn string `json:"fromColumn"`
	ToColumn   string `json:"toColumn"`
	OnUpdate   string `json:"onUpdate"`
	OnDelete   string `json:"onDelete"`
}

// ReferencedBy counts child rows referencing one parent row.
type ReferencedBy struct {
	FromTable  string `json:"fromTable"`
	FromColumn string `json:"fromColumn"`
	ToColumn   string `json:"toColumn"`
	Count      int64  `json:"count"`
}

// RowDetail is one full row for the detail drawer, plus a ready-to-copy
// INSERT statement reproducing it.
type RowDetail struct {
	Table     string       `json:"table"`
	Columns   []ColumnInfo `json:"columns"`
	Row       []Cell       `json:"row"`
	InsertSQL string       `json:"insertSql"`
}

// AuditEntry is one applied ChangeSet in the local audit log. SQLPreview
// holds the preview statements with masked params, never raw secrets.
//
// Actor/PrevHash/EntryHash are the v17 hash chain (Community/MIT core):
// every entry appended since v17 records the OS username and a SHA-256
// hash over the previous entry's hash plus this entry's canonical
// fields (see AuditEntryHash), so later edits or deletions in app.db
// are detectable. Entries written before v17 have empty hashes
// ("pre-chain") and cannot be verified retroactively.
type AuditEntry struct {
	ID          int64  `json:"id"`
	ProfileID   int64  `json:"profileId"`
	ProfileName string `json:"profileName"`
	Table       string `json:"table"`
	Kind        string `json:"kind"` // update | insert | delete | mixed
	Affected    int64  `json:"affected"`
	SQLPreview  string `json:"sqlPreview"`
	CreatedAt   string `json:"createdAt"`
	Actor       string `json:"actor,omitempty"`     // OS username that performed the action
	PrevHash    string `json:"prevHash,omitempty"`  // EntryHash of the previous entry, "" at chain start
	EntryHash   string `json:"entryHash,omitempty"` // SHA-256 hex, "" for pre-chain (pre-v17) entries
}

// ComputeEditable fills Editable/EditReason/KeyColumns from the columns
// and indexes. The key is the primary key (in PKPosition order); failing
// that, the first unique index whose columns all exist and are NOT NULL
// (a unique index over nullable columns cannot identify a row: NULLs are
// distinct). Views and key-less tables are not editable. Idempotent.
func (d *TableDetail) ComputeEditable() {
	d.Editable = false
	d.EditReason = ""
	d.KeyColumns = []string{}
	if d.Table.Type == "view" {
		d.EditReason = "Views are read-only — edit the underlying table instead"
		return
	}
	var pk []ColumnInfo
	for _, c := range d.Columns {
		if c.PK {
			pk = append(pk, c)
		}
	}
	if len(pk) > 0 {
		sort.SliceStable(pk, func(i, j int) bool {
			return pk[i].PKPosition < pk[j].PKPosition
		})
		for _, c := range pk {
			d.KeyColumns = append(d.KeyColumns, c.Name)
		}
		d.Editable = true
		return
	}
	byName := map[string]ColumnInfo{}
	for _, c := range d.Columns {
		byName[c.Name] = c
	}
	for _, ix := range d.Indexes {
		if !ix.Unique || len(ix.Columns) == 0 {
			continue
		}
		usable := true
		seen := map[string]bool{}
		for _, name := range ix.Columns {
			col, ok := byName[name]
			if !ok || !col.NotNull || seen[name] {
				usable = false
				break
			}
			seen[name] = true
		}
		if usable {
			d.KeyColumns = append(d.KeyColumns, ix.Columns...)
			d.Editable = true
			return
		}
	}
	d.EditReason = "No primary key or unique key — rows cannot be identified safely, so this table is read-only"
}
