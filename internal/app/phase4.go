package app

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dbquickbrowser/internal/backup"
	"dbquickbrowser/internal/codegen"
	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/export"
	"io"

	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/plugin"
	"dbquickbrowser/internal/query"
	"dbquickbrowser/internal/routing"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Phase 4 bound methods: multi-statement tab runner with cancellation,
// saved queries, history search, settings, query tabs, streaming
// export, code generation, column stats and backup/dump.

// --- Cancellation registry (query tabs + export/backup jobs) ---

type cancelEntry struct {
	token  int64
	cancel context.CancelFunc
}

// registerCancel creates a cancellable context registered under id so
// CancelQuery/CancelJob can abort it. Registering the same id again
// cancels the previous operation. The returned func unregisters (only
// if this registration is still current) and cancels the context.
func (a *App) registerCancel(id string) (context.Context, func()) {
	ctx, cancel := context.WithCancel(context.Background())
	token := a.counter.Add(1)
	a.jobsMu.Lock()
	if a.cancels == nil {
		a.cancels = map[string]cancelEntry{}
	}
	if previous, ok := a.cancels[id]; ok {
		previous.cancel()
	}
	a.cancels[id] = cancelEntry{token: token, cancel: cancel}
	a.jobsMu.Unlock()
	return ctx, func() {
		a.jobsMu.Lock()
		if entry, ok := a.cancels[id]; ok && entry.token == token {
			delete(a.cancels, id)
		}
		a.jobsMu.Unlock()
		cancel()
	}
}

func (a *App) cancelByID(id string) {
	a.jobsMu.Lock()
	entry, ok := a.cancels[id]
	a.jobsMu.Unlock()
	if ok {
		entry.cancel()
	}
}

// CancelQuery cancels the running statement of a query tab. Harmless
// when nothing is running for that tab.
func (a *App) CancelQuery(tabID string) error {
	a.cancelByID(tabID)
	return nil
}

// CancelJob cancels a running export or backup job by its job ID.
// Harmless when no such job is running.
func (a *App) CancelJob(jobID string) error {
	a.cancelByID(jobID)
	return nil
}

// --- Multi-statement tab runner ---

// SplitSQL splits SQL text into statements using the session dialect's
// rules (strings, quoted identifiers, comments, dollar-quoting,
// MySQL backslash escapes). An empty sessionID uses generic rules.
// Offsets are rune offsets into the original text.
func (a *App) SplitSQL(sessionID, sqlText string) ([]model.StatementSpan, error) {
	dialectName := ""
	if sessionID != "" {
		s, err := a.getSession(sessionID)
		if err != nil {
			return nil, err
		}
		dialectName = s.dialect.Name()
	}
	return query.SplitStatements(dialectName, sqlText), nil
}

// RunQueryTab splits sqlText into statements and executes them
// sequentially with the same safety/read-only/history rules as
// RunQuery (one history entry per statement). It stops at the first
// failing statement: that statement's Error is set and later
// statements do not run. The top-level error is nil in that case —
// per-statement errors live in the results. The whole tab is
// cancellable via CancelQuery(tabID); each statement gets the
// effective timeout (min of profile/settings) and the settings result
// cap applies per statement.
func (a *App) RunQueryTab(sessionID, tabID, sqlText string) ([]model.StatementResult, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	if tabID == "" {
		tabID = fmt.Sprintf("tab-%d", a.counter.Add(1))
	}
	ctx, unregister := a.registerCancel(tabID)
	defer unregister()

	settings := a.settings()
	timeout := effectiveTimeout(s.profile, settings)
	spans := query.SplitStatements(s.dialect.Name(), sqlText)
	results := []model.StatementResult{}
	for i, span := range spans {
		result, routedTo, note, runErr := runRead(s, routing.OpQuery,
			s.dialect.Classify(span.SQL),
			func(db *sql.DB, d drivers.Dialect) (model.QueryResult, error) {
				return query.RunQueryCap(ctx, db, d, span.SQL,
					s.profile.ReadOnly, timeout, settings.ResultCap)
			})
		result.RoutedTo, result.RoutingNote = routedTo, note
		if result.Columns == nil {
			result.Columns = []string{}
		}
		if result.Rows == nil {
			result.Rows = [][]model.Cell{}
		}
		a.recordHistory(s, span.SQL, result, runErr)
		entry := model.StatementResult{Index: i, SQL: span.SQL, Result: result}
		if runErr != nil {
			entry.Error = mapError(runErr).Error()
			results = append(results, entry)
			return results, nil
		}
		results = append(results, entry)
		if result.Kind == string(drivers.KindDDL) {
			s.schema.Invalidate()
		}
		if drivers.StmtKind(result.Kind).IsMutation() {
			a.clearStatsCache(sessionID)
		}
	}
	return results, nil
}

