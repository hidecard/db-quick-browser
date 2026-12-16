// Package export streams query/table rows to CSV, JSON, NDJSON, XLSX or SQL INSERT
// files without loading the result into memory: callers feed raw driver
// values row by row (WriteRow) and Close flushes the trailer. The same
// literal escaping backs the SQL format and the backup dump
// (internal/backup), so a value is escaped identically everywhere.
//
// Value rendering, by format:
//   - CSV: header row, then text forms; NULL is empty. Text cells
//     starting with =, +, -, @, tab or CR are prefixed with a single
//     quote (spreadsheet formula-injection guard); genuinely numeric
//     cells are not. Blobs render as 0x-hex.
//   - JSON: one streamed array of objects with typed values (numbers
//     stay numbers, DECIMAL stays an exact JSON number, JSON columns
//     embed raw, blobs are base64 strings, timestamps RFC3339 strings,
//     NaN/Inf become null). Duplicate column names get _2, _3 suffixes.
//   - SQL: INSERT batches of 100 rows with dialect quoting and literal
//     escaping (blob hex X'..', PostgreSQL '\x..'::bytea).
package export

import (
	"bufio"
	"database/sql/driver"
	"encoding/base64"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/xuri/excelize/v2"
)

// InsertBatchSize is the number of rows per INSERT statement in the
// SQL format (and in backup dumps).
const InsertBatchSize = 100

// Stream is one in-progress export file. Not safe for concurrent use.
type Stream struct {
	format   string
	dialect  drivers.Dialect
	table    string
	columns  []model.ColumnInfo
	keys     []string // JSON object keys (deduplicated column names)
	jsonKeys [][]byte // keys pre-marshaled for the JSON/NDJSON writers
	record   []string // reusable CSV record buffer
	values   []any    // reusable XLSX row buffer
	literals []string // reusable SQL literal buffer

	counting *countingWriter
	buf      *bufio.Writer
	csvw     *csv.Writer
	xlsx     *excelize.File
	xlsxSW   *excelize.StreamWriter
	xlsxDate int
	xlsxHead int
	parquet  *parquetExport

	rows    int64
	started bool     // header / opening bracket written
	batch   []string // pending SQL VALUES tuples
	closed  bool
}

