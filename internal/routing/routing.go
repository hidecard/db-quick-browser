// Package routing decides, for one operation on a session with a
// linked read replica, whether it runs on the replica or the
// primary. The rule is deliberately small and auditable:
//
//   - Reads (grid page + quick search, SQL SELECT, EXPLAIN of a
//     SELECT, global search, export) go to the replica when one
//     is connected.
//   - Everything else — writes, DDL, import, restore, backup,
//     EXPLAIN of a mutation, transaction/session control — goes
//     to the primary. Always.
//
// Read-only profiles are unaffected: layer 2 still rejects
// non-SELECT before routing is even consulted, and the replica
// connection itself is opened read-only. Fallback (replica down
// -> primary with a notice) lives in internal/app, which owns the
// connections; this package is the pure decision.
package routing

import "dbquickbrowser/internal/drivers"

// Op names one routable operation.
type Op string

const (
	OpGrid         Op = "grid"          // FetchPage incl. quick search/filters
	OpQuery        Op = "query"         // SQL runner statement (kind decides)
	OpExplain      Op = "explain"       // EXPLAIN (kind decides)
	OpGlobalSearch Op = "global-search" // Explore global search
	OpExport       Op = "export"        // data export (SELECT-only by construction)
	OpWrite        Op = "write"         // grid edits, fake data, anonymize, sync apply
	OpDDL          Op = "ddl"           // table designer
	OpImport       Op = "import"        // CSV/XLSX/JSON import
	OpRestore      Op = "restore"       // restore from backup
	OpBackup       Op = "backup"        // whole-database dump (primary: consistent + complete)
	OpOther        Op = "other"         // anything unclassified
)

// Target is where an operation runs.
type Target string

const (
	Primary Target = "primary"
	Replica Target = "replica"
)

// Decision is the routing outcome plus the human reason shown in
// the UI badge tooltip / result note.
type Decision struct {
	Target Target
	Reason string
}

// Decide routes op. kind is the classified statement kind for
// OpQuery/OpExplain (zero value otherwise). hasReplica reports
// whether a replica connection is currently established.
func Decide(op Op, kind drivers.StmtKind, hasReplica bool) Decision {
	if !IsRead(op, kind) {
		return Decision{Primary, "writes and DDL always run on the primary"}
	}
	if !hasReplica {
		return Decision{Primary, "no replica connected"}
	}
	return Decision{Replica, "read routed to replica"}
}

// IsRead reports whether op (with statement kind, where relevant)
// is a pure read that may run on a replica. Unknown ops and
// non-SELECT statements are not reads.
func IsRead(op Op, kind drivers.StmtKind) bool {
	switch op {
	case OpGrid, OpGlobalSearch, OpExport:
		return true
	case OpQuery, OpExplain:
		return kind == drivers.KindSelect
	default:
		return false
	}
}
