package csvimport

// Parquet import source (Data Studio Phase 7). parquet-go is pure Go
// (already vendored for file-query), so no CGO/heavy dependency is
// added. Leaf columns become import columns; nested paths flatten to
// parent_child names and repeated values become JSON array text —
// both labelled in the preview note, never silent.

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"dbquickbrowser/internal/model"

	"github.com/parquet-go/parquet-go"
)

type parquetImportColumn struct {
	name     string
	kind     parquet.Kind
	typeText string
	repeated bool
}

type parquetSource struct {
	file    *os.File
	reader  *parquet.GenericReader[any]
	columns []parquetImportColumn
	buffer  []parquet.Row
	index   int
	done    bool
}

func parquetImportColumns(schema *parquet.Schema) []parquetImportColumn {
	paths := schema.Columns()
	columns := make([]parquetImportColumn, 0, len(paths))
	used := map[string]int{}
	for _, path := range paths {
		leaf, ok := schema.Lookup(path...)
		if !ok {
			continue
		}
		name := sanitizeParquetName(strings.Join(path, "_"))
		if n := used[strings.ToLower(name)]; n > 0 {
			used[strings.ToLower(name)] = n + 1
			name = fmt.Sprintf("%s_%d", name, n+1)
		} else {
			used[strings.ToLower(name)] = 1
		}
		columns = append(columns, parquetImportColumn{
			name:     name,
			kind:     leaf.Node.Type().Kind(),
			typeText: strings.ToUpper(leaf.Node.Type().String()),
			repeated: leaf.MaxRepetitionLevel > 0,
		})
	}
	return columns
}

func sanitizeParquetName(name string) string {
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

func openParquetSource(path string) (*parquetSource, []string, string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, "", model.NewError("db_not_found",
			"Import file not found — check the path", err.Error(), true)
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, nil, "", err
	}
	pf, err := parquet.OpenFile(file, info.Size())
	if err != nil {
		file.Close()
		return nil, nil, "", model.NewError("invalid_import",
			"The Parquet file could not be read — check it is a valid .parquet file",
			err.Error(), false)
	}
	columns := parquetImportColumns(pf.Schema())
	if len(columns) == 0 {
		file.Close()
		return nil, nil, "", model.NewError("invalid_import",
			"The Parquet file has no columns", path, false)
	}
	headers := make([]string, len(columns))
	nested := false
	for i, col := range columns {
		headers[i] = col.name
		if col.repeated {
			nested = true
		}
	}
	note := "Parquet types map to int/float/bool/date/text by logical type; timestamps import as ISO text."
	if nested {
		note += " Repeated/nested values import as JSON array text."
	}
	src := &parquetSource{
		file: file, reader: parquet.NewGenericReader[any](file), columns: columns,
	}
	return src, headers, note, nil
}

func (s *parquetSource) close() {
	_ = s.reader.Close()
	_ = s.file.Close()
}

func (s *parquetSource) next() ([]sourceCell, error) {
	for s.index >= len(s.buffer) {
		if s.done {
			return nil, io.EOF
		}
		s.buffer = make([]parquet.Row, 512)
		n, err := s.reader.ReadRows(s.buffer)
		s.buffer = s.buffer[:n]
		s.index = 0
		if err == io.EOF {
			s.done = true
			if n == 0 {
				return nil, io.EOF
			}
		} else if err != nil {
			return nil, err
		} else if n == 0 {
			s.done = true
			return nil, io.EOF
		}
	}
	row := s.buffer[s.index]
	s.index++
	return parquetRowCells(s.columns, row), nil
}

