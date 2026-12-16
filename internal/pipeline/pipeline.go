// Package pipeline is the Data Engineering Studio engine (Phase 9,
// docs/STUDIO_SPEC.md §4.11): saved source -> column mapping ->
// transforms (internal/datastudio) -> validation -> target pipelines
// with batch processing, progress, pause-between-batches, cancel,
// per-batch error reports and explicit retry of a failed batch.
//
// Safety: writes are structured parameterised INSERTs built here
// (never raw SQL from the frontend), each batch runs in one
// transaction, a read-only target is refused before anything runs,
// and a failed batch is never auto-retried — retry is an explicit
// user action on the stored batch payload.
package pipeline

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"dbquickbrowser/internal/csvimport"
	"dbquickbrowser/internal/datastudio"
	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
)

// MaxRows caps one run's source scan (labelled in preview/run notes).
const MaxRows = 500000

// Control carries pause/cancel state for a running pipeline. Pause
// is honest: it takes effect between batches, never mid-transaction.
type Control struct {
	paused    atomic.Bool
	cancelled atomic.Bool
}

func (c *Control) Pause()  { c.paused.Store(true) }
func (c *Control) Resume() { c.paused.Store(false) }
func (c *Control) Cancel() { c.cancelled.Store(true) }
func (c *Control) Paused() bool {
	return c != nil && c.paused.Load()
}