// --- Saved queries & history search ---

func (a *App) ListSavedQueries() ([]model.SavedQuery, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	queries, err := store.ListSavedQueries()
	return queries, mapError(err)
}

// SaveSavedQuery inserts (ID == 0) or updates a saved query.
func (a *App) SaveSavedQuery(q model.SavedQuery) (model.SavedQuery, error) {
	store, err := a.requireStore()
	if err != nil {
		return q, err
	}
	saved, err := store.SaveSavedQuery(q)
	return saved, mapError(err)
}

func (a *App) DeleteSavedQuery(id int64) error {
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	return mapError(store.DeleteSavedQuery(id))
}

// SearchHistory searches past SQL text (substring, case-insensitive),
// newest first. Empty query returns the most recent entries.
func (a *App) SearchHistory(search string, limit int) ([]model.HistoryEntry, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	entries, err := store.SearchHistory(search, limit)
	return entries, mapError(err)
}

// --- Settings & query tabs ---

func (a *App) GetSettings() (model.Settings, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.DefaultSettings(), err
	}
	settings, err := store.GetSettings()
	return settings, mapError(err)
}

// SaveSettings persists the settings object (normalized/clamped).
func (a *App) SaveSettings(settings model.Settings) error {
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	_, err = store.SaveSettings(settings)
	return mapError(err)
}

func (a *App) GetQueryTabs() ([]model.QueryTab, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	tabs, err := store.GetQueryTabs()
	return tabs, mapError(err)
}

func (a *App) SaveQueryTabs(tabs []model.QueryTab) error {
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	return mapError(store.SaveQueryTabs(tabs))
}

// --- Code generation ---

// GenerateCode renders a table as a Laravel model, Go struct or
// TypeScript interface (target laravel|go|typescript).
func (a *App) GenerateCode(sessionID, table, target string) (string, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return "", err
	}
	detail, err := s.schema.Describe(context.Background(), table)
	if err != nil {
		return "", mapError(err)
	}
	var incoming []model.IncomingFK
	if strings.EqualFold(strings.TrimSpace(target), "laravel") {
		ctx, cancel := s.queryContext()
		defer cancel()
		incoming, err = s.schema.IncomingFKs(ctx, table)
		if err != nil {
			return "", mapError(err)
		}
	}
	code, err := codegen.Generate(s.dialect.Name(), detail, incoming, target)
	return code, mapError(err)
}

// --- Column stats ---

