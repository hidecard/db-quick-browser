package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"dbquickbrowser/internal/advisor"
	"dbquickbrowser/internal/ddl"
	"dbquickbrowser/internal/explain"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/perfstats"
	"dbquickbrowser/internal/restore"
	"dbquickbrowser/internal/updatecheck"
	"dbquickbrowser/internal/version"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Phase 7 bound methods: table designer/DDL, generic import aliases,
// restore, index advisor and update checks.

func (a *App) designerExisting(s *session, req model.DDLRequest) (*model.TableDetail, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tables, err := s.schema.Tables(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	exists := false
	canonical := req.Table
	for _, t := range tables {
		if strings.EqualFold(t.Name, req.Table) {
			exists, canonical = true, t.Name
			break
		}
	}
	if strings.EqualFold(req.Action, "create_table") {
		if !exists {
			return nil, nil
		}
		detail, err := s.schema.Describe(ctx, canonical)
		if err != nil {
			return nil, mapError(err)
		}
		return &detail, nil
	}
	if !exists {
		return nil, nil // ddl.Preview reports the missing table
	}
	detail, err := s.schema.Describe(ctx, canonical)
	if err != nil {
		return nil, mapError(err)
	}
	// Rename target must not already exist.
	if strings.EqualFold(req.Action, "rename_table") {
		for _, t := range tables {
			if strings.EqualFold(t.Name, req.NewName) && !strings.EqualFold(t.Name, req.Table) {
				return nil, model.NewError("invalid_ddl",
					"Table already exists: "+req.NewName, "", false)
			}
		}
	}
	return &detail, nil
}

// PreviewDDL generates designer DDL without executing it. Allowed on
// read-only sessions; ApplyDDL is the gate.
func (a *App) PreviewDDL(sessionID string, req model.DDLRequest) (model.DDLPreview, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.DDLPreview{}, err
	}
	existing, err := a.designerExisting(s, req)
	if err != nil {
		return model.DDLPreview{}, err
	}
	preview, err := ddl.Preview(s.dialect, req, existing)
	return preview, mapError(err)
}

// ApplyDDL applies a structured designer operation after regenerating
// and re-validating the preview server-side. Destructive operations
// require ConfirmText; read-only sessions are rejected. Success writes
// an audit entry and invalidates schema/stats caches.
func (a *App) ApplyDDL(sessionID string, req model.DDLRequest) (model.DDLResult, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.DDLResult{}, err
	}
	existing, err := a.designerExisting(s, req)
	if err != nil {
		return model.DDLResult{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(),
		effectiveTimeout(s.profile, a.settings()))
	defer cancel()
	preview, result, err := ddl.Apply(ctx, s.db, s.dialect, req, existing, s.profile.ReadOnly)
	if err != nil {
		return model.DDLResult{}, mapError(err)
	}
	s.schema.Invalidate()
	a.clearStatsCache(sessionID)
	if store, err := a.requireStore(); err == nil {
		_ = store.AddAudit(model.AuditEntry{
			ProfileID: s.profile.ID, ProfileName: s.profile.Name,
			Table: result.Table, Kind: "ddl", Affected: int64(result.Statements),
			SQLPreview: strings.Join(preview.Statements, "\n"),
		})
	}
	return result, nil
}

// --- Restore ---

// PickRestoreFile opens the native picker for a .sql dump or SQLite
// backup file. Returns "" on cancel.
func (a *App) PickRestoreFile() (string, error) {
	if a.ctx == nil {
		return "", model.NewError("unavailable",
			"File picker is only available in the desktop window", "", true)
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Restore from backup",
		Filters: []runtime.FileFilter{
			{DisplayName: "SQL dumps / SQLite backups (*.sql;*.db;*.sqlite)", Pattern: "*.sql;*.db;*.sqlite"},
			{DisplayName: "All files (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil {
		return "", mapError(err)
	}
	return path, nil
}

// PreviewRestore summarises a backup file against the target session
// without executing anything.
func (a *App) PreviewRestore(sessionID, filePath string) (model.RestorePreview, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.RestorePreview{}, err
	}
	preview, err := restore.Preview(filePath, s.dialect, s.profile)
	return preview, mapError(err)
}

// RestoreDatabase executes a confirmed restore. Progress is emitted on
// "restore:progress"; CancelJob(req.JobID) stops between statements
// (SQLite/PostgreSQL roll back; MySQL may be partially applied and the
// result says how far it got). Success writes an audit entry.
func (a *App) RestoreDatabase(sessionID string, req model.RestoreRequest) (model.RestoreResult, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.RestoreResult{}, err
	}
	if req.JobID == "" {
		req.JobID = fmt.Sprintf("restore-%d", a.counter.Add(1))
	}
	ctx, unregister := a.registerCancel(req.JobID)
	defer unregister()
	progress := a.newProgressEmitter("restore:progress", req.JobID)
	result, err := restore.Apply(ctx, s.db, s.dialect, s.profile, req,
		func(executed, total int64) { progress.emit(executed, total, false, "") })
	s.schema.Invalidate()
	a.clearStatsCache(sessionID)
	if err != nil {
		mapped := jobError(ctx, err)
		progress.emit(int64(result.Executed), int64(result.Total), false, mapped.Error())
		if result.Executed > 0 {
			if store, serr := a.requireStore(); serr == nil {
				_ = store.AddAudit(model.AuditEntry{
					ProfileID: s.profile.ID, ProfileName: s.profile.Name,
					Table: "(restore)", Kind: "restore", Affected: int64(result.Executed),
					SQLPreview: fmt.Sprintf("Restore from %s stopped after %d/%d statements: %s",
						req.FilePath, result.Executed, result.Total, mapped.Error()),
				})
			}
		}
		// Return the partial result alongside the error text in Error;
		// a non-nil binding error would discard the counts.
		result.Error = mapped.Error()
		return result, nil
	}
	progress.emit(int64(result.Executed), int64(result.Total), true, "")
	if store, err := a.requireStore(); err == nil {
		_ = store.AddAudit(model.AuditEntry{
			ProfileID: s.profile.ID, ProfileName: s.profile.Name,
			Table: "(restore)", Kind: "restore", Affected: int64(result.Executed),
			SQLPreview: fmt.Sprintf("Restored %s (%d statements)", req.FilePath, result.Executed),
		})
	}
	return result, nil
}

