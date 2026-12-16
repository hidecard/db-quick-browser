package export

// Parquet export (Data Studio Phase 7) via the pure-Go parquet-go
// already vendored for file-query — no CGO, no new dependency.
// The schema is built from declared column types: integer columns
// become INT64, float/real/double become DOUBLE, boolean BOOLEAN,
// everything else (text, dates, DECIMAL, JSON, UUID, blobs) becomes
// STRING so exact decimal text and ISO dates survive losslessly.
// A value that cannot fit its declared type fails the export (the
// app removes the partial file) instead of being silently nulled.

import (
	"encoding/base64"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"

	"dbquickbrowser/internal/model"

	"github.com/parquet-go/parquet-go"
)

type parquetKind int

const (
	parquetString parquetKind = iota
	parquetInt
	parquetDouble
	parquetBool
)

type parquetExport struct {
	writer *parquet.GenericWriter[any]
	rowTyp reflect.Type
	kinds  []parquetKind
}

func parquetKindFor(col model.ColumnInfo) parquetKind {
	t := strings.ToUpper(col.Type)
	switch {
	case strings.Contains(t, "BOOL"):
		return parquetBool
	case strings.Contains(t, "INT") && !strings.Contains(t, "POINT"):
		return parquetInt
	case strings.Contains(t, "FLOAT"), strings.Contains(t, "DOUBLE"),
		strings.Contains(t, "REAL"):
		return parquetDouble
	default:
		return parquetString
	}
}

func (s *Stream) initParquet() error {
	fields := make([]reflect.StructField, len(s.columns))
	kinds := make([]parquetKind, len(s.columns))
	for i, col := range s.columns {
		kinds[i] = parquetKindFor(col)
		var fieldType reflect.Type
		switch kinds[i] {
		case parquetInt:
			fieldType = reflect.TypeOf((*int64)(nil))
		case parquetDouble:
			fieldType = reflect.TypeOf((*float64)(nil))
		case parquetBool:
			fieldType = reflect.TypeOf((*bool)(nil))
		default:
			fieldType = reflect.TypeOf((*string)(nil))
		}
		// Deduped key keeps duplicate column names addressable;
		// struct field order preserves the table's column order.
		fields[i] = reflect.StructField{
			Name: fmt.Sprintf("F%d", i),
			Type: fieldType,
			Tag:  reflect.StructTag(fmt.Sprintf(`parquet:%q`, s.keys[i])),
		}
	}
	rowTyp := reflect.StructOf(fields)
	schema := parquet.SchemaOf(reflect.New(rowTyp).Elem().Interface())
	s.parquet = &parquetExport{
		writer: parquet.NewGenericWriter[any](s.buf, schema),
		rowTyp: rowTyp,
		kinds:  kinds,
	}
	return nil
}

func (s *Stream) writeParquetRow(raw []any) error {
	row := reflect.New(s.parquet.rowTyp).Elem()
	for i, col := range s.columns {
		v := unwrap(valueAt(raw, i))
		if v == nil {
			continue // nil pointer = NULL
		}
		field := row.Field(i)
		switch s.parquet.kinds[i] {
		case parquetInt:
			n, err := parquetIntValue(col, v)
			if err != nil {
				return err
			}
			field.Set(reflect.ValueOf(&n))
		case parquetDouble:
			f, err := parquetDoubleValue(col, v)
			if err != nil {
				return err
			}
			field.Set(reflect.ValueOf(&f))
		case parquetBool:
			b, err := parquetBoolValue(col, v)
			if err != nil {
				return err
			}
			field.Set(reflect.ValueOf(&b))
		default:
			text := parquetStringValue(col, v)
			field.Set(reflect.ValueOf(&text))
		}
	}
	_, err := s.parquet.writer.Write([]any{row.Interface()})
	return err
}

func parquetIntValue(col model.ColumnInfo, v any) (int64, error) {
	switch val := v.(type) {
	case int64:
		return val, nil
	case int32:
		return int64(val), nil
	case int:
		return int64(val), nil
	case float64:
		if val == math.Trunc(val) {
			return int64(val), nil
		}
	case string:
		if n, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64); err == nil {
			return n, nil
		}
	case []byte:
		if n, err := strconv.ParseInt(strings.TrimSpace(string(val)), 10, 64); err == nil {
			return n, nil
		}
	case bool:
		if val {
			return 1, nil
		}
		return 0, nil
	}
	return 0, model.NewError("invalid_export",
		fmt.Sprintf("Parquet export: value %v in column %s does not fit its declared integer type %s",
			v, col.Name, col.Type), "", false)
}

func parquetDoubleValue(col model.ColumnInfo, v any) (float64, error) {
	switch val := v.(type) {
	case float64:
		return val, nil
	case float32:
		return float64(val), nil
	case int64:
		return float64(val), nil
	case int32:
		return float64(val), nil
	case int:
		return float64(val), nil
	case string:
		if f, err := strconv.ParseFloat(strings.TrimSpace(val), 64); err == nil {
			return f, nil
		}
	case []byte:
		if f, err := strconv.ParseFloat(strings.TrimSpace(string(val)), 64); err == nil {
			return f, nil
		}
	}
	return 0, model.NewError("invalid_export",
		fmt.Sprintf("Parquet export: value %v in column %s does not fit its declared numeric type %s",
			v, col.Name, col.Type), "", false)
}

func parquetBoolValue(col model.ColumnInfo, v any) (bool, error) {
	switch val := v.(type) {
	case bool:
		return val, nil
	case int64:
		return val != 0, nil
	case string:
		switch strings.ToLower(strings.TrimSpace(val)) {
		case "true", "1", "yes":
			return true, nil
		case "false", "0", "no":
			return false, nil
		}
	case []byte:
		return parquetBoolValue(col, string(val))
	}
	return false, model.NewError("invalid_export",
		fmt.Sprintf("Parquet export: value %v in column %s does not fit its declared boolean type %s",
			v, col.Name, col.Type), "", false)
}

func parquetStringValue(col model.ColumnInfo, v any) string {
	switch val := v.(type) {
	case string:
		return val
	case []byte:
		if bytesAsText(col, val) {
			return string(val)
		}
		return base64.StdEncoding.EncodeToString(val)
	case time.Time:
		return val.Format(time.RFC3339Nano)
	default:
		return textForm(col, val)
	}
}