type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// New starts an export stream over w. format is csv|json|ndjson|sql|xlsx; table is
// the INSERT target for the sql format (ignored otherwise). columns
// carries names and, when known, declared types for value rendering.
func New(w io.Writer, format string, d drivers.Dialect, table string, columns []model.ColumnInfo) (*Stream, error) {
	format = strings.ToLower(strings.TrimSpace(format))
	switch format {
	case "csv", "json", "ndjson", "sql", "xlsx", "parquet":
	default:
		return nil, model.NewError("invalid_export",
			"Unknown export format: "+format, "expected csv, json, ndjson, sql, xlsx or parquet", false)
	}
	if len(columns) == 0 {
		return nil, model.NewError("invalid_export",
			"Export has no columns", "", false)
	}
	if format == "sql" && strings.TrimSpace(table) == "" {
		table = "query_result"
	}
	cw := &countingWriter{w: w}
	s := &Stream{
		format: format, dialect: d, table: table, columns: columns,
		counting: cw, buf: bufio.NewWriterSize(cw, 64*1024),
	}
	s.keys = dedupeKeys(columns)
	s.jsonKeys = make([][]byte, len(s.keys))
	for i, k := range s.keys {
		s.jsonKeys[i], _ = json.Marshal(k)
	}
	s.record = make([]string, len(columns))
	s.values = make([]any, len(columns))
	s.literals = make([]string, len(columns))
	if format == "csv" {
		s.csvw = csv.NewWriter(s.buf)
	}
	if format == "xlsx" {
		if err := s.initXLSX(); err != nil {
			return nil, err
		}
	}
	if format == "parquet" {
		if err := s.initParquet(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func dedupeKeys(columns []model.ColumnInfo) []string {
	seen := map[string]int{}
	keys := make([]string, len(columns))
	for i, c := range columns {
		seen[c.Name]++
		if seen[c.Name] == 1 {
			keys[i] = c.Name
		} else {
			keys[i] = fmt.Sprintf("%s_%d", c.Name, seen[c.Name])
		}
	}
	return keys
}

// Rows returns the number of data rows written so far.
func (s *Stream) Rows() int64 { return s.rows }

// Bytes returns bytes flushed to the underlying writer so far (the
// buffered tail is included after Flush/Close).
func (s *Stream) Bytes() int64 { return s.counting.n + int64(s.buf.Buffered()) }

// Flush pushes buffered bytes to the underlying writer (progress
// reporting uses it so Bytes tracks the file).
func (s *Stream) Flush() error {
	if s.format == "parquet" && s.parquet != nil && !s.closed {
		if err := s.parquet.writer.Flush(); err != nil {
			return err
		}
	}
	if s.csvw != nil {
		s.csvw.Flush()
		if err := s.csvw.Error(); err != nil {
			return err
		}
	}
	return s.buf.Flush()
}

func (s *Stream) writeHeader() error {
	if s.started {
		return nil
	}
	s.started = true
	switch s.format {
	case "csv":
		names := make([]string, len(s.columns))
		for i, c := range s.columns {
			names[i] = c.Name
		}
		return s.csvw.Write(names)
	case "json":
		_, err := s.buf.WriteString("[\n")
		return err
	case "xlsx":
		values := make([]any, len(s.columns))
		for i, c := range s.columns {
			values[i] = excelize.Cell{StyleID: s.xlsxHead, Value: c.Name}
		}
		return s.xlsxSW.SetRow("A1", values)
	}
	return nil
}

func (s *Stream) initXLSX() error {
	f := excelize.NewFile()
	sheet := "Data"
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return err
	}
	// Freeze the header row.
	if err := f.SetPanes(sheet, &excelize.Panes{
		Freeze: true, Split: false, XSplit: 0, YSplit: 1,
		TopLeftCell: "A2", ActivePane: "bottomLeft",
		Selection: []excelize.Selection{{SQRef: "A2", ActiveCell: "A2", Pane: "bottomLeft"}},
	}); err != nil {
		return err
	}
	head, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	if err != nil {
		return err
	}
	date, err := f.NewStyle(&excelize.Style{NumFmt: 22}) // m/d/yy h:mm
	if err != nil {
		return err
	}
	sw, err := f.NewStreamWriter(sheet)
	if err != nil {
		return err
	}
	s.xlsx, s.xlsxSW, s.xlsxHead, s.xlsxDate = f, sw, head, date
	return nil
}

func (s *Stream) xlsxValue(col model.ColumnInfo, v any) any {
	v = unwrap(v)
	switch val := v.(type) {
	case nil:
		return nil
	case bool, int64, int32:
		return val
	case float64:
		if math.IsNaN(val) || math.IsInf(val, 0) {
			return nil
		}
		return val
	case float32:
		f := float64(val)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil
		}
		return f
	case time.Time:
		return excelize.Cell{StyleID: s.xlsxDate, Value: val}
	case string:
		if isDecimalType(col) && decimalText(strings.TrimSpace(val)) {
			if f, err := strconv.ParseFloat(strings.TrimSpace(val), 64); err == nil {
				return f
			}
		}
		if declaredHas(col, "INT", "FLOAT", "DOUBLE", "REAL") && decimalText(strings.TrimSpace(val)) {
			if f, err := strconv.ParseFloat(strings.TrimSpace(val), 64); err == nil {
				return f
			}
		}
		return escapeFormula(val)
	case []byte:
		if bytesAsText(col, val) {
			return s.xlsxValue(col, string(val))
		}
		return "0x" + hex.EncodeToString(val)
	default:
		return escapeFormula(textForm(col, val))
	}
}

// WriteRow streams one row of raw driver values aligned with the
// columns given to New. Short rows are NULL-padded; extra values are
// ignored.
func (s *Stream) WriteRow(raw []any) error {
	if s.closed {
		return model.NewError("invalid_export", "Export stream is closed", "", false)
	}
	if err := s.writeHeader(); err != nil {
		return err
	}
	switch s.format {
	case "parquet":
		if err := s.writeParquetRow(raw); err != nil {
			return err
		}
	case "csv":
		for i, col := range s.columns {
			s.record[i] = csvCell(s.dialect, col, valueAt(raw, i))
		}
		if err := s.csvw.Write(s.record); err != nil {
			return err
		}
	case "json", "ndjson":
		if s.format == "json" && s.rows > 0 {
			if _, err := s.buf.WriteString(",\n"); err != nil {
				return err
			}
		}
		if err := s.writeJSONObject(raw); err != nil {
			return err
		}
		if s.format == "ndjson" {
			if _, err := s.buf.WriteString("\n"); err != nil {
				return err
			}
		}
	case "xlsx":
		for i, col := range s.columns {
			s.values[i] = s.xlsxValue(col, valueAt(raw, i))
		}
		cellRef := "A" + strconv.FormatInt(s.rows+2, 10)
		if err := s.xlsxSW.SetRow(cellRef, s.values); err != nil {
			return err
		}
	case "sql":
		for i, col := range s.columns {
			s.literals[i] = Literal(s.dialect, col, valueAt(raw, i))
		}
		s.batch = append(s.batch, "("+strings.Join(s.literals, ", ")+")")
		// Oracle (pre-23ai) has no multi-row VALUES: one row
		// per INSERT there.
		batchSize := InsertBatchSize
		if s.dialect.Name() == "oracle" {
			batchSize = 1
		}
		if len(s.batch) >= batchSize {
			if err := s.flushBatch(); err != nil {
				return err
			}
		}
	}
	s.rows++
	return nil
}

func valueAt(raw []any, i int) any {
	if i < len(raw) {
		return raw[i]
	}
	return nil
}

func (s *Stream) writeJSONObject(raw []any) error {
	if _, err := s.buf.WriteString("{"); err != nil {
		return err
	}
	for i, col := range s.columns {
		if i > 0 {
			if _, err := s.buf.WriteString(", "); err != nil {
				return err
			}
		}
		if _, err := s.buf.Write(s.jsonKeys[i]); err != nil {
			return err
		}
		if _, err := s.buf.WriteString(": "); err != nil {
			return err
		}
		if _, err := s.buf.Write(jsonValue(col, valueAt(raw, i))); err != nil {
			return err
		}
	}
	_, err := s.buf.WriteString("}")
	return err
}

func (s *Stream) flushBatch() error {
	if len(s.batch) == 0 {
		return nil
	}
	cols := make([]string, len(s.columns))
	for i, c := range s.columns {
		cols[i] = s.dialect.QuoteIdent(c.Name)
	}
	stmt := "INSERT INTO " + s.dialect.QuoteIdent(s.table) +
		" (" + strings.Join(cols, ", ") + ") VALUES\n" +
		strings.Join(s.batch, ",\n") + ";\n"
	s.batch = s.batch[:0]
	_, err := s.buf.WriteString(stmt)
	return err
}

// Close writes the trailer (JSON closing bracket, final INSERT batch,
// CSV header for an empty result) and flushes. The underlying writer
// is not closed.
func (s *Stream) Close() error {
	if s.closed {
		return nil
	}
	s.closed = true
	if err := s.writeHeader(); err != nil {
		return err
	}
	switch s.format {
	case "json":
		if s.rows > 0 {
			if _, err := s.buf.WriteString("\n"); err != nil {
				return err
			}
		}
		if _, err := s.buf.WriteString("]\n"); err != nil {
			return err
		}
	case "sql":
		if err := s.flushBatch(); err != nil {
			return err
		}
	case "parquet":
		if err := s.parquet.writer.Close(); err != nil {
			return err
		}
	case "xlsx":
		if err := s.xlsxSW.Flush(); err != nil {
			return err
		}
		if err := s.xlsx.Write(s.buf); err != nil {
			return err
		}
		_ = s.xlsx.Close()
	}
	return s.Flush()
}

// --- Value rendering ---

// unwrap normalises driver values: pgtype numeric/uuid and other
// driver.Valuer values become plain Go values.
func unwrap(v any) any {
	switch val := v.(type) {
	case pgtype.Numeric:
		if !val.Valid {
			return nil
		}
		if unwrapped, err := val.Value(); err == nil {
			return unwrapped // string form, exact
		}
		return nil
	case pgtype.UUID:
		if !val.Valid {
			return nil
		}
		return formatUUID(val.Bytes)
	}
	if valuer, ok := v.(driver.Valuer); ok {
		if unwrapped, err := valuer.Value(); err == nil {
			if _, still := unwrapped.(driver.Valuer); !still {
				return unwrapped
			}
		} else {
			return nil
		}
	}
	return v
}

func formatUUID(b [16]byte) string {
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func declaredHas(col model.ColumnInfo, subs ...string) bool {
	t := strings.ToUpper(col.Type)
	for _, sub := range subs {
		if strings.Contains(t, sub) {
			return true
		}
	}
	return false
}

func isBlobType(col model.ColumnInfo) bool {
	if declaredHas(col, "BINARY_DOUBLE", "BINARY_FLOAT") {
		return false
	}
	return declaredHas(col, "BLOB", "BYTEA", "BINARY", "RAW")
}

func isDecimalType(col model.ColumnInfo) bool {
	return declaredHas(col, "DECIMAL", "NUMERIC") ||
		strings.HasPrefix(strings.ToUpper(strings.TrimSpace(col.Type)), "NUMBER")
}

func isJSONType(col model.ColumnInfo) bool {
	return declaredHas(col, "JSON")
}

func isTextType(col model.ColumnInfo) bool {
	t := strings.ToUpper(strings.TrimSpace(col.Type))
	return t == "" || strings.Contains(t, "CHAR") || strings.Contains(t, "TEXT") ||
		strings.Contains(t, "CLOB") || strings.Contains(t, "JSON") ||
		strings.Contains(t, "CITEXT") || strings.Contains(t, "UUID") ||
		strings.Contains(t, "ENUM") || strings.HasPrefix(t, "SET(") ||
		strings.Contains(t, "DATE") || strings.Contains(t, "TIME")
}

// bytesAsText decides whether a []byte value is text (MySQL delivers
// text/decimal/json as []byte) or a blob. Declared type wins; with no
// declared type (query export) valid UTF-8 is treated as text.
func bytesAsText(col model.ColumnInfo, b []byte) bool {
	if isBlobType(col) {
		return false
	}
	if col.Type != "" {
		return isTextType(col) || isDecimalType(col) || declaredHas(col, "BIT")
	}
	return utf8.Valid(b)
}

// textForm renders a value as plain text (CSV cells, JSON strings).
func textForm(col model.ColumnInfo, v any) string {
	v = unwrap(v)
	switch val := v.(type) {
	case nil:
		return ""
	case string:
		return val
	case []byte:
		if bytesAsText(col, val) {
			if declaredHas(col, "BIT") && !isTextType(col) {
				var n uint64
				for _, b := range val {
					n = n<<8 | uint64(b)
				}
				return strconv.FormatUint(n, 10)
			}
			return string(val)
		}
		return "0x" + hex.EncodeToString(val)
	case bool:
		return strconv.FormatBool(val)
	case int64:
		return strconv.FormatInt(val, 10)
	case int32:
		return strconv.FormatInt(int64(val), 10)
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(val), 'f', -1, 32)
	case time.Time:
		return val.Format(time.RFC3339Nano)
	case [16]byte:
		return formatUUID(val)
	default:
		return fmt.Sprintf("%v", val)
	}
}

// csvCell renders one CSV cell, applying the formula-injection guard to
// text values: a leading =, +, -, @, tab or CR gets a single-quote
// prefix so spreadsheet apps treat the cell as text, not a formula.
// Numeric/bool typed values are exempt (a real -5 is just a number).
func csvCell(d drivers.Dialect, col model.ColumnInfo, v any) string {
	unwrapped := unwrap(v)
	text := textForm(col, unwrapped)
	switch val := unwrapped.(type) {
	case string:
		// A DECIMAL column's exact text form is a number, not a
		// formula, even when negative.
		if isDecimalType(col) && decimalText(strings.TrimSpace(val)) {
			return text
		}
		return escapeFormula(text)
	case []byte:
		if bytesAsText(col, unwrapped.([]byte)) && !isDecimalType(col) {
			return escapeFormula(text)
		}
	}
	return text
}

func escapeFormula(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	}
	return s
}

