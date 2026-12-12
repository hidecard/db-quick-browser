// Package workspace holds the advanced query-workspace logic:
// named-parameter detection/rendering for presets, EXPLAIN plan
// comparison, and the execution-timeline summary. Pure functions —
// execution still goes through the normal guarded query runner, so
// read-only/classifier/destructive-confirm rules apply unchanged to
// rendered SQL.
package workspace

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"dbquickbrowser/internal/model"
)

// --- Named parameters ---

// paramSpan is one :name occurrence outside strings/comments.
type paramSpan struct {
	start, end int // byte offsets, end exclusive
	name       string
}

func isNameStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
func isNameChar(c byte) bool { return isNameStart(c) || (c >= '0' && c <= '9') }

// scanParams finds :name placeholders, skipping single-quoted strings
// (” escape), double-quoted/backtick/bracket identifiers, line and
// block comments, and PostgreSQL :: casts / := assignments. A colon
// inside a time literal ('12:30') is inside a string, so it is safe;
// an unquoted 12:30 is not a parameter either (name must not start
// with a digit and the colon must not follow a digit or colon).
func scanParams(sqlText string) []paramSpan {
	var spans []paramSpan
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
		case c == ':' && i+1 < len(sqlText) && isNameStart(sqlText[i+1]) &&
			(i == 0 || (sqlText[i-1] != ':' && !(sqlText[i-1] >= '0' && sqlText[i-1] <= '9'))):
			j := i + 1
			for j < len(sqlText) && isNameChar(sqlText[j]) {
				j++
			}
			spans = append(spans, paramSpan{start: i, end: j, name: sqlText[i+1 : j]})
			i = j
		default:
			i++
		}
	}
	return spans
}

// DetectParameters returns the distinct :name parameters in order of
// first appearance, merged with declared metadata (type/default/label)
// when the preset declares them.
func DetectParameters(sqlText string, declared []model.QueryParameter) []model.QueryParameter {
	byName := map[string]model.QueryParameter{}
	for _, p := range declared {
		byName[p.Name] = p
	}
	seen := map[string]bool{}
	out := []model.QueryParameter{}
	for _, span := range scanParams(sqlText) {
		if seen[span.name] {
			continue
		}
		seen[span.name] = true
		p, ok := byName[span.name]
		if !ok {
			p = model.QueryParameter{Name: span.name, Type: "text"}
		}
		if p.Type == "" {
			p.Type = "text"
		}
		out = append(out, p)
	}
	return out
}

// literal renders one prompted value as a safe SQL literal for its
// declared type. Text/date are single-quoted with ” escaping (and
// backslashes escaped for MySQL-style string parsing); numbers must
// parse as a finite number and are emitted canonicalised; bools emit
// TRUE/FALSE. An empty value with no default is an error, never a
// silent empty string — except an explicitly empty text value is
// allowed when the caller passes it (values map presence decides).
func literal(param model.QueryParameter, value string, present bool) (string, error) {
	if !present {
		if param.DefaultValue != "" {
			value = param.DefaultValue
			present = true
		} else {
			return "", fmt.Errorf("parameter :%s needs a value", param.Name)
		}
	}
	switch param.Type {
	case "number":
		f, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return "", fmt.Errorf("parameter :%s must be a number, got %q", param.Name, value)
		}
		return strconv.FormatFloat(f, 'g', -1, 64), nil
	case "bool":
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "true", "1", "yes":
			return "TRUE", nil
		case "false", "0", "no":
			return "FALSE", nil
		}
		return "", fmt.Errorf("parameter :%s must be true or false, got %q", param.Name, value)
	case "date", "text", "":
		escaped := strings.ReplaceAll(value, `\`, `\\`)
		escaped = strings.ReplaceAll(escaped, `'`, `''`)
		return "'" + escaped + "'", nil
	default:
		return "", fmt.Errorf("parameter :%s has unknown type %q (text, number, bool or date)", param.Name, param.Type)
	}
}

// Render substitutes every :name with its escaped literal. Unknown
// values in the map are ignored; missing values fall back to the
// declared default, then error. The result must still go through the
// guarded runner — rendering is not an execution path.
func Render(req model.RenderPresetRequest) (model.RenderedQuery, error) {
	params := DetectParameters(req.SQL, req.Parameters)
	byName := map[string]model.QueryParameter{}
	for _, p := range params {
		byName[p.Name] = p
	}
	spans := scanParams(req.SQL)
	var b strings.Builder
	last := 0
	for _, span := range spans {
		value, present := req.Values[span.name]
		lit, err := literal(byName[span.name], value, present)
		if err != nil {
			return model.RenderedQuery{}, err
		}
		b.WriteString(req.SQL[last:span.start])
		b.WriteString(lit)
		last = span.end
	}
	b.WriteString(req.SQL[last:])
	return model.RenderedQuery{SQL: b.String(), Parameters: params}, nil
}