// waitPoint blocks while paused (polling, so cancel stays prompt)
// and reports whether the run should stop.
func (c *Control) waitPoint(ctx context.Context) bool {
	for {
		if ctx.Err() != nil || (c != nil && c.cancelled.Load()) {
			return true
		}
		if c == nil || !c.paused.Load() {
			return false
		}
		select {
		case <-ctx.Done():
			return true
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// Source is a resolved pipeline input.
type Source struct {
	Columns []string
	Types   []string // source column types when known (table source)
	Rows    [][]string
	Nulls   [][]bool
	Note    string
}

// Validate checks a definition before save/preview/run.
func Validate(p model.Pipeline) error {
	if strings.TrimSpace(p.Name) == "" {
		return model.NewError("invalid_pipeline", "Pipeline name is required", "", false)
	}
	if err := validateEndpoint("source", p.Source, true); err != nil {
		return err
	}
	if err := validateEndpoint("target", p.Target, false); err != nil {
		return err
	}
	if len(p.Mappings) == 0 {
		return model.NewError("invalid_pipeline", "Add at least one column mapping", "", false)
	}
	seen := map[string]bool{}
	for _, m := range p.Mappings {
		if strings.TrimSpace(m.Source) == "" || strings.TrimSpace(m.Target) == "" {
			return model.NewError("invalid_pipeline", "Every mapping needs a source and a target column", "", false)
		}
		if seen[strings.ToLower(m.Target)] {
			return model.NewError("invalid_pipeline", "Target column mapped twice: "+m.Target, "", false)
		}
		seen[strings.ToLower(m.Target)] = true
		if err := datastudio.ValidateTransform(m.Transform); err != nil {
			return model.NewError("invalid_pipeline", "Mapping "+m.Source+" -> "+m.Target+": "+err.Error(), "", false)
		}
		switch strings.ToLower(m.Type) {
		case "", "text", "int", "real", "bool", "date":
		default:
			return model.NewError("invalid_pipeline", "Unknown target type "+m.Type+" (use text, int, real, bool or date)", "", false)
		}
	}
	for _, v := range p.Validations {
		if !seen[strings.ToLower(v.Column)] {
			return model.NewError("invalid_pipeline", "Validation column is not a mapped target: "+v.Column, "", false)
		}
		switch v.Kind {
		case "required", "unique":
		case "regex":
			if _, err := regexp.Compile(v.Param); err != nil {
				return model.NewError("invalid_pipeline", "Validation regex for "+v.Column+" does not compile: "+err.Error(), "", false)
			}
		case "range", "length":
			if _, _, err := parseRange(v.Param); err != nil {
				return model.NewError("invalid_pipeline", "Validation "+v.Kind+" for "+v.Column+": "+err.Error(), "", false)
			}
		case "enum":
			if strings.TrimSpace(v.Param) == "" {
				return model.NewError("invalid_pipeline", "Validation enum for "+v.Column+" needs a comma list", "", false)
			}
		case "type":
			switch strings.ToLower(v.Param) {
			case "int", "real", "bool", "date":
			default:
				return model.NewError("invalid_pipeline", "Validation type for "+v.Column+" must be int, real, bool or date", "", false)
			}
		default:
			return model.NewError("invalid_pipeline", "Unknown validation kind "+v.Kind+" (use required, unique, regex, range, length, enum or type)", "", false)
		}
	}
	if p.BatchSize < 0 || p.BatchSize > 100000 {
		return model.NewError("invalid_pipeline", "Batch size must be between 1 and 100000", "", false)
	}
	switch p.OnValidationError {
	case "", "skip", "fail":
	default:
		return model.NewError("invalid_pipeline", "On validation error must be skip or fail", "", false)
	}
	return nil
}

func validateEndpoint(which string, e model.PipelineEndpoint, isSource bool) error {
	switch e.Kind {
	case "table":
		if strings.TrimSpace(e.Table) == "" {
			return model.NewError("invalid_pipeline", "Pipeline "+which+" table is required", "", false)
		}
	case "file":
		if strings.TrimSpace(e.FilePath) == "" {
			return model.NewError("invalid_pipeline", "Pipeline "+which+" file path is required", "", false)
		}
		format := fileFormat(e)
		if isSource {
			switch format {
			case "csv", "json", "parquet", "sql":
			default:
				return model.NewError("invalid_pipeline", "Source file format must be csv, json, parquet or sql", "", false)
			}
		} else if format != "csv" && format != "json" {
			return model.NewError("invalid_pipeline", "Target file format must be csv or json", "", false)
		}
	default:
		return model.NewError("invalid_pipeline", "Pipeline "+which+" kind must be table or file", "", false)
	}
	return nil
}

func fileFormat(e model.PipelineEndpoint) string {
	f := strings.ToLower(strings.TrimSpace(e.FileFormat))
	if f != "" {
		return f
	}
	switch strings.ToLower(filepath.Ext(e.FilePath)) {
	case ".json", ".ndjson", ".jsonl":
		return "json"
	case ".parquet":
		return "parquet"
	case ".sql":
		return "sql"
	default:
		return "csv"
	}
}

func batchSize(p model.Pipeline) int {
	if p.BatchSize <= 0 {
		return 500
	}
	return p.BatchSize
}

// ReadTableSource reads the mapped source columns from a table.
func ReadTableSource(ctx context.Context, db *sql.DB, d drivers.Dialect, table string, mappings []model.PipelineMapping) (Source, error) {
	cols, err := d.ListColumns(ctx, db, table)
	if err != nil {
		return Source{}, err
	}
	if len(cols) == 0 {
		return Source{}, model.NewError("table_not_found", "Source table not found or has no columns: "+table, "", false)
	}
	byName := map[string]model.ColumnInfo{}
	for _, c := range cols {
		byName[strings.ToLower(c.Name)] = c
	}
	src := Source{}
	quoted := make([]string, 0, len(mappings))
	for _, m := range mappings {
		c, ok := byName[strings.ToLower(m.Source)]
		if !ok {
			return Source{}, model.NewError("invalid_pipeline", "Source column does not exist on "+table+": "+m.Source, "", false)
		}
		src.Columns = append(src.Columns, c.Name)
		src.Types = append(src.Types, c.Type)
		quoted = append(quoted, d.QuoteIdent(c.Name))
	}
	query := "SELECT " + strings.Join(quoted, ", ") + " FROM " + d.QuoteIdent(table) +
		drivers.LimitSuffix(d, MaxRows+1, false)
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return Source{}, err
	}
	defer rows.Close()
	for rows.Next() {
		raw := make([]any, len(mappings))
		ptrs := make([]any, len(mappings))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return Source{}, err
		}
		row := make([]string, len(mappings))
		nulls := make([]bool, len(mappings))
		for i, v := range raw {
			row[i], nulls[i] = cellText(v)
		}
		src.Rows = append(src.Rows, row)
		src.Nulls = append(src.Nulls, nulls)
		if len(src.Rows) > MaxRows {
			src.Rows = src.Rows[:MaxRows]
			src.Nulls = src.Nulls[:MaxRows]
			src.Note = fmt.Sprintf("Source capped at %d rows for one run.", MaxRows)
			break
		}
	}
	return src, rows.Err()
}

func cellText(v any) (string, bool) {
	switch val := v.(type) {
	case nil:
		return "", true
	case []byte:
		return string(val), false
	case time.Time:
		return val.Format(time.RFC3339), false
	case bool:
		if val {
			return "true", false
		}
		return "false", false
	default:
		return fmt.Sprintf("%v", val), false
	}
}

// ReadFileSource reads a CSV/JSON/Parquet file (via csvimport, the
// Data Studio readers) or a SQL dump (INSERT statements parsed here).
func ReadFileSource(e model.PipelineEndpoint) (Source, error) {
	format := fileFormat(e)
	if format == "sql" {
		return readSQLDump(e.FilePath)
	}
	fr, err := csvimport.ReadRows(e.FilePath, format, MaxRows)
	if err != nil {
		return Source{}, err
	}
	src := Source{Columns: fr.Headers, Rows: fr.Rows, Nulls: fr.Nulls}
	src.Types = make([]string, len(fr.Headers))
	for i := range src.Types {
		src.Types[i] = strings.ToUpper(format) + " value"
	}
	if fr.Truncated {
		src.Note = fmt.Sprintf("Source capped at %d rows for one run.", MaxRows)
	}
	return src, nil
}

// --- transform / cleaning / validation / conversion ---

type converted struct {
	values []any    // bind values (nil = NULL)
	text   []string // display text per target column
}

type outcome struct {
	rows       []converted
	rowNums    []int // 1-based source row per kept row
	errors     []model.PipelineRowError
	invalid    int
	duplicates int
}

// process applies cleaning, transforms, type conversion, validation
// and duplicate detection to every source row. Invalid rows are
// collected (never silently dropped without a report entry).
func process(p model.Pipeline, src Source) (outcome, error) {
	index := map[string]int{}
	for i, c := range src.Columns {
		index[strings.ToLower(c)] = i
	}
	for _, m := range p.Mappings {
		if _, ok := index[strings.ToLower(m.Source)]; !ok {
			return outcome{}, model.NewError("invalid_pipeline",
				"Source column not found: "+m.Source+" (source has "+strings.Join(src.Columns, ", ")+")", "", false)
		}
	}
	targetIndex := map[string]int{}
	for i, m := range p.Mappings {
		targetIndex[strings.ToLower(m.Target)] = i
	}
	uniqueSeen := map[string]map[string]bool{}
	for _, v := range p.Validations {
		if v.Kind == "unique" {
			uniqueSeen[strings.ToLower(v.Column)] = map[string]bool{}
		}
	}
	dedupeIdx := []int{}
	if p.Cleaning.Dedupe {
		if len(p.Cleaning.DedupeColumns) == 0 {
			for i := range p.Mappings {
				dedupeIdx = append(dedupeIdx, i)
			}
		} else {
			for _, c := range p.Cleaning.DedupeColumns {
				i, ok := targetIndex[strings.ToLower(c)]
				if !ok {
					return outcome{}, model.NewError("invalid_pipeline", "Dedupe column is not a mapped target: "+c, "", false)
				}
				dedupeIdx = append(dedupeIdx, i)
			}
		}
	}
	seenRows := map[string]bool{}
	out := outcome{errors: []model.PipelineRowError{}}
	addErr := func(e model.PipelineRowError) {
		if len(out.errors) < 200 {
			out.errors = append(out.errors, e)
		}
	}
	for r, row := range src.Rows {
		rowNum := r + 1
		texts := make([]string, len(p.Mappings))
		nulls := make([]bool, len(p.Mappings))
		rowErrs := []model.PipelineRowError{}
		for i, m := range p.Mappings {
			si := index[strings.ToLower(m.Source)]
			value, isNull := "", true
			if si < len(row) {
				value = row[si]
				isNull = si < len(src.Nulls[r]) && src.Nulls[r][si]
			}
			// Cleaning first, then the mapping's transform chain.
			if !isNull && p.Cleaning.Trim {
				value = strings.TrimSpace(value)
			}
			if !isNull && p.Cleaning.CollapseSpace {
				value = strings.Join(strings.Fields(value), " ")
			}
			if (isNull || value == "") && p.Cleaning.NullFill != "" {
				value, isNull = p.Cleaning.NullFill, false
			}
			v, n, err := datastudio.ApplyTransform(m.Transform, value, isNull)
			if err != nil {
				rowErrs = append(rowErrs, model.PipelineRowError{Row: rowNum, Column: m.Target, Message: err.Error()})
				continue
			}
			texts[i], nulls[i] = v, n
		}
		// Validation rules on transformed text.
		for _, v := range p.Validations {
			i := targetIndex[strings.ToLower(v.Column)]
			if msg := checkRule(v, texts[i], nulls[i], uniqueSeen[strings.ToLower(v.Column)]); msg != "" {
				rowErrs = append(rowErrs, model.PipelineRowError{Row: rowNum, Column: v.Column, Message: msg})
			}
		}
		// Type conversion to bind values.
		values := make([]any, len(p.Mappings))
		for i, m := range p.Mappings {
			if nulls[i] {
				values[i] = nil
				continue
			}
			convertedValue, err := convertValue(texts[i], m.Type)
			if err != nil {
				rowErrs = append(rowErrs, model.PipelineRowError{Row: rowNum, Column: m.Target, Message: err.Error()})
				continue
			}
			values[i] = convertedValue
		}
		if len(rowErrs) > 0 {
			out.invalid++
			for _, e := range rowErrs {
				addErr(e)
			}
			continue
		}
		if p.Cleaning.Dedupe {
			keyParts := make([]any, len(dedupeIdx))
			for j, i := range dedupeIdx {
				keyParts[j] = values[i]
			}
			key := datastudio.DedupeKey(keyParts)
			if seenRows[key] {
				out.duplicates++
				continue
			}
			seenRows[key] = true
		}
		display := make([]string, len(texts))
		for i := range texts {
			if nulls[i] {
				display[i] = "NULL"
			} else {
				display[i] = texts[i]
			}
		}
		out.rows = append(out.rows, converted{values: values, text: display})
		out.rowNums = append(out.rowNums, rowNum)
	}
	return out, nil
}

func parseRange(param string) (float64, float64, error) {
	lo, hi, ok := strings.Cut(param, "..")
	if !ok {
		return 0, 0, fmt.Errorf("use min..max, got %q", param)
	}
	loF, err1 := strconv.ParseFloat(strings.TrimSpace(lo), 64)
	hiF, err2 := strconv.ParseFloat(strings.TrimSpace(hi), 64)
	if err1 != nil || err2 != nil || loF > hiF {
		return 0, 0, fmt.Errorf("use numeric min..max with min <= max, got %q", param)
	}
	return loF, hiF, nil
}

func checkRule(v model.ValidationRule, value string, isNull bool, uniqueSeen map[string]bool) string {
	empty := isNull || strings.TrimSpace(value) == ""
	switch v.Kind {
	case "required":
		if empty {
			return v.Column + " is required but empty"
		}
	case "unique":
		if empty {
			return ""
		}
		if uniqueSeen[value] {
			return v.Column + " duplicates an earlier value " + strconv.Quote(value)
		}
		uniqueSeen[value] = true
	case "regex":
		if empty {
			return ""
		}
		if !regexp.MustCompile(v.Param).MatchString(value) {
			return v.Column + " value " + strconv.Quote(value) + " does not match " + v.Param
		}
	case "range":
		if empty {
			return ""
		}
		n, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil {
			return v.Column + " value " + strconv.Quote(value) + " is not a number"
		}
		lo, hi, _ := parseRange(v.Param)
		if n < lo || n > hi {
			return fmt.Sprintf("%s value %v is outside %v..%v", v.Column, n, lo, hi)
		}
	case "length":
		lo, hi, _ := parseRange(v.Param)
		if float64(len([]rune(value))) < lo || float64(len([]rune(value))) > hi {
			return fmt.Sprintf("%s length %d is outside %v..%v", v.Column, len([]rune(value)), lo, hi)
		}
	case "enum":
		if empty {
			return ""
		}
		for _, allowed := range strings.Split(v.Param, ",") {
			if value == strings.TrimSpace(allowed) {
				return ""
			}
		}
		return v.Column + " value " + strconv.Quote(value) + " is not one of " + v.Param
	case "type":
		if empty {
			return ""
		}
		if _, err := convertValue(value, v.Param); err != nil {
			return v.Column + ": " + err.Error()
		}
	}
	return ""
}

// convertValue converts transformed text to a bind value of the
// mapping's target type. Empty text for non-text types is NULL.
func convertValue(value, typ string) (any, error) {
	switch strings.ToLower(typ) {
	case "", "text":
		return value, nil
	case "int":
		if strings.TrimSpace(value) == "" {
			return nil, nil
		}
		n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err != nil {
			f, ferr := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if ferr != nil || f != float64(int64(f)) {
				return nil, fmt.Errorf("%q is not an integer", value)
			}
			n = int64(f)
		}
		return n, nil
	case "real":
		if strings.TrimSpace(value) == "" {
			return nil, nil
		}
		f, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil {
			return nil, fmt.Errorf("%q is not a number", value)
		}
		return f, nil
	case "bool":
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "true", "1", "yes", "y", "t":
			return true, nil
		case "false", "0", "no", "n", "f":
			return false, nil
		case "":
			return nil, nil
		default:
			return nil, fmt.Errorf("%q is not a boolean", value)
		}
	case "date":
		if strings.TrimSpace(value) == "" {
			return nil, nil
		}
		// Normalise through the datastudio date transform (ISO out).
		v, _, err := datastudio.ApplyTransform("date:iso", value, false)
		if err != nil {
			return nil, fmt.Errorf("%q is not a recognised date", value)
		}
		return v, nil
	}
	return nil, fmt.Errorf("unknown type %q", typ)
}

