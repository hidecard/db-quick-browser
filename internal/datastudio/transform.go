// Package datastudio holds the Data Studio (Phase 7) import transform
// rules and duplicate detection. Transforms are a small, explicit,
// pipe-separated vocabulary applied to a cell before type conversion:
//
//	trim | upper | lower | title | collapse-space
//	null-if-empty | null-if:<value> | default:<value> | coalesce:<value>
//	replace:<old>=><new> | prefix:<text> | suffix:<text>
//	date:iso | date:date | date:datetime | date:<Go layout>
//	round:<places> | abs
//
// NULL cells pass through untouched except default/coalesce, which
// fill them. An unknown rule is an error, never silently ignored, so
// a typo cannot quietly import untransformed data.
package datastudio

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// TransformVocabulary lists the rule names for UI help text.
var TransformVocabulary = []string{
	"trim", "upper", "lower", "title", "collapse-space",
	"null-if-empty", "null-if:<value>", "default:<value>",
	"replace:<old>=><new>", "prefix:<text>", "suffix:<text>",
	"date:iso", "date:date", "date:datetime", "round:<places>", "abs",
}

type rule struct {
	name string
	arg  string
}

func parseRules(chain string) ([]rule, error) {
	chain = strings.TrimSpace(chain)
	if chain == "" {
		return nil, nil
	}
	var rules []rule
	for _, part := range strings.Split(chain, "|") {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, fmt.Errorf("empty transform rule in %q", chain)
		}
		name, arg, hasArg := strings.Cut(part, ":")
		name = strings.ToLower(strings.TrimSpace(name))
		switch name {
		case "trim", "upper", "lower", "title", "collapse-space",
			"null-if-empty", "abs":
			if hasArg {
				return nil, fmt.Errorf("transform %q takes no argument", name)
			}
		case "null-if", "default", "coalesce", "replace", "prefix",
			"suffix", "date", "round":
			if !hasArg {
				return nil, fmt.Errorf("transform %q needs an argument, e.g. %s:<value>", name, name)
			}
			if name == "replace" && !strings.Contains(arg, "=>") {
				return nil, fmt.Errorf("transform replace needs <old>=><new>, got %q", arg)
			}
			if name == "round" {
				if _, err := strconv.Atoi(strings.TrimSpace(arg)); err != nil {
					return nil, fmt.Errorf("transform round needs a place count, got %q", arg)
				}
			}
		default:
			return nil, fmt.Errorf("unknown transform %q (use %s)",
				name, strings.Join(TransformVocabulary, ", "))
		}
		rules = append(rules, rule{name: name, arg: arg})
	}
	return rules, nil
}

// ValidateTransform reports whether a chain parses.
func ValidateTransform(chain string) error {
	_, err := parseRules(chain)
	return err
}

// ApplyTransform runs one chain over one cell. isNull distinguishes a
// real NULL (JSON null / Parquet null) from an empty string.
func ApplyTransform(chain, value string, isNull bool) (string, bool, error) {
	rules, err := parseRules(chain)
	if err != nil {
		return value, isNull, err
	}
	for _, r := range rules {
		switch r.name {
		case "default", "coalesce":
			if isNull || value == "" {
				value, isNull = r.arg, false
			}
			continue
		}
		if isNull {
			continue // every other rule leaves NULL alone
		}
		switch r.name {
		case "trim":
			value = strings.TrimSpace(value)
		case "upper":
			value = strings.ToUpper(value)
		case "lower":
			value = strings.ToLower(value)
		case "title":
			value = titleCase(value)
		case "collapse-space":
			value = strings.Join(strings.Fields(value), " ")
		case "null-if-empty":
			if strings.TrimSpace(value) == "" {
				value, isNull = "", true
			}
		case "null-if":
			if value == r.arg {
				value, isNull = "", true
			}
		case "replace":
			old, replacement, _ := strings.Cut(r.arg, "=>")
			if old == "" {
				return value, isNull, fmt.Errorf("transform replace: <old> must not be empty")
			}
			value = strings.ReplaceAll(value, old, replacement)
		case "prefix":
			value = r.arg + value
		case "suffix":
			value = value + r.arg
		case "date":
			if strings.TrimSpace(value) == "" {
				continue
			}
			converted, err := convertDate(value, r.arg)
			if err != nil {
				return value, isNull, err
			}
			value = converted
		case "round":
			if strings.TrimSpace(value) == "" {
				continue
			}
			places, _ := strconv.Atoi(strings.TrimSpace(r.arg))
			n, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil {
				return value, isNull, fmt.Errorf("transform round: %q is not a number", value)
			}
			factor := math.Pow(10, float64(places))
			value = strconv.FormatFloat(math.Round(n*factor)/factor, 'f', -1, 64)
		case "abs":
			if strings.TrimSpace(value) == "" {
				continue
			}
			n, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil {
				return value, isNull, fmt.Errorf("transform abs: %q is not a number", value)
			}
			value = strconv.FormatFloat(math.Abs(n), 'f', -1, 64)
		}
	}
	return value, isNull, nil
}

