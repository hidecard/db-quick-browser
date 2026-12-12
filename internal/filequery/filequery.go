// Package filequery implements file-query mode: a Parquet, CSV
// or JSON/NDJSON file is imported into a temporary SQLite
// database so it can be browsed and queried with the normal SQL
// tools. This is the honest DuckDB substitute — DuckDB's Go
// driver needs CGO and this build is pure Go, so files are
// materialised into SQLite instead of queried in place. The note
// returned to the frontend says exactly that.
package filequery

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"dbquickbrowser/internal/csvimport"
	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"

	"github.com/parquet-go/parquet-go"
)

// MaxRows caps one file import.
const MaxRows int64 = 500_000

const duckDBNote = "Imported into a temporary SQLite database for querying " +
	"(DuckDB needs CGO; this build is pure Go)"

// FormatOf maps a file extension to parquet|csv|json, or "".
func FormatOf(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".parquet", ".pq":
		return "parquet"
	case ".csv", ".tsv":
		return "csv"
	case ".json", ".ndjson", ".jsonl":
		return "json"
	default:
		return ""
	}
}

// TableNameFor derives a safe SQLite table name from a file name:
// "My Sales-2026.parquet" -> "my_sales_2026".
func TableNameFor(path string) string {
	base := filepath.Base(path)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	var b strings.Builder
	lastUnderscore := false
	for _, r := range strings.ToLower(base) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastUnderscore = false
		} else if !lastUnderscore && b.Len() > 0 {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	name := strings.Trim(b.String(), "_")
	if name == "" {
		return "data"
	}
	if name[0] >= '0' && name[0] <= '9' {
		name = "t_" + name
	}
	return name
}

// TempDir is where imported file databases live.
func TempDir() string {
	return filepath.Join(os.TempDir(), "db-quick-browser-files")
}

// Open imports path into a fresh temp SQLite database under
// tempDir ("" means TempDir()). The returned result has no
// profile yet; internal/app saves the read-only profile for it.
// On failure the partial temp file is removed.
func Open(ctx context.Context, path, tempDir string) (model.DataFileResult, error) {
	return OpenWithCap(ctx, path, tempDir, MaxRows)
}

// OpenWithCap is Open with a caller-chosen row cap (tests).
func OpenWithCap(ctx context.Context, path, tempDir string, capRows int64) (model.DataFileResult, error) {
	format := FormatOf(path)
	if format == "" {
		return model.DataFileResult{}, model.NewError("unsupported_file",
			"File-query mode supports Parquet (.parquet), CSV (.csv) and JSON/NDJSON (.json, .ndjson) files",
			path, false)
	}
	info, err := os.Stat(path)
	if err != nil {
		return model.DataFileResult{}, model.NewError("db_not_found",
			"Data file not found — check the path", err.Error(), true)
	}
	if info.IsDir() {
		return model.DataFileResult{}, model.NewError("unsupported_file",
			"That path is a folder, not a data file", path, false)
	}
	if tempDir == "" {
		tempDir = TempDir()
	}
	if err := os.MkdirAll(tempDir, 0o755); err != nil {
		return model.DataFileResult{}, model.NewError("internal",
			"Could not create the temp folder for file imports", err.Error(), true)
	}
	table := TableNameFor(path)
	suffix := make([]byte, 6)
	if _, err := rand.Read(suffix); err != nil {
		return model.DataFileResult{}, err
	}
	tempPath := filepath.Join(tempDir,
		fmt.Sprintf("%s-%s.db", table, hex.EncodeToString(suffix)))

	result := model.DataFileResult{
		SourcePath: path, TempDbPath: tempPath, Table: table,
		Format: format, Columns: []model.DataFileColumn{}, Note: duckDBNote,
	}
	cleanup := func(err error) (model.DataFileResult, error) {
		_ = os.Remove(tempPath)
		_ = os.Remove(tempPath + "-wal")
		_ = os.Remove(tempPath + "-shm")
		return model.DataFileResult{}, err
	}

	dialect := drivers.SQLite{}
	db, err := dialect.Open(model.Profile{Driver: "sqlite", Path: tempPath}, "")
	if err != nil {
		return cleanup(err)
	}
	defer db.Close()

	switch format {
	case "parquet":
		err = importParquet(ctx, db, dialect, path, table, capRows, &result)
	default: // csv | json via the existing import pipeline
		err = importDelimited(ctx, db, dialect, path, table, format, capRows, &result)
	}
	if err != nil {
		return cleanup(err)
	}
	if result.Truncated {
		result.Note += fmt.Sprintf(". Only the first %d rows were imported (row cap)", capRows)
	}
	// Read back the real column list/types from the temp database.
	cols, err := dialect.ListColumns(ctx, db, table)
	if err == nil {
		result.Columns = make([]model.DataFileColumn, 0, len(cols))
		for _, c := range cols {
			result.Columns = append(result.Columns,
				model.DataFileColumn{Name: c.Name, Type: c.Type})
		}
	}
	return result, nil
}

