package model

// v0.8.0 DTOs: passphrase-protected SSH keys, query-result diff and
// the visual query builder. (Redis/MongoDB CLI output shapes live in
// internal/cli; they reuse RedisKeyDetail/MongoFindResult.)

// SSHKeyInfo is the result of inspecting an SSH private-key file
// (InspectSSHKey binding): whether the file exists, parses as a
// private key, and is passphrase-protected, so the profile form can
// show the passphrase field only when the chosen key needs one.
// The key material itself never crosses the bridge.
type SSHKeyInfo struct {
	Path      string `json:"path"`
	Exists    bool   `json:"exists"`
	Valid     bool   `json:"valid"`     // parses as a private key (encrypted or not)
	Encrypted bool   `json:"encrypted"` // passphrase-protected
	Message   string `json:"message"`   // human-readable summary / problem
}

// --- Query-result diff ---

// QueryDiffRequest diffs two SELECT results (same or different
// sessions/connections). Both statements must classify as SELECT —
// the diff is read-only regardless of profile read-only flags —
// and each must be a single statement. KeyColumns must exist in
// both results and be unique (and non-NULL) per side. Limit caps
// rows scanned per side (0 = 50000, max 500000); Truncated in the
// result says a side hit the cap.
type QueryDiffRequest struct {
	SourceSession string   `json:"sourceSession"`
	SourceSQL     string   `json:"sourceSql"`
	TargetSession string   `json:"targetSession"`
	TargetSQL     string   `json:"targetSql"`
	KeyColumns    []string `json:"keyColumns"`
	Limit         int      `json:"limit"`
}

// QueryDiffResult is export-ready: Columns is the common column
// list (source order) every Row in Rows is projected to; Rows
// reuses DiffRow (added = in source only, removed = in target
// only, changed = same key, Changes old=target new=source),
// capped at 5000 rows while counts stay exact for scanned input.
// SourceColumns/TargetColumns keep each side's full column list.
type QueryDiffResult struct {
	Columns       []string  `json:"columns"`
	KeyColumns    []string  `json:"keyColumns"`
	SourceColumns []string  `json:"sourceColumns"`
	TargetColumns []string  `json:"targetColumns"`
	Added         int       `json:"added"`
	Removed       int       `json:"removed"`
	Changed       int       `json:"changed"`
	Unchanged     int       `json:"unchanged"`
	SourceScanned int       `json:"sourceScanned"`
	TargetScanned int       `json:"targetScanned"`
	Truncated     bool      `json:"truncated"`
	Rows          []DiffRow `json:"rows"`
	DurationMs    int64     `json:"durationMs"`
}

// --- Visual query builder ---

// QBValue is one typed literal in a builder condition. Kind is
// text|number|bool|null; number/bool values are validated before
// rendering, text is escaped per dialect. There is deliberately
// no "raw SQL" kind.
type QBValue struct {
	Kind  string `json:"kind"` // text | number | bool | null
	Value string `json:"value"`
}

// QBColumn is one selected column. Table is a table name or alias
// ("" = the main table). Column "*" selects all (only without an
// aggregate, or as COUNT(*)). Aggregate is
// ""|count|sum|avg|min|max|count-distinct.
type QBColumn struct {
	Table     string `json:"table"`
	Column    string `json:"column"`
	Alias     string `json:"alias"`
	Aggregate string `json:"aggregate"`
}

// QBJoin is one JOIN. Type is inner|left|right|full|cross. The ON
// condition is LeftTable.LeftColumn <Operator> RightTable.
// RightColumn (Operator default "="; ignored for cross joins).
type QBJoin struct {
	Type        string `json:"type"`
	Schema      string `json:"schema"`
	Table       string `json:"table"`
	Alias       string `json:"alias"`
	LeftTable   string `json:"leftTable"`
	LeftColumn  string `json:"leftColumn"`
	Operator    string `json:"operator"`
	RightTable  string `json:"rightTable"`
	RightColumn string `json:"rightColumn"`
}

// QBCondition is one WHERE/HAVING predicate. Operator is
// eq|ne|gt|gte|lt|lte|like|ilike|contains|startswith|isnull|
// notnull|in|between. Value is the operand (Values for in,
// Value+Value2 for between; none for isnull/notnull). Connector
// (and|or, default and) joins this condition to the previous one;
// conditions combine left-to-right. Aggregate is for HAVING.
type QBCondition struct {
	Table     string    `json:"table"`
	Column    string    `json:"column"`
	Aggregate string    `json:"aggregate"`
	Operator  string    `json:"operator"`
	Value     QBValue   `json:"value"`
	Value2    QBValue   `json:"value2"`
	Values    []QBValue `json:"values"`
	Connector string    `json:"connector"`
}

// QBOrder is one ORDER BY term.
type QBOrder struct {
	Table     string `json:"table"`
	Column    string `json:"column"`
	Aggregate string `json:"aggregate"`
	Desc      bool   `json:"desc"`
}

// QueryBuilderRequest is the structured visual-builder state.
// Dialect is sqlite|mysql|postgres|sqlserver (the session binding
// overrides it from the live session). Empty Columns means *.
// Limit 0 means no LIMIT clause; Offset requires Limit on
// non-SQL-Server dialects (SQL Server uses OFFSET/FETCH).
type QueryBuilderRequest struct {
	Dialect    string        `json:"dialect"`
	Schema     string        `json:"schema"`
	Table      string        `json:"table"`
	TableAlias string        `json:"tableAlias"`
	Distinct   bool          `json:"distinct"`
	Columns    []QBColumn    `json:"columns"`
	Joins      []QBJoin      `json:"joins"`
	Where      []QBCondition `json:"where"`
	GroupBy    []QBColumn    `json:"groupBy"`
	Having     []QBCondition `json:"having"`
	OrderBy    []QBOrder     `json:"orderBy"`
	Limit      int           `json:"limit"`
	Offset     int           `json:"offset"`
}

// QueryBuilderResult carries the runnable SQL (literals escaped
// per dialect, ready for the SQL runner) plus the parameterized
// form and its bind values in placeholder order.
type QueryBuilderResult struct {
	Dialect          string    `json:"dialect"`
	SQL              string    `json:"sql"`
	ParameterizedSQL string    `json:"parameterizedSql"`
	Params           []QBValue `json:"params"`
}
