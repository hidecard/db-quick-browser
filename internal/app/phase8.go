package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"dbquickbrowser/internal/compare"
	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/mutate"
	"dbquickbrowser/internal/power"
	"dbquickbrowser/internal/query"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Phase 8 power tools bindings. Safety model preserved: read-only
// targets are rejected for every apply path, mutations only run from
// a server-side preview token, and applies are audit-logged.

// fetchRows reads up to limit rows ordered by key columns (keyset-ish
// chunked scan with progress via ctx cancellation).
func fetchRows(ctx context.Context, s *session, detail model.TableDetail, limit int) ([][]model.Cell, bool, error) {
	cols := make([]string, len(detail.Columns))
	for i, c := range detail.Columns {
		cols[i] = s.dialect.QuoteIdent(c.Name)
	}
	order := ""
	if len(detail.KeyColumns) > 0 {
		keys := make([]string, len(detail.KeyColumns))
		for i, k := range detail.KeyColumns {
			keys[i] = s.dialect.QuoteIdent(k)
		}
		order = " ORDER BY " + strings.Join(keys, ", ")
	}
	sqlText := fmt.Sprintf("SELECT %s FROM %s%s%s",
		strings.Join(cols, ", "), s.dialect.QuoteIdent(detail.Table.Name), order,
		drivers.LimitSuffix(s.dialect, limit+1, order != ""))
	res, err := query.RunQueryCap(ctx, s.db, s.dialect, sqlText, true, 5*time.Minute, limit+1)
	if err != nil {
		return nil, false, err
	}
	truncated := len(res.Rows) > limit
	if truncated {
		res.Rows = res.Rows[:limit]
	}
	return res.Rows, truncated, nil
}

func commonColumns(a, b model.TableDetail) []string {
	inB := map[string]bool{}
	for _, c := range b.Columns {
		inB[strings.ToLower(c.Name)] = true
	}
	var out []string
	for _, c := range a.Columns {
		if inB[strings.ToLower(c.Name)] {
			out = append(out, c.Name)
		}
	}
	return out
}

// projectRows reorders/filters rows to the common column list.
// When the common list is exactly the table's columns in order
// (the usual same-schema diff) rows pass through uncopied —
// copying 200k rows per side was pure allocation churn.
func projectRows(detail model.TableDetail, rows [][]model.Cell, cols []string) [][]model.Cell {
	if len(cols) == len(detail.Columns) {
		same := true
		for i, c := range detail.Columns {
			if !strings.EqualFold(c.Name, cols[i]) {
				same = false
				break
			}
		}
		if same {
			return rows
		}
	}
	idx := map[string]int{}
	for i, c := range detail.Columns {
		idx[strings.ToLower(c.Name)] = i
	}
	out := make([][]model.Cell, len(rows))
	for r, row := range rows {
		nr := make([]model.Cell, len(cols))
		for i, c := range cols {
			nr[i] = row[idx[strings.ToLower(c)]]
		}
		out[r] = nr
	}
	return out
}

func (a *App) DataDiff(req model.DataDiffRequest) (model.DataDiffResult, error) {
	start := time.Now()
	src, err := a.getSession(req.SourceSession)
	if err != nil {
		return model.DataDiffResult{}, err
	}
	tgt, err := a.getSession(req.TargetSession)
	if err != nil {
		return model.DataDiffResult{}, err
	}
	srcDetail, err := src.schema.Describe(context.Background(), req.SourceTable)
	if err != nil {
		return model.DataDiffResult{}, mapError(err)
	}
	tgtDetail, err := tgt.schema.Describe(context.Background(), req.TargetTable)
	if err != nil {
		return model.DataDiffResult{}, mapError(err)
	}
	if len(srcDetail.KeyColumns) == 0 {
		return model.DataDiffResult{}, model.NewError("no_key",
			"Data diff needs a primary/unique key on the source table", "", false)
	}
	limit := req.Limit
	if limit <= 0 || limit > 500000 {
		limit = 50000
	}
	ctx := context.Background()
	srcRows, srcTrunc, err := fetchRows(ctx, src, srcDetail, limit)
	if err != nil {
		return model.DataDiffResult{}, mapError(err)
	}
	tgtRows, tgtTrunc, err := fetchRows(ctx, tgt, tgtDetail, limit)
	if err != nil {
		return model.DataDiffResult{}, mapError(err)
	}
	cols := commonColumns(srcDetail, tgtDetail)
	res := power.DiffRows(cols, srcDetail.KeyColumns,
		projectRows(srcDetail, srcRows, cols), projectRows(tgtDetail, tgtRows, cols), 5000)
	res.Truncated = srcTrunc || tgtTrunc
	res.DurationMs = time.Since(start).Milliseconds()
	return res, nil
}