// ColumnStats returns aggregate stats for one column (10s timeout),
// cached per session|table|column until data changes through this app
// (grid edits, mutations, DDL) or the session disconnects.
func (a *App) ColumnStats(sessionID, table, column string) (model.ColumnStats, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.ColumnStats{}, err
	}
	key := sessionID + "|" + table + "|" + column
	a.statsMu.Lock()
	if cached, ok := a.statsCache[key]; ok {
		a.statsMu.Unlock()
		cached.Cached = true
		return cached, nil
	}
	a.statsMu.Unlock()

	detail, err := s.schema.Describe(context.Background(), table)
	if err != nil {
		return model.ColumnStats{}, mapError(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	stats, err := query.ColumnStats(ctx, s.db, s.dialect, detail, column)
	if err != nil {
		return model.ColumnStats{}, mapError(err)
	}
	a.statsMu.Lock()
	if a.statsCache == nil {
		a.statsCache = map[string]model.ColumnStats{}
	}
	a.statsCache[key] = stats
	a.statsMu.Unlock()
	return stats, nil
}

func (a *App) clearStatsCache(sessionID string) {
	a.statsMu.Lock()
	defer a.statsMu.Unlock()
	prefix := sessionID + "|"
	for key := range a.statsCache {
		if strings.HasPrefix(key, prefix) {
			delete(a.statsCache, key)
		}
	}
}

// --- Progress events ---

// progressEmitter throttles Wails progress events to every 1000 rows
// or 100ms (forced emits always go through). No-op without a window
// context (tests).
type progressEmitter struct {
	app      *App
	event    string
	jobID    string
	lastRows int64
	lastEmit time.Time
}

func (a *App) newProgressEmitter(event, jobID string) *progressEmitter {
	return &progressEmitter{app: a, event: event, jobID: jobID}
}

func (e *progressEmitter) emit(rows, bytes int64, done bool, errText string) {
	if e.app.ctx == nil {
		return
	}
	force := done || errText != ""
	if !force && rows-e.lastRows < 1000 && time.Since(e.lastEmit) < 100*time.Millisecond {
		return
	}
	e.lastRows = rows
	e.lastEmit = time.Now()
	runtime.EventsEmit(e.app.ctx, e.event, model.ProgressEvent{
		JobID: e.jobID, Rows: rows, Bytes: bytes, Done: done, Error: errText,
	})
}

// jobError maps an export/backup failure, distinguishing cancellation.
func jobError(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if ctx.Err() == context.Canceled {
		return model.NewError("cancelled", "Job was cancelled", err.Error(), true)
	}
	if ctx.Err() == context.DeadlineExceeded {
		return model.NewError("query_timeout", "Job timed out and was cancelled", err.Error(), true)
	}
	return mapError(err)
}

// --- Export ---

// ExportData streams an export to req.FilePath, or asks with a native
// save dialog when FilePath is empty (desktop window only; cancelling
// the dialog returns an empty result and no error). Progress is
// emitted on "export:progress"; CancelJob(req.JobID) aborts. On any
// failure or cancellation the partial file is removed.
func (a *App) ExportData(sessionID string, req model.ExportRequest) (model.ExportResult, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.ExportResult{}, err
	}
	req.Format = strings.ToLower(strings.TrimSpace(req.Format))
	req.Scope = strings.ToLower(strings.TrimSpace(req.Scope))
	ext := req.Format
	switch req.Format {
	case "csv", "json", "ndjson", "sql", "xlsx":
	default:
		// Exporter plugin: format is "plugin:<id>"; the file
		// extension comes from the validated manifest.
		if !strings.HasPrefix(req.Format, "plugin:") {
			return model.ExportResult{}, model.NewError("invalid_export",
				"Unknown export format: "+req.Format,
				"expected csv, json, ndjson, sql, xlsx or plugin:<id>", false)
		}
		manifest, err := a.resolveExporterPlugin(req.Format)
		if err != nil {
			return model.ExportResult{}, err
		}
		ext = manifest.Exporter.Extension
	}
	switch req.Scope {
	case "page", "filtered", "query":
	default:
		return model.ExportResult{}, model.NewError("invalid_export",
			"Unknown export scope: "+req.Scope, "expected page, filtered or query", false)
	}
	if req.JobID == "" {
		req.JobID = fmt.Sprintf("export-%d", a.counter.Add(1))
	}
	if req.FilePath == "" {
		if a.ctx == nil {
			return model.ExportResult{}, model.NewError("unavailable",
				"Export needs a file path (save dialog only exists in the desktop window)", "", true)
		}
		path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
			Title:           "Export data",
			DefaultFilename: exportDefaultFilename(req, ext),
			Filters: []runtime.FileFilter{
				{DisplayName: strings.ToUpper(ext) + " files (*." + ext + ")",
					Pattern: "*." + ext},
				{DisplayName: "All files (*.*)", Pattern: "*.*"},
			},
			CanCreateDirectories: true,
		})
		if err != nil {
			return model.ExportResult{}, mapError(err)
		}
		if path == "" {
			return model.ExportResult{}, nil // user cancelled the dialog
		}
		req.FilePath = path
	}
	return a.exportToPath(s, req)
}

