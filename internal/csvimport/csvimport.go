// Package csvimport previews and imports CSV, XLSX and JSON files into a session
// database. Preview streams the file once (header guess, first 20
// rows, per-column type inference, total row count); Import streams
// it again inside one transaction:
//
//   - abort mode (default): the first bad row rolls everything back.
//   - skip mode: each row runs under a SAVEPOINT, so a conflicting or
//     invalid row is skipped and reported while the rest commit. This
//     works the same on SQLite/PostgreSQL/MySQL and only skips rows
//     that actually fail (unlike INSERT OR IGNORE / INSERT IGNORE,
//     which also swallow other errors, or ON CONFLICT DO NOTHING,
//     which needs a conflict target).
//
// Cancellation rolls the transaction back — a cancelled import never
// leaves a partial table behind (MySQL DDL implicit-commits, so a
// cancelled create-table import on MySQL can leave the empty table;
// the rows are still rolled back).
package csvimport

import (
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"dbquickbrowser/internal/datastudio"
	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

// Column types (inference + mapping).
const (
	TypeInt   = "int"
	TypeFloat = "float"
	TypeBool  = "bool"
	TypeDate  = "date"
	TypeText  = "text"
)

const (
	previewRows    = 20
	maxErrors      = 100
	inferenceLimit = 10000 // data rows sampled for type inference
	progressEvery  = 500
)

// ProgressFunc receives cumulative processed (inserted+skipped) rows.
type ProgressFunc func(rows int64)

// dateLayouts are tried in order for inference and conversion. Only
// unambiguous layouts: no 01/02/2006-style guesses.
var dateLayouts = []string{
	"2006-01-02",
	time.RFC3339,
	"2006-01-02 15:04:05",
	"2006-01-02T15:04:05",
	"2006/01/02",
	"2006-01-02 15:04",
}

func parseDate(s string) (time.Time, bool) {
	for _, layout := range dateLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// classifyValue returns the narrowest type a single non-empty value
// fits. Bool is true/false only (yes/no stay text — too ambiguous to
// guess), ints must be plain integers, floats must not be NaN/Inf
// spellings.
func classifyValue(s string) string {
	v := strings.TrimSpace(s)
	if v == "" {
		return ""
	}
	if _, err := strconv.ParseInt(v, 10, 64); err == nil {
		return TypeInt
	}
	if strings.EqualFold(v, "true") || strings.EqualFold(v, "false") {
		return TypeBool
	}
	if f, err := strconv.ParseFloat(v, 64); err == nil &&
		!strings.EqualFold(v, "nan") && !strings.Contains(strings.ToLower(v), "inf") {
		_ = f
		return TypeFloat
	}
	if _, ok := parseDate(v); ok {
		return TypeDate
	}
	return TypeText
}

// widen merges two inferred types: int+float=float, anything mixed
// with text/bool/date (other than itself) becomes text.
func widen(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" || a == b {
		return a
	}
	if (a == TypeInt && b == TypeFloat) || (a == TypeFloat && b == TypeInt) {
		return TypeFloat
	}
	return TypeText
}

// InferTypes infers one type per column from sample rows (all-empty
// columns are text).
func InferTypes(rows [][]string, width int) []string {
	types := make([]string, width)
	for _, row := range rows {
		for i := 0; i < width && i < len(row); i++ {
			types[i] = widen(types[i], classifyValue(row[i]))
		}
	}
	for i := range types {
		if types[i] == "" {
			types[i] = TypeText
		}
	}
	return types
}

// guessHeader decides whether the first row is a header: every cell
// non-empty, identifier-like text (not a number/date/bool), distinct,
// and — when a second row exists — either some second-row cell is
// typed (number/date/bool) or the first row looks like names while
// the second row does not repeat them. It is a guess; the import
// request carries the user's final choice.
func guessHeader(first, second []string) bool {
	if len(first) == 0 {
		return false
	}
	seen := map[string]bool{}
	for _, cell := range first {
		v := strings.TrimSpace(cell)
		if v == "" || seen[strings.ToLower(v)] {
			return false
		}
		seen[strings.ToLower(v)] = true
		if classifyValue(v) != TypeText || !startsWithLetterOrUnderscore(v) {
			return false
		}
	}
	if second == nil {
		return true
	}
	for _, cell := range second {
		if classifyValue(cell) != TypeText && strings.TrimSpace(cell) != "" {
			return true
		}
	}
	// All-text data: still call it a header when the first row is
	// distinct identifier-like names (the common CSV shape).
	return true
}

func startsWithLetterOrUnderscore(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r > 127
}

// sniffDelimiter picks the delimiter (comma, semicolon, tab, pipe)
// appearing most often outside quotes in the first line. Plain comma
// CSVs are unaffected; European Excel semicolon files just work.
func sniffDelimiter(firstLine string) rune {
	counts := map[rune]int{}
	inQuotes := false
	for _, r := range firstLine {
		switch {
		case r == '"':
			inQuotes = !inQuotes
		case !inQuotes && (r == ',' || r == ';' || r == '\t' || r == '|'):
			counts[r]++
		}
	}
	best, bestCount := ',', 0
	for _, candidate := range []rune{',', ';', '\t', '|'} {
		if counts[candidate] > bestCount {
			best, bestCount = candidate, counts[candidate]
		}
	}
	return best
}

// openCSV opens the file, strips a UTF-8 BOM, sniffs the delimiter
// from the first line and returns a streaming reader positioned at
// the first record.
func openCSV(path string) (*os.File, *csv.Reader, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, model.NewError("csv_unreadable",
			"Could not open the CSV file — check the path", err.Error(), true)
	}
	// Read the first line for delimiter sniffing, then rewind.
	buf := make([]byte, 8192)
	n, _ := file.Read(buf)
	firstLine := string(buf[:n])
	if i := strings.IndexByte(firstLine, '\n'); i >= 0 {
		firstLine = firstLine[:i]
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		file.Close()
		return nil, nil, model.NewError("csv_unreadable",
			"Could not read the CSV file", err.Error(), true)
	}
	reader := csv.NewReader(file)
	reader.Comma = sniffDelimiter(firstLine)
	reader.FieldsPerRecord = -1 // ragged rows handled per-row
	reader.TrimLeadingSpace = true
	reader.LazyQuotes = true
	reader.ReuseRecord = false
	return file, reader, nil
}