// NormalizeTags trims, lower-cases, de-duplicates and sorts preset tags.
func NormalizeTags(tags []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, tag := range tags {
		tag = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(tag), "#")))
		if tag == "" || seen[tag] {
			continue
		}
		seen[tag] = true
		out = append(out, tag)
	}
	sort.Strings(out)
	return out
}

// --- Plan comparison ---

func flattenPlan(node *model.ExplainNode, depth int, out *[]model.PlanLine) {
	if node == nil {
		return
	}
	*out = append(*out, model.PlanLine{
		Depth: depth, Label: node.Label, Detail: node.Detail,
		Cost: node.Cost, Rows: node.Rows, Warning: node.Warning,
		Status: "same",
	})
	for _, child := range node.Children {
		flattenPlan(child, depth+1, out)
	}
}

func planKey(line model.PlanLine) string {
	return strings.ToLower(strings.TrimSpace(line.Label))
}

// ComparePlans aligns two explain trees by node identity (label,
// occurrence order for repeats) and marks each line same / only-a /
// only-b / changed. Changed means the same node with a different
// cost, row estimate or detail — the highlight the UI shows.
func ComparePlans(a, b model.ExplainResult) model.PlanComparison {
	var linesA, linesB []model.PlanLine
	flattenPlan(a.Root, 0, &linesA)
	flattenPlan(b.Root, 0, &linesB)
	if linesA == nil {
		linesA = []model.PlanLine{}
	}
	if linesB == nil {
		linesB = []model.PlanLine{}
	}
	// Index B lines by key, queue per key for repeated node types.
	bQueues := map[string][]int{}
	for i, line := range linesB {
		bQueues[planKey(line)] = append(bQueues[planKey(line)], i)
	}
	matchedB := make([]bool, len(linesB))
	for i := range linesA {
		key := planKey(linesA[i])
		queue := bQueues[key]
		if len(queue) == 0 {
			linesA[i].Status = "only-a"
			continue
		}
		j := queue[0]
		bQueues[key] = queue[1:]
		matchedB[j] = true
		if linesA[i].Cost != linesB[j].Cost || linesA[i].Rows != linesB[j].Rows ||
			linesA[i].Detail != linesB[j].Detail {
			linesA[i].Status = "changed"
			linesB[j].Status = "changed"
		}
	}
	for j := range linesB {
		if !matchedB[j] {
			linesB[j].Status = "only-b"
		}
	}
	total := func(lines []model.PlanLine) float64 {
		if len(lines) == 0 {
			return 0
		}
		return lines[0].Cost // root cost is the plan total where present
	}
	cmp := model.PlanComparison{
		A: a, B: b, LinesA: linesA, LinesB: linesB,
		TotalCostA: total(linesA), TotalCostB: total(linesB),
	}
	onlyA, onlyB, changed := 0, 0, 0
	for _, l := range linesA {
		switch l.Status {
		case "only-a":
			onlyA++
		case "changed":
			changed++
		}
	}
	for _, l := range linesB {
		if l.Status == "only-b" {
			onlyB++
		}
	}
	switch {
	case onlyA == 0 && onlyB == 0 && changed == 0:
		cmp.Summary = "Plans are identical in structure, cost and row estimates."
	default:
		cmp.Summary = fmt.Sprintf("%d node(s) only in A, %d only in B, %d changed (cost/rows/detail).",
			onlyA, onlyB, changed)
		if cmp.TotalCostA > 0 && cmp.TotalCostB > 0 && cmp.TotalCostA != cmp.TotalCostB {
			delta := (cmp.TotalCostB - cmp.TotalCostA) / cmp.TotalCostA * 100
			cmp.Summary += fmt.Sprintf(" Root cost A %.2f to B %.2f (%+.1f%%).",
				cmp.TotalCostA, cmp.TotalCostB, delta)
		}
	}
	return cmp
}

// --- Execution timeline ---

// Timeline summarises history entries (any order) into chronological
// order plus duration stats. P95 uses the nearest-rank method.
func Timeline(entries []model.HistoryEntry) model.ExecutionTimeline {
	sorted := append([]model.HistoryEntry{}, entries...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].CreatedAt != sorted[j].CreatedAt {
			return sorted[i].CreatedAt < sorted[j].CreatedAt
		}
		return sorted[i].ID < sorted[j].ID
	})
	tl := model.ExecutionTimeline{Entries: sorted, TotalRuns: len(sorted)}
	if tl.Entries == nil {
		tl.Entries = []model.HistoryEntry{}
	}
	if len(sorted) == 0 {
		return tl
	}
	durations := make([]int64, 0, len(sorted))
	var sum int64
	for _, e := range sorted {
		if !e.Success {
			tl.Errors++
		}
		durations = append(durations, e.DurationMs)
		sum += e.DurationMs
		if e.DurationMs > tl.MaxMs {
			tl.MaxMs = e.DurationMs
		}
	}
	tl.AvgMs = sum / int64(len(sorted))
	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	rank := int(math.Ceil(0.95 * float64(len(durations))))
	if rank < 1 {
		rank = 1
	}
	tl.P95Ms = durations[rank-1]
	return tl
}
