package model

// Phase 9 Group B DTOs: SQL Server dialect (profile driver
// "sqlserver", schema default "dbo"), Redis browser (driver
// "redis", Database = numeric DB index as string, default port
// 6379), MongoDB browser (driver "mongodb", default port 27017,
// Database = database name, authSource = Database or "admin" when
// Database is empty), file-query mode (Parquet/CSV/JSON imported
// into a temporary read-only SQLite profile), performance dashboard
// and user/grants viewer. Backend only in this group; the frontend
// wires these bindings in a later group. Redis/Mongo profiles do
// not open SQL sessions: ConnectProfile refuses them with a message
// directing the user to the Explore tab, and the bindings below take
// a profile ID instead of a session ID.

// --- Redis ---

// RedisKeyInfo is one key from a SCAN page. TTLSeconds is -1 when
// the key has no expiry, -2 when it vanished between SCAN and the
// TYPE/TTL probe.
type RedisKeyInfo struct {
	Key        string `json:"key"`
	Type       string `json:"type"` // string|hash|list|set|zset|stream|none|...
	TTLSeconds int64  `json:"ttlSeconds"`
}

// RedisScanResult is one SCAN page. Pass NextCursor back for the
// next page; 0 means the scan is complete. Count is a hint to the
// server (clamped 1..1000, default 100), so a page may hold fewer
// or more keys than Count.
type RedisScanResult struct {
	Keys       []RedisKeyInfo `json:"keys"`
	NextCursor uint64         `json:"nextCursor"`
	Pattern    string         `json:"pattern"`
	Database   int            `json:"database"`
}

// RedisEntry is one member of a collection value. Field is the hash
// field or zset member name (empty for list/set/string); Score is
// the zset score (0 otherwise).
type RedisEntry struct {
	Field string  `json:"field"`
	Value string  `json:"value"`
	Score float64 `json:"score"`
}

// RedisKeyDetail is one key's value, capped: at most 200 entries
// for hash/list/set/zset and 64 KiB for a string value. Size is the
// full size (entry count, or byte length for strings) when known,
// -1 otherwise. Truncated says the cap cut the value. Exists=false
// (Type "none") when the key is gone.
type RedisKeyDetail struct {
	Key        string       `json:"key"`
	Type       string       `json:"type"`
	Exists     bool         `json:"exists"`
	TTLSeconds int64        `json:"ttlSeconds"` // -1 no expiry, -2 missing
	Value      string       `json:"value"`      // string type only
	Entries    []RedisEntry `json:"entries"`    // hash/list/set/zset only
	Size       int64        `json:"size"`
	Truncated  bool         `json:"truncated"`
	Note       string       `json:"note"`
}

// RedisMutationResult reports one confirmed Redis write. Affected
// is the server-reported count (keys deleted, TTL changed 0/1,
// string set = 1).
type RedisMutationResult struct {
	OK       bool   `json:"ok"`
	Key      string `json:"key"`
	Affected int64  `json:"affected"`
	Message  string `json:"message"`
}

// --- MongoDB ---

// MongoCollectionInfo is one collection with an estimated document
// count (-1 when the estimate is unavailable).
type MongoCollectionInfo struct {
	Name          string `json:"name"`
	Type          string `json:"type"` // collection | view | timeseries
	EstimatedDocs int64  `json:"estimatedDocs"`
}

// MongoFindResult holds documents as extended-JSON strings (relaxed
// form, so ObjectId appears as {"$oid": "..."}). Count is the exact
// count matching the filter (capped counting is not used; -1 when
// counting failed). Limit is clamped to 1..200 (default 50).
type MongoFindResult struct {
	Collection string   `json:"collection"`
	Documents  []string `json:"documents"`
	Count      int64    `json:"count"`
	Limit      int      `json:"limit"`
	Truncated  bool     `json:"truncated"` // more documents match than returned
}

// MongoMutationResult reports one confirmed MongoDB write.
// InsertedID is the extended-JSON form of the new _id (insert only).
type MongoMutationResult struct {
	OK         bool   `json:"ok"`
	Collection string `json:"collection"`
	Affected   int64  `json:"affected"`
	InsertedID string `json:"insertedId"`
	Message    string `json:"message"`
}

// --- File-query mode ---

// DataFileColumn is one imported column with its SQLite type.
type DataFileColumn struct {
	Name string `json:"name"`
	Type string `json:"type"` // INTEGER | REAL | TEXT | BLOB
}

// DataFileResult is the outcome of OpenDataFile: the file was
// imported into a temporary SQLite database and a saved read-only
// SQLite profile ("File: <name>") was created for it, so the
// frontend connects ProfileID like any other profile and queries
// Table. TempDbPath lives under the OS temp dir
// (db-quick-browser-files/); it is not deleted automatically —
// deleting the profile leaves the temp file for the OS to clean,
// and re-opening the same file creates a fresh import + profile.
// RowCount is rows imported (cap 500000; Truncated + Note say when
// the cap cut the file). Format: parquet | csv | json.
type DataFileResult struct {
	ProfileID  int64            `json:"profileId"`
	Profile    Profile          `json:"profile"`
	SourcePath string           `json:"sourcePath"`
	TempDbPath string           `json:"tempDbPath"`
	Table      string           `json:"table"`
	RowCount   int64            `json:"rowCount"`
	Columns    []DataFileColumn `json:"columns"`
	Format     string           `json:"format"`
	Truncated  bool             `json:"truncated"`
	Note       string           `json:"note"`
}

// --- Performance dashboard ---

