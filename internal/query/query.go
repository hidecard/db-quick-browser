// Package query builds and executes grid queries and SQL-runner
// statements. Identifiers are whitelisted against introspected schema and
// quoted per dialect; values are always bound parameters, never spliced.
package query

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"

	"github.com/jackc/pgx/v5/pgtype"
)

// ResultCap is the maximum rows a SQL-runner SELECT returns before the
// result is flagged truncated (protects memory and the Wails bridge).
const ResultCap = 10000

const previewLen = 200

var filterOps = map[string]string{
	"eq": "=", "ne": "<>", "gt": ">", "gte": ">=", "lt": "<", "lte": "<=",
	"like": "LIKE",
}

// BuildPageQuery turns a structured PageRequest into parameterized SQL.
// detail is the whitelist: sort/filter/search columns not present in the
// table are rejected. Exported for golden tests.
func BuildPageQuery(d drivers.Dialect, detail model.TableDetail, req model.PageRequest) (string, []any, error) {
	return buildGridQuery(d, detail, req, true)
}

// BuildFilteredQuery is BuildPageQuery without LIMIT/OFFSET: every row
// matching the filters/search, in grid sort order. Streaming exports
// use it so a 200k-row export is one scan instead of 200 offset-paged
// chunk queries that re-walk the table from the start each time
// (O(n^2/chunk) row visits).
func BuildFilteredQuery(d drivers.Dialect, detail model.TableDetail, req model.PageRequest) (string, []any, error) {
	return buildGridQuery(d, detail, req, false)
}