// readRecord reads one record, stripping a BOM from the first cell of
// the first record. Blank lines are skipped by encoding/csv.
func readRecord(reader *csv.Reader, first bool) ([]string, error) {
	record, err := reader.Read()
	if err != nil {
		return nil, err
	}
	if first && len(record) > 0 {
		record[0] = strings.TrimPrefix(record[0], "\ufeff")
	}
	return record, nil
}

func generatedHeaders(width int) []string {
	headers := make([]string, width)
	for i := range headers {
		headers[i] = fmt.Sprintf("column%d", i+1)
	}
	return headers
}

func padRow(row []string, width int) []string {
	if len(row) >= width {
		return row
	}
	out := make([]string, width)
	copy(out, row)
	return out
}

// Preview streams a CSV file once. Kept for existing callers/tests.
func Preview(path string) (model.CSVPreview, error) {
	return PreviewWithOptions(path, "", "")
}

// PreviewWithOptions previews CSV, XLSX or JSON: headers (or generated
// names), first 20 data rows, inferred types and total data-row count.
// JSON headers are the union of object keys in first-seen order; nested
// values preview/import as compact JSON text and JSON null stays NULL.
func PreviewWithOptions(path, format, sheet string) (model.CSVPreview, error) {
	if strings.TrimSpace(path) == "" {
		return model.CSVPreview{}, model.NewError("invalid_import",
			"Import file path is required", "", false)
	}
	format, err := DetectFormat(path, format)
	if err != nil {
		return model.CSVPreview{}, err
	}
	if format == "json" {
		return previewJSON(path)
	}
	if format == "parquet" {
		return previewParquet(path)
	}
	src, sheets, err := openSource(path, format, sheet, nil)
	if err != nil {
		return model.CSVPreview{}, err
	}
	defer src.close()
	firstCells, err := src.next()
	if err == io.EOF {
		return model.CSVPreview{}, model.NewError("invalid_import",
			"The import file is empty", path, false)
	}
	if err != nil {
		return model.CSVPreview{}, importParseError(format, err)
	}
	secondCells, err := src.next()
	if err != nil && err != io.EOF {
		return model.CSVPreview{}, importParseError(format, err)
	}
	first := stringsFromCells(firstCells)
	var second []string
	if secondCells != nil {
		second = stringsFromCells(secondCells)
	}
	hasHeader := guessHeader(first, second)
	preview := model.CSVPreview{
		HasHeader: hasHeader, Rows: [][]string{}, Format: format,
		SheetNames: sheets,
	}
	if preview.SheetNames == nil {
		preview.SheetNames = []string{}
	}
	var sample [][]string
	width := len(first)
	if hasHeader {
		preview.Headers = append([]string{}, first...)
	} else {
		preview.Headers = generatedHeaders(width)
		preview.TotalRows++
		preview.Rows = append(preview.Rows, padRow(first, width))
		sample = append(sample, first)
	}
	pending := second
	for {
		var record []string
		if pending != nil {
			record, pending = pending, nil
		} else {
			cells, err := src.next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return model.CSVPreview{}, importParseError(format, err)
			}
			record = stringsFromCells(cells)
		}
		preview.TotalRows++
		if len(record) > width {
			width = len(record)
		}
		if len(preview.Rows) < previewRows {
			preview.Rows = append(preview.Rows, record)
		}
		if len(sample) < inferenceLimit {
			sample = append(sample, record)
		}
	}
	if len(preview.Headers) < width {
		if hasHeader {
			for len(preview.Headers) < width {
				preview.Headers = append(preview.Headers,
					fmt.Sprintf("column%d", len(preview.Headers)+1))
			}
		} else {
			preview.Headers = generatedHeaders(width)
		}
	}
	for i := range preview.Rows {
		preview.Rows[i] = padRow(preview.Rows[i], width)
	}
	preview.InferredTypes = InferTypes(sample, width)
	return preview, nil
}