// PerfTableSize is one table's size row. Rows/SizeBytes are -1
// when the server does not report them.
type PerfTableSize struct {
	Table     string `json:"table"`
	Rows      int64  `json:"rows"`
	SizeBytes int64  `json:"sizeBytes"`
	// IndexBytes is the index share of SizeBytes where the catalog
	// separates it; -1 when the driver does not report it.
	IndexBytes int64 `json:"indexBytes"`
}

// PerfSlowQuery is one slow/recent statement summary. Source says
// where it came from ("performance_schema", "pg_stat_statements",
// or "local history"). Calls is -1 when unknown.
type PerfSlowQuery struct {
	SQL     string  `json:"sql"`
	Calls   int64   `json:"calls"`
	AvgMs   float64 `json:"avgMs"`
	TotalMs float64 `json:"totalMs"`
	Source  string  `json:"source"`
}

// PerfLongQuery is one currently-running statement on the server
// (other sessions included where the account may see them; this
// app's own monitoring query is excluded). DurationSec is how long
// it has been running; the UI warns at LongQueryThresholdSec.
type PerfLongQuery struct {
	ID          string  `json:"id"`
	User        string  `json:"user"`
	Database    string  `json:"database"`
	State       string  `json:"state"`
	SQL         string  `json:"sql"`
	DurationSec float64 `json:"durationSec"`
	WaitEvent   string  `json:"waitEvent"`
}

// PerfPoolStatus is this app's own sql.DB connection pool to the
// server (always measurable) plus the server's configured maximum
// connections (-1 when the server does not expose it / unlimited).
type PerfPoolStatus struct {
	Open           int    `json:"open"`
	InUse          int    `json:"inUse"`
	Idle           int    `json:"idle"`
	WaitCount      int64  `json:"waitCount"`
	WaitDurationMs int64  `json:"waitDurationMs"`
	MaxOpen        int    `json:"maxOpen"` // 0 = no app-side cap set
	ServerMaxConns int64  `json:"serverMaxConns"`
	Note           string `json:"note"`
}

// PerfDeadlocks is the best-effort cumulative deadlock counter.
// Available=false (Count=-1) with an honest Note when the server
// does not expose one to this account — never guessed.
type PerfDeadlocks struct {
	Available bool   `json:"available"`
	Count     int64  `json:"count"`
	Source    string `json:"source"`
	Note      string `json:"note"`
}

// PerfSizePoint is one stored size snapshot (app.db): database
// size plus the top-20 table sizes at capture time. History is
// recorded when the dashboard is viewed (throttled) and on the
// configured schedule for connected sessions while the app is open.
type PerfSizePoint struct {
	CapturedAt        string          `json:"capturedAt"` // RFC3339 UTC
	DatabaseSizeBytes int64           `json:"databaseSizeBytes"`
	Tables            []PerfTableSize `json:"tables"`
}

// PerfHealthCategory is one measured health category. Score is
// 0..100, or -1 with Status "na" when nothing real could be
// measured; Evidence lists the exact measurements behind it.
type PerfHealthCategory struct {
	ID       string   `json:"id"` // connection|index|dataQuality|slow|size
	Label    string   `json:"label"`
	Status   string   `json:"status"` // ok|warn|bad|na
	Score    int      `json:"score"`
	Evidence []string `json:"evidence"`
}

// PerfHealth is the transparent health summary: Score is the mean
// of the measured category scores (-1 when none could be
// measured) and Formula states exactly how each score is derived.
type PerfHealth struct {
	Score      int                  `json:"score"`
	Formula    string               `json:"formula"`
	Categories []PerfHealthCategory `json:"categories"`
}

// PerfStats is the performance dashboard payload. Every numeric
// field uses -1 for "not available on this server/driver" and
// Notes explains each gap honestly; a failing section never fails
// the whole call. CacheHitRatio is 0..1 or -1.
type PerfStats struct {
	Driver            string          `json:"driver"`
	ServerVersion     string          `json:"serverVersion"`
	Database          string          `json:"database"`
	DatabaseSizeBytes int64           `json:"databaseSizeBytes"`
	TableSizes        []PerfTableSize `json:"tableSizes"` // top 20 by size
	ActiveConnections int64           `json:"activeConnections"`
	UptimeSec         int64           `json:"uptimeSec"`
	CacheHitRatio     float64         `json:"cacheHitRatio"`
	SlowQueries       []PerfSlowQuery `json:"slowQueries"`
	Notes             []string        `json:"notes"`
	DurationMs        int64           `json:"durationMs"`
	// Monitoring (hardening Group B).
	LongRunning           []PerfLongQuery `json:"longRunning"`
	LongQueryThresholdSec int             `json:"longQueryThresholdSec"`
	Pool                  PerfPoolStatus  `json:"pool"`
	Deadlocks             PerfDeadlocks   `json:"deadlocks"`
	SizeHistory           []PerfSizePoint `json:"sizeHistory"`
	SnapshotNote          string          `json:"snapshotNote"`
	Health                PerfHealth      `json:"health"`
}

// --- User & grants viewer ---

// UserGrants is one database user/role. Host is MySQL's host part
// (empty elsewhere); Roles lists role memberships/attributes;
// Grants are human-readable privilege summaries, capped per user.
type UserGrants struct {
	Name   string   `json:"name"`
	Host   string   `json:"host"`
	Roles  []string `json:"roles"`
	Grants []string `json:"grants"`
}

// UsersGrantsResult: Supported=false with an honest Note for
// drivers without a user model (SQLite). Read-only everywhere.
type UsersGrantsResult struct {
	Supported bool         `json:"supported"`
	Driver    string       `json:"driver"`
	Note      string       `json:"note"`
	Users     []UserGrants `json:"users"`
}
