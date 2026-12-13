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

// RefreshReadOnly restarts a read-only snapshot before a read.
// Only Oracle needs it: SET TRANSACTION READ ONLY pins a snapshot
// at connect time, so later DDL by anyone makes reads fail with
// ORA-01466 and data goes stale. COMMIT + SET TRANSACTION READ
// ONLY gives a fresh snapshot while the server still refuses DML
// (ORA-01456) during the read. Callers must only invoke this on
// connections that are read-only (never a writable primary: the
// COMMIT would end the user's transaction).
func RefreshReadOnly(ctx context.Context, db *sql.DB, d Dialect) error {
	if d.Name() != "oracle" {
		return nil
	}
	if _, err := db.ExecContext(ctx, "COMMIT"); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, "SET TRANSACTION READ ONLY")
	return err
}

// Dialect is the per-driver contract from SPEC.md §3.
type Dialect interface {
	Name() string // sqlite | mysql | postgres | sqlserver | oracle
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
// leading whitespace, BOM, -- / # line comments and /* */ block comments
// (nested, as PostgreSQL and T-SQL allow: /* /* */ SELECT */ DELETE is a
// DELETE there, and classifying it as SELECT would be a read-only
// bypass). It is a guard rail, not a full parser: anything unrecognised
// is KindOther, which read-only sessions also reject.
func Classify(sqlText string) StmtKind {
	s := stripLeadingNoise(sqlText)
	for strings.HasPrefix(s, "(") {
		s = stripLeadingNoise(s[1:])
	}
	word := s
	if i := strings.IndexAny(s, " \t\r\n(;"); i >= 0 {
		word = s[:i]
	}
	upperWord := strings.ToUpper(word)
	stripped := stripStringLiterals(s)
	switch upperWord {
	case "SELECT", "VALUES", "SHOW", "DESCRIBE", "DESC", "TABLE":
		// SELECT ... INTO creates/writes a table or file (MySQL/PG/T-SQL)
		// — that is a mutation, not a plain read.
		if upperWord == "SELECT" && containsWord(stripped, "INTO") {
			return KindDDL
		}
		return KindSelect
	case "PRAGMA":
		// PRAGMA name reads; PRAGMA name=value (or name(value) for the
		// known writers) changes session/database state — e.g.
		// writable_schema=ON or journal_mode=DELETE must not ride
		// through a read-only session as a "select".
		rest := strings.TrimSpace(s[len(word):])
		name := rest
		if i := strings.IndexAny(rest, " \t\r\n(=;"); i >= 0 {
			name = rest[:i]
		}
		// schema-qualified PRAGMA main.table_info(t)
		if i := strings.LastIndex(name, "."); i >= 0 {
			name = name[i+1:]
		}
		if strings.Contains(rest, "=") {
			return KindDDL
		}
		switch strings.ToLower(name) {
		case "optimize", "shrink_memory", "wal_checkpoint",
			"incremental_vacuum":
			// These write even with no argument.
			return KindDDL
		case "foreign_keys", "query_only", "writable_schema",
			"journal_mode", "synchronous", "user_version",
			"application_id", "encoding":
			// Session switches that could weaken the read-only
			// layers if set with an argument; bare reads are fine.
			if strings.Contains(rest, "(") {
				return KindDDL
			}
		}
		return KindSelect
	case "EXPLAIN":
		// Plain EXPLAIN never executes. EXPLAIN ANALYZE (PG) /
		// EXPLAIN (ANALYZE, ...) does execute the statement, so an
		// analysed mutation is that mutation.
		if containsWord(stripped, "ANALYZE") {
			for _, kw := range []string{"INSERT", "UPDATE", "DELETE", "MERGE"} {
				if containsWord(stripped, kw) {
					switch kw {
					case "INSERT":
						return KindInsert
					case "UPDATE", "MERGE":
						return KindUpdate
					case "DELETE":
						return KindDelete
					}
				}
			}
			if containsWord(stripped, "INTO") {
				return KindDDL
			}
		}
		return KindSelect
	case "WITH":
		// A CTE can wrap a mutation (WITH ... DELETE, data-modifying
		// CTEs, WITH ... MERGE on T-SQL). Scan the tail for mutation
		// keywords at word boundaries; otherwise treat as select.
		for _, kw := range []string{"INSERT", "UPDATE", "DELETE", "MERGE"} {
			if containsWord(stripped, kw) {
				switch kw {
				case "INSERT":
					return KindInsert
				case "UPDATE", "MERGE":
					return KindUpdate
				case "DELETE":
					return KindDelete
				}
			}
		}
		if containsWord(stripped, "INTO") {
			return KindDDL
		}
		return KindSelect
	case "INSERT", "REPLACE":
		return KindInsert
	case "UPDATE", "MERGE":
		return KindUpdate
	case "DELETE":
		return KindDelete
	case "CREATE", "DROP", "ALTER", "TRUNCATE", "VACUUM", "REINDEX", "ANALYZE",
		"GRANT", "REVOKE", "COMMENT", "REFRESH", "ATTACH", "DETACH":
		return KindDDL
	case "SET", "USE", "CALL", "LOCK", "COPY", "BEGIN", "COMMIT",
		"ROLLBACK", "SAVEPOINT", "RELEASE", "START", "EXEC", "EXECUTE":
		// Session/transaction control, bulk copy and procedure calls:
		// not plain reads, so read-only sessions reject them
		// (KindOther is not KindSelect).
		return KindOther
	default:
		return KindOther
	}
}

// stripLeadingNoise removes leading whitespace/BOM and comments.
// Block comments nest (PostgreSQL/T-SQL rule); an unterminated comment
// consumes the rest, yielding "" (KindOther — rejected read-only).
// MySQL conditional comments /*!...*/ are treated as plain comments
// here, so a statement hidden in one classifies KindOther and is
// rejected on read-only sessions rather than executed.
func stripLeadingNoise(s string) string {
	for {
		s = strings.TrimSpace(strings.TrimPrefix(s, "\ufeff"))
		switch {
		case strings.HasPrefix(s, "--"), strings.HasPrefix(s, "#"):
			if i := strings.IndexByte(s, '\n'); i >= 0 {
				s = s[i+1:]
				continue
			}
			return ""
		case strings.HasPrefix(s, "/*"):
			depth := 0
			i := 0
			for i < len(s) {
				switch {
				case strings.HasPrefix(s[i:], "/*"):
					depth++
					i += 2
				case strings.HasPrefix(s[i:], "*/"):
					depth--
					i += 2
					if depth == 0 {
						goto closed
					}
				default:
					i++
				}
			}
			return ""
		closed:
			s = s[i:]
			continue
		}
		return s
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

// stripStringLiterals blanks string literals, quoted identifiers and
// dollar-quoted strings so keyword scans do not trip on words inside
// them (SELECT ... WHERE name='into', SELECT "delete" FROM t,
// SELECT $$update$$). Handles ” doubling, E'...' backslash escapes,
// "..." / `...` doubling and [...] with ]] doubling.
func stripStringLiterals(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	blank := func(n int) {
		for ; n > 0; n-- {
			b.WriteByte(' ')
		}
	}
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\'' || c == '"' || c == '`':
			escape := c == '\'' && i > 0 && (s[i-1] == 'E' || s[i-1] == 'e') &&
				(i < 2 || !isWordByte(toUpperByte(s[i-2])))
			j := i + 1
			for j < len(s) {
				if escape && s[j] == '\\' {
					j += 2
					continue
				}
				if s[j] == c {
					if j+1 < len(s) && s[j+1] == c {
						j += 2
						continue
					}
					j++
					break
				}
				j++
			}
			if j > len(s) {
				j = len(s)
			}
			blank(j - i)
			i = j
		case c == '[':
			j := i + 1
			for j < len(s) {
				if s[j] == ']' {
					if j+1 < len(s) && s[j+1] == ']' {
						j += 2
						continue
					}
					j++
					break
				}
				j++
			}
			if j > len(s) {
				j = len(s)
			}
			blank(j - i)
			i = j
		case c == '$':
			// PostgreSQL dollar-quoting $tag$...$tag$ (tag may be empty;
			// $1 placeholders never match because tags cannot start
			// with a digit).
			if tag, ok := dollarTag(s[i:]); ok {
				rest := s[i+len(tag):]
				if k := strings.Index(rest, tag); k >= 0 {
					blank(len(tag)*2 + k)
					i += len(tag)*2 + k
					continue
				}
				blank(len(s) - i)
				i = len(s)
				continue
			}
			b.WriteByte(c)
			i++
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String()
}

func toUpperByte(c byte) byte {
	if c >= 'a' && c <= 'z' {
		return c - ('a' - 'A')
	}
	return c
}