func previewJSON(path string) (model.CSVPreview, error) {
	src, err := openJSONSource(path, nil)
	if err != nil {
		return model.CSVPreview{}, err
	}
	defer src.close()
	preview := model.CSVPreview{
		HasHeader: true, Rows: [][]string{}, Format: "json", SheetNames: []string{},
	}
	var firstObjects []jsonObject
	inferredByKey := map[string]string{}
	for {
		obj, err := src.nextObject()
		if err == io.EOF {
			break
		}
		if err != nil {
			return model.CSVPreview{}, importParseError("json", err)
		}
		preview.TotalRows++
		for _, key := range obj.keys {
			if _, ok := inferredByKey[key]; !ok {
				preview.Headers = append(preview.Headers, key)
				inferredByKey[key] = ""
			}
			if preview.TotalRows <= inferenceLimit {
				cell := obj.values[key]
				if !cell.isNull {
					inferredByKey[key] = widen(inferredByKey[key], classifyValue(cell.text))
				}
			}
		}
		if len(firstObjects) < previewRows {
			firstObjects = append(firstObjects, obj)
		}
	}
	if preview.TotalRows == 0 {
		return model.CSVPreview{}, model.NewError("invalid_import",
			"The JSON file contains no objects to import", path, false)
	}
	for _, obj := range firstObjects {
		row := make([]string, len(preview.Headers))
		for i, h := range preview.Headers {
			if cell, ok := obj.values[h]; ok && !cell.isNull {
				row[i] = cell.text
			}
		}
		preview.Rows = append(preview.Rows, row)
	}
	preview.InferredTypes = make([]string, len(preview.Headers))
	for i, h := range preview.Headers {
		preview.InferredTypes[i] = inferredByKey[h]
		if preview.InferredTypes[i] == "" {
			preview.InferredTypes[i] = TypeText
		}
	}
	return preview, nil
}

func importParseError(format string, err error) error {
	if format == "csv" {
		return csvParseError(err)
	}
	return model.NewError("invalid_import",
		"The "+strings.ToUpper(format)+" file could not be parsed",
		err.Error(), false)
}

func csvParseError(err error) error {
	return model.NewError("invalid_csv",
		"The CSV file could not be parsed — check quoting and encoding (UTF-8 expected)",
		err.Error(), false)
}