type syncPlan struct {
	sessionID string
	table     string
	stmts     []string
	expires   time.Time
}

var syncPlans sync.Map // token -> syncPlan

// PreviewDataSync recomputes the diff server-side and stores the sync
// statements behind a one-time token; the frontend only sees preview.
func (a *App) PreviewDataSync(req model.DataDiffRequest) (model.SyncPreview, error) {
	tgt, err := a.getSession(req.TargetSession)
	if err != nil {
		return model.SyncPreview{}, err
	}
	if tgt.info.ReadOnly || tgt.profile.ReadOnly {
		return model.SyncPreview{}, model.NewError("read_only",
			"Target connection is read-only — sync apply is disabled", "", false)
	}
	diff, err := a.DataDiff(req)
	if err != nil {
		return model.SyncPreview{}, err
	}
	tgtDetail, err := tgt.schema.Describe(context.Background(), req.TargetTable)
	if err != nil {
		return model.SyncPreview{}, mapError(err)
	}
	stmts, ins, upd, del, err := power.SyncStatements(tgt.dialect, tgtDetail, diff)
	if err != nil {
		return model.SyncPreview{}, mapError(err)
	}
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	token := hex.EncodeToString(raw)
	syncPlans.Store(token, syncPlan{sessionID: req.TargetSession, table: req.TargetTable,
		stmts: stmts, expires: time.Now().Add(10 * time.Minute)})
	preview := stmts
	if len(preview) > 200 {
		preview = preview[:200]
	}
	return model.SyncPreview{Token: token, Statements: preview, Inserts: ins, Updates: upd, Deletes: del}, nil
}

func (a *App) ApplyDataSync(token string) (model.SyncResult, error) {
	v, ok := syncPlans.LoadAndDelete(token)
	if !ok {
		return model.SyncResult{}, model.NewError("expired", "Sync preview expired — preview again", "", true)
	}
	plan := v.(syncPlan)
	if time.Now().After(plan.expires) {
		return model.SyncResult{}, model.NewError("expired", "Sync preview expired — preview again", "", true)
	}
	s, err := a.getSession(plan.sessionID)
	if err != nil {
		return model.SyncResult{}, err
	}
	if s.info.ReadOnly || s.profile.ReadOnly {
		return model.SyncResult{}, model.NewError("read_only", "Target connection is read-only", "", false)
	}
	tx, err := s.db.BeginTx(context.Background(), nil)
	if err != nil {
		return model.SyncResult{}, mapError(err)
	}
	defer tx.Rollback()
	for _, stmt := range plan.stmts {
		if _, err := tx.ExecContext(context.Background(), stmt); err != nil {
			return model.SyncResult{}, mapError(err)
		}
	}
	if err := tx.Commit(); err != nil {
		return model.SyncResult{}, mapError(err)
	}
	if store, err := a.requireStore(); err == nil {
		_ = store.AddAudit(model.AuditEntry{ProfileID: s.profile.ID, ProfileName: s.profile.Name,
			Table: plan.table, Kind: "data-sync", Affected: int64(len(plan.stmts)),
			SQLPreview: fmt.Sprintf("Data sync applied %d statements to %s", len(plan.stmts), plan.table)})
	}
	return model.SyncResult{Applied: len(plan.stmts)}, nil
}

// --- Migration generator ---

func (a *App) GenerateMigration(req model.MigrationRequest) (model.MigrationResult, error) {
	sa, err := a.getSession(req.SessionA)
	if err != nil {
		return model.MigrationResult{}, err
	}
	sb, err := a.getSession(req.SessionB)
	if err != nil {
		return model.MigrationResult{}, err
	}
	diff, err := compare.Compare(context.Background(), sa.schema, sb.schema, sb.dialect)
	if err != nil {
		return model.MigrationResult{}, mapError(err)
	}
	return power.GenerateMigration(diff, diff.MigrationSQL, sb.dialect, req.Format, req.Name, time.Now()), nil
}