func exportDefaultFilename(req model.ExportRequest, ext string) string {
	base := req.Table
	if base == "" {
		base = req.Page.Table
	}
	if base == "" {
		base = "query-result"
	}
	return sanitizeFilename(base) + "-" +
		time.Now().Format("20060102-150405") + "." + ext
}

func sanitizeFilename(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z',
			r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-.")
	if out == "" {
		return "export"
	}
	return out
}

// exportSource is a prepared row stream: columns plus an iterate
// function feeding raw rows to emit until exhausted or emit fails.
type exportSource struct {
	columns  []model.ColumnInfo
	sqlTable string
	iterate  func(emit func(raw []any) error) error
}

func (a *App) exportToPath(s *session, req model.ExportRequest) (model.ExportResult, error) {
	ctx, unregister := a.registerCancel(req.JobID)
	defer unregister()
	progress := a.newProgressEmitter("export:progress", req.JobID)

	// Exports are reads: replica when connected (preflight ping;
	// a streaming export cannot retry mid-file, so a replica that
	// dies mid-export fails the export and the partial file is
	// removed, like any other export failure).
	exportDB, exportDialect, routedTo, routingNote := s.exportTarget()
	source, err := a.prepareExportSource(ctx, s, req, exportDB, exportDialect)
	if err != nil {
		mapped := jobError(ctx, err)
		progress.emit(0, 0, false, mapped.Error())
		return model.ExportResult{}, mapped
	}
	// rowStream is the shared shape of export.Stream and
	// plugin.ExporterStream.
	type rowStream interface {
		WriteRow(raw []any) error
		Close() error
		Flush() error
		Bytes() int64
	}
	var exporterManifest *plugin.Manifest
	if strings.HasPrefix(req.Format, "plugin:") {
		manifest, err := a.resolveExporterPlugin(req.Format)
		if err != nil {
			progress.emit(0, 0, false, err.Error())
			return model.ExportResult{}, err
		}
		exporterManifest = &manifest
		// Validate templates against the actual columns before
		// creating the file (unknown {{col:…}} fails cleanly).
		if _, err := plugin.NewExporterStream(io.Discard, manifest,
			exportDialect, source.sqlTable, source.columns); err != nil {
			mapped := mapError(err)
			progress.emit(0, 0, false, mapped.Error())
			return model.ExportResult{}, mapped
		}
	}
	file, err := os.Create(req.FilePath)
	if err != nil {
		mapped := mapError(err)
		progress.emit(0, 0, false, mapped.Error())
		return model.ExportResult{}, mapped
	}
	var stream rowStream
	if exporterManifest != nil {
		stream, err = plugin.NewExporterStream(file, *exporterManifest,
			exportDialect, source.sqlTable, source.columns)
	} else {
		stream, err = export.New(file, req.Format, exportDialect, source.sqlTable, source.columns)
	}
	if err != nil {
		file.Close()
		os.Remove(req.FilePath)
		return model.ExportResult{}, mapError(err)
	}
	var written int64
	emit := func(raw []any) error {
		if err := stream.WriteRow(raw); err != nil {
			return err
		}
		written++
		if written%100 == 0 {
			progress.emit(written, stream.Bytes(), false, "")
		}
		return nil
	}
	runErr := source.iterate(emit)
	if runErr == nil {
		runErr = stream.Close()
	} else {
		_ = stream.Flush()
	}
	closeErr := file.Close()
	if runErr == nil {
		runErr = closeErr
	}
	if runErr != nil {
		// Partial exports are removed, never left looking complete.
		os.Remove(req.FilePath)
		mapped := jobError(ctx, runErr)
		progress.emit(written, 0, false, mapped.Error())
		return model.ExportResult{}, mapped
	}
	var bytes int64
	if info, err := os.Stat(req.FilePath); err == nil {
		bytes = info.Size()
	}
	progress.emit(written, bytes, true, "")
	return model.ExportResult{
		FilePath: req.FilePath, Rows: written, Bytes: bytes, Format: req.Format,
		RoutedTo: routedTo, RoutingNote: routingNote,
	}, nil
}