func buildGridQuery(d drivers.Dialect, detail model.TableDetail, req model.PageRequest, paged bool) (string, []any, error) {
	if len(detail.Columns) == 0 {
		return "", nil, model.NewError("unknown_table", "Table has no columns: "+req.Table, "", false)
	}
	byName := map[string]model.ColumnInfo{}
	for _, c := range detail.Columns {
		byName[c.Name] = c
	}
	page := req.Page
	if page < 1 {
		page = 1
	}
	pageSize := req.PageSize
	if pageSize < 1 {
		pageSize = 100
	}
	if pageSize > 1000 {
		pageSize = 1000
	}

	quoted := make([]string, len(detail.Columns))
	for i, c := range detail.Columns {
		quoted[i] = d.QuoteIdent(c.Name)
	}
	var sb strings.Builder
	sb.WriteString("SELECT " + strings.Join(quoted, ", ") + " FROM " + d.QuoteIdent(detail.Table.Name))

	var args []any
	var where []string
	ph := func() string { return d.Placeholder(len(args) + 1) }

	for _, f := range req.Filters {
		if _, ok := byName[f.Column]; !ok {
			return "", nil, model.NewError("unknown_column", "Unknown filter column: "+f.Column, "", false)
		}
		col := d.QuoteIdent(f.Column)
		switch f.Operator {
		case "isnull":
			where = append(where, col+" IS NULL")
		case "notnull":
			where = append(where, col+" IS NOT NULL")
		case "between":
			if strings.TrimSpace(f.Value) == "" || strings.TrimSpace(f.Value2) == "" {
				return "", nil, model.NewError("invalid_filter",
					"BETWEEN needs both a lower and an upper bound", "", false)
			}
			lo := ph()
			args = append(args, f.Value)
			hi := ph()
			args = append(args, f.Value2)
			where = append(where, col+" BETWEEN "+lo+" AND "+hi)
		case "in":
			if strings.TrimSpace(f.Value) == "" {
				return "", nil, model.NewError("invalid_filter",
					"IN needs at least one value", "", false)
			}
			parts := strings.Split(f.Value, ",")
			placeholders := make([]string, 0, len(parts))
			for _, p := range parts {
				placeholders = append(placeholders, ph())
				args = append(args, strings.TrimSpace(p))
			}
			where = append(where, col+" IN ("+strings.Join(placeholders, ", ")+")")
		default:
			op, ok := filterOps[f.Operator]
			if !ok {
				return "", nil, model.NewError("invalid_filter", "Unknown filter operator: "+f.Operator, "", false)
			}
			where = append(where, col+" "+op+" "+ph())
			args = append(args, f.Value)
		}
	}

	if term := strings.TrimSpace(req.Search); term != "" {
		var likes []string
		pattern := "%" + escapeLike(term) + "%"
		for _, c := range detail.Columns {
			if isTextType(c.Type) {
				likes = append(likes, d.SearchExpr(c, ph()))
				args = append(args, pattern)
			}
		}
		if len(likes) > 0 {
			where = append(where, "("+strings.Join(likes, " OR ")+")")
		}
	}
	if len(where) > 0 {
		sb.WriteString(" WHERE " + strings.Join(where, " AND "))
	}

	// Stable sort: requested column first, PK columns as tie-breakers so
	// rows never repeat or vanish between pages.
	var order []string
	seen := map[string]bool{}
	// Multi-column sort (Data Studio Phase 7): Sorts wins over the
	// legacy single SortColumn. Every key is validated against the
	// real columns, duplicates keep their first direction.
	for _, spec := range req.Sorts {
		if _, ok := byName[spec.Column]; !ok {
			return "", nil, model.NewError("unknown_column", "Unknown sort column: "+spec.Column, "", false)
		}
		if seen[spec.Column] {
			continue
		}
		dir := "ASC"
		if spec.Desc {
			dir = "DESC"
		}
		order = append(order, d.QuoteIdent(spec.Column)+" "+dir)
		seen[spec.Column] = true
	}
	if len(req.Sorts) == 0 && req.SortColumn != "" {
		if _, ok := byName[req.SortColumn]; !ok {
			return "", nil, model.NewError("unknown_column", "Unknown sort column: "+req.SortColumn, "", false)
		}
		dir := "ASC"
		if req.SortDesc {
			dir = "DESC"
		}
		order = append(order, d.QuoteIdent(req.SortColumn)+" "+dir)
		seen[req.SortColumn] = true
	}
	for _, c := range detail.Columns {
		if c.PK && !seen[c.Name] {
			order = append(order, d.QuoteIdent(c.Name)+" ASC")
			seen[c.Name] = true
		}
	}
	if len(order) > 0 {
		sb.WriteString(" ORDER BY " + strings.Join(order, ", "))
	}

	if !paged {
		return sb.String(), args, nil
	}
	// Fetch one extra row to compute hasMore without an exact COUNT.
	// SQL Server/Oracle have no LIMIT: OFFSET/FETCH via the pager
	// interface. Allocate the offset placeholder first so argument
	// order matches placeholder occurrence order in the text
	// (go-ora binds unique :N names in occurrence order, so
	// OFFSET :4 FETCH :3 would swap limit and offset).
	if pager, ok := d.(drivers.OffsetPager); ok {
		offsetPH := ph()
		args = append(args, (page-1)*pageSize)
		limitPH := ph()
		args = append(args, pageSize+1)
		sb.WriteString(pager.PageClause(limitPH, offsetPH, len(order) > 0))
	} else {
		limitPH := ph()
		args = append(args, pageSize+1)
		offsetPH := ph()
		args = append(args, (page-1)*pageSize)
		sb.WriteString(" LIMIT " + limitPH + " OFFSET " + offsetPH)
	}
	return sb.String(), args, nil
}

// [ and ] are LIKE wildcards in T-SQL; escaping them is a literal
// [ / ] under ESCAPE '\' on every other dialect too. Package-level:
// building a Replacer per search allocates a trie every call.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`, `[`, `\[`, `]`, `\]`)

func escapeLike(s string) string {
	return likeEscaper.Replace(s)
}

func isTextType(t string) bool {
	t = strings.ToUpper(t)
	return t == "" || strings.Contains(t, "CHAR") || strings.Contains(t, "TEXT") ||
		strings.Contains(t, "CLOB") || strings.Contains(t, "JSON") ||
		strings.Contains(t, "CITEXT") || strings.Contains(t, "UUID") ||
		strings.Contains(t, "ENUM") || strings.Contains(t, "SET(")
}