func importDelimited(ctx context.Context, db *sql.DB, dialect drivers.Dialect,
	path, table, format string, capRows int64, result *model.DataFileResult) error {
	preview, err := csvimport.PreviewWithOptions(path, format, "")
	if err != nil {
		return err
	}
	imported, err := csvimport.Import(ctx, db, dialect, model.CSVImportRequest{
		FilePath: path, Table: table, CreateTable: true,
		HasHeader: preview.HasHeader, Format: format,
		ConflictMode: "skip", MaxRows: capRows,
	}, nil)
	if err != nil {
		return err
	}
	if len(imported.Errors) > 0 && imported.RowsInserted == 0 {
		return model.NewError("invalid_import",
			"The file could not be imported: "+imported.Errors[0].Message, path, false)
	}
	result.RowCount = imported.RowsInserted
	result.Truncated = imported.Truncated
	if imported.RowsSkipped > 0 {
		result.Note += fmt.Sprintf(". %d rows were skipped (parse/type errors)",
			imported.RowsSkipped)
	}
	return nil
}

// --- Parquet ---

type parquetColumn struct {
	name     string
	sqlType  string
	kind     parquet.Kind
	typeText string // logical type string, e.g. STRING, TIMESTAMP(...)
	repeated bool
}

func parquetColumns(schema *parquet.Schema) []parquetColumn {
	paths := schema.Columns()
	columns := make([]parquetColumn, 0, len(paths))
	used := map[string]int{}
	for _, path := range paths {
		leaf, ok := schema.Lookup(path...)
		if !ok {
			continue
		}
		name := sanitizeColumnName(strings.Join(path, "_"))
		if n := used[strings.ToLower(name)]; n > 0 {
			used[strings.ToLower(name)] = n + 1
			name = fmt.Sprintf("%s_%d", name, n+1)
		} else {
			used[strings.ToLower(name)] = 1
		}
		col := parquetColumn{
			name:     name,
			kind:     leaf.Node.Type().Kind(),
			typeText: strings.ToUpper(leaf.Node.Type().String()),
			repeated: leaf.MaxRepetitionLevel > 0,
		}
		col.sqlType = parquetSQLType(col)
		columns = append(columns, col)
	}
	return columns
}

func sanitizeColumnName(name string) string {
	var b strings.Builder
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "column"
	}
	if out[0] >= '0' && out[0] <= '9' {
		out = "c_" + out
	}
	return out
}

func parquetSQLType(col parquetColumn) string {
	if col.repeated {
		return "TEXT" // repeated values become a JSON array
	}
	switch {
	case strings.Contains(col.typeText, "DATE"),
		strings.Contains(col.typeText, "TIMESTAMP"),
		strings.Contains(col.typeText, "DECIMAL"),
		strings.Contains(col.typeText, "STRING"),
		strings.Contains(col.typeText, "JSON"),
		strings.Contains(col.typeText, "ENUM"),
		strings.Contains(col.typeText, "UUID"):
		return "TEXT"
	}
	switch col.kind {
	case parquet.Boolean, parquet.Int32, parquet.Int64:
		return "INTEGER"
	case parquet.Float, parquet.Double:
		return "REAL"
	case parquet.Int96:
		return "TEXT"
	default: // byte arrays without a string logical type
		return "BLOB"
	}
}

// parquetValue converts one parquet value to a SQLite bind value.
func parquetValue(col parquetColumn, v parquet.Value) any {
	if v.IsNull() {
		return nil
	}
	switch {
	case strings.Contains(col.typeText, "TIMESTAMP"):
		return formatParquetTimestamp(col.typeText, v.Int64())
	case col.typeText == "DATE":
		days := int64(v.Int32())
		return time.Unix(days*86400, 0).UTC().Format("2006-01-02")
	case strings.Contains(col.typeText, "DECIMAL"):
		return v.String()
	}
	switch col.kind {
	case parquet.Boolean:
		if v.Boolean() {
			return int64(1)
		}
		return int64(0)
	case parquet.Int32:
		return int64(v.Int32())
	case parquet.Int64:
		return v.Int64()
	case parquet.Float:
		return float64(v.Float())
	case parquet.Double:
		return v.Double()
	case parquet.Int96:
		return v.String()
	default:
		data := v.ByteArray()
		if col.sqlType == "TEXT" {
			return string(data)
		}
		out := make([]byte, len(data))
		copy(out, data)
		return out
	}
}