// MapType is the dialect type-mapping table: a source column type
// mapped to the suggested target type for a target dialect.
func MapType(sourceType, targetDialect string) (string, string) {
	t := strings.ToUpper(sourceType)
	canonical := "text"
	switch {
	case strings.Contains(t, "BOOL"):
		canonical = "bool"
	case strings.Contains(t, "INT") || strings.Contains(t, "SERIAL"):
		canonical = "int"
	case strings.Contains(t, "REAL") || strings.Contains(t, "DOUBLE") ||
		strings.Contains(t, "FLOAT") || strings.Contains(t, "DECIMAL") ||
		strings.Contains(t, "NUMERIC") || strings.Contains(t, "MONEY"):
		canonical = "real"
	case strings.Contains(t, "DATE") || strings.Contains(t, "TIME"):
		canonical = "date"
	case strings.Contains(t, "JSON"):
		return "text", "JSON is carried as exact text"
	case strings.Contains(t, "BLOB") || strings.Contains(t, "BYTEA") || strings.Contains(t, "BINARY"):
		return "text", "binary is carried as text; verify encoding before running"
	}
	note := ""
	if canonical == "real" && (strings.Contains(t, "DECIMAL") || strings.Contains(t, "NUMERIC")) {
		note = "decimal precision: real conversion may round; use text to keep exact digits"
	}
	_ = targetDialect // canonical types are dialect-neutral bind types
	return canonical, note
}