// ddlType maps an import type to a column type per dialect.
func ddlType(dialectName, typ string) string {
	switch typ {
	case TypeInt:
		if dialectName == "sqlite" {
			return "INTEGER"
		}
		if dialectName == "oracle" {
			return "NUMBER(19)"
		}
		return "BIGINT"
	case TypeFloat:
		switch dialectName {
		case "postgres":
			return "DOUBLE PRECISION"
		case "mysql":
			return "DOUBLE"
		case "oracle":
			return "BINARY_DOUBLE"
		default:
			return "REAL"
		}
	case TypeBool:
		if dialectName == "sqlite" {
			return "INTEGER" // 0/1; SQLite has no native bool
		}
		if dialectName == "sqlserver" {
			return "BIT"
		}
		if dialectName == "oracle" {
			return "NUMBER(1)" // pre-23ai Oracle has no SQL BOOLEAN
		}
		return "BOOLEAN"
	case TypeDate:
		switch dialectName {
		case "postgres":
			return "TIMESTAMP"
		case "mysql":
			return "DATETIME"
		case "sqlserver":
			return "DATETIME2"
		case "oracle":
			return "TIMESTAMP"
		default:
			return "TEXT" // ISO text, lossless in SQLite
		}
	default:
		if dialectName == "sqlserver" {
			return "NVARCHAR(MAX)"
		}
		if dialectName == "oracle" {
			return "CLOB"
		}
		return "TEXT"
	}
}

// convertValue converts one cell to a bind parameter. Empty cells are
// NULL for typed columns always, and for text when emptyAsNull.
func convertCell(cell sourceCell, typ, dialectName string, emptyAsNull bool) (any, error) {
	if cell.isNull {
		return nil, nil
	}
	return convertValue(cell.text, typ, dialectName, emptyAsNull)
}

func convertValue(raw, typ, dialectName string, emptyAsNull bool) (any, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		if typ == TypeText && !emptyAsNull {
			return "", nil
		}
		return nil, nil
	}
	switch typ {
	case TypeInt:
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%q is not an integer", raw)
		}
		return n, nil
	case TypeFloat:
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return nil, fmt.Errorf("%q is not a number", raw)
		}
		return f, nil
	case TypeBool:
		var b bool
		switch strings.ToLower(v) {
		case "true", "1", "yes":
			b = true
		case "false", "0", "no":
			b = false
		default:
			return nil, fmt.Errorf("%q is not a boolean (true/false)", raw)
		}
		if dialectName == "sqlite" || dialectName == "oracle" {
			if b {
				return int64(1), nil
			}
			return int64(0), nil
		}
		return b, nil
	case TypeDate:
		t, ok := parseDate(v)
		if !ok {
			return nil, fmt.Errorf("%q is not a recognised date (use YYYY-MM-DD)", raw)
		}
		if dialectName == "sqlite" {
			// Keep the original text form (already validated).
			return v, nil
		}
		return t, nil
	default: // text: keep exactly as written (no trimming)
		return raw, nil
	}
}

type resolvedColumn struct {
	sourceIndex int
	target      string
	typ         string
	transform   string
}

// convertWithTransform applies the column's transform chain (Phase 7)
// then the usual type conversion.
func convertWithTransform(cell sourceCell, col resolvedColumn, dialectName string, emptyAsNull bool) (any, error) {
	if col.transform != "" {
		text, isNull, err := datastudio.ApplyTransform(col.transform, cell.text, cell.isNull)
		if err != nil {
			return nil, err
		}
		cell = sourceCell{text: text, isNull: isNull}
	}
	return convertCell(cell, col.typ, dialectName, emptyAsNull)
}