// formatParquetTimestamp renders a TIMESTAMP logical value as
// ISO-8601 UTC text using the unit in the type string.
func formatParquetTimestamp(typeText string, raw int64) string {
	var t time.Time
	switch {
	case strings.Contains(typeText, "NANOS"):
		t = time.Unix(0, raw).UTC()
	case strings.Contains(typeText, "MICROS"):
		t = time.UnixMicro(raw).UTC()
	case strings.Contains(typeText, "MILLIS"):
		t = time.UnixMilli(raw).UTC()
	default:
		return fmt.Sprintf("%d", raw)
	}
	return t.Format("2006-01-02 15:04:05.999999999")
}

func importParquet(ctx context.Context, db *sql.DB, dialect drivers.Dialect,
	path, table string, capRows int64, result *model.DataFileResult) error {
	file, err := os.Open(path)
	if err != nil {
		return model.NewError("db_not_found",
			"Data file not found — check the path", err.Error(), true)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	pf, err := parquet.OpenFile(file, info.Size())
	if err != nil {
		return model.NewError("invalid_import",
			"The Parquet file could not be read — check it is a valid .parquet file",
			err.Error(), false)
	}
	columns := parquetColumns(pf.Schema())
	if len(columns) == 0 {
		return model.NewError("invalid_import",
			"The Parquet file has no columns", path, false)
	}
	if pf.NumRows() > capRows {
		result.Truncated = true
	}

	defs := make([]string, len(columns))
	quoted := make([]string, len(columns))
	placeholders := make([]string, len(columns))
	for i, col := range columns {
		defs[i] = dialect.QuoteIdent(col.name) + " " + col.sqlType
		quoted[i] = dialect.QuoteIdent(col.name)
		placeholders[i] = "?"
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	if _, err := tx.ExecContext(ctx, "CREATE TABLE "+dialect.QuoteIdent(table)+
		" ("+strings.Join(defs, ", ")+")"); err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, "INSERT INTO "+dialect.QuoteIdent(table)+
		" ("+strings.Join(quoted, ", ")+") VALUES ("+
		strings.Join(placeholders, ", ")+")")
	if err != nil {
		return err
	}
	defer stmt.Close()

	reader := parquet.NewReader(file)
	defer reader.Close()
	rows := make([]parquet.Row, 512)
	var inserted int64
	for inserted < capRows {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, readErr := reader.ReadRows(rows)
		for i := 0; i < n && inserted < capRows; i++ {
			args := parquetRowArgs(columns, rows[i])
			if _, err := stmt.ExecContext(ctx, args...); err != nil {
				return err
			}
			inserted++
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return model.NewError("invalid_import",
				"The Parquet file could not be read fully", readErr.Error(), false)
		}
		if n == 0 {
			break
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	committed = true
	result.RowCount = inserted
	return nil
}

// parquetRowArgs maps one parquet row (leaf values with column
// indexes, possibly repeated) onto bind arguments. Repeated
// columns collect into a JSON array text; missing/null stays NULL.
func parquetRowArgs(columns []parquetColumn, row parquet.Row) []any {
	collected := make([][]any, len(columns))
	for _, value := range row {
		idx := value.Column()
		if idx < 0 || idx >= len(columns) {
			continue
		}
		collected[idx] = append(collected[idx], parquetValue(columns[idx], value))
	}
	args := make([]any, len(columns))
	for i, values := range collected {
		switch {
		case len(values) == 0:
			args[i] = nil
		case columns[i].repeated:
			// Drop null placeholders from empty lists.
			nonNull := values[:0]
			for _, v := range values {
				if v != nil {
					nonNull = append(nonNull, v)
				}
			}
			if len(nonNull) == 0 {
				args[i] = nil
				continue
			}
			data, err := json.Marshal(nonNull)
			if err != nil {
				args[i] = fmt.Sprintf("%v", nonNull)
			} else {
				args[i] = string(data)
			}
		default:
			args[i] = values[0]
		}
	}
	return args
}