// InsertSQLPreview renders the parameterised INSERT with masked
// placeholders (never real values) for the confirm preview.
func InsertSQLPreview(p model.Pipeline, d drivers.Dialect) string {
	if p.Target.Kind == "file" {
		return "Write " + strings.ToUpper(fileFormat(p.Target)) + " file: " + p.Target.FilePath +
			" (columns: " + strings.Join(targetColumns(p), ", ") + ")"
	}
	cols := make([]string, len(p.Mappings))
	holders := make([]string, len(p.Mappings))
	for i, m := range p.Mappings {
		cols[i] = d.QuoteIdent(m.Target)
		holders[i] = d.Placeholder(i + 1)
	}
	return "INSERT INTO " + d.QuoteIdent(p.Target.Table) + " (" + strings.Join(cols, ", ") +
		") VALUES (" + strings.Join(holders, ", ") + ")  -- one per row, batched in a transaction"
}

func targetColumns(p model.Pipeline) []string {
	out := make([]string, len(p.Mappings))
	for i, m := range p.Mappings {
		out[i] = m.Target
	}
	return out
}

// Preview runs the full transform/validation pipeline as a dry run.
// Nothing is written.
func Preview(p model.Pipeline, src Source, targetDialect drivers.Dialect) (model.PipelinePreview, error) {
	if err := Validate(p); err != nil {
		return model.PipelinePreview{}, err
	}
	out, err := process(p, src)
	if err != nil {
		return model.PipelinePreview{}, err
	}
	preview := model.PipelinePreview{
		SourceColumns: src.Columns,
		TargetColumns: targetColumns(p),
		Rows:          [][]string{},
		Scanned:       len(src.Rows),
		Valid:         len(out.rows),
		Invalid:       out.invalid,
		Duplicates:    out.duplicates,
		Errors:        out.errors,
		InsertSQL:     InsertSQLPreview(p, targetDialect),
		Note:          src.Note,
	}
	for i, row := range out.rows {
		if i >= 20 {
			break
		}
		preview.Rows = append(preview.Rows, row.text)
	}
	index := map[string]int{}
	for i, c := range src.Columns {
		index[strings.ToLower(c)] = i
	}
	for _, m := range p.Mappings {
		sourceType := ""
		if i, ok := index[strings.ToLower(m.Source)]; ok && i < len(src.Types) {
			sourceType = src.Types[i]
		}
		suggested, note := MapType(sourceType, targetDialect.Name())
		targetType := m.Type
		if targetType == "" {
			targetType = "text"
		}
		if targetType != suggested && note == "" {
			note = "suggested " + suggested + " from source type"
		}
		preview.TypeMapping = append(preview.TypeMapping, model.TypeMappingRow{
			SourceColumn: m.Source, SourceType: sourceType,
			TargetColumn: m.Target, TargetType: targetType, Note: note,
		})
	}
	return preview, nil
}

