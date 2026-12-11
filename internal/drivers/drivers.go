// Package drivers hides every per-database difference behind the Dialect
// interface. Layers above this package never branch on the driver name.
// Phase 1 ships the SQLite implementation; MySQL/PostgreSQL arrive in
// Phase 2 behind the same interface.
package drivers

import (
	"context"
	"database/sql"
	"strings"

	"dbquickbrowser/internal/model"
)

// StmtKind classifies a SQL statement for the safety guard.
type StmtKind string

const (
	KindSelect StmtKind = "select"
	KindInsert StmtKind = "insert"
	KindUpdate StmtKind = "update"
	KindDelete StmtKind = "delete"
	KindDDL    StmtKind = "ddl"
	KindOther  StmtKind = "other"
)

// IsMutation reports whether the kind changes data or schema. Read-only
// sessions reject mutations in the backend (layer 2 of the read-only
// guard), before anything reaches the database.
func (k StmtKind) IsMutation() bool {
	switch k {
	case KindInsert, KindUpdate, KindDelete, KindDDL:
		return true
	}
	return false
}

// Dialect is the per-driver contract from SPEC.md §3.
type Dialect interface {
	Name() string // sqlite | mysql | postgres
	Open(p model.Profile, secret string) (*sql.DB, error)
	QuoteIdent(name string) string
	Placeholder(n int) string
	ListTables(ctx context.Context, db *sql.DB) ([]model.TableInfo, error)
	ListColumns(ctx context.Context, db *sql.DB, table string) ([]model.ColumnInfo, error)
	ListIndexes(ctx context.Context, db *sql.DB, table string) ([]model.IndexInfo, error)
	ListForeignKeys(ctx context.Context, db *sql.DB, table string) ([]model.FKInfo, error)
	ApplyReadOnly(ctx context.Context, db *sql.DB) error
	Classify(sql string) StmtKind
	ServerVersion(ctx context.Context, db *sql.DB) (string, error)
}

// Classify determines the statement kind from its first keyword, skipping
// leading whitespace and -- / /* */ comments. It is a guard rail, not a
// full parser: anything unrecognised is KindOther, which read-only
// sessions also reject.
func Classify(sqlText string) StmtKind {
	s := strings.TrimSpace(sqlText)
	for {
		switch {
		case strings.HasPrefix(s, "--"):
			if i := strings.IndexByte(s, '\n'); i >= 0 {
				s = strings.TrimSpace(s[i+1:])
				continue
			}
			return KindOther
		case strings.HasPrefix(s, "/*"):
			if i := strings.Index(s, "*/"); i >= 0 {
				s = strings.TrimSpace(s[i+2:])
				continue
			}
			return KindOther
		case strings.HasPrefix(s, "("):
			s = strings.TrimSpace(s[1:])
			continue
		}
		break
	}
	word := s
	if i := strings.IndexAny(s, " \t\r\n(;"); i >= 0 {
		word = s[:i]
	}
	switch strings.ToUpper(word) {
	case "SELECT", "PRAGMA", "EXPLAIN", "VALUES":
		return KindSelect
	case "WITH":
		// A CTE can wrap a mutation (WITH ... DELETE). Scan the tail for
		// mutation keywords at word boundaries; otherwise treat as select.
		upper := " " + strings.ToUpper(s) + " "
		for _, kw := range []string{" INSERT ", " UPDATE ", " DELETE "} {
			if strings.Contains(upper, kw) {
				switch strings.TrimSpace(kw) {
				case "INSERT":
					return KindInsert
				case "UPDATE":
					return KindUpdate
				case "DELETE":
					return KindDelete
				}
			}
		}
		return KindSelect
	case "INSERT", "REPLACE":
		return KindInsert
	case "UPDATE":
		return KindUpdate
	case "DELETE":
		return KindDelete
	case "CREATE", "DROP", "ALTER", "TRUNCATE", "VACUUM", "REINDEX", "ANALYZE":
		return KindDDL
	default:
		return KindOther
	}
}
