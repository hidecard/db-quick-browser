package app

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"

	"dbquickbrowser/internal/compare"
	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/phase9"
	"dbquickbrowser/internal/power"
	"dbquickbrowser/internal/routing"
)

// Phase 9 Group A bindings: global search, data quality, schema
// docs, SQL notebooks, formatter/linter, geo preview, pgvector
// similarity and saved-query Git sync. Everything database-facing
// here is SELECT-only; the only writes are notebook/doc files the
// user asked for, saved-query import, and git commits in the chosen
// sync folder (never forced).

func (a *App) GlobalSearch(req model.GlobalSearchRequest) (model.GlobalSearchResult, error) {
	s, err := a.getSession(req.SessionID)
	if err != nil {
		return model.GlobalSearchResult{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if req.JobID != "" {
		jobCtx, unregister := a.registerCancel(req.JobID)
		defer unregister()
		var stop func()
		ctx, stop = context.WithTimeout(jobCtx, 60*time.Second)
		defer stop()
	}
	res, routedTo, note, err := runRead(s, routing.OpGlobalSearch, "",
		func(db *sql.DB, d drivers.Dialect) (model.GlobalSearchResult, error) {
			return phase9.GlobalSearch(ctx, db, d, s.schema, req.Term, req.LimitPerTable)
		})
	res.RoutedTo, res.RoutingNote = routedTo, note
	return res, mapError(err)
}

func (a *App) RunQualityChecks(sessionID, table string) (model.QualityReport, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.QualityReport{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	detail, err := s.schema.Describe(ctx, table)
	if err != nil {
		return model.QualityReport{}, mapError(err)
	}
	report, err := phase9.RunQualityChecks(ctx, s.db, s.dialect, detail)
	return report, mapError(err)
}

// ExportQualityReport renders a report the frontend already has as
// JSON/CSV text for SaveTextFile.
func (a *App) ExportQualityReport(report model.QualityReport, format string) (string, error) {
	text, err := phase9.QualityReportText(report, format)
	if err != nil {
		return "", model.NewError("validation", err.Error(), "", false)
	}
	return text, nil
}

func (a *App) GenerateSchemaDoc(sessionID, format string) (model.SchemaDoc, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.SchemaDoc{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	tables, err := s.schema.Tables(ctx)
	if err != nil {
		return model.SchemaDoc{}, mapError(err)
	}
	sort.Slice(tables, func(i, j int) bool { return tables[i].Name < tables[j].Name })
	if len(tables) > 1000 {
		tables = tables[:1000]
	}
	details := make([]model.TableDetail, 0, len(tables))
	for _, table := range tables {
		detail, err := s.schema.Describe(ctx, table.Name)
		if err != nil {
			return model.SchemaDoc{}, mapError(err)
		}
		details = append(details, detail)
	}
	erdSVG := ""
	if strings.EqualFold(format, "html") {
		if data, err := compare.ERD(ctx, s.schema); err == nil {
			erdSVG = power.ERDSVG(data, false).SVG
		}
	}
	title := s.profile.Name
	if title == "" {
		title = "Database schema"
	}
	doc, err := phase9.GenerateSchemaDoc(title+" schema", details, format, erdSVG, time.Now())
	if err != nil {
		return model.SchemaDoc{}, model.NewError("validation", err.Error(), "", false)
	}
	return doc, nil
}

// --- Notebook ---

// SaveNotebookFile writes a .dbqnb file; returns the path written
// (extension added when missing).
func (a *App) SaveNotebookFile(path string, nb model.Notebook) (string, error) {
	written, err := phase9.SaveNotebookFile(path, nb)
	if err != nil {
		return "", mapError(err)
	}
	return written, nil
}

func (a *App) LoadNotebookFile(path string) (model.Notebook, error) {
	nb, err := phase9.LoadNotebookFile(path)
	if err != nil {
		return model.Notebook{}, mapError(err)
	}
	return nb, nil
}

func (a *App) ExportNotebookHTML(nb model.Notebook, results []model.NotebookCellResult) (string, error) {
	content, err := phase9.ExportNotebookHTML(nb, results)
	if err != nil {
		return "", model.NewError("validation", err.Error(), "", false)
	}
	return content, nil
}

// --- Formatter + linter ---

func (a *App) FormatAndLint(sql string) (model.FormatLintResult, error) {
	return phase9.FormatAndLint(sql), nil
}

// --- Geo + vector ---

func (a *App) GetGeoPreview(sessionID, table, column string, limit int) (model.GeoPreview, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.GeoPreview{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	detail, err := s.schema.Describe(ctx, table)
	if err != nil {
		return model.GeoPreview{}, mapError(err)
	}
	preview, err := phase9.GetGeoPreview(ctx, s.db, s.dialect, detail, column, limit)
	return preview, mapError(err)
}

func (a *App) VectorSimilarity(req model.VectorSimilarityRequest) (model.VectorSimilarityResult, error) {
	s, err := a.getSession(req.SessionID)
	if err != nil {
		return model.VectorSimilarityResult{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	detail, err := s.schema.Describe(ctx, req.Table)
	if err != nil {
		return model.VectorSimilarityResult{}, mapError(err)
	}
	res, err := phase9.VectorSimilarity(ctx, s.db, s.dialect, detail, req)
	return res, mapError(err)
}

// --- Saved-query Git sync ---

func (a *App) GitSyncStatus(dir string) (model.GitSyncStatus, error) {
	status, err := phase9.GitSyncStatus(dir)
	return status, mapError(err)
}

func (a *App) GitSyncInit(dir, remote string) (model.GitSyncResult, error) {
	res, err := phase9.GitSyncInit(dir, remote)
	return res, mapError(err)
}

func (a *App) GitSyncPull(dir string) (model.GitSyncResult, error) {
	res, err := phase9.GitSyncPull(dir)
	return res, mapError(err)
}

func (a *App) GitSyncPush(dir, message string) (model.GitSyncResult, error) {
	res, err := phase9.GitSyncPush(dir, message)
	if err == nil {
		a.auditGitSync("git-push", res.Message)
	}
	return res, mapError(err)
}

func (a *App) ExportSavedQueriesToDir(dir string) (model.GitSyncResult, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.GitSyncResult{}, err
	}
	queries, err := store.ListSavedQueries()
	if err != nil {
		return model.GitSyncResult{}, mapError(err)
	}
	res, err := phase9.ExportSavedQueriesToDir(dir, queries)
	if err == nil {
		a.auditGitSync("git-export", res.Message)
	}
	return res, mapError(err)
}

// ImportSavedQueriesFromDir upserts .sql files into saved queries by
// name (case-insensitive): an existing query with the same name is
// updated, never duplicated; nothing is deleted.
func (a *App) ImportSavedQueriesFromDir(dir string) (model.GitSyncResult, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.GitSyncResult{}, err
	}
	queries, files, err := phase9.ImportSavedQueriesFromDir(dir)
	if err != nil {
		return model.GitSyncResult{}, mapError(err)
	}
	existing, err := store.ListSavedQueries()
	if err != nil {
		return model.GitSyncResult{}, mapError(err)
	}
	byName := map[string]model.SavedQuery{}
	for _, q := range existing {
		byName[strings.ToLower(q.Name)] = q
	}
	imported := 0
	for _, q := range queries {
		if old, ok := byName[strings.ToLower(q.Name)]; ok {
			q.ID = old.ID
			q.ProfileID = old.ProfileID
		}
		if _, err := store.SaveSavedQuery(q); err != nil {
			return model.GitSyncResult{}, mapError(err)
		}
		imported++
	}
	res := model.GitSyncResult{OK: true, Files: files, Count: imported,
		Message: fmt.Sprintf("Imported %d saved queries from %s", imported, dir)}
	a.auditGitSync("git-import", res.Message)
	return res, nil
}

func (a *App) auditGitSync(kind, message string) {
	if store, err := a.requireStore(); err == nil {
		_ = store.AddAudit(model.AuditEntry{Kind: kind, SQLPreview: message})
	}
}