// ProgressFunc reports rows inserted so far and total valid rows.
type ProgressFunc func(done, total int)

// Run executes a pipeline into a table target. targetReadOnly is
// refused up front. Each batch is one transaction; a failed batch
// rolls back, keeps its payload for explicit retry, and stops the
// run (later batches are not attempted, never auto-retried).
func Run(ctx context.Context, p model.Pipeline, src Source, targetDB *sql.DB, targetDialect drivers.Dialect, targetReadOnly bool, control *Control, progress ProgressFunc) model.PipelineRun {
	run := model.PipelineRun{
		PipelineID: p.ID, Pipeline: p.Name, Status: "running",
		Batches: []model.PipelineBatch{}, StartedAt: time.Now().UTC().Format(time.RFC3339),
	}
	start := time.Now()
	finish := func(status string) model.PipelineRun {
		run.Status = status
		run.FinishedAt = time.Now().UTC().Format(time.RFC3339)
		run.DurationMs = time.Since(start).Milliseconds()
		return run
	}
	if err := Validate(p); err != nil {
		run.Error = err.Error()
		return finish("failed")
	}
	if p.Target.Kind == "table" && targetReadOnly {
		run.Error = "Target connection is read-only — pipeline writes are refused"
		return finish("failed")
	}
	out, err := process(p, src)
	if err != nil {
		run.Error = err.Error()
		return finish("failed")
	}
	run.Scanned = len(src.Rows)
	run.Duplicates = out.duplicates
	run.Skipped = out.invalid + out.duplicates
	if p.OnValidationError == "fail" && out.invalid > 0 {
		run.Error = fmt.Sprintf("%d invalid row(s) and on-validation-error is fail — nothing was written", out.invalid)
		run.Batches = append(run.Batches, model.PipelineBatch{
			Index: 0, Status: "failed", Rows: len(src.Rows), Errors: out.errors,
			Error: run.Error,
		})
		return finish("failed")
	}
	size := batchSize(p)
	if p.Target.Kind == "file" {
		return runToFile(ctx, p, out, &run, control, progress, finish)
	}
	insertSQL := buildInsert(p, targetDialect)
	done := 0
	for startIdx := 0; startIdx < len(out.rows); startIdx += size {
		if control.waitPoint(ctx) {
			run.Error = "Cancelled between batches — committed batches stay committed"
			return finish("cancelled")
		}
		end := min(startIdx+size, len(out.rows))
		batch := model.PipelineBatch{
			Index: len(run.Batches), Rows: end - startIdx,
			StartedAt: time.Now().UTC().Format(time.RFC3339),
		}
		inserted, err := insertBatch(ctx, targetDB, insertSQL, out.rows[startIdx:end])
		batch.FinishedAt = time.Now().UTC().Format(time.RFC3339)
		if err != nil {
			batch.Status = "failed"
			batch.Error = err.Error()
			batch.PayloadJSON = payloadJSON(out.rows[startIdx:end])
			run.Batches = append(run.Batches, batch)
			run.Error = fmt.Sprintf("Batch %d failed and rolled back: %s. Retry is explicit — use Retry failed batch.", batch.Index+1, err.Error())
			if run.Inserted > 0 {
				return finish("partial")
			}
			return finish("failed")
		}
		batch.Status = "ok"
		batch.Inserted = inserted
		run.Batches = append(run.Batches, batch)
		run.Inserted += inserted
		done += inserted
		if progress != nil {
			progress(done, len(out.rows))
		}
	}
	if len(out.rows) == 0 {
		run.Batches = append(run.Batches, model.PipelineBatch{Index: 0, Status: "skipped", Rows: 0,
			Error: "No valid rows to insert"})
	}
	return finish("ok")
}