// resolveMapping turns the request mapping (or the default identity
// mapping) into concrete source indexes. headers are the source names
// (real header row or generated columnN).
func resolveMapping(req model.CSVImportRequest, headers, inferred []string) ([]resolvedColumn, error) {
	indexBySource := map[string]int{}
	for i, h := range headers {
		key := strings.ToLower(strings.TrimSpace(h))
		if _, dup := indexBySource[key]; dup {
			return nil, model.NewError("invalid_csv",
				"Duplicate CSV column name: "+h+" — rename it in the file or map columns explicitly", "", false)
		}
		indexBySource[key] = i
	}
	mapping := req.Mapping
	if len(mapping) == 0 {
		for i, h := range headers {
			typ := TypeText
			if i < len(inferred) {
				typ = inferred[i]
			}
			mapping = append(mapping, model.CSVColumnMapping{Source: h, Target: h, Type: typ})
		}
	}
	var resolved []resolvedColumn
	seenTargets := map[string]bool{}
	for _, m := range mapping {
		target := strings.TrimSpace(m.Target)
		if target == "" {
			continue // explicitly skipped column
		}
		idx, ok := indexBySource[strings.ToLower(strings.TrimSpace(m.Source))]
		if !ok {
			return nil, model.NewError("invalid_csv",
				"CSV column not found: "+m.Source, "available: "+strings.Join(headers, ", "), false)
		}
		if seenTargets[strings.ToLower(target)] {
			return nil, model.NewError("invalid_csv",
				"Two CSV columns map to the same target column: "+target, "", false)
		}
		seenTargets[strings.ToLower(target)] = true
		typ := strings.ToLower(strings.TrimSpace(m.Type))
		if typ == "" && idx < len(inferred) {
			typ = inferred[idx]
		}
		switch typ {
		case TypeInt, TypeFloat, TypeBool, TypeDate, TypeText:
		case "":
			typ = TypeText
		default:
			return nil, model.NewError("invalid_csv",
				"Unknown column type: "+m.Type+" (use int, float, bool, date or text)", "", false)
		}
		if err := datastudio.ValidateTransform(m.Transform); err != nil {
			return nil, model.NewError("invalid_csv",
				"Column "+m.Source+": "+err.Error(), "", false)
		}
		resolved = append(resolved, resolvedColumn{
			sourceIndex: idx, target: target, typ: typ,
			transform: strings.TrimSpace(m.Transform),
		})
	}
	if len(resolved) == 0 {
		return nil, model.NewError("invalid_csv",
			"No columns are mapped for import", "", false)
	}
	return resolved, nil
}

