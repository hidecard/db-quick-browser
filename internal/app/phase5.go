package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"dbquickbrowser/internal/compare"
	"dbquickbrowser/internal/csvimport"
	"dbquickbrowser/internal/model"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// v1.5 bound methods: CSV import (pick/preview/import), read-only ERD
// and schema compare. SSH tunnel wiring lives in ssh.go + app.go.

// PickCSVFile opens the native file picker for a CSV file. Returns ""
// when the user cancels.
func (a *App) PickCSVFile() (string, error) {
	if a.ctx == nil {
		return "", model.NewError("unavailable",
			"File picker is only available in the desktop window", "", true)
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Import CSV file",
		Filters: []runtime.FileFilter{
			{DisplayName: "CSV files (*.csv;*.tsv)", Pattern: "*.csv;*.tsv"},
			{DisplayName: "All files (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil {
		return "", mapError(err)
	}
	return path, nil // "" on cancel
}

// PreviewCSV streams a CSV file once and returns headers (or
// generated column names), the first 20 data rows, inferred column
// types and the total data-row count. HasHeader is a guess the user
// can override in the import request.
func (a *App) PreviewCSV(filePath string) (model.CSVPreview, error) {
	preview, err := csvimport.Preview(filePath)
	if err != nil {
		return model.CSVPreview{}, mapError(err)
	}
	if preview.Rows == nil {
		preview.Rows = [][]string{}
	}
	return preview, nil
}

// ImportCSV imports a CSV file into a session table in one
// transaction. Read-only sessions are rejected before anything runs.
// Progress is emitted on "import:progress" (same ProgressEvent shape
// as export/backup); CancelJob(req.JobID) aborts and rolls back. In
// abort mode a bad row rolls the whole import back and the result
// (RowsInserted=0, Errors=[that row]) is returned with a nil error
// so it reaches the frontend. A successful import writes an audit
// entry and invalidates the schema/stats caches.
func (a *App) ImportCSV(sessionID string, req model.CSVImportRequest) (model.CSVImportResult, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.CSVImportResult{}, err
	}
	if s.profile.ReadOnly {
		return model.CSVImportResult{}, model.NewError("read_only",
			"This connection is read-only — CSV import is disabled", "", false)
	}
	if strings.TrimSpace(req.FilePath) == "" {
		return model.CSVImportResult{}, model.NewError("invalid_csv",
			"CSV file path is required — pick a file first", "", false)
	}
	if req.JobID == "" {
		req.JobID = fmt.Sprintf("import-%d", a.counter.Add(1))
	}
	ctx, unregister := a.registerCancel(req.JobID)
	defer unregister()
	progress := a.newProgressEmitter("import:progress", req.JobID)

	result, err := csvimport.Import(ctx, s.db, s.dialect, req,
		func(rows int64) { progress.emit(rows, 0, false, "") })
	// A create-table attempt may have changed the schema even on
	// failure (MySQL DDL implicit-commits); always refresh caches.
	s.schema.Invalidate()
	a.clearStatsCache(sessionID)
	if err != nil {
		mapped := jobError(ctx, err)
		progress.emit(result.RowsInserted+result.RowsSkipped, 0, false, mapped.Error())
		return model.CSVImportResult{}, mapped
	}
	progress.emit(result.RowsInserted+result.RowsSkipped, 0, true, "")
	if result.RowsInserted > 0 {
		if store, err := a.requireStore(); err == nil {
			_ = store.AddAudit(model.AuditEntry{
				ProfileID:   s.profile.ID,
				ProfileName: s.profile.Name,
				Table:       req.Table,
				Kind:        "insert",
				Affected:    result.RowsInserted,
				SQLPreview: fmt.Sprintf("CSV import into %s (%d inserted, %d skipped)",
					req.Table, result.RowsInserted, result.RowsSkipped),
			})
		}
	}
	return result, nil
}

// GetERD returns the read-only ERD payload for a session: every
// table/view (capped at compare.MaxERDTables) with columns and
// outgoing foreign keys.
func (a *App) GetERD(sessionID string) (model.ERDData, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.ERDData{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	data, err := compare.ERD(ctx, s.schema)
	return data, mapError(err)
}

// CompareSchemas diffs session A (source) against session B (target):
// the result describes what B needs to match A, and MigrationSQL is a
// preview of transforming B into A. It is never executed.
func (a *App) CompareSchemas(sessionA, sessionB string) (model.SchemaDiff, error) {
	source, err := a.getSession(sessionA)
	if err != nil {
		return model.SchemaDiff{}, err
	}
	target, err := a.getSession(sessionB)
	if err != nil {
		return model.SchemaDiff{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	diff, err := compare.Compare(ctx, source.schema, target.schema, target.dialect)
	return diff, mapError(err)
}