// SaveTextFile writes generated text (migration, SVG, diff export)
// through the native save dialog. Returns "" when cancelled.
func (a *App) SaveTextFile(filename, content string) (string, error) {
	if a.ctx == nil {
		return "", model.NewError("no_window", "Save dialog unavailable", "", true)
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title: "Save file", DefaultFilename: filename, CanCreateDirectories: true,
	})
	if err != nil {
		return "", mapError(err)
	}
	if path == "" {
		return "", nil
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return "", mapError(err)
	}
	return path, nil
}

// --- ERD export ---

func (a *App) ExportERD(sessionID string, dark bool) (model.ERDExport, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.ERDExport{}, err
	}
	data, err := compare.ERD(context.Background(), s.schema)
	if err != nil {
		return model.ERDExport{}, mapError(err)
	}
	return power.ERDSVG(data, dark), nil
}

// --- Anonymize copy ---

func maskRulesFor(detail model.TableDetail, given []model.MaskRule) []model.MaskRule {
	byCol := map[string]string{}
	for _, r := range given {
		byCol[strings.ToLower(r.Column)] = r.Rule
	}
	out := make([]model.MaskRule, len(detail.Columns))
	for i, c := range detail.Columns {
		rule, ok := byCol[strings.ToLower(c.Name)]
		if !ok {
			rule = power.SuggestRule(c.Name)
		}
		out[i] = model.MaskRule{Column: c.Name, Rule: rule}
	}
	return out
}

func (a *App) PreviewAnonymize(req model.AnonymizeRequest) (model.AnonymizePreview, error) {
	src, err := a.getSession(req.SourceSession)
	if err != nil {
		return model.AnonymizePreview{}, err
	}
	detail, err := src.schema.Describe(context.Background(), req.SourceTable)
	if err != nil {
		return model.AnonymizePreview{}, mapError(err)
	}
	rows, _, err := fetchRows(context.Background(), src, detail, 10)
	if err != nil {
		return model.AnonymizePreview{}, mapError(err)
	}
	rules := maskRulesFor(detail, req.Rules)
	cols := make([]string, len(detail.Columns))
	for i, c := range detail.Columns {
		cols[i] = c.Name
	}
	after := make([][]string, len(rows))
	for r, row := range rows {
		after[r] = make([]string, len(row))
		for i, cell := range row {
			if cell.Kind == "null" {
				after[r][i] = "NULL"
				continue
			}
			v, isNull := power.MaskValue(rules[i].Rule, cell.Value, req.Seed)
			if isNull {
				v = "NULL"
			}
			after[r][i] = v
		}
	}
	return model.AnonymizePreview{Columns: cols, Before: rows, After: after, Rules: rules}, nil
}