// --- Index advisor ---

// AnalyzeIndexes lists a table's indexes with usage/duplicate notes
// and FK-index suggestions.
func (a *App) AnalyzeIndexes(sessionID, table string) (model.IndexAnalysis, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.IndexAnalysis{}, err
	}
	detail, err := s.schema.Describe(context.Background(), table)
	if err != nil {
		return model.IndexAnalysis{}, mapError(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	analysis, err := advisor.AnalyzeTable(ctx, s.db, s.dialect, detail)
	return analysis, mapError(err)
}

// ExplainWithAdvice explains a statement and attaches index
// suggestions for any full/sequential scans in the plan.
func (a *App) ExplainWithAdvice(sessionID, sqlText string, analyze bool) (model.ExplainAdvice, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.ExplainAdvice{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(),
		effectiveTimeout(s.profile, a.settings()))
	defer cancel()
	result, err := explain.Explain(ctx, s.db, s.dialect, sqlText, analyze, s.profile.ReadOnly)
	if err != nil {
		return model.ExplainAdvice{}, jobError(ctx, err)
	}
	// Load metadata for scanned tables to validate suggested columns.
	details := map[string]*model.TableDetail{}
	var collect func(node *model.ExplainNode)
	collect = func(node *model.ExplainNode) {
		if node == nil {
			return
		}
		if node.Warning && node.Table != "" {
			if _, ok := details[node.Table]; !ok {
				if detail, err := s.schema.Describe(context.Background(), node.Table); err == nil {
					copied := detail
					details[node.Table] = &copied
				}
			}
		}
		for _, child := range node.Children {
			collect(child)
		}
	}
	collect(result.Root)
	suggestions := advisor.SuggestFromExplain(s.dialect, sqlText, result, details)
	return model.ExplainAdvice{
		Explain:     result,
		Suggestions: suggestions,
		Analysis:    perfstats.AnalyzePlan(result, suggestions),
	}, nil
}

// --- Update check ---

const lastUpdateCheckKey = "lastUpdateCheck"

// updateClient is replaceable in tests.
var updateClient = &updatecheck.Client{}

// CheckForUpdates checks GitHub Releases for a newer version.
// manual=false is the startup check: it respects the Settings toggle
// and runs at most once per day, and any failure (offline, rate
// limit) returns Checked=false with no error. manual=true always
// checks and surfaces failures. Nothing is downloaded or installed.
func (a *App) CheckForUpdates(manual bool) (model.UpdateInfo, error) {
	info := model.UpdateInfo{CurrentVersion: version.Current}
	store, _ := a.requireStore()
	if !manual {
		if !a.settings().CheckForUpdates {
			info.Message = "Automatic update checks are off."
			return info, nil
		}
		if store != nil {
			if last := store.GetSetting(lastUpdateCheckKey, ""); last != "" {
				if parsed, err := time.Parse(time.RFC3339, last); err == nil &&
					time.Since(parsed) < 24*time.Hour {
					info.Message = "Update check throttled (once per day)."
					return info, nil
				}
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	checked, err := updateClient.Check(ctx)
	if store != nil {
		_ = store.SetSetting(lastUpdateCheckKey, time.Now().UTC().Format(time.RFC3339))
	}
	if err != nil {
		if manual {
			return info, model.NewError("update_check_failed",
				"Could not check for updates — check your internet connection", err.Error(), true)
		}
		info.Message = "Update check failed silently."
		return info, nil
	}
	return checked, nil
}

// GetAppVersion returns the running version (single source:
// internal/version).
func (a *App) GetAppVersion() string {
	return version.Current
}