// prepareExportSource validates the scope and builds its row stream.
// The query scope runs its SELECT here so column names are known
// before the file is created; rows still stream one by one.
func (a *App) prepareExportSource(ctx context.Context, s *session, req model.ExportRequest, db *sql.DB, d drivers.Dialect) (*exportSource, error) {
	switch req.Scope {
	case "page", "filtered":
		table := req.Page.Table
		if table == "" {
			table = req.Table
		}
		if table == "" {
			return nil, model.NewError("invalid_export",
				"Export table is required for page/filtered scope", "", false)
		}
		detail, err := s.schema.Describe(ctx, table)
		if err != nil {
			return nil, err
		}
		pageReq := req.Page
		pageReq.Table = table
		if req.Scope == "page" {
			if pageReq.PageSize <= 0 {
				pageReq.PageSize = a.settings().DefaultPageSize
			}
			return &exportSource{
				columns: detail.Columns, sqlTable: table,
				iterate: func(emit func(raw []any) error) error {
					sqlText, args, err := query.BuildPageQuery(d, detail, pageReq)
					if err != nil {
						return err
					}
					rows, err := db.QueryContext(ctx, sqlText, args...)
					if err != nil {
						return err
					}
					defer rows.Close()
					// BuildPageQuery fetches pageSize+1 for hasMore;
					// the export is exactly the page.
					return scanRawRows(rows, pageReq.PageSize, emit)
				},
			}, nil
		}
		// Filtered: every matching row in one streaming query (no
		// LIMIT/OFFSET). The previous 1000-row offset-paged chunks
		// re-walked the table from the start for every chunk —
		// O(n^2/1000) row visits, ~5.5s for 200k SQLite rows.
		// Rows still stream one by one through scanRawRows, so
		// memory stays bounded; ctx cancellation aborts the query.
		return &exportSource{
			columns: detail.Columns, sqlTable: table,
			iterate: func(emit func(raw []any) error) error {
				sqlText, args, err := query.BuildFilteredQuery(d, detail, pageReq)
				if err != nil {
					return err
				}
				rows, err := db.QueryContext(ctx, sqlText, args...)
				if err != nil {
					return err
				}
				defer rows.Close()
				return scanRawRows(rows, -1, emit)
			},
		}, nil
	default: // query
		spans := query.SplitStatements(d.Name(), req.SQL)
		if len(spans) != 1 {
			return nil, model.NewError("invalid_export",
				"Query export needs exactly one SELECT statement", "", false)
		}
		sqlText := spans[0].SQL
		if d.Classify(sqlText) != drivers.KindSelect {
			return nil, model.NewError("invalid_export",
				"Query export only runs SELECT statements",
				"statement kind: "+string(d.Classify(sqlText)), false)
		}
		rows, err := db.QueryContext(ctx, sqlText)
		if err != nil {
			return nil, err
		}
		names, err := rows.Columns()
		if err != nil {
			rows.Close()
			return nil, err
		}
		columns := make([]model.ColumnInfo, len(names))
		for i, name := range names {
			columns[i] = model.ColumnInfo{Name: name}
		}
		sqlTable := req.Table
		if sqlTable == "" {
			sqlTable = "query_result"
		}
		return &exportSource{
			columns: columns, sqlTable: sqlTable,
			iterate: func(emit func(raw []any) error) error {
				defer rows.Close()
				return scanRawRows(rows, -1, emit)
			},
		}, nil
	}
}