// Import streams req.FilePath into req.Table. See the package comment
// for abort/skip/cancel semantics. The caller (app layer) enforces
// read-only sessions before calling.
func Import(ctx context.Context, db *sql.DB, d drivers.Dialect,
	req model.CSVImportRequest, progress ProgressFunc) (model.CSVImportResult, error) {

	result := model.CSVImportResult{Errors: []model.CSVRowError{}}
	table := strings.TrimSpace(req.Table)
	if table == "" {
		return result, model.NewError("invalid_csv", "Target table name is required", "", false)
	}
	mode := strings.ToLower(strings.TrimSpace(req.ConflictMode))
	if mode == "" {
		mode = "abort"
	}
	if mode != "abort" && mode != "skip" {
		return result, model.NewError("invalid_csv",
			"Unknown conflict mode: "+req.ConflictMode+" (use skip or abort)", "", false)
	}

	// Preview first for headers + inferred types (also validates the
	// file parses). Import re-reads the file for the actual rows, so
	// memory stays flat on huge files.
	preview, err := PreviewWithOptions(req.FilePath, req.Format, req.Sheet)
	if err != nil {
		return result, err
	}
	// Headers depend on the user's HasHeader choice, which may differ
	// from the preview guess: re-derive source names accordingly.
	headers := preview.Headers
	inferred := preview.InferredTypes
	if preview.Format == "json" || preview.Format == "parquet" {
		req.HasHeader = true // keys/schema are the headers; no header row exists
	}
	if req.HasHeader != preview.HasHeader {
		// Recompute from the file head with the chosen interpretation.
		headers, inferred, err = headersFor(req.FilePath, preview.Format, req.Sheet, req.HasHeader)
		if err != nil {
			return result, err
		}
	}
	columns, err := resolveMapping(req, headers, inferred)
	if err != nil {
		return result, err
	}
	dupIndexes, err := duplicateIndexes(req, columns)
	if err != nil {
		return result, err
	}
	seenRows := map[string]bool{}
	var pendingDupKey string

	// Existence checks up front for clear errors (and because MySQL
	// DDL implicit-commits, we never want a surprise CREATE failure
	// mid-transaction).
	tables, err := d.ListTables(ctx, db)
	if err != nil {
		return result, err
	}
	exists := false
	for _, t := range tables {
		if strings.EqualFold(t.Name, table) {
			exists = true
			table = t.Name // canonical case
			break
		}
	}
	if req.CreateTable && exists {
		return result, model.NewError("invalid_csv",
			"Table already exists: "+table+" — choose a new name or import into the existing table", "", false)
	}
	if !req.CreateTable && !exists {
		return result, model.NewError("invalid_csv",
			"Table does not exist: "+table+" — enable create-table or pick an existing table", "", false)
	}
	if !req.CreateTable {
		existing, err := d.ListColumns(ctx, db, table)
		if err != nil {
			return result, err
		}
		known := map[string]bool{}
		for _, c := range existing {
			known[strings.ToLower(c.Name)] = true
		}
		for _, col := range columns {
			if !known[strings.ToLower(col.target)] {
				return result, model.NewError("invalid_csv",
					"Target column does not exist on "+table+": "+col.target, "", false)
			}
		}
	}

	src, _, err := openSource(req.FilePath, preview.Format, req.Sheet, headers)
	if err != nil {
		return result, err
	}
	defer src.close()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	if req.CreateTable {
		defs := make([]string, len(columns))
		for i, col := range columns {
			defs[i] = d.QuoteIdent(col.target) + " " + ddlType(d.Name(), col.typ)
		}
		createSQL := "CREATE TABLE " + d.QuoteIdent(table) +
			" (" + strings.Join(defs, ", ") + ")"
		if _, err := tx.ExecContext(ctx, createSQL); err != nil {
			return result, model.NewError("csv_import_failed",
				"Could not create table "+table, err.Error(), false)
		}
	}

	targets := make([]string, len(columns))
	placeholders := make([]string, len(columns))
	for i, col := range columns {
		targets[i] = d.QuoteIdent(col.target)
		placeholders[i] = d.Placeholder(i + 1)
	}
	insertSQL := "INSERT INTO " + d.QuoteIdent(table) +
		" (" + strings.Join(targets, ", ") + ") VALUES (" +
		strings.Join(placeholders, ", ") + ")"
	stmt, err := tx.PrepareContext(ctx, insertSQL)
	if err != nil {
		return result, err
	}
	defer stmt.Close()

	if req.MaxRows > 0 && preview.TotalRows > req.MaxRows {
		result.Truncated = true
	}
	var recordNo int64 // 1-based file record number (header = 1)
	var processed int64
	for {
		if req.MaxRows > 0 && result.RowsInserted >= req.MaxRows {
			break // cap reached; Truncated already set from the preview count
		}
		if err := ctx.Err(); err != nil {
			return result, err // deferred rollback discards partial work
		}
		record, err := src.next()
		if err == io.EOF {
			break
		}
		recordNo++
		if err != nil {
			rowErr := model.CSVRowError{Row: recordNo, Message: "Parse error: " + err.Error()}
			if mode == "abort" {
				result.Errors = append(result.Errors, rowErr)
				result.RowsInserted = 0
				return result, nil
			}
			result.RowsSkipped++
			result.Errors = appendCapped(result.Errors, rowErr)
			continue
		}
		if preview.Format != "json" && preview.Format != "parquet" && req.HasHeader && recordNo == 1 {
			continue
		}
		if len(record) > len(headers) {
			rowErr := model.CSVRowError{Row: recordNo,
				Message: fmt.Sprintf("row has %d fields, expected %d", len(record), len(headers))}
			if mode == "abort" {
				result.Errors = append(result.Errors, rowErr)
				result.RowsInserted = 0
				return result, nil
			}
			result.RowsSkipped++
			result.Errors = appendCapped(result.Errors, rowErr)
			continue
		}
		for len(record) < len(headers) {
			record = append(record, sourceCell{})
		}

		args := make([]any, len(columns))
		var convErr error
		for i, col := range columns {
			args[i], convErr = convertWithTransform(record[col.sourceIndex], col, d.Name(), req.EmptyAsNull)
			if convErr != nil {
				convErr = fmt.Errorf("column %s: %w", col.target, convErr)
				break
			}
		}
		if convErr != nil {
			rowErr := model.CSVRowError{Row: recordNo, Message: convErr.Error()}
			if mode == "abort" {
				result.Errors = append(result.Errors, rowErr)
				result.RowsInserted = 0
				return result, nil
			}
			result.RowsSkipped++
			result.Errors = appendCapped(result.Errors, rowErr)
			processed++
			reportProgress(progress, processed)
			continue
		}

		pendingDupKey = ""
		if req.RemoveDuplicates {
			keyValues := make([]any, len(dupIndexes))
			for i, idx := range dupIndexes {
				keyValues[i] = args[idx]
			}
			key := datastudio.DedupeKey(keyValues)
			if seenRows[key] {
				result.DuplicatesRemoved++
				processed++
				reportProgress(progress, processed)
				continue
			}
			pendingDupKey = key // marked seen only after a successful insert
		}

		if mode == "skip" {
			if _, err := tx.ExecContext(ctx, "SAVEPOINT dbqb_csv_row"); err != nil {
				return result, err
			}
		}
		_, execErr := stmt.ExecContext(ctx, args...)
		if execErr != nil {
			if ctx.Err() != nil {
				return result, ctx.Err()
			}
			if mode == "abort" {
				result.Errors = append(result.Errors, model.CSVRowError{
					Row: recordNo, Message: friendlyRowError(execErr)})
				result.RowsInserted = 0
				return result, nil // deferred rollback
			}
			if _, err := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT dbqb_csv_row"); err != nil {
				return result, err
			}
			if _, err := tx.ExecContext(ctx, "RELEASE SAVEPOINT dbqb_csv_row"); err != nil {
				return result, err
			}
			result.RowsSkipped++
			result.Errors = appendCapped(result.Errors, model.CSVRowError{
				Row: recordNo, Message: friendlyRowError(execErr)})
		} else {
			if mode == "skip" {
				if _, err := tx.ExecContext(ctx, "RELEASE SAVEPOINT dbqb_csv_row"); err != nil {
					return result, err
				}
			}
			result.RowsInserted++
			if pendingDupKey != "" {
				seenRows[pendingDupKey] = true
				pendingDupKey = ""
			}
		}
		processed++
		reportProgress(progress, processed)
	}

	if err := ctx.Err(); err != nil {
		return result, err
	}
	if err := tx.Commit(); err != nil {
		return result, model.NewError("csv_import_failed",
			"Import could not be committed", err.Error(), true)
	}
	committed = true
	reportProgress(progress, processed)
	return result, nil
}

