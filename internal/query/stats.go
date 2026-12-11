package query

import (
	"context"
	"database/sql"
	"strings"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

// FullScanHintRows is the table size above which ColumnStats flags
// FullScanHint: the aggregate has no usable index in general, so it
// scans the table.
const FullScanHintRows = 100000

// ColumnStats computes total/null/distinct counts, native MIN/MAX
// (rendered as text) and maximum text length for one whitelisted
// column in a single aggregate query. The caller supplies the timeout
// via ctx (the app uses 10s) and any caching.
//
// Dialect notes: length is LENGTH(col) on SQLite/MySQL (bytes for
// MySQL multi-byte text) and length(col::text) on PostgreSQL. MIN/MAX
// are computed on the native type, then cast to text, so numeric
// extremes are numeric — except JSON columns, which have no native
// MIN/MAX on PostgreSQL and fall back to text ordering.
func ColumnStats(ctx context.Context, db *sql.DB, d drivers.Dialect, detail model.TableDetail, column string) (model.ColumnStats, error) {
	var col *model.ColumnInfo
	for i := range detail.Columns {
		if detail.Columns[i].Name == column {
			col = &detail.Columns[i]
			break
		}
	}
	if col == nil {
		return model.ColumnStats{}, model.NewError("unknown_column",
			"Unknown column: "+column, "table: "+detail.Table.Name, false)
	}
	quoted := d.QuoteIdent(column)
	table := d.QuoteIdent(detail.Table.Name)

	var lengthExpr, minExpr, maxExpr string
	isJSON := strings.Contains(strings.ToUpper(col.Type), "JSON")
	switch d.Name() {
	case "postgres":
		lengthExpr = "length(" + quoted + "::text)"
		if isJSON {
			minExpr = "MIN(" + quoted + "::text)"
			maxExpr = "MAX(" + quoted + "::text)"
		} else {
			minExpr = "MIN(" + quoted + ")::text"
			maxExpr = "MAX(" + quoted + ")::text"
		}
	case "mysql":
		lengthExpr = "LENGTH(" + quoted + ")"
		if isJSON {
			minExpr = "MIN(CAST(" + quoted + " AS CHAR))"
			maxExpr = "MAX(CAST(" + quoted + " AS CHAR))"
		} else {
			minExpr = "CAST(MIN(" + quoted + ") AS CHAR)"
			maxExpr = "CAST(MAX(" + quoted + ") AS CHAR)"
		}
	default: // sqlite
		lengthExpr = "LENGTH(" + quoted + ")"
		minExpr = "CAST(MIN(" + quoted + ") AS TEXT)"
		maxExpr = "CAST(MAX(" + quoted + ") AS TEXT)"
	}

	sqlText := "SELECT COUNT(*), " +
		"COALESCE(SUM(CASE WHEN " + quoted + " IS NULL THEN 1 ELSE 0 END), 0), " +
		"COUNT(DISTINCT " + quoted + "), " +
		minExpr + ", " + maxExpr + ", " +
		"COALESCE(MAX(" + lengthExpr + "), 0) " +
		"FROM " + table

	stats := model.ColumnStats{Table: detail.Table.Name, Column: column}
	var minV, maxV sql.NullString
	var maxLen sql.NullInt64
	err := db.QueryRowContext(ctx, sqlText).Scan(
		&stats.TotalRows, &stats.NullCount, &stats.DistinctCount,
		&minV, &maxV, &maxLen)
	if err != nil {
		return model.ColumnStats{}, wrapExecError(ctx, err)
	}
	if minV.Valid {
		stats.Min = minV.String
	}
	if maxV.Valid {
		stats.Max = maxV.String
	}
	if maxLen.Valid {
		stats.MaxLength = int(maxLen.Int64)
	}
	if stats.TotalRows > 0 {
		stats.NullPercent = float64(stats.NullCount) * 100 / float64(stats.TotalRows)
	}
	stats.FullScanHint = stats.TotalRows > FullScanHintRows
	return stats, nil
}