func buildInsert(p model.Pipeline, d drivers.Dialect) string {
	cols := make([]string, len(p.Mappings))
	holders := make([]string, len(p.Mappings))
	for i, m := range p.Mappings {
		cols[i] = d.QuoteIdent(m.Target)
		holders[i] = d.Placeholder(i + 1)
	}
	return "INSERT INTO " + d.QuoteIdent(p.Target.Table) + " (" + strings.Join(cols, ", ") +
		") VALUES (" + strings.Join(holders, ", ") + ")"
}

func insertBatch(ctx context.Context, db *sql.DB, insertSQL string, rows []converted) (int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, insertSQL)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()
	for _, row := range rows {
		if _, err := stmt.ExecContext(ctx, row.values...); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(rows), nil
}

func payloadJSON(rows []converted) string {
	values := make([][]any, len(rows))
	for i, r := range rows {
		values[i] = r.values
	}
	data, err := json.Marshal(values)
	if err != nil {
		return ""
	}
	return string(data)
}

// RetryBatch re-inserts one failed batch's stored payload. This is
// only ever called from an explicit user action.
func RetryBatch(ctx context.Context, p model.Pipeline, batch model.PipelineBatch, targetDB *sql.DB, targetDialect drivers.Dialect, targetReadOnly bool) (model.PipelineBatch, error) {
	if targetReadOnly {
		return batch, model.NewError("read_only", "Target connection is read-only — retry refused", "", false)
	}
	if batch.Status != "failed" || batch.PayloadJSON == "" {
		return batch, model.NewError("invalid_pipeline", "Only a failed batch with a stored payload can be retried", "", false)
	}
	var values [][]any
	if err := json.Unmarshal([]byte(batch.PayloadJSON), &values); err != nil {
		return batch, model.NewError("invalid_pipeline", "Stored batch payload is unreadable", err.Error(), true)
	}
	rows := make([]converted, len(values))
	for i, v := range values {
		// JSON numbers decode as float64; restore integral values.
		for j, cell := range v {
			if f, ok := cell.(float64); ok && f == float64(int64(f)) {
				v[j] = int64(f)
			}
		}
		rows[i] = converted{values: v}
	}
	inserted, err := insertBatch(ctx, targetDB, buildInsert(p, targetDialect), rows)
	batch.FinishedAt = time.Now().UTC().Format(time.RFC3339)
	if err != nil {
		batch.Error = err.Error()
		return batch, nil // still failed, payload kept for another explicit retry
	}
	batch.Status = "ok"
	batch.Inserted = inserted
	batch.Error = ""
	batch.PayloadJSON = ""
	return batch, nil
}