func titleCase(s string) string {
	prevSpace := true
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			prevSpace = true
			return r
		}
		if prevSpace {
			prevSpace = false
			return unicode.ToTitle(r)
		}
		return unicode.ToLower(r)
	}, s)
}

// dateLayouts are the input layouts accepted by the date transform,
// most specific first. Ambiguous slash dates are read day-first
// (02/01/2006) — the convention in Myanmar and most of the world;
// the preview shows the result before import so a wrong reading is
// visible, never silent.
var dateLayouts = []string{
	time.RFC3339Nano, time.RFC3339,
	"2006-01-02 15:04:05.999999999", "2006-01-02 15:04:05",
	"2006-01-02T15:04:05", "2006-01-02 15:04", "2006-01-02",
	"02/01/2006 15:04:05", "02/01/2006", "02-01-2006",
	"2006/01/02", "02 Jan 2006", "Jan 2, 2006", "20060102",
}

func convertDate(value, target string) (string, error) {
	trimmed := strings.TrimSpace(value)
	var parsed time.Time
	ok := false
	for _, layout := range dateLayouts {
		if t, err := time.Parse(layout, trimmed); err == nil {
			parsed, ok = t, true
			break
		}
	}
	if !ok {
		return value, fmt.Errorf("transform date: cannot parse %q as a date", value)
	}
	switch strings.ToLower(strings.TrimSpace(target)) {
	case "iso":
		return parsed.Format(time.RFC3339), nil
	case "date":
		return parsed.Format("2006-01-02"), nil
	case "datetime":
		return parsed.Format("2006-01-02 15:04:05"), nil
	default:
		// Any other argument is a Go reference layout.
		return parsed.Format(target), nil
	}
}

// DedupeKey builds a collision-safe key from converted cell values.
// NULL, "" and the string "NULL" all stay distinct.
func DedupeKey(values []any) string {
	var b strings.Builder
	for _, v := range values {
		switch val := v.(type) {
		case nil:
			b.WriteString("\x00N;")
		case string:
			fmt.Fprintf(&b, "\x00S%d:%s;", len(val), val)
		case []byte:
			fmt.Fprintf(&b, "\x00B%d:%s;", len(val), val)
		case bool:
			fmt.Fprintf(&b, "\x00T%v;", val)
		case int64:
			fmt.Fprintf(&b, "\x00I%d;", val)
		case float64:
			fmt.Fprintf(&b, "\x00F%v;", val)
		case time.Time:
			fmt.Fprintf(&b, "\x00D%s;", val.Format(time.RFC3339Nano))
		default:
			fmt.Fprintf(&b, "\x00O%T:%v;", v, v)
		}
	}
	return b.String()
}

// DedupeRows removes later duplicate rows, keying on cols (indexes
// into each row; empty = whole row). First occurrence wins and order
// is preserved. Returns the kept rows and how many were removed.
func DedupeRows(rows [][]string, cols []int) ([][]string, int) {
	seen := map[string]bool{}
	kept := make([][]string, 0, len(rows))
	removed := 0
	for _, row := range rows {
		var values []any
		if len(cols) == 0 {
			for _, cell := range row {
				values = append(values, cell)
			}
		} else {
			for _, c := range cols {
				if c >= 0 && c < len(row) {
					values = append(values, row[c])
				} else {
					values = append(values, nil)
				}
			}
		}
		key := DedupeKey(values)
		if seen[key] {
			removed++
			continue
		}
		seen[key] = true
		kept = append(kept, row)
	}
	return kept, removed
}
