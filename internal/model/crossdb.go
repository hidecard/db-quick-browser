package model

// Cross-database (v0.10): SQLite ATTACH of extra local files to a
// session, plus federated in-memory joins between two profiles.

// AttachedDB is one SQLite file attached to a session under an
// alias. Attached files are always opened read-only.
type AttachedDB struct {
	Alias string `json:"alias"`
	Path  string `json:"path"`
}

// FederatedSource is one side of a federated join: a table or a
// SELECT on a saved profile. Exactly one of Table/SQL is used
// (SQL wins when both are set).
type FederatedSource struct {
	ProfileID int64  `json:"profileId"`
	Table     string `json:"table"`
	SQL       string `json:"sql"`
}

// FederatedJoinRequest joins Left and Right on one key column
// each. Cap bounds rows fetched per side (default 10000, max
// 50000) and rows returned; exceeding the input cap is an error,
// exceeding the output cap truncates with Truncated=true.
type FederatedJoinRequest struct {
	Left     FederatedSource `json:"left"`
	Right    FederatedSource `json:"right"`
	LeftKey  string          `json:"leftKey"`
	RightKey string          `json:"rightKey"`
	JoinType string          `json:"joinType"` // inner | left
	Cap      int             `json:"cap"`
	JobID    string          `json:"jobId"`
}

// FederatedJoinResult: columns are prefixed left./right. so
// same-named columns stay distinct.
type FederatedJoinResult struct {
	Columns    []string `json:"columns"`
	Rows       [][]Cell `json:"rows"`
	LeftRows   int      `json:"leftRows"`
	RightRows  int      `json:"rightRows"`
	Truncated  bool     `json:"truncated"`
	DurationMs int64    `json:"durationMs"`
	Note       string   `json:"note"`
}
