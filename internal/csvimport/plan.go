package csvimport

// Import plan preview (Data Studio Phase 7): dry-run the exact
// mapping/transform/type-conversion/duplicate rules an import would
// use, without writing anything. This is the preview-before-import
// gate for every format (CSV/XLSX/JSON/Parquet); SQL dumps keep the
// restore preview, which summarises statements instead of rows.

import (
	"fmt"
	"io"
	"strings"

	"dbquickbrowser/internal/datastudio"
	"dbquickbrowser/internal/model"
)

// planScanCap bounds the dry-run so previewing a huge file stays
// responsive; counts then cover scanned rows only and Truncated
// says so.
const planScanCap = 200000
const planSampleRows = 10

// PreviewPlan dry-runs req against dialectName (for type conversion
// rules). The target table is not consulted: mapping validity
// against an existing table is still checked by Import itself.
func PreviewPlan(req model.CSVImportRequest, dialectName string) (model.ImportPlanPreview, error) {
	plan := model.ImportPlanPreview{
		Columns: []string{}, Sample: [][]string{}, SampleNulls: [][]bool{},
		Errors: []model.CSVRowError{}, Notes: []string{},
	}
	preview, err := PreviewWithOptions(req.FilePath, req.Format, req.Sheet)
	if err != nil {
		return plan, err
	}
	plan.Format = preview.Format
	plan.TotalRows = preview.TotalRows
	if preview.Note != "" {
		plan.Notes = append(plan.Notes, preview.Note)
	}
	headers := preview.Headers
	inferred := preview.InferredTypes
	if preview.Format == "json" || preview.Format == "parquet" {
		req.HasHeader = true
	}
	if req.HasHeader != preview.HasHeader {
		headers, inferred, err = headersFor(req.FilePath, preview.Format, req.Sheet, req.HasHeader)
		if err != nil {
			return plan, err
		}
	}
	columns, err := resolveMapping(req, headers, inferred)
	if err != nil {
		return plan, err
	}
	for _, col := range columns {
		plan.Columns = append(plan.Columns, col.target)
	}
	dupIndexes, err := duplicateIndexes(req, columns)
	if err != nil {
		return plan, err
	}

	src, _, err := openSource(req.FilePath, preview.Format, req.Sheet, headers)
	if err != nil {
		return plan, err
	}
	defer src.close()

	seenRows := map[string]bool{}
	var recordNo int64
	for {
		record, err := src.next()
		if err == io.EOF {
			break
		}
		recordNo++
		if err != nil {
			plan.ErrorCount++
			plan.Errors = appendCapped(plan.Errors, model.CSVRowError{
				Row: recordNo, Message: "Parse error: " + err.Error()})
			continue
		}
		if preview.Format != "json" && preview.Format != "parquet" &&
			req.HasHeader && recordNo == 1 {
			continue
		}
		if plan.ScannedRows >= planScanCap {
			plan.Truncated = true
			break
		}
		plan.ScannedRows++
		if len(record) > len(headers) {
			plan.ErrorCount++
			plan.Errors = appendCapped(plan.Errors, model.CSVRowError{
				Row: recordNo,
				Message: fmt.Sprintf("row has %d fields, expected %d",
					len(record), len(headers))})
			continue
		}
		for len(record) < len(headers) {
			record = append(record, sourceCell{})
		}
		args := make([]any, len(columns))
		var convErr error
		for i, col := range columns {
			args[i], convErr = convertWithTransform(
				record[col.sourceIndex], col, dialectName, req.EmptyAsNull)
			if convErr != nil {
				convErr = fmt.Errorf("column %s: %w", col.target, convErr)
				break
			}
		}
		if convErr != nil {
			plan.ErrorCount++
			plan.Errors = appendCapped(plan.Errors, model.CSVRowError{
				Row: recordNo, Message: convErr.Error()})
			continue
		}
		if req.RemoveDuplicates {
			keyValues := make([]any, len(dupIndexes))
			for i, idx := range dupIndexes {
				keyValues[i] = args[idx]
			}
			key := datastudio.DedupeKey(keyValues)
			if seenRows[key] {
				plan.DuplicatesRemoved++
				continue
			}
			seenRows[key] = true
		}
		plan.ValidRows++
		if len(plan.Sample) < planSampleRows {
			row := make([]string, len(args))
			nulls := make([]bool, len(args))
			for i, arg := range args {
				if arg == nil {
					nulls[i] = true
				} else {
					row[i] = fmt.Sprintf("%v", arg)
				}
			}
			plan.Sample = append(plan.Sample, row)
			plan.SampleNulls = append(plan.SampleNulls, nulls)
		}
	}
	if plan.Truncated {
		plan.Notes = append(plan.Notes, fmt.Sprintf(
			"Preview scanned the first %s rows of %s; counts cover scanned rows only. The import itself is not capped.",
			comma(plan.ScannedRows), comma(plan.TotalRows)))
	}
	if strings.TrimSpace(req.ConflictMode) == "abort" && plan.ErrorCount > 0 {
		plan.Notes = append(plan.Notes,
			"Conflict mode is abort: the first bad row would roll the whole import back. Fix the rows above or switch to skip.")
	}
	return plan, nil
}

func comma(n int64) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	return s + "," + strings.Join(parts, ",")
}