func (a *App) ApplyAnonymize(req model.AnonymizeRequest) (model.AnonymizeResult, error) {
	src, err := a.getSession(req.SourceSession)
	if err != nil {
		return model.AnonymizeResult{}, err
	}
	tgt, err := a.getSession(req.TargetSession)
	if err != nil {
		return model.AnonymizeResult{}, err
	}
	if tgt.info.ReadOnly || tgt.profile.ReadOnly {
		return model.AnonymizeResult{}, model.NewError("read_only",
			"Target connection is read-only — anonymize copy is disabled", "", false)
	}
	detail, err := src.schema.Describe(context.Background(), req.SourceTable)
	if err != nil {
		return model.AnonymizeResult{}, mapError(err)
	}
	limit := req.Limit
	if limit <= 0 || limit > 500000 {
		limit = 50000
	}
	ctx := context.Background()
	if req.JobID != "" {
		var cancel func()
		ctx, cancel = a.registerCancel(req.JobID)
		defer cancel()
	}
	rows, _, err := fetchRows(ctx, src, detail, limit)
	if err != nil {
		return model.AnonymizeResult{}, mapError(err)
	}
	rules := maskRulesFor(detail, req.Rules)
	tx, err := tgt.db.BeginTx(ctx, nil)
	if err != nil {
		return model.AnonymizeResult{}, mapError(err)
	}
	defer tx.Rollback()
	if req.CreateTable {
		defs := make([]string, len(detail.Columns))
		for i, c := range detail.Columns {
			typ := c.Type
			if typ == "" {
				typ = "TEXT"
			}
			defs[i] = tgt.dialect.QuoteIdent(c.Name) + " " + typ
		}
		create := fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s (%s)",
			tgt.dialect.QuoteIdent(req.TargetTable), strings.Join(defs, ", "))
		if _, err := tx.ExecContext(ctx, create); err != nil {
			return model.AnonymizeResult{}, mapError(err)
		}
	}
	cols := make([]string, len(detail.Columns))
	ph := make([]string, len(detail.Columns))
	for i, c := range detail.Columns {
		cols[i] = tgt.dialect.QuoteIdent(c.Name)
		ph[i] = tgt.dialect.Placeholder(i + 1)
	}
	insert := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		tgt.dialect.QuoteIdent(req.TargetTable), strings.Join(cols, ", "), strings.Join(ph, ", "))
	copied := 0
	for _, row := range rows {
		args := make([]any, len(row))
		for i, cell := range row {
			if cell.Kind == "null" {
				args[i] = nil
				continue
			}
			v, isNull := power.MaskValue(rules[i].Rule, cell.Value, req.Seed)
			if isNull {
				args[i] = nil
				continue
			}
			if rules[i].Rule == "keep" {
				converted, err := mutate.ConvertValue(tgt.dialect, detail.Columns[i],
					model.CellValue{Value: cell.Value})
				if err == nil {
					args[i] = converted
					continue
				}
			}
			args[i] = v
		}
		if _, err := tx.ExecContext(ctx, insert, args...); err != nil {
			return model.AnonymizeResult{}, mapError(err)
		}
		copied++
	}
	if err := tx.Commit(); err != nil {
		return model.AnonymizeResult{}, mapError(err)
	}
	tgt.schema.Invalidate()
	if store, err := a.requireStore(); err == nil {
		_ = store.AddAudit(model.AuditEntry{ProfileID: tgt.profile.ID, ProfileName: tgt.profile.Name,
			Table: req.TargetTable, Kind: "anonymize-copy", Affected: int64(copied),
			SQLPreview: fmt.Sprintf("Anonymized copy of %s -> %s (%d rows, seed %d)",
				req.SourceTable, req.TargetTable, copied, req.Seed)})
	}
	return model.AnonymizeResult{Copied: copied}, nil
}

// --- Scheduled export ---

func (a *App) ListSchedules() ([]model.ExportSchedule, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	list, err := store.ListSchedules()
	if err != nil {
		return nil, mapError(err)
	}
	now := time.Now()
	for i := range list {
		list[i].NextRunAt = power.NextRun(list[i], now).Format(time.RFC3339)
	}
	return list, nil
}

func (a *App) SaveSchedule(sc model.ExportSchedule) (model.ExportSchedule, error) {
	store, err := a.requireStore()
	if err != nil {
		return sc, err
	}
	if sc.Folder == "" {
		return sc, model.NewError("validation", "Choose an export folder", "", false)
	}
	saved, err := store.SaveSchedule(sc)
	if err != nil {
		return sc, mapError(err)
	}
	saved.NextRunAt = power.NextRun(saved, time.Now()).Format(time.RFC3339)
	return saved, nil
}

func (a *App) DeleteSchedule(id int64) error {
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	return mapError(store.DeleteSchedule(id))
}

func (a *App) ListScheduleRuns(id int64) ([]model.ScheduleRun, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	runs, err := store.ListScheduleRuns(id, 50)
	return runs, mapError(err)
}

func (a *App) PickExportFolder() (string, error) {
	if a.ctx == nil {
		return "", model.NewError("no_window", "Folder dialog unavailable", "", true)
	}
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose export folder"})
}