// FetchPage executes a structured grid request.
func FetchPage(ctx context.Context, db *sql.DB, d drivers.Dialect, detail model.TableDetail, req model.PageRequest) (model.Page, error) {
	page := req.Page
	if page < 1 {
		page = 1
	}
	pageSize := req.PageSize
	if pageSize < 1 {
		pageSize = 100
	}
	if pageSize > 1000 {
		pageSize = 1000
	}
	sqlText, args, err := BuildPageQuery(d, detail, req)
	if err != nil {
		return model.Page{}, err
	}
	start := time.Now()
	rows, err := db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return model.Page{}, err
	}
	defer rows.Close()
	cells, err := scanRows(rows, detail.Columns, pageSize+1)
	if err != nil {
		return model.Page{}, err
	}
	hasMore := len(cells) > pageSize
	if hasMore {
		cells = cells[:pageSize]
	}
	if cells == nil {
		cells = [][]model.Cell{}
	}
	return model.Page{
		Table: detail.Table.Name, Columns: detail.Columns, Rows: cells,
		Page: page, PageSize: pageSize, HasMore: hasMore,
		DurationMs: time.Since(start).Milliseconds(),
	}, nil
}

// RunQuery executes one SQL-runner statement with a timeout. Read-only
// sessions reject mutations and unrecognised statements before execution
// (backend layer of the read-only guard). SELECT results are capped at
// ResultCap rows with a truncated flag.
func RunQuery(ctx context.Context, db *sql.DB, d drivers.Dialect, sqlText string, readOnly bool, timeout time.Duration) (model.QueryResult, error) {
	return RunQueryCap(ctx, db, d, sqlText, readOnly, timeout, ResultCap)
}

// Executor is the subset of *sql.DB / *sql.Tx the runner needs, so a
// statement can run on the pool or inside a tab's explicit
// transaction (Studio Phase 3) through the exact same safety path.
type Executor interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// RunQueryCap is RunQuery with a caller-chosen result cap (the Settings
// result cap; <= 0 means ResultCap). Cancelling ctx aborts the running
// statement and reports code "query_cancelled".
func RunQueryCap(ctx context.Context, db *sql.DB, d drivers.Dialect, sqlText string, readOnly bool, timeout time.Duration, resultCap int) (model.QueryResult, error) {
	return RunQueryExec(ctx, db, db, d, sqlText, nil, readOnly, timeout, resultCap)
}

// RunQueryExec is RunQueryCap on an explicit executor with bound
// arguments. pool is the session pool used only for the read-only
// session refresh (layer 3); pass nil inside a transaction, where
// read-only profiles cannot be (write transactions are refused on
// read-only connections before Begin). args are driver-bound values
// for placeholders already rewritten by BindParameters — never
// interpolated text.
func RunQueryExec(ctx context.Context, exec Executor, pool *sql.DB, d drivers.Dialect, sqlText string, args []any, readOnly bool, timeout time.Duration, resultCap int) (model.QueryResult, error) {
	if resultCap <= 0 {
		resultCap = ResultCap
	}
	trimmed := strings.TrimSpace(sqlText)
	if d.Name() == "oracle" {
		// go-ora rejects a trailing semicolon on plain SQL.
		trimmed = strings.TrimSpace(strings.TrimSuffix(trimmed, ";"))
	}
	if trimmed == "" {
		return model.QueryResult{}, model.NewError("empty_query", "Query is empty", "", false)
	}
	kind := d.Classify(trimmed)
	// Multi-statement guard: RunQueryCap executes exactly one
	// statement. Without this, "SELECT 1; DELETE FROM t" classifies
	// as SELECT and batch-executing drivers (SQL Server, PostgreSQL
	// simple protocol) would run the DELETE even on a read-only
	// profile. Callers that accept several statements (tab runner,
	// CLI) split first and call once per statement. DDL is exempt:
	// CREATE TRIGGER/PROCEDURE bodies legitimately contain
	// semicolons, and read-only sessions reject DDL below anyway.
	if kind != drivers.KindDDL && len(SplitStatements(d.Name(), trimmed)) > 1 {
		return model.QueryResult{}, model.NewError(
			"multi_statement",
			"Only one statement can run here — use the SQL tab runner for multiple statements",
			"statement kind: "+string(kind), false)
	}
	if readOnly && kind != drivers.KindSelect {
		return model.QueryResult{}, model.NewError(
			"read_only",
			"This connection is read-only — only SELECT statements can run",
			"statement kind: "+string(kind), false)
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if readOnly && kind == drivers.KindSelect && pool != nil {
		if err := drivers.RefreshReadOnly(ctx, pool, d); err != nil {
			return model.QueryResult{}, wrapExecError(ctx, err)
		}
	}
	start := time.Now()
	result := model.QueryResult{Kind: string(kind), Columns: []string{}, Rows: [][]model.Cell{}}

	returnsRows := kind == drivers.KindSelect ||
		strings.Contains(strings.ToUpper(trimmed), "RETURNING")
	if returnsRows {
		rows, err := exec.QueryContext(ctx, trimmed, args...)
		// ORA-01466: table definition changed after the
		// read-only snapshot (DDL/stats racing the snapshot).
		// Restart the snapshot and retry a few times with a
		// short pause so the new definition settles.
		for attempt := 0; err != nil && readOnly &&
			d.Name() == "oracle" && attempt < 3 &&
			strings.Contains(err.Error(), "ORA-01466"); attempt++ {
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
			}
			if pool == nil {
				break
			}
			if rerr := drivers.RefreshReadOnly(ctx, pool, d); rerr != nil {
				break
			}
			rows, err = exec.QueryContext(ctx, trimmed, args...)
		}
		if err != nil {
			return result, wrapExecError(ctx, err)
		}
		defer rows.Close()
		cols, err := rows.Columns()
		if err != nil {
			return result, err
		}
		result.Columns = cols
		cells, err := scanRows(rows, nil, resultCap+1)
		if err != nil {
			return result, wrapExecError(ctx, err)
		}
		if len(cells) > resultCap {
			result.Truncated = true
			cells = cells[:resultCap]
		}
		result.Rows = cells
		result.RowsReturned = len(cells)
	} else {
		res, err := exec.ExecContext(ctx, trimmed, args...)
		if err != nil {
			return result, wrapExecError(ctx, err)
		}
		if n, err := res.RowsAffected(); err == nil {
			result.RowsAffected = n
		}
	}
	result.DurationMs = time.Since(start).Milliseconds()
	return result, nil
}

