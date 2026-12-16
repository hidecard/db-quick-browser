package csvimport

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"dbquickbrowser/internal/model"

	"github.com/xuri/excelize/v2"
)

// sourceCell is one imported cell. JSON null is distinct from "".
type sourceCell struct {
	text   string
	isNull bool
}

type rowSource interface {
	next() ([]sourceCell, error) // io.EOF at end
	close()
}

// DetectFormat infers csv|xlsx|json from an explicit format or extension.
func DetectFormat(path, explicit string) (string, error) {
	format := strings.ToLower(strings.TrimSpace(explicit))
	if format == "" {
		switch strings.ToLower(filepath.Ext(path)) {
		case ".xlsx":
			format = "xlsx"
		case ".json", ".ndjson", ".jsonl":
			format = "json"
		case ".parquet":
			format = "parquet"
		default:
			format = "csv"
		}
	}
	switch format {
	case "csv", "tsv":
		return "csv", nil
	case "xlsx", "excel":
		return "xlsx", nil
	case "json", "ndjson", "jsonl":
		return "json", nil
	case "parquet":
		return "parquet", nil
	default:
		return "", model.NewError("invalid_import",
			"Unsupported import format: "+explicit+" (use CSV, XLSX, JSON or Parquet)", "", false)
	}
}

func cellsFromStrings(row []string) []sourceCell {
	out := make([]sourceCell, len(row))
	for i, v := range row {
		out[i] = sourceCell{text: v}
	}
	return out
}

func stringsFromCells(row []sourceCell) []string {
	out := make([]string, len(row))
	for i, c := range row {
		out[i] = c.text
	}
	return out
}

// --- CSV source ---

type csvSource struct {
	file   *os.File
	reader *csv.Reader
	first  bool
}

func openCSVSource(path string) (*csvSource, error) {
	file, reader, err := openCSV(path)
	if err != nil {
		return nil, err
	}
	return &csvSource{file: file, reader: reader, first: true}, nil
}

func (s *csvSource) next() ([]sourceCell, error) {
	// readRecord needs the concrete csv.Reader; openCSV returns it.
	record, err := readRecord(s.reader, s.first)
	s.first = false
	if err != nil {
		return nil, err
	}
	return cellsFromStrings(record), nil
}
func (s *csvSource) close() { s.file.Close() }

// --- XLSX source ---

type xlsxSource struct {
	file *excelize.File
	rows *excelize.Rows
}

func openXLSXSource(path, sheet string) (*xlsxSource, []string, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, nil, model.NewError("xlsx_unreadable",
			"Could not open the Excel file — check it is a valid .xlsx workbook", err.Error(), true)
	}
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		f.Close()
		return nil, nil, model.NewError("invalid_import", "The Excel workbook has no sheets", path, false)
	}
	if strings.TrimSpace(sheet) == "" {
		sheet = sheets[0]
	}
	found := false
	for _, name := range sheets {
		if name == sheet {
			found = true
		}
	}
	if !found {
		f.Close()
		return nil, sheets, model.NewError("invalid_import",
			"Excel sheet not found: "+sheet, "available: "+strings.Join(sheets, ", "), false)
	}
	rows, err := f.Rows(sheet)
	if err != nil {
		f.Close()
		return nil, sheets, model.NewError("xlsx_unreadable",
			"Could not read Excel sheet "+sheet, err.Error(), true)
	}
	return &xlsxSource{file: f, rows: rows}, sheets, nil
}

func (s *xlsxSource) next() ([]sourceCell, error) {
	for s.rows.Next() {
		cols, err := s.rows.Columns()
		if err != nil {
			return nil, err
		}
		empty := true
		for _, c := range cols {
			if strings.TrimSpace(c) != "" {
				empty = false
				break
			}
		}
		if empty {
			continue
		}
		return cellsFromStrings(cols), nil
	}
	if err := s.rows.Error(); err != nil {
		return nil, err
	}
	return nil, io.EOF
}
func (s *xlsxSource) close() {
	_ = s.rows.Close()
	_ = s.file.Close()
}

// --- JSON source (array of objects, NDJSON, or one object) ---

type jsonObject struct {
	keys   []string
	values map[string]sourceCell
}

