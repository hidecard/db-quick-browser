package query

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/mutate"
)

// FetchRowDetail loads one full row by its key for the detail drawer.
// The key must contain exactly the table's key columns; anything other
// than exactly one matching row is an error (the row vanished, or the
// key does not actually identify one row). Values are full-length typed
// cells (only blob bytes stay preview-only in Cell, as in the grid), and
// InsertSQL is built from the raw driver values so blob bytes survive.
func FetchRowDetail(ctx context.Context, db *sql.DB, d drivers.Dialect, detail model.TableDetail, key []model.KeyValue) (model.RowDetail, error) {
	ordered, err := mutate.OrderedKey(detail, key)
	if err != nil {
		return model.RowDetail{}, err
	}
	byName := map[string]model.ColumnInfo{}
	for _, c := range detail.Columns {
		byName[c.Name] = c
	}
	var args []any
	var where []string
	for _, kv := range ordered {
		if kv.Value.IsNull {
			where = append(where, d.QuoteIdent(kv.Column)+" IS NULL")
			continue
		}
		converted, err := mutate.ConvertValue(d, byName[kv.Column], kv.Value)
		if err != nil {
			return model.RowDetail{}, err
		}
		args = append(args, converted)
		where = append(where, d.QuoteIdent(kv.Column)+" = "+d.Placeholder(len(args)))
	}
	quoted := make([]string, len(detail.Columns))
	for i, c := range detail.Columns {
		quoted[i] = d.QuoteIdent(c.Name)
	}
	sqlText := "SELECT " + strings.Join(quoted, ", ") +
		" FROM " + d.QuoteIdent(detail.Table.Name) +
		" WHERE " + strings.Join(where, " AND ") + drivers.LimitSuffix(d, 2, false)
	rows, err := db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return model.RowDetail{}, wrapExecError(ctx, err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return model.RowDetail{}, err
	}
	var found [][]any
	for rows.Next() {
		raw := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return model.RowDetail{}, err
		}
		found = append(found, raw)
	}
	if err := rows.Err(); err != nil {
		return model.RowDetail{}, wrapExecError(ctx, err)
	}
	if len(found) == 0 {
		return model.RowDetail{}, model.NewError("row_not_found",
			"That row no longer exists — refresh the grid", "table: "+detail.Table.Name, true)
	}
	if len(found) > 1 {
		return model.RowDetail{}, model.NewError("row_not_unique",
			fmt.Sprintf("The key matches more than one row in %s — it does not identify a single row", detail.Table.Name),
			"", false)
	}
	cells := make([]model.Cell, len(detail.Columns))
	for i, col := range detail.Columns {
		cells[i] = ToCell(found[0][i], col.Type)
	}
	return model.RowDetail{
		Table:     detail.Table.Name,
		Columns:   detail.Columns,
		Row:       cells,
		InsertSQL: mutate.InsertSQLRaw(d, detail, found[0]),
	}, nil
}