func runToFile(ctx context.Context, p model.Pipeline, out outcome, run *model.PipelineRun, control *Control, progress ProgressFunc, finish func(string) model.PipelineRun) model.PipelineRun {
	if control.waitPoint(ctx) {
		run.Error = "Cancelled before writing the target file"
		return finish("cancelled")
	}
	format := fileFormat(p.Target)
	batch := model.PipelineBatch{Index: 0, Rows: len(out.rows),
		StartedAt: time.Now().UTC().Format(time.RFC3339)}
	err := writeTargetFile(p, out, format)
	batch.FinishedAt = time.Now().UTC().Format(time.RFC3339)
	if err != nil {
		batch.Status = "failed"
		batch.Error = err.Error()
		run.Batches = append(run.Batches, batch)
		run.Error = err.Error()
		return finish("failed")
	}
	batch.Status = "ok"
	batch.Inserted = len(out.rows)
	run.Batches = append(run.Batches, batch)
	run.Inserted = len(out.rows)
	if progress != nil {
		progress(len(out.rows), len(out.rows))
	}
	return finish("ok")
}

func writeTargetFile(p model.Pipeline, out outcome, format string) error {
	if dir := filepath.Dir(p.Target.FilePath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return err
		}
	}
	tmp := p.Target.FilePath + ".tmp"
	file, err := os.Create(tmp)
	if err != nil {
		return err
	}
	cols := targetColumns(p)
	if format == "json" {
		records := make([]map[string]any, len(out.rows))
		for i, row := range out.rows {
			record := map[string]any{}
			for j, col := range cols {
				record[col] = row.values[j]
			}
			records[i] = record
		}
		enc := json.NewEncoder(file)
		enc.SetIndent("", "  ")
		err = enc.Encode(records)
	} else {
		w := csv.NewWriter(file)
		_ = w.Write(cols)
		for _, row := range out.rows {
			record := make([]string, len(cols))
			for j, v := range row.values {
				if v != nil {
					record[j] = fmt.Sprintf("%v", v)
				}
			}
			_ = w.Write(record)
		}
		w.Flush()
		err = w.Error()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, p.Target.FilePath)
}

// ExportJSON renders a pipeline definition for a project folder.
func ExportJSON(p model.Pipeline) (string, error) {
	p.ID = 0
	data, err := json.MarshalIndent(p, "", "  ")
	return string(data), err
}

// ParseJSON loads a pipeline definition from project JSON.
func ParseJSON(text string) (model.Pipeline, error) {
	var p model.Pipeline
	if err := json.Unmarshal([]byte(text), &p); err != nil {
		return p, model.NewError("invalid_pipeline", "Pipeline file is not valid JSON", err.Error(), false)
	}
	p.ID = 0
	return p, Validate(p)
}
