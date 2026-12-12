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

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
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
		for _, col := range textCols {
			if len(group.Hits) >= limitPerTable || res.TotalHits >= maxSearchTotal {
				group.Truncated = true
				res.Truncated = true
				break
			}
			res.ColumnsScanned++
			hits, truncated, err := searchColumn(ctx, db, d, detail, col, pattern,
				min(limitPerTable-len(group.Hits), maxSearchTotal-res.TotalHits))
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

func searchColumn(ctx context.Context, db *sql.DB, d drivers.Dialect,
	detail model.TableDetail, col model.ColumnInfo, pattern string, limit int,
) ([]model.GlobalSearchHit, bool, error) {
	selectCols := make([]string, 0, len(detail.KeyColumns)+1)
	for _, k := range detail.KeyColumns {
		selectCols = append(selectCols, d.QuoteIdent(k))
	}
	selectCols = append(selectCols, d.QuoteIdent(col.Name))
	sqlText := fmt.Sprintf("SELECT %s FROM %s WHERE %s%s",
		strings.Join(selectCols, ", "), d.QuoteIdent(detail.Table.Name),
		d.SearchExpr(col, d.Placeholder(1)), drivers.LimitSuffix(d, limit+1, false))
	rows, err := db.QueryContext(ctx, sqlText, pattern)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var hits []model.GlobalSearchHit
	truncated := false
	for rows.Next() {
		vals := make([]any, len(selectCols))
		ptrs := make([]any, len(selectCols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, false, err
		}
		if len(hits) >= limit {
			truncated = true
			break
		}
		value, _ := cellText(vals[len(vals)-1])
		hits = append(hits, model.GlobalSearchHit{
			Table:  detail.Table.Name,
			Column: col.Name,
			RowKey: keyValuesFrom(detail.KeyColumns, vals[:len(detail.KeyColumns)]),
			Value:  truncateRunes(value, 200),
		})
	}
	return hits, truncated, rows.Err()
}