type jsonSource struct {
	file    *os.File
	dec     *json.Decoder
	array   bool
	started bool
	done    bool
	headers []string // when set, rows align to these keys
}

func openJSONSource(path string, headers []string) (*jsonSource, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, model.NewError("json_unreadable",
			"Could not open the JSON file — check the path", err.Error(), true)
	}
	reader := bufio.NewReader(file)
	// Skip BOM/whitespace to decide array vs NDJSON/object.
	for {
		b, err := reader.Peek(1)
		if err != nil {
			file.Close()
			return nil, model.NewError("invalid_import", "The JSON file is empty", path, false)
		}
		if b[0] == 0xEF { // BOM start; consume 3 bytes best-effort
			_, _ = reader.Discard(3)
			continue
		}
		if b[0] == ' ' || b[0] == '\t' || b[0] == '\r' || b[0] == '\n' {
			_, _ = reader.ReadByte()
			continue
		}
		break
	}
	peek, _ := reader.Peek(1)
	dec := json.NewDecoder(reader)
	dec.UseNumber()
	return &jsonSource{
		file: file, dec: dec, array: len(peek) > 0 && peek[0] == '[',
		headers: headers,
	}, nil
}

func jsonValueCell(raw json.RawMessage) sourceCell {
	trimmed := bytes.TrimSpace(raw)
	if string(trimmed) == "null" {
		return sourceCell{isNull: true}
	}
	if len(trimmed) > 0 && trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err == nil {
			return sourceCell{text: s}
		}
	}
	if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
		var compact bytes.Buffer
		if err := json.Compact(&compact, trimmed); err == nil {
			return sourceCell{text: compact.String()}
		}
	}
	// Numbers and booleans keep their JSON spelling.
	return sourceCell{text: string(trimmed)}
}

func (s *jsonSource) nextObject() (jsonObject, error) {
	if s.done {
		return jsonObject{}, io.EOF
	}
	if s.array && !s.started {
		s.started = true
		tok, err := s.dec.Token()
		if err != nil {
			return jsonObject{}, err
		}
		if delim, ok := tok.(json.Delim); !ok || delim != '[' {
			return jsonObject{}, fmt.Errorf("expected JSON array")
		}
	}
	if s.array && !s.dec.More() {
		s.done = true
		_, _ = s.dec.Token() // closing ]
		return jsonObject{}, io.EOF
	}
	tok, err := s.dec.Token()
	if err == io.EOF {
		s.done = true
		return jsonObject{}, io.EOF
	}
	if err != nil {
		return jsonObject{}, err
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return jsonObject{}, fmt.Errorf("JSON import needs an array of objects (each row must be an object)")
	}
	obj := jsonObject{values: map[string]sourceCell{}}
	for s.dec.More() {
		keyTok, err := s.dec.Token()
		if err != nil {
			return jsonObject{}, err
		}
		key, _ := keyTok.(string)
		var raw json.RawMessage
		if err := s.dec.Decode(&raw); err != nil {
			return jsonObject{}, err
		}
		if _, exists := obj.values[key]; !exists {
			obj.keys = append(obj.keys, key)
		}
		obj.values[key] = jsonValueCell(raw)
	}
	if _, err := s.dec.Token(); err != nil { // closing }
		return jsonObject{}, err
	}
	return obj, nil
}

func (s *jsonSource) next() ([]sourceCell, error) {
	obj, err := s.nextObject()
	if err != nil {
		return nil, err
	}
	headers := s.headers
	if headers == nil {
		headers = obj.keys
	}
	row := make([]sourceCell, len(headers))
	for i, h := range headers {
		if v, ok := obj.values[h]; ok {
			row[i] = v
		} else {
			row[i] = sourceCell{isNull: true}
		}
	}
	return row, nil
}
func (s *jsonSource) close() { s.file.Close() }

func openSource(path, format, sheet string, jsonHeaders []string) (rowSource, []string, error) {
	switch format {
	case "xlsx":
		src, sheets, err := openXLSXSource(path, sheet)
		return src, sheets, err
	case "json":
		src, err := openJSONSource(path, jsonHeaders)
		return src, nil, err
	case "parquet":
		src, _, _, err := openParquetSource(path)
		return src, nil, err
	default:
		src, err := openCSVSource(path)
		return src, nil, err
	}
}
