package query

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

// Bound query parameters (Studio Phase 3, spec §4.4): SQL written with
// :name (named) or ? (positional) placeholders is rewritten to the
// dialect's native placeholders and the prompted values are passed to
// the driver as bound arguments. Values are NEVER interpolated into
// the SQL text, so a value like `x'; DROP TABLE t; --` is data, not
// code. Placeholders inside strings, quoted identifiers and comments
// are not parameters; PostgreSQL :: casts and := assignments are not
// named parameters either.

type paramOccurrence struct {
	start, end int // byte offsets, end exclusive
	name       string
	position   int // 1-based for ?, 0 for :name
}

func isParamNameStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
func isParamNameChar(c byte) bool {
	return isParamNameStart(c) || (c >= '0' && c <= '9')
}

// scanParamOccurrences finds :name and ? placeholders outside strings,
// quoted identifiers and comments. Dollar-quoted PostgreSQL bodies
// ($tag$...$tag$) are skipped as strings.
func scanParamOccurrences(sqlText string) []paramOccurrence {
	var out []paramOccurrence
	positional := 0
	i := 0
	for i < len(sqlText) {
		c := sqlText[i]
		switch {
		case c == '\'' || c == '"' || c == '`':
			i++
			for i < len(sqlText) {
				if sqlText[i] == c {
					if i+1 < len(sqlText) && sqlText[i+1] == c {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
		case c == '[':
			for i < len(sqlText) && sqlText[i] != ']' {
				i++
			}
			i++
		case c == '-' && i+1 < len(sqlText) && sqlText[i+1] == '-':
			for i < len(sqlText) && sqlText[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(sqlText) && sqlText[i+1] == '*':
			i += 2
			for i+1 < len(sqlText) && !(sqlText[i] == '*' && sqlText[i+1] == '/') {
				i++
			}
			i += 2
		case c == '$':
			// Dollar-quote opener $tag$ (tag may be empty). A bare $1
			// positional placeholder already in the SQL is left alone:
			// it is not one of our prompt parameters.
			j := i + 1
			for j < len(sqlText) && isParamNameChar(sqlText[j]) {
				j++
			}
			if j < len(sqlText) && sqlText[j] == '$' && (j == i+1 || isParamNameStart(sqlText[i+1])) {
				tag := sqlText[i : j+1]
				if end := strings.Index(sqlText[j+1:], tag); end >= 0 {
					i = j + 1 + end + len(tag)
					continue
				}
			}
			i++
		case c == ':' && i+1 < len(sqlText) && isParamNameStart(sqlText[i+1]) &&
			(i == 0 || (sqlText[i-1] != ':' && !(sqlText[i-1] >= '0' && sqlText[i-1] <= '9'))):
			j := i + 1
			for j < len(sqlText) && isParamNameChar(sqlText[j]) {
				j++
			}
			out = append(out, paramOccurrence{start: i, end: j, name: sqlText[i+1 : j]})
			i = j
		case c == '?':
			positional++
			out = append(out, paramOccurrence{
				start: i, end: i + 1,
				name: fmt.Sprintf("?%d", positional), position: positional,
			})
			i++
		default:
			i++
		}
	}
	return out
}

// DetectStatementParameters returns the distinct prompt parameters of
// one statement (or a whole tab text), in first-appearance order.
// Named params keep their name; positional ones are named ?1, ?2, …
// Type defaults to text; the prompt UI lets the user pick a type.
func DetectStatementParameters(sqlText string) []model.QueryParameter {
	seen := map[string]bool{}
	out := []model.QueryParameter{}
	for _, occ := range scanParamOccurrences(sqlText) {
		if seen[occ.name] {
			continue
		}
		seen[occ.name] = true
		out = append(out, model.QueryParameter{Name: occ.name, Type: "text"})
	}
	return out
}

// convertParamValue turns one prompted value into a typed driver
// argument. Numbers must parse finite; bools accept true/false/1/0/
// yes/no; date/text bind as strings (the server casts); IsNull binds
// SQL NULL regardless of the text field.
func convertParamValue(p model.ParamValue) (any, error) {
	if p.IsNull {
		return nil, nil
	}
	switch strings.ToLower(strings.TrimSpace(p.Type)) {
	case "number":
		text := strings.TrimSpace(p.Value)
		if n, err := strconv.ParseInt(text, 10, 64); err == nil {
			return n, nil
		}
		f, err := strconv.ParseFloat(text, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, model.NewError("invalid_parameter",
				fmt.Sprintf("Parameter %s must be a number, got %q", displayParamName(p), p.Value), "", false)
		}
		return f, nil
	case "bool":
		switch strings.ToLower(strings.TrimSpace(p.Value)) {
		case "true", "1", "yes":
			return true, nil
		case "false", "0", "no":
			return false, nil
		}
		return nil, model.NewError("invalid_parameter",
			fmt.Sprintf("Parameter %s must be true or false, got %q", displayParamName(p), p.Value), "", false)
	case "date", "text", "":
		return p.Value, nil
	default:
		return nil, model.NewError("invalid_parameter",
			fmt.Sprintf("Parameter %s has unknown type %q (text, number, bool or date)",
				displayParamName(p), p.Type), "", false)
	}
}

func displayParamName(p model.ParamValue) string {
	if p.Position > 0 {
		return fmt.Sprintf("?%d", p.Position)
	}
	return ":" + p.Name
}

// BindParameters rewrites :name / ? placeholders in ONE statement to
// the dialect's native placeholders and returns the bound arguments
// in placeholder order. A repeated :name binds its value again under
// a fresh placeholder number (portable across drivers). Missing
// values are an error — never a silent empty string or NULL.
func BindParameters(d drivers.Dialect, sqlText string, values []model.ParamValue) (string, []any, error) {
	occurrences := scanParamOccurrences(sqlText)
	if len(occurrences) == 0 {
		return sqlText, nil, nil
	}
	byName := map[string]model.ParamValue{}
	for _, v := range values {
		key := v.Name
		if v.Position > 0 {
			key = fmt.Sprintf("?%d", v.Position)
		}
		byName[key] = v
	}
	var b strings.Builder
	var args []any
	last := 0
	for _, occ := range occurrences {
		value, ok := byName[occ.name]
		if !ok {
			return "", nil, model.NewError("invalid_parameter",
				"Parameter "+occ.name+" needs a value", "", false)
		}
		arg, err := convertParamValue(value)
		if err != nil {
			return "", nil, err
		}
		args = append(args, arg)
		b.WriteString(sqlText[last:occ.start])
		b.WriteString(d.Placeholder(len(args)))
		last = occ.end
	}
	b.WriteString(sqlText[last:])
	return b.String(), args, nil
}