var decimalText = func(s string) bool {
	// Exact-decimal text that is safe to embed as a JSON number.
	if s == "" {
		return false
	}
	_, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c == '.' || c == '-' || c == '+' || c == 'e' || c == 'E') {
			return false
		}
	}
	return true
}

// jsonValue renders one typed JSON value.
func jsonValue(col model.ColumnInfo, v any) []byte {
	v = unwrap(v)
	switch val := v.(type) {
	case nil:
		return []byte("null")
	case bool:
		if val {
			return []byte("true")
		}
		return []byte("false")
	case int64:
		return []byte(strconv.FormatInt(val, 10))
	case int32:
		return []byte(strconv.FormatInt(int64(val), 10))
	case float64:
		if math.IsNaN(val) || math.IsInf(val, 0) {
			return []byte("null")
		}
		return []byte(strconv.FormatFloat(val, 'f', -1, 64))
	case float32:
		f := float64(val)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return []byte("null")
		}
		return []byte(strconv.FormatFloat(f, 'f', -1, 32))
	case string:
		if isDecimalType(col) && decimalText(strings.TrimSpace(val)) {
			return []byte(strings.TrimSpace(val))
		}
		if isJSONType(col) && json.Valid([]byte(val)) {
			return []byte(val)
		}
		encoded, _ := json.Marshal(val)
		return encoded
	case []byte:
		if bytesAsText(col, val) {
			return jsonValue(col, string(val))
		}
		encoded, _ := json.Marshal(base64.StdEncoding.EncodeToString(val))
		return encoded
	case time.Time:
		encoded, _ := json.Marshal(val.Format(time.RFC3339Nano))
		return encoded
	case [16]byte:
		encoded, _ := json.Marshal(formatUUID(val))
		return encoded
	default:
		encoded, _ := json.Marshal(textForm(col, val))
		return encoded
	}
}