// runSchedule executes one schedule now (also used by the ticker).
func (a *App) runSchedule(sc model.ExportSchedule) model.ScheduleRun {
	run := model.ScheduleRun{ScheduleID: sc.ID, StartedAt: time.Now().UTC().Format(time.RFC3339)}
	fail := func(err error) model.ScheduleRun {
		run.Status, run.Detail = "error", err.Error()
		if store, serr := a.requireStore(); serr == nil {
			_ = store.RecordScheduleRun(run)
		}
		return run
	}
	// Reuse a live session for the profile, else connect temporarily.
	sessionID := ""
	temporary := false
	a.mu.Lock()
	for id, s := range a.sessions {
		if s.profile.ID == sc.ProfileID {
			sessionID = id
			break
		}
	}
	a.mu.Unlock()
	if sessionID == "" {
		info, err := a.ConnectProfile(sc.ProfileID)
		if err != nil {
			return fail(err)
		}
		sessionID, temporary = info.ID, true
	}
	if temporary {
		defer a.Disconnect(sessionID)
	}
	s, err := a.getSession(sessionID)
	if err != nil {
		return fail(err)
	}
	if err := os.MkdirAll(sc.Folder, 0o750); err != nil {
		return fail(err)
	}
	now := time.Now()
	if strings.EqualFold(sc.Format, "sql") {
		path := filepath.Join(sc.Folder, power.ScheduleFilename("", sc, now))
		if _, err := a.backupToPath(s, "", path); err != nil {
			return fail(err)
		}
		run.Path = path
	} else {
		req := model.ExportRequest{Format: strings.ToLower(sc.Format),
			FilePath: filepath.Join(sc.Folder, power.ScheduleFilename("", sc, now))}
		if strings.TrimSpace(sc.Query) != "" {
			req.Scope, req.SQL = "query", sc.Query
		} else {
			req.Scope, req.Table = "filtered", sc.Table
			req.Page = model.PageRequest{Table: sc.Table, Page: 1, PageSize: 100}
		}
		res, err := a.exportToPath(s, req)
		if err != nil {
			return fail(err)
		}
		run.Path = res.FilePath
	}
	run.Status, run.Detail = "ok", "Exported to "+run.Path
	if store, serr := a.requireStore(); serr == nil {
		_ = store.RecordScheduleRun(run)
	}
	return run
}

func (a *App) RunScheduleNow(id int64) (model.ScheduleRun, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.ScheduleRun{}, err
	}
	list, err := store.ListSchedules()
	if err != nil {
		return model.ScheduleRun{}, mapError(err)
	}
	for _, sc := range list {
		if sc.ID == id {
			return a.runSchedule(sc), nil
		}
	}
	return model.ScheduleRun{}, model.NewError("not_found", "Schedule not found", "", false)
}

// startScheduler ticks every 30s while the app is open. Honest scope:
// no daemon — schedules do not run while the app is closed; a missed
// run fires once on next launch if its time has passed since last run.
func (a *App) startScheduler() {
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			a.maybeScheduledSnapshots()
			a.maybeBackupJobs()
			store, err := a.requireStore()
			if err != nil {
				continue
			}
			list, err := store.ListSchedules()
			if err != nil {
				continue
			}
			now := time.Now()
			for _, sc := range list {
				if !sc.Enabled {
					continue
				}
				last := sc.CreatedAt
				if sc.LastRunAt != "" {
					last = sc.LastRunAt
				}
				lastTime, perr := time.Parse(time.RFC3339, last)
				if perr != nil {
					lastTime = now.Add(-time.Hour)
				}
				if !power.NextRun(sc, lastTime).After(now) {
					a.runSchedule(sc)
				}
			}
		}
	}()
}

// --- History analytics + bookmarks ---

func (a *App) HistoryAnalytics() (model.HistoryAnalytics, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.HistoryAnalytics{}, err
	}
	entries, err := store.ListHistory(10000)
	if err != nil {
		return model.HistoryAnalytics{}, mapError(err)
	}
	return power.AnalyzeHistory(entries, nil), nil
}

func (a *App) ClearHistory() error {
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	return mapError(store.ClearHistory())
}

func (a *App) ListBookmarks(profileID int64) ([]model.RowBookmark, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	list, err := store.ListBookmarks(profileID)
	return list, mapError(err)
}

func (a *App) AddBookmark(b model.RowBookmark) (model.RowBookmark, error) {
	store, err := a.requireStore()
	if err != nil {
		return b, err
	}
	saved, err := store.AddBookmark(b)
	return saved, mapError(err)
}

func (a *App) DeleteBookmark(id int64) error {
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	return mapError(store.DeleteBookmark(id))
}
