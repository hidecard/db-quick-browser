// Package drivers hides every per-database difference behind the Dialect
// interface. Layers above this package never branch on the driver name.
package drivers

import (
	"context"
	"database/sql"
	"strconv"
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

// OffsetPager is implemented by dialects without LIMIT (SQL
// Server): PageClause returns the paging suffix for a SELECT,
// given the already-numbered limit/offset placeholders and whether
// the query already has an ORDER BY (OFFSET/FETCH requires one).
type OffsetPager interface {
	PageClause(limitPlaceholder, offsetPlaceholder string, hasOrder bool) string
}

// LimitSuffix returns a "return at most n rows" suffix for a
// SELECT built by this codebase (n is always our own capped int,
// never user input). hasOrder says the SELECT already ends with
// ORDER BY. SQL Server gets OFFSET/FETCH; everyone else LIMIT.
func LimitSuffix(d Dialect, n int, hasOrder bool) string {
	if pager, ok := d.(OffsetPager); ok {
		return pager.PageClause(strconv.Itoa(n), "0", hasOrder)
	}
	return " LIMIT " + strconv.Itoa(n)
}

// Dialect is the per-driver contract from SPEC.md §3.
type Dialect interface {
	Name() string // sqlite | mysql | postgres | sqlserver
	Open(p model.Profile, secret string) (*sql.DB, error)
	QuoteIdent(name string) string
	Placeholder(n int) string
	ListTables(ctx context.Context, db *sql.DB) ([]model.TableInfo, error)
	ListColumns(ctx context.Context, db *sql.DB, table string) ([]model.ColumnInfo, error)
	ListIndexes(ctx context.Context, db *sql.DB, table string) ([]model.IndexInfo, error)
	ListForeignKeys(ctx context.Context, db *sql.DB, table string) ([]model.FKInfo, error)
	// ListIncomingForeignKeys returns FKs in other tables that reference
	// table ("referenced by" / reverse FK jump).
	ListIncomingForeignKeys(ctx context.Context, db *sql.DB, table string) ([]model.IncomingFK, error)
	ApplyReadOnly(ctx context.Context, db *sql.DB) error
	Classify(sql string) StmtKind
	ServerVersion(ctx context.Context, db *sql.DB) (string, error)
	// SearchExpr builds one quick-search predicate for a text column,
	// e.g. `"name" LIKE $1 ESCAPE '\'` (PostgreSQL ILIKE, MySQL doubled
	// backslash). placeholder is the already-numbered bind placeholder.
	SearchExpr(c model.ColumnInfo, placeholder string) string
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
	case "SELECT", "PRAGMA", "EXPLAIN", "VALUES",
		"SHOW", "DESCRIBE", "DESC", "TABLE":
		// SELECT ... INTO creates/writes a table or file (MySQL/PG) —
		// that is a mutation, not a plain read.
		if strings.EqualFold(word, "SELECT") && containsWord(stripStringLiterals(s), "INTO") {
			return KindDDL
		}
		return KindSelect
	case "WITH":
		// A CTE can wrap a mutation (WITH ... DELETE). Scan the tail for
		// mutation keywords at word boundaries; otherwise treat as select.
		upper := " " + strings.ToUpper(stripStringLiterals(s)) + " "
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
		if containsWord(stripStringLiterals(s), "INTO") {
			return KindDDL
		}
		return KindSelect
	case "INSERT", "REPLACE":
		return KindInsert
	case "UPDATE":
		return KindUpdate
	case "DELETE":
		return KindDelete
	case "CREATE", "DROP", "ALTER", "TRUNCATE", "VACUUM", "REINDEX", "ANALYZE",
		"GRANT", "REVOKE", "COMMENT", "REFRESH":
		return KindDDL
	case "SET", "USE", "CALL", "LOCK", "COPY", "BEGIN", "COMMIT":
		// Session/transaction control and bulk copy: not plain reads, so
		// read-only sessions reject them (KindOther is not KindSelect).
		return KindOther
	default:
		return KindOther
	}
}

// containsWord reports whether kw appears in s as a whole word
// (case-insensitive), ignoring occurrences inside the first word itself
// is not a concern for the keywords this is used with.
func containsWord(s, kw string) bool {
	upper := strings.ToUpper(s)
	for i := 0; ; {
		j := strings.Index(upper[i:], kw)
		if j < 0 {
			return false
		}
		start := i + j
		end := start + len(kw)
		beforeOK := start == 0 || !isWordByte(upper[start-1])
		afterOK := end == len(upper) || !isWordByte(upper[end])
		if beforeOK && afterOK {
			return true
		}
		i = start + 1
	}
}

func isWordByte(b byte) bool {
	return b == '_' || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

// stripStringLiterals blanks single-quoted literals so keyword scans do
// not trip on words inside strings (SELECT ... WHERE name='into').
func stripStringLiterals(s string) string {
	var b strings.Builder
	inString := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inString {
			if c == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' {
					i++ // escaped quote ''
					continue
				}
				inString = false
			}
			b.WriteByte(' ')
			continue
		}
		if c == '\'' {
			inString = true
			b.WriteByte(' ')
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}