// TextValue renders one raw driver value in its plain text form
// (NULL is ""). Exporter plugins (internal/plugin) use it as the
// unescaped value their per-format escaping then processes.
func TextValue(col model.ColumnInfo, v any) string { return textForm(col, v) }

// JSONValue renders one raw driver value as a typed JSON value
// (numbers stay numbers, NULL is null). Exporter plugins expose it
// as {{valueJson}}.
func JSONValue(col model.ColumnInfo, v any) []byte { return jsonValue(col, v) }

// Literal escapes one raw driver value as a SQL literal for the
// dialect: NULL, unquoted numbers, TRUE/FALSE on PostgreSQL (1/0
// elsewhere), blob hex (X'..' on SQLite/MySQL, '\x..'::bytea on
// PostgreSQL), and single-quoted strings (quotes doubled; backslashes
// doubled on MySQL, where they are escape characters). Shared by the
// SQL export format and backup dumps.
func Literal(d drivers.Dialect, col model.ColumnInfo, v any) string {
	v = unwrap(v)
	switch val := v.(type) {
	case nil:
		return "NULL"
	case bool:
		if d.Name() == "postgres" {
			if val {
				return "TRUE"
			}
			return "FALSE"
		}
		if val {
			return "1"
		}
		return "0"
	case int64:
		return strconv.FormatInt(val, 10)
	case int32:
		return strconv.FormatInt(int64(val), 10)
	case float64:
		if math.IsNaN(val) || math.IsInf(val, 0) {
			// No portable literal; NULL keeps the dump loadable.
			return "NULL"
		}
		return strconv.FormatFloat(val, 'f', -1, 64)
	case float32:
		f := float64(val)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return "NULL"
		}
		return strconv.FormatFloat(f, 'f', -1, 32)
	case time.Time:
		if d.Name() == "oracle" {
			return "TIMESTAMP '" + val.Format("2006-01-02 15:04:05.999999999") + "'"
		}
		return stringLiteral(d, val.Format(time.RFC3339Nano))
	case [16]byte:
		return stringLiteral(d, formatUUID(val))
	case []byte:
		if bytesAsText(col, val) {
			return Literal(d, col, string(val))
		}
		return bytesLiteral(d, val)
	case string:
		trimmed := strings.TrimSpace(val)
		if (isDecimalType(col) || declaredHas(col, "INT", "FLOAT", "DOUBLE", "REAL")) &&
			decimalText(trimmed) {
			return trimmed
		}
		if declaredHas(col, "BOOL") {
			if val == "t" || strings.EqualFold(val, "true") {
				return Literal(d, col, true)
			}
			if val == "f" || strings.EqualFold(val, "false") {
				return Literal(d, col, false)
			}
		}
		if isBlobType(col) {
			// A blob that arrived as text (e.g. hex from some paths):
			// keep the bytes, escaped as a blob literal.
			return bytesLiteral(d, []byte(val))
		}
		return stringLiteral(d, val)
	default:
		return stringLiteral(d, fmt.Sprintf("%v", val))
	}
}

func bytesLiteral(d drivers.Dialect, b []byte) string {
	encoded := hex.EncodeToString(b)
	if d.Name() == "oracle" {
		return "HEXTORAW('" + encoded + "')"
	}
	if d.Name() == "postgres" {
		return `'\x` + encoded + `'::bytea`
	}
	return "X'" + encoded + "'"
}

func stringLiteral(d drivers.Dialect, s string) string {
	if d.Name() == "mysql" {
		s = strings.ReplaceAll(s, `\`, `\\`)
	}
	return "'" + strings.ReplaceAll(s, `'`, `''`) + "'"
}