func reportProgress(progress ProgressFunc, processed int64) {
	if progress != nil && processed%progressEvery == 0 {
		progress(processed)
	}
}

func appendCapped(errors []model.CSVRowError, err model.CSVRowError) []model.CSVRowError {
	if len(errors) < maxErrors {
		return append(errors, err)
	}
	return errors
}

// friendlyRowError turns common constraint failures into plain words,
// keeping the driver detail for the rest.
func friendlyRowError(err error) string {
	msg := err.Error()
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "unique"), strings.Contains(lower, "duplicate"):
		return "duplicate value violates a unique constraint (" + msg + ")"
	case strings.Contains(lower, "not null"), strings.Contains(lower, "cannot be null"):
		return "a required column was empty (" + msg + ")"
	case strings.Contains(lower, "foreign key"):
		return "referenced row does not exist (" + msg + ")"
	default:
		return msg
	}
}

// headersFor re-derives source names + inferred types under a forced
// header interpretation (when the user overrode the preview guess).
func headersFor(path, format, sheet string, hasHeader bool) ([]string, []string, error) {
	src, _, err := openSource(path, format, sheet, nil)
	if err != nil {
		return nil, nil, err
	}
	defer src.close()
	firstCells, err := src.next()
	if err == io.EOF {
		return nil, nil, model.NewError("invalid_import", "The import file is empty", path, false)
	}
	if err != nil {
		return nil, nil, importParseError(format, err)
	}
	first := stringsFromCells(firstCells)
	width := len(first)
	var headers []string
	var sample [][]string
	if hasHeader {
		headers = append([]string{}, first...)
	} else {
		headers = generatedHeaders(width)
		sample = append(sample, first)
	}
	for len(sample) < inferenceLimit {
		cells, err := src.next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, importParseError(format, err)
		}
		record := stringsFromCells(cells)
		if len(record) > width {
			width = len(record)
		}
		sample = append(sample, record)
	}
	for len(headers) < width {
		headers = append(headers, fmt.Sprintf("column%d", len(headers)+1))
	}
	return headers, InferTypes(sample, width), nil
}

// duplicateIndexes resolves req.DuplicateColumns (target names) to
// indexes into the resolved mapping; empty means every mapped column.
func duplicateIndexes(req model.CSVImportRequest, columns []resolvedColumn) ([]int, error) {
	if len(req.DuplicateColumns) == 0 {
		indexes := make([]int, len(columns))
		for i := range columns {
			indexes[i] = i
		}
		return indexes, nil
	}
	var indexes []int
	for _, name := range req.DuplicateColumns {
		found := -1
		for i, col := range columns {
			if strings.EqualFold(col.target, strings.TrimSpace(name)) {
				found = i
				break
			}
		}
		if found < 0 {
			return nil, model.NewError("invalid_csv",
				"Duplicate-key column is not mapped: "+name, "", false)
		}
		indexes = append(indexes, found)
	}
	return indexes, nil
}