func wrapExecError(ctx context.Context, err error) error {
	if ctx.Err() == context.Canceled {
		return model.NewError("query_cancelled", "Query was cancelled", err.Error(), true)
	}
	if ctx.Err() == context.DeadlineExceeded {
		return model.NewError("query_timeout", "Query timed out and was cancelled", err.Error(), true)
	}
	if strings.Contains(err.Error(), "readonly") || strings.Contains(err.Error(), "read-only") {
		return model.NewError("read_only", "Database refused the write (read-only connection)", err.Error(), false)
	}
	if strings.Contains(err.Error(), "database is locked") {
		return model.NewError("db_locked", "Database is locked by another app — close it and retry", err.Error(), true)
	}
	return model.NewError("query_failed", "Query failed", err.Error(), false)
}

// scanRows reads up to limit rows as typed cells. colMeta (when provided)
// supplies declared types for decimal/json detection.
func scanRows(rows *sql.Rows, colMeta []model.ColumnInfo, limit int) ([][]model.Cell, error) {
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out [][]model.Cell
	// Scan buffers are reused across rows; only the Cell row escapes.
	raw := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range raw {
		ptrs[i] = &raw[i]
	}
	for rows.Next() {
		if len(out) >= limit {
			break
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make([]model.Cell, len(cols))
		for i, v := range raw {
			declared := ""
			if i < len(colMeta) {
				declared = colMeta[i].Type
			}
			row[i] = ToCell(v, declared)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// ToCell converts a driver value into a typed Cell. NULL and empty string
// stay distinct; blobs never cross the bridge in full. declaredType (when
// known from introspection) disambiguates values whose Go type is lossy:
// MySQL returns DECIMAL/JSON/text as []byte, PostgreSQL returns uuid as
// [16]byte and numeric via driver.Valuer (pgtype.Numeric).
func ToCell(v any, declaredType string) model.Cell {
	// PostgreSQL types that arrive as pgtype values (SQL runner has no
	// declared-type metadata, so detect them by Go type).
	switch val := v.(type) {
	case pgtype.Numeric:
		if !val.Valid {
			return model.Cell{Kind: "null"}
		}
		if unwrapped, err := val.Value(); err == nil {
			if str, ok := unwrapped.(string); ok {
				return model.Cell{Kind: "decimal", Value: str}
			}
		}
	case pgtype.UUID:
		if !val.Valid {
			return model.Cell{Kind: "null"}
		}
		return model.Cell{Kind: "uuid", Value: formatUUID(val.Bytes)}
	}
	// Unwrap driver.Valuer before the type switch. Guard against a
	// Valuer returning itself to avoid an infinite loop.
	if valuer, ok := v.(driver.Valuer); ok {
		if unwrapped, err := valuer.Value(); err == nil && unwrapped != nil {
			if _, stillValuer := unwrapped.(driver.Valuer); !stillValuer {
				return ToCell(unwrapped, declaredType)
			}
		} else if err == nil && unwrapped == nil {
			return model.Cell{Kind: "null"}
		}
	}
	switch val := v.(type) {
	case nil:
		return model.Cell{Kind: "null"}
	case int64:
		return model.Cell{Kind: "int", Value: strconv.FormatInt(val, 10)}
	case int32:
		return model.Cell{Kind: "int", Value: strconv.FormatInt(int64(val), 10)}
	case float64:
		s := strconv.FormatFloat(val, 'f', -1, 64)
		if isDecimalType(declaredType) {
			return model.Cell{Kind: "decimal", Value: s}
		}
		return model.Cell{Kind: "float", Value: s}
	case float32:
		s := strconv.FormatFloat(float64(val), 'f', -1, 32)
		if isDecimalType(declaredType) {
			return model.Cell{Kind: "decimal", Value: s}
		}
		return model.Cell{Kind: "float", Value: s}
	case bool:
		return model.Cell{Kind: "bool", Value: strconv.FormatBool(val)}
	case time.Time:
		return model.Cell{Kind: "date", Value: val.Format(time.RFC3339)}
	case [16]byte:
		// PostgreSQL uuid.
		return model.Cell{Kind: "uuid", Value: formatUUID(val)}
	case []byte:
		switch {
		case isUUIDType(declaredType) && len(val) == 16:
			var b [16]byte
			copy(b[:], val)
			return model.Cell{Kind: "uuid", Value: formatUUID(b)}
		case isDecimalType(declaredType) && utf8.Valid(val):
			// MySQL DECIMAL arrives as []byte; keep exact string form.
			return model.Cell{Kind: "decimal", Value: string(val)}
		case isBitType(declaredType):
			// MySQL BIT(n) arrives as big-endian bytes.
			var n uint64
			for _, b := range val {
				n = n<<8 | uint64(b)
			}
			return model.Cell{Kind: "int", Value: strconv.FormatUint(n, 10)}
		case utf8.Valid(val) && isTextType(declaredType):
			return textCell(string(val))
		}
		preview := val
		if len(preview) > 32 {
			preview = preview[:32]
		}
		return model.Cell{
			Kind: "bytes", Size: len(val),
			Preview: "0x" + hex.EncodeToString(preview),
		}
	case string:
		switch {
		case isDecimalType(declaredType):
			return model.Cell{Kind: "decimal", Value: val}
		case isUUIDType(declaredType):
			return model.Cell{Kind: "uuid", Value: val}
		case isBoolType(declaredType):
			if b, err := strconv.ParseBool(val); err == nil {
				return model.Cell{Kind: "bool", Value: strconv.FormatBool(b)}
			}
			// PostgreSQL boolean text form via some paths is t/f.
			if val == "t" || val == "f" {
				return model.Cell{Kind: "bool", Value: strconv.FormatBool(val == "t")}
			}
			return textCell(val)
		}
		return textCell(val)
	default:
		return textCell(fmt.Sprintf("%v", val))
	}
}

func formatUUID(b [16]byte) string {
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func textCell(s string) model.Cell {
	kind := "text"
	trimmed := strings.TrimSpace(s)
	if (strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[")) && json.Valid([]byte(trimmed)) {
		kind = "json"
	}
	cell := model.Cell{Kind: kind, Value: s, Size: len(s)}
	if len(s) > previewLen {
		cell.Preview = s[:previewLen] + "…"
	}
	return cell
}

func isDecimalType(t string) bool {
	t = strings.ToUpper(t)
	return strings.Contains(t, "DECIMAL") || strings.Contains(t, "NUMERIC") ||
		strings.HasPrefix(t, "NUMBER")
}

func isUUIDType(t string) bool {
	return strings.Contains(strings.ToUpper(t), "UUID")
}

func isBitType(t string) bool {
	t = strings.ToUpper(strings.TrimSpace(t))
	return t == "BIT" || strings.HasPrefix(t, "BIT(")
}

func isBoolType(t string) bool {
	t = strings.ToUpper(t)
	return strings.Contains(t, "BOOL")
}