// scanRawRows feeds up to limit rows (limit < 0: all) to emit.
func scanRawRows(rows *sql.Rows, limit int, emit func(raw []any) error) error {
	_, err := scanRawRowsCount(rows, limit, emit)
	return err
}

func scanRawRowsCount(rows *sql.Rows, limit int, emit func(raw []any) error) (int, error) {
	cols, err := rows.Columns()
	if err != nil {
		return 0, err
	}
	raw := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range raw {
		ptrs[i] = &raw[i]
	}
	n := 0
	for rows.Next() {
		if limit >= 0 && n >= limit {
			break
		}
		if err := rows.Scan(ptrs...); err != nil {
			return n, err
		}
		if err := emit(raw); err != nil {
			return n, err
		}
		n++
	}
	return n, rows.Err()
}

// --- Backup ---

// BackupDatabase dumps the whole session database to a file chosen
// with a native save dialog (default name
// <database>-YYYYMMDD-HHMMSS.sql, or .db for SQLite). Progress is
// emitted on "backup:progress"; CancelJob(jobID) aborts and the
// partial file is removed. Cancelling the dialog returns an empty
// result and no error. RestoreDatabase (phase7.go) loads dumps back.
func (a *App) BackupDatabase(sessionID, jobID string) (model.BackupResult, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.BackupResult{}, err
	}
	if a.ctx == nil {
		return model.BackupResult{}, model.NewError("unavailable",
			"Backup needs the save dialog, which only exists in the desktop window", "", true)
	}
	ext := "sql"
	if s.dialect.Name() == "sqlite" {
		ext = "db"
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Back up database",
		DefaultFilename: backupDefaultFilename(s.profile, ext),
		Filters: []runtime.FileFilter{
			{DisplayName: strings.ToUpper(ext) + " files (*." + ext + ")", Pattern: "*." + ext},
			{DisplayName: "All files (*.*)", Pattern: "*.*"},
		},
		CanCreateDirectories: true,
	})
	if err != nil {
		return model.BackupResult{}, mapError(err)
	}
	if path == "" {
		return model.BackupResult{}, nil // user cancelled the dialog
	}
	return a.backupToPath(s, jobID, path)
}

func backupDefaultFilename(profile model.Profile, ext string) string {
	base := profile.Database
	if base == "" && profile.Path != "" {
		base = strings.TrimSuffix(filepath.Base(profile.Path),
			filepath.Ext(profile.Path))
	}
	if base == "" {
		base = profile.Name
	}
	if base == "" {
		base = "database"
	}
	return sanitizeFilename(base) + "-" +
		time.Now().Format("20060102-150405") + "." + ext
}

// backupToPath is BackupDatabase with an explicit destination (tests,
// and the dialog path above).
func (a *App) backupToPath(s *session, jobID, path string) (model.BackupResult, error) {
	if jobID == "" {
		jobID = fmt.Sprintf("backup-%d", a.counter.Add(1))
	}
	ctx, unregister := a.registerCancel(jobID)
	defer unregister()
	progress := a.newProgressEmitter("backup:progress", jobID)
	result, err := backup.Dump(ctx, s.db, s.dialect, s.schema,
		s.profile.Path, path, func(rows, bytes int64) {
			progress.emit(rows, bytes, false, "")
		})
	if err != nil {
		mapped := jobError(ctx, err)
		progress.emit(result.Rows, 0, false, mapped.Error())
		return model.BackupResult{}, mapped
	}
	progress.emit(result.Rows, result.Bytes, true, "")
	return result, nil
}
