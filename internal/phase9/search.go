package phase9

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/schema"
)

// Global search (Phase 9): parameterized LIKE/ILIKE over text-like
// columns of tables (views skipped), with hard caps so a huge schema
// cannot turn one search into an unbounded scan. Read-only SELECTs.

const (
	maxSearchTables  = 200
	maxSearchColumns = 50 // text columns per table
	maxSearchTotal   = 500
)

func isTextColumn(c model.ColumnInfo) bool {
	t := strings.ToUpper(c.Type)
	return t == "" || strings.Contains(t, "CHAR") || strings.Contains(t, "TEXT") ||
		strings.Contains(t, "CLOB") || strings.Contains(t, "JSON") ||
		strings.Contains(t, "CITEXT") || strings.Contains(t, "UUID") ||
		strings.Contains(t, "ENUM") || strings.Contains(t, "SET(")
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`, `[`, `\[`, `]`, `\]`)

func escapeLike(s string) string {
	return likeEscaper.Replace(s)
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// cellText renders a scanned driver value as text ("" for NULL).
func cellText(v any) (string, bool) {
	switch x := v.(type) {
	case nil:
		return "", true
	case []byte:
		return string(x), false
	case string:
		return x, false
	case bool:
		if x {
			return "true", false
		}
		return "false", false
	case time.Time:
		return x.Format(time.RFC3339), false
	default:
		return fmt.Sprintf("%v", x), false
	}
}

// keyValuesFrom builds RowKey DTOs from scanned key column values.
func keyValuesFrom(keyCols []string, vals []any) []model.KeyValue {
	out := make([]model.KeyValue, 0, len(keyCols))
	for i, col := range keyCols {
		text, isNull := cellText(vals[i])
		out = append(out, model.KeyValue{Column: col,
			Value: model.CellValue{IsNull: isNull, Value: text}})
	}
	return out
}

// GlobalSearch runs the capped cross-table search.
func GlobalSearch(ctx context.Context, db *sql.DB, d drivers.Dialect,
	svc *schema.Service, term string, limitPerTable int) (model.GlobalSearchResult, error) {
	start := time.Now()
	term = strings.TrimSpace(term)
	if term == "" {
		return model.GlobalSearchResult{}, model.NewError("validation", "Enter a search term", "", false)
	}
	if limitPerTable <= 0 {
		limitPerTable = 20
	}
	if limitPerTable > 100 {
		limitPerTable = 100
	}
	tables, err := svc.Tables(ctx)
	if err != nil {
		return model.GlobalSearchResult{}, err
	}
	res := model.GlobalSearchResult{
		Term:   term,
		Tables: []model.GlobalSearchTable{},
		Note:   "Tables only — views are skipped. Caps: 200 tables, 50 text columns per table, 500 hits total.",
	}
	pattern := "%" + escapeLike(term) + "%"
	for _, table := range tables {
		if table.Type == "view" {
			res.TablesSkipped++
			continue
		}
		if res.TablesScanned >= maxSearchTables || res.TotalHits >= maxSearchTotal {
			res.TablesSkipped++
			res.Truncated = true
			continue
		}
		detail, err := svc.Describe(ctx, table.Name)
		if err != nil {
			return res, err
		}
		res.TablesScanned++
		var textCols []model.ColumnInfo
		for _, c := range detail.Columns {
			if isTextColumn(c) {
				textCols = append(textCols, c)
			}
		}
		if len(textCols) > maxSearchColumns {
			textCols = textCols[:maxSearchColumns]
			res.Truncated = true
		}
		group := model.GlobalSearchTable{Table: table.Name, Hits: []model.GlobalSearchHit{}}
		if len(textCols) > 0 {
			res.ColumnsScanned += len(textCols)
			limit := min(limitPerTable, maxSearchTotal-res.TotalHits)
			hits, truncated, err := searchTable(ctx, db, d, detail, textCols, pattern, limit)
			if err != nil {
				return res, err
			}
			group.Hits = append(group.Hits, hits...)
			res.TotalHits += len(hits)
			if truncated {
				group.Truncated = true
				res.Truncated = true
			}
		}
		if len(group.Hits) > 0 {
			res.Tables = append(res.Tables, group)
		}
	}
	res.DurationMs = time.Since(start).Milliseconds()
	return res, nil
}

// searchTable scans one table once, however many text columns it
// has. The previous implementation ran one full-table LIKE query
// per text column (5 scans for a 5-text-column table). Column
// attribution stays exact — the database itself evaluates each
// column's predicate in a CASE flag — so dialect collation/ILIKE
// semantics are unchanged. Hits are returned in row order (then
// column order within a row) and capped at limit hits; truncated
// reports whether more matching rows/hits existed beyond the cap.
func searchTable(ctx context.Context, db *sql.DB, d drivers.Dialect,
	detail model.TableDetail, textCols []model.ColumnInfo, pattern string, limit int,
) ([]model.GlobalSearchHit, bool, error) {
	var args []any
	ph := func() string {
		args = append(args, pattern)
		return d.Placeholder(len(args))
	}
	selectCols := make([]string, 0, len(detail.KeyColumns)+2*len(textCols))
	for _, k := range detail.KeyColumns {
		selectCols = append(selectCols, d.QuoteIdent(k))
	}
	for _, col := range textCols {
		selectCols = append(selectCols, d.QuoteIdent(col.Name))
	}
	for _, col := range textCols {
		selectCols = append(selectCols,
			"CASE WHEN "+d.SearchExpr(col, ph())+" THEN 1 ELSE 0 END")
	}
	predicates := make([]string, len(textCols))
	for i, col := range textCols {
		predicates[i] = d.SearchExpr(col, ph())
	}
	sqlText := fmt.Sprintf("SELECT %s FROM %s WHERE (%s)%s",
		strings.Join(selectCols, ", "), d.QuoteIdent(detail.Table.Name),
		strings.Join(predicates, " OR "), drivers.LimitSuffix(d, limit+1, false))
	rows, err := db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	nKeys := len(detail.KeyColumns)
	nCols := nKeys + 2*len(textCols)
	vals := make([]any, nCols)
	ptrs := make([]any, nCols)
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	var hits []model.GlobalSearchHit
	truncated := false
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return nil, false, err
		}
		if len(hits) >= limit {
			truncated = true
			break
		}
		for i, col := range textCols {
			if !flagTrue(vals[nKeys+len(textCols)+i]) {
				continue
			}
			if len(hits) >= limit {
				truncated = true
				break
			}
			value, _ := cellText(vals[nKeys+i])
			hits = append(hits, model.GlobalSearchHit{
				Table:  detail.Table.Name,
				Column: col.Name,
				RowKey: keyValuesFrom(detail.KeyColumns, vals[:nKeys]),
				Value:  truncateRunes(value, 200),
			})
		}
	}
	return hits, truncated, rows.Err()
}

// flagTrue reads a CASE WHEN ... THEN 1 ELSE 0 END value across
// drivers (int64 on SQLite/MySQL/Postgres, bool or []byte elsewhere).
func flagTrue(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case int64:
		return x != 0
	case int32:
		return x != 0
	case float64:
		return x != 0
	case []byte:
		return string(x) == "1" || strings.EqualFold(string(x), "true")
	case string:
		return x == "1" || strings.EqualFold(x, "true")
	}
	return false
}
