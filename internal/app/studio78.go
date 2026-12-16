package app

// Database Engineering Studio Phases 7+8 bound methods: import plan
// preview (Data Studio) and performance analysis (Performance
// Analyzer). Both are read-only: the plan preview writes nothing,
// and performance recommendations are copy-only SQL — the app never
// creates an index automatically (spec §4.10).

import (
	"strings"

	"dbquickbrowser/internal/csvimport"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/perfstats"
)

// PreviewImportPlan dry-runs an import mapping (transforms, type
// conversion, duplicate removal) and returns counts, row errors and
// a transformed sample without writing anything. Works for
// CSV/XLSX/JSON/Parquet; SQL dumps use PreviewRestore instead.
func (a *App) PreviewImportPlan(sessionID string, req model.CSVImportRequest) (model.ImportPlanPreview, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.ImportPlanPreview{}, err
	}
	if strings.TrimSpace(req.FilePath) == "" {
		return model.ImportPlanPreview{}, model.NewError("invalid_import",
			"Import file path is required — pick a file first", "", false)
	}
	plan, err := csvimport.PreviewPlan(req, s.dialect.Name())
	if err != nil {
		return model.ImportPlanPreview{}, mapError(err)
	}
	return plan, nil
}

// GetPerfAnalysis returns PerfStats plus evidence-ranked
// bottlenecks, local query-time statistics and the honest
// per-driver capability subset.
func (a *App) GetPerfAnalysis(sessionID string) (model.PerfAnalysis, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.PerfAnalysis{}, err
	}
	stats := a.collectPerf(s, "view")
	var entries []model.HistoryEntry
	if store, err := a.requireStore(); err == nil {
		entries, _ = store.ListHistory(500)
	}
	return model.PerfAnalysis{
		Stats:        stats,
		Bottlenecks:  perfstats.Bottlenecks(stats),
		QueryStats:   perfstats.QueryStats(entries),
		Capabilities: perfstats.Capabilities(stats.Driver),
	}, nil
}
