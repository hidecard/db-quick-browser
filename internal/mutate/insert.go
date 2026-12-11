package mutate

import (
	"database/sql/driver"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

// InsertSQL renders a copyable INSERT statement for one row given as
// column values (row-duplicate / copy-as-INSERT). Unlike Plan this is a
// literal statement for the clipboard, so values are escaped as SQL
// literals per dialect instead of bound. Columns are whitelisted against
// detail; at least one column is required.
func InsertSQL(d drivers.Dialect, detail model.TableDetail, values []model.KeyValue) (string, error) {
	if len(values) == 0 {
		return "", model.NewError("invalid_changeset",
			"An inserted row must set at least one column", "", false)
	}
	byName := map[string]model.ColumnInfo{}
	for _, c := range detail.Columns {
		byName[c.Name] = c
	}
	seen := map[string]bool{}
	var cols, literals []string
	for _, kv := range values {
		col, ok := byName[kv.Column]
		if !ok {
			return "", model.NewError("unknown_column",
				"Unknown column: "+kv.Column, "table: "+detail.Table.Name, false)
		}
		if seen[kv.Column] {
			return "", model.NewError("invalid_changeset",
				"Duplicate column in inserted row: "+kv.Column, "", false)
		}
		seen[kv.Column] = true
		lit, err := Literal(d, col, kv.Value)
		if err != nil {
			return "", err
		}
		cols = append(cols, d.QuoteIdent(kv.Column))
		literals = append(literals, lit)
	}
	return fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s);",
		d.QuoteIdent(detail.Table.Name),
		strings.Join(cols, ", "), strings.Join(literals, ", ")), nil
}

// InsertSQLRaw renders the INSERT for a row scanned straight from the
// database (row-detail drawer), preserving full blob bytes that the
// typed Cell transport only previews. raw aligns with detail.Columns.
func InsertSQLRaw(d drivers.Dialect, detail model.TableDetail, raw []any) string {
	cols := make([]string, len(detail.Columns))
	literals := make([]string, len(detail.Columns))
	for i, col := range detail.Columns {
		cols[i] = d.QuoteIdent(col.Name)
		var v any
		if i < len(raw) {
			v = raw[i]
		}
		literals[i] = rawLiteral(d, col, v)
	}
	return fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s);",
		d.QuoteIdent(detail.Table.Name),
		strings.Join(cols, ", "), strings.Join(literals, ", "))
}

// Literal escapes one frontend value as a SQL literal for its column:
// NULL, unquoted numbers for numeric columns, TRUE/FALSE (PostgreSQL) or
// 1/0 for booleans, hex literals for blob columns (value given as hex),
// and single-quoted strings otherwise.
func Literal(d drivers.Dialect, col model.ColumnInfo, value model.CellValue) (string, error) {
	if value.IsNull {
		return "NULL", nil
	}
	raw := value.Value
	switch classifyType(col.Type) {
	case typeBool:
		b, ok := parseBool(raw)
		if !ok {
			return "", model.NewError("invalid_value",
				fmt.Sprintf("Value %q is not a valid boolean for column %s", raw, col.Name),
				"declared type: "+col.Type, false)
		}
		return boolLiteral(d, b), nil
	case typeInt:
		trimmed := strings.TrimSpace(raw)
		if _, err := strconv.ParseInt(trimmed, 10, 64); err != nil {
			if _, uerr := strconv.ParseUint(trimmed, 10, 64); uerr != nil {
				return "", model.NewError("invalid_value",
					fmt.Sprintf("Value %q is not a valid integer for column %s", raw, col.Name),
					"declared type: "+col.Type, false)
			}
		}
		return trimmed, nil
	case typeFloat, typeDecimal:
		trimmed := strings.TrimSpace(raw)
		if !decimalPattern.MatchString(trimmed) {
			return "", model.NewError("invalid_value",
				fmt.Sprintf("Value %q is not a valid number for column %s", raw, col.Name),
				"declared type: "+col.Type, false)
		}
		return trimmed, nil
	case typeBytes:
		if decoded, ok := decodeHex(raw); ok {
			return bytesLiteral(d, decoded), nil
		}
		return bytesLiteral(d, []byte(raw)), nil
	default:
		return stringLiteral(d, raw), nil
	}
}

func boolLiteral(d drivers.Dialect, b bool) string {
	if d.Name() == "postgres" {
		if b {
			return "TRUE"
		}
		return "FALSE"
	}
	if b {
		return "1"
	}
	return "0"
}

func bytesLiteral(d drivers.Dialect, b []byte) string {
	encoded := hex.EncodeToString(b)
	if d.Name() == "postgres" {
		// bytea hex input format.
		return `'\x` + encoded + `'`
	}
	return "X'" + encoded + "'"
}

// stringLiteral single-quotes s, doubling embedded quotes. MySQL also
// processes backslash escapes in string literals, so backslashes are
// doubled there first (making \' sequences in the value inert data).
// Newlines and unicode pass through unchanged.
func stringLiteral(d drivers.Dialect, s string) string {
	if d.Name() == "mysql" {
		s = strings.ReplaceAll(s, `\`, `\\`)
	}
	return "'" + strings.ReplaceAll(s, `'`, `''`) + "'"
}

// rawLiteral escapes one driver value. Declared type disambiguates
// []byte (MySQL text/decimal/json vs blob) the same way query.ToCell does.
func rawLiteral(d drivers.Dialect, col model.ColumnInfo, v any) string {
	if valuer, ok := v.(driver.Valuer); ok {
		if unwrapped, err := valuer.Value(); err == nil {
			if _, still := unwrapped.(driver.Valuer); !still {
				v = unwrapped
			}
		}
	}
	switch val := v.(type) {
	case nil:
		return "NULL"
	case bool:
		return boolLiteral(d, val)
	case int64:
		return strconv.FormatInt(val, 10)
	case int32:
		return strconv.FormatInt(int64(val), 10)
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(val), 'f', -1, 32)
	case time.Time:
		return stringLiteral(d, val.Format(time.RFC3339Nano))
	case [16]byte:
		// PostgreSQL uuid.
		return stringLiteral(d, fmt.Sprintf("%x-%x-%x-%x-%x",
			val[0:4], val[4:6], val[6:8], val[8:10], val[10:16]))
	case []byte:
		switch classifyType(col.Type) {
		case typeBytes:
			return bytesLiteral(d, val)
		case typeDecimal, typeInt, typeFloat:
			if decimalPattern.MatchString(string(val)) {
				return string(val)
			}
			return stringLiteral(d, string(val))
		default:
			// Text/json/uuid columns arrive as []byte on MySQL.
			if isUUIDColumn(col.Type) && len(val) == 16 {
				var b [16]byte
				copy(b[:], val)
				return rawLiteral(d, col, b)
			}
			return stringLiteral(d, string(val))
		}
	case string:
		switch classifyType(col.Type) {
		case typeDecimal, typeInt, typeFloat:
			if decimalPattern.MatchString(strings.TrimSpace(val)) {
				return strings.TrimSpace(val)
			}
		case typeBool:
			if b, ok := parseBool(val); ok {
				return boolLiteral(d, b)
			}
		case typeBytes:
			if decoded, ok := decodeHex(val); ok {
				return bytesLiteral(d, decoded)
			}
			return bytesLiteral(d, []byte(val))
		}
		return stringLiteral(d, val)
	default:
		return stringLiteral(d, fmt.Sprintf("%v", val))
	}
}

func isUUIDColumn(declared string) bool {
	return strings.Contains(strings.ToLower(declared), "uuid")
}