func parquetRowCells(columns []parquetImportColumn, row parquet.Row) []sourceCell {
	collected := make([][]sourceCell, len(columns))
	for _, value := range row {
		idx := value.Column()
		if idx < 0 || idx >= len(columns) {
			continue
		}
		collected[idx] = append(collected[idx], parquetCell(columns[idx], value))
	}
	cells := make([]sourceCell, len(columns))
	for i, values := range collected {
		switch {
		case len(values) == 0:
			cells[i] = sourceCell{isNull: true}
		case columns[i].repeated:
			var texts []string
			for _, v := range values {
				if !v.isNull {
					texts = append(texts, v.text)
				}
			}
			if len(texts) == 0 {
				cells[i] = sourceCell{isNull: true}
				continue
			}
			data, err := json.Marshal(texts)
			if err != nil {
				cells[i] = sourceCell{text: fmt.Sprintf("%v", texts)}
			} else {
				cells[i] = sourceCell{text: string(data)}
			}
		default:
			cells[i] = values[0]
		}
	}
	return cells
}

func parquetCell(col parquetImportColumn, v parquet.Value) sourceCell {
	if v.IsNull() {
		return sourceCell{isNull: true}
	}
	switch {
	case strings.Contains(col.typeText, "TIMESTAMP"):
		return sourceCell{text: formatParquetImportTimestamp(col.typeText, v.Int64())}
	case col.typeText == "DATE":
		days := int64(v.Int32())
		return sourceCell{text: time.Unix(days*86400, 0).UTC().Format("2006-01-02")}
	case strings.Contains(col.typeText, "DECIMAL"):
		return sourceCell{text: v.String()}
	}
	switch col.kind {
	case parquet.Boolean:
		return sourceCell{text: strconv.FormatBool(v.Boolean())}
	case parquet.Int32:
		return sourceCell{text: strconv.FormatInt(int64(v.Int32()), 10)}
	case parquet.Int64:
		return sourceCell{text: strconv.FormatInt(v.Int64(), 10)}
	case parquet.Float:
		return sourceCell{text: strconv.FormatFloat(float64(v.Float()), 'g', -1, 64)}
	case parquet.Double:
		return sourceCell{text: strconv.FormatFloat(v.Double(), 'g', -1, 64)}
	case parquet.Int96:
		return sourceCell{text: v.String()}
	default:
		data := v.ByteArray()
		if strings.Contains(col.typeText, "STRING") ||
			strings.Contains(col.typeText, "JSON") ||
			strings.Contains(col.typeText, "ENUM") ||
			strings.Contains(col.typeText, "UUID") {
			return sourceCell{text: string(data)}
		}
		// Raw bytes have no text form; base64 keeps them lossless
		// and visibly encoded in the preview.
		return sourceCell{text: base64.StdEncoding.EncodeToString(data)}
	}
}

func formatParquetImportTimestamp(typeText string, raw int64) string {
	var t time.Time
	switch {
	case strings.Contains(typeText, "NANOS"):
		t = time.Unix(0, raw).UTC()
	case strings.Contains(typeText, "MICROS"):
		t = time.UnixMicro(raw).UTC()
	case strings.Contains(typeText, "MILLIS"):
		t = time.UnixMilli(raw).UTC()
	default:
		return strconv.FormatInt(raw, 10)
	}
	return t.Format("2006-01-02 15:04:05.999999999")
}

// previewParquet streams the file once for headers, sample rows,
// inferred types and the total row count (same shape as CSV/JSON).
func previewParquet(path string) (model.CSVPreview, error) {
	src, headers, note, err := openParquetSource(path)
	if err != nil {
		return model.CSVPreview{}, err
	}
	defer src.close()
	preview := model.CSVPreview{
		Headers: headers, Rows: [][]string{}, HasHeader: true,
		Format: "parquet", SheetNames: []string{}, Note: note,
	}
	var sample [][]string
	for {
		cells, err := src.next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return model.CSVPreview{}, importParseError("parquet", err)
		}
		preview.TotalRows++
		record := stringsFromCells(cells)
		if len(preview.Rows) < previewRows {
			preview.Rows = append(preview.Rows, record)
		}
		if len(sample) < inferenceLimit {
			sample = append(sample, record)
		}
	}
	preview.InferredTypes = InferTypes(sample, len(headers))
	return preview, nil
}
