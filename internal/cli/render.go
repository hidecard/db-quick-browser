package cli

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"dbquickbrowser/internal/model"
)

// cellText is the plain-text form of a cell: NULL stays visible in
// tables, blobs show their hex preview, newlines/tabs are escaped so
// one row stays on one line.
func cellText(c model.Cell) string {
	if c.Kind == "null" {
		return "NULL"
	}
	v := c.Value
	if v == "" && c.Preview != "" {
		v = c.Preview
	}
	v = strings.ReplaceAll(v, "\r\n", `\n`)
	v = strings.ReplaceAll(v, "\n", `\n`)
	v = strings.ReplaceAll(v, "\t", `\t`)
	return v
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}

// writeTable renders an aligned text table. Cell text is capped at
// 60 runes so one long value cannot wreck the layout (use csv/json
// for full values).
func writeTable(w io.Writer, headers []string, rows [][]string) {
	widths := make([]int, len(headers))
	for i, h := range headers {
		widths[i] = len([]rune(h))
	}
	capped := make([][]string, len(rows))
	for r, row := range rows {
		capped[r] = make([]string, len(headers))
		for i := range headers {
			v := ""
			if i < len(row) {
				v = truncateRunes(row[i], 60)
			}
			capped[r][i] = v
			if n := len([]rune(v)); n > widths[i] {
				widths[i] = n
			}
		}
	}
	line := func(cells []string) {
		parts := make([]string, len(headers))
		for i, c := range cells {
			parts[i] = c + strings.Repeat(" ", widths[i]-len([]rune(c)))
		}
		fmt.Fprintln(w, strings.TrimRight(strings.Join(parts, "  "), " "))
	}
	line(headers)
	sep := make([]string, len(headers))
	for i := range headers {
		sep[i] = strings.Repeat("-", widths[i])
	}
	line(sep)
	for _, row := range capped {
		line(row)
	}
}

// writeQueryResult renders one statement result in table/csv/json.
// Truncation and row counts go to stderr for csv (stdout stays pure
// CSV) and into the footer/object for table/json.
func (e *env) writeQueryResult(res model.QueryResult, format string) error {
	switch format {
	case "json":
		return writeJSON(e.stdout, queryResultJSON(res))
	case "csv":
		w := csv.NewWriter(e.stdout)
		if len(res.Columns) > 0 {
			if err := w.Write(res.Columns); err != nil {
				return err
			}
			for _, row := range res.Rows {
				rec := make([]string, len(row))
				for i, c := range row {
					if c.Kind == "null" {
						rec[i] = ""
					} else {
						rec[i] = cellText(c)
					}
				}
				if err := w.Write(rec); err != nil {
					return err
				}
			}
			w.Flush()
			if err := w.Error(); err != nil {
				return err
			}
			fmt.Fprintf(e.stderr, "(%d rows, %d ms%s)\n",
				res.RowsReturned, res.DurationMs, truncatedNote(res))
		} else {
			fmt.Fprintf(e.stdout, "OK: %d rows affected (%s, %d ms)\n",
				res.RowsAffected, res.Kind, res.DurationMs)
		}
		return nil
	default: // table
		if len(res.Columns) > 0 {
			rows := make([][]string, len(res.Rows))
			for r, row := range res.Rows {
				rows[r] = make([]string, len(row))
				for i, c := range row {
					rows[r][i] = cellText(c)
				}
			}
			writeTable(e.stdout, res.Columns, rows)
			fmt.Fprintf(e.stdout, "(%d rows, %d ms%s)\n",
				res.RowsReturned, res.DurationMs, truncatedNote(res))
		} else {
			fmt.Fprintf(e.stdout, "OK: %d rows affected (%s, %d ms)\n",
				res.RowsAffected, res.Kind, res.DurationMs)
		}
		return nil
	}
}

func truncatedNote(res model.QueryResult) string {
	if res.Truncated {
		return ", truncated at limit — raise --limit for more"
	}
	return ""
}

// queryResultJSON is the stable JSON shape for query output. Rows are
// arrays (duplicate column names survive) with typed values: numbers
// stay numbers, NULL is null, everything else is a string.
func queryResultJSON(res model.QueryResult) map[string]any {
	rows := make([][]any, len(res.Rows))
	for r, row := range res.Rows {
		rows[r] = make([]any, len(row))
		for i, c := range row {
			rows[r][i] = cellJSONValue(c)
		}
	}
	cols := res.Columns
	if cols == nil {
		cols = []string{}
	}
	return map[string]any{
		"columns":      cols,
		"rows":         rows,
		"rowsReturned": res.RowsReturned,
		"rowsAffected": res.RowsAffected,
		"kind":         res.Kind,
		"truncated":    res.Truncated,
		"durationMs":   res.DurationMs,
	}
}

func cellJSONValue(c model.Cell) any {
	switch c.Kind {
	case "null":
		return nil
	case "int":
		if n, err := strconv.ParseInt(c.Value, 10, 64); err == nil {
			return n
		}
		return json.Number(c.Value)
	case "float", "decimal":
		if _, err := strconv.ParseFloat(c.Value, 64); err == nil {
			return json.Number(c.Value)
		}
		return c.Value
	case "bool":
		if b, err := strconv.ParseBool(c.Value); err == nil {
			return b
		}
		return c.Value
	case "bytes":
		return c.Preview
	default:
		return c.Value
	}
}

func writeJSON(w io.Writer, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, string(data))
	return err
}
