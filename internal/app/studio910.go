package app

// Database Engineering Studio Phases 9+10 bound methods:
// Data Engineering pipelines (§4.11) and Testing Studio (§4.12).
//
// Safety: pipeline writes need an explicit confirm after preview,
// a read-only target session is refused, batches are structured
// parameterised INSERTs in transactions, retry is explicit only,
// and every run/retry/seed insert is audit-logged. SQL assertions
// are classifier-gated read-only; migration tests run on scratch
// SQLite only.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/fakedata"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/pipeline"
	"dbquickbrowser/internal/teststudio"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// --- Pipelines: CRUD ---

func (a *App) ListPipelines() ([]model.Pipeline, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	out, err := store.ListPipelines()
	return out, mapError(err)
}

func (a *App) SavePipeline(p model.Pipeline) (model.Pipeline, error) {
	if err := pipeline.Validate(p); err != nil {
		return model.Pipeline{}, mapError(err)
	}
	store, err := a.requireStore()
	if err != nil {
		return model.Pipeline{}, err
	}
	saved, err := store.SavePipeline(p)
	return saved, mapError(err)
}

func (a *App) DeletePipeline(id int64) error {
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	return mapError(store.DeletePipeline(id))
}

func (a *App) ListPipelineRuns(pipelineID int64) ([]model.PipelineRun, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	out, err := store.ListPipelineRuns(pipelineID, 50)
	return out, mapError(err)
}

// pipelineSource resolves the source side: a connected session's
// table, or a data file (CSV/JSON/Parquet/SQL dump).
func (a *App) pipelineSource(ctx context.Context, p model.Pipeline, sourceSessionID string) (pipeline.Source, error) {
	if p.Source.Kind == "file" {
		return pipeline.ReadFileSource(p.Source)
	}
	s, err := a.getSession(sourceSessionID)
	if err != nil {
		return pipeline.Source{}, model.NewError("session_not_found",
			"Connect the source connection first, then preview/run the pipeline", "", false)
	}
	return pipeline.ReadTableSource(ctx, s.db, s.dialect, p.Source.Table, p.Mappings)
}

func (a *App) pipelineTarget(p model.Pipeline, targetSessionID string) (*session, drivers.Dialect, error) {
	if p.Target.Kind == "file" {
		dialect, _ := drivers.For(model.Profile{Driver: "sqlite"})
		return nil, dialect, nil // preview dialect only
	}
	s, err := a.getSession(targetSessionID)
	if err != nil {
		return nil, nil, model.NewError("session_not_found",
			"Connect the target connection first, then preview/run the pipeline", "", false)
	}
	return s, s.dialect, nil
}

// PreviewPipeline is the dry run: mapped/transformed/validated
// sample, counts, errors, type mapping and the parameterised INSERT
// preview. Nothing is written.
func (a *App) PreviewPipeline(p model.Pipeline, sourceSessionID, targetSessionID string) (model.PipelinePreview, error) {
	if err := pipeline.Validate(p); err != nil {
		return model.PipelinePreview{}, mapError(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	src, err := a.pipelineSource(ctx, p, sourceSessionID)
	if err != nil {
		return model.PipelinePreview{}, mapError(err)
	}
	_, dialect, err := a.pipelineTarget(p, targetSessionID)
	if err != nil {
		return model.PipelinePreview{}, mapError(err)
	}
	preview, err := pipeline.Preview(p, src, dialect)
	return preview, mapError(err)
}

// RunPipeline executes after the confirm preview (confirm must be
// true). Progress is emitted on "pipeline:progress"; PausePipeline
// pauses between batches and CancelJob(jobID) cancels between
// batches (committed batches stay committed and are reported).
func (a *App) RunPipeline(jobID string, p model.Pipeline, sourceSessionID, targetSessionID string, confirm bool) (model.PipelineRun, error) {
	if !confirm {
		return model.PipelineRun{}, model.NewError("confirm_required",
			"Preview the pipeline and confirm before running — writes never start without the confirm step", "", false)
	}
	if err := pipeline.Validate(p); err != nil {
		return model.PipelineRun{}, mapError(err)
	}
	target, dialect, err := a.pipelineTarget(p, targetSessionID)
	if err != nil {
		return model.PipelineRun{}, mapError(err)
	}
	if target != nil && target.profile.ReadOnly {
		return model.PipelineRun{}, model.NewError("read_only",
			"Target connection "+target.profile.Name+" is read-only — pipeline writes are refused", "", false)
	}
	if jobID == "" {
		jobID = "pipeline"
	}
	ctx, unregister := a.registerCancel(jobID)
	defer unregister()
	src, err := a.pipelineSource(ctx, p, sourceSessionID)
	if err != nil {
		return model.PipelineRun{}, mapError(err)
	}
	control := &pipeline.Control{}
	a.pipeMu.Lock()
	if a.pipeControls == nil {
		a.pipeControls = map[string]*pipeline.Control{}
	}
	a.pipeControls[jobID] = control
	a.pipeMu.Unlock()
	defer func() {
		a.pipeMu.Lock()
		delete(a.pipeControls, jobID)
		a.pipeMu.Unlock()
	}()
	emitter := a.newProgressEmitter("pipeline:progress", jobID)
	var run model.PipelineRun
	if target != nil {
		run = pipeline.Run(ctx, p, src, target.db, dialect, target.profile.ReadOnly, control,
			func(done, total int) { emitter.emit(int64(done), int64(total), false, "") })
	} else {
		run = pipeline.Run(ctx, p, src, nil, dialect, false, control,
			func(done, total int) { emitter.emit(int64(done), int64(total), false, "") })
	}
	emitter.emit(int64(run.Inserted), int64(run.Scanned), true, run.Error)
	if store, err := a.requireStore(); err == nil {
		if saved, err := store.SavePipelineRun(run); err == nil {
			run = saved
		}
		profileID, profileName := int64(0), ""
		if target != nil {
			profileID, profileName = target.profile.ID, target.profile.Name
		}
		_ = store.AddAudit(model.AuditEntry{
			ProfileID: profileID, ProfileName: profileName, Table: p.Target.Table,
			Kind: "pipeline-run", Affected: int64(run.Inserted),
			SQLPreview: fmt.Sprintf("Pipeline %q %s: scanned %d, inserted %d, skipped %d (%s)",
				p.Name, run.Status, run.Scanned, run.Inserted, run.Skipped, pipeline.InsertSQLPreview(p, dialect)),
		})
	}
	return run, nil
}

// PausePipeline pauses/resumes a running pipeline between batches.
func (a *App) PausePipeline(jobID string, paused bool) error {
	a.pipeMu.Lock()
	control := a.pipeControls[jobID]
	a.pipeMu.Unlock()
	if control == nil {
		return model.NewError("job_not_found", "No running pipeline with that job id", "", false)
	}
	if paused {
		control.Pause()
	} else {
		control.Resume()
	}
	return nil
}

// RetryPipelineBatch explicitly retries one failed batch of a stored
// run. This is the only retry path — writes are never auto-retried.
func (a *App) RetryPipelineBatch(runID int64, batchIndex int, targetSessionID string, confirm bool) (model.PipelineRun, error) {
	if !confirm {
		return model.PipelineRun{}, model.NewError("confirm_required",
			"Confirm the explicit retry of the failed batch", "", false)
	}
	store, err := a.requireStore()
	if err != nil {
		return model.PipelineRun{}, err
	}
	run, err := store.GetPipelineRun(runID)
	if err != nil {
		return model.PipelineRun{}, mapError(err)
	}
	p, err := store.GetPipeline(run.PipelineID)
	if err != nil {
		return model.PipelineRun{}, model.NewError("pipeline_not_found",
			"The pipeline definition was deleted — recreate it before retrying", "", false)
	}
	if batchIndex < 0 || batchIndex >= len(run.Batches) {
		return model.PipelineRun{}, model.NewError("invalid_pipeline", "Batch index out of range", "", false)
	}
	target, dialect, err := a.pipelineTarget(p, targetSessionID)
	if err != nil {
		return model.PipelineRun{}, mapError(err)
	}
	if target == nil {
		return model.PipelineRun{}, model.NewError("invalid_pipeline",
			"File-target pipelines are re-run, not batch-retried", "", false)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	batch, err := pipeline.RetryBatch(ctx, p, run.Batches[batchIndex], target.db, dialect, target.profile.ReadOnly)
	if err != nil {
		return model.PipelineRun{}, mapError(err)
	}
	run.Batches[batchIndex] = batch
	if batch.Status == "ok" {
		run.Inserted += batch.Inserted
		stillFailed := false
		for _, b := range run.Batches {
			if b.Status == "failed" {
				stillFailed = true
			}
		}
		if !stillFailed {
			run.Status = "ok"
			run.Error = ""
		}
	}
	if err := store.UpdatePipelineRun(run); err != nil {
		return model.PipelineRun{}, mapError(err)
	}
	_ = store.AddAudit(model.AuditEntry{
		ProfileID: target.profile.ID, ProfileName: target.profile.Name, Table: p.Target.Table,
		Kind: "pipeline-retry", Affected: int64(batch.Inserted),
		SQLPreview: fmt.Sprintf("Explicit retry of pipeline %q batch %d: %s", p.Name, batchIndex+1, batch.Status),
	})
	// Never send payloads to the frontend.
	for i := range run.Batches {
		run.Batches[i].PayloadJSON = ""
	}
	return run, nil
}

// ExportPipelineToProject writes pipelines/<name>.json into a
// project folder; ImportPipelineFromProject reads one back.
func (a *App) ExportPipelineToProject(projectDir string, p model.Pipeline) (string, error) {
	if err := pipeline.Validate(p); err != nil {
		return "", mapError(err)
	}
	text, err := pipeline.ExportJSON(p)
	if err != nil {
		return "", mapError(err)
	}
	dir := filepath.Join(projectDir, "pipelines")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", mapError(err)
	}
	path := filepath.Join(dir, slugName(p.Name)+".json")
	if err := os.WriteFile(path, []byte(text+"\n"), 0o600); err != nil {
		return "", mapError(err)
	}
	return path, nil
}

func (a *App) ImportPipelineFromProject(path string) (model.Pipeline, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return model.Pipeline{}, mapError(err)
	}
	p, err := pipeline.ParseJSON(string(data))
	if err != nil {
		return model.Pipeline{}, mapError(err)
	}
	return a.SavePipeline(p)
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

func slugName(name string) string {
	slug := slugRe.ReplaceAllString(strings.ToLower(strings.TrimSpace(name)), "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		return "pipeline"
	}
	return slug
}

// --- Testing Studio: suites ---

func (a *App) ListTestSuites() ([]model.TestSuite, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	out, err := store.ListTestSuites()
	return out, mapError(err)
}

func (a *App) SaveTestSuite(suite model.TestSuite) (model.TestSuite, error) {
	if err := teststudio.ValidateSuite(suite); err != nil {
		return model.TestSuite{}, mapError(err)
	}
	store, err := a.requireStore()
	if err != nil {
		return model.TestSuite{}, err
	}
	saved, err := store.SaveTestSuite(suite)
	return saved, mapError(err)
}

func (a *App) DeleteTestSuite(id int64) error {
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	return mapError(store.DeleteTestSuite(id))
}

func (a *App) ListTestReports(suiteID int64) ([]model.TestReport, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	out, err := store.ListTestReports(suiteID, 50)
	return out, mapError(err)
}

// RunTestSuite runs a suite read-only against the connected session
// (migration tests use scratch SQLite) and stores the report.
func (a *App) RunTestSuite(sessionID string, suite model.TestSuite) (model.TestReport, error) {
	if err := teststudio.ValidateSuite(suite); err != nil {
		return model.TestReport{}, mapError(err)
	}
	s, err := a.getSession(sessionID)
	if err != nil {
		// Migration-only suites can run without a connection.
		needsDB := false
		for _, t := range suite.Tests {
			if t.Enabled && t.Kind != "migration" {
				needsDB = true
			}
		}
		if needsDB {
			return model.TestReport{}, model.NewError("session_not_found",
				"Connect a connection first, then run the test suite", "", false)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		dialect, _ := drivers.For(model.Profile{Driver: "sqlite"})
		report := teststudio.RunSuite(ctx, suite, nil, dialect, "")
		return a.storeTestReport(report), nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	report := teststudio.RunSuite(ctx, suite, s.db, s.dialect, s.profile.Name)
	return a.storeTestReport(report), nil
}

func (a *App) storeTestReport(report model.TestReport) model.TestReport {
	if store, err := a.requireStore(); err == nil {
		if saved, err := store.SaveTestReport(report); err == nil {
			return saved
		}
	}
	return report
}

// ExportTestReport renders a report as HTML or JSON text (the UI
// saves it through SaveTextFile).
func (a *App) ExportTestReport(report model.TestReport, format string) (string, error) {
	switch strings.ToLower(format) {
	case "html":
		return teststudio.ReportHTML(report), nil
	case "json", "":
		text, err := teststudio.ReportJSON(report)
		return text, mapError(err)
	default:
		return "", model.NewError("invalid_format", "Report format must be html or json", "", false)
	}
}

func (a *App) ExportTestSuiteToProject(projectDir string, suite model.TestSuite) (string, error) {
	if err := teststudio.ValidateSuite(suite); err != nil {
		return "", mapError(err)
	}
	text, err := teststudio.ExportJSON(suite)
	if err != nil {
		return "", mapError(err)
	}
	dir := filepath.Join(projectDir, "tests")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", mapError(err)
	}
	path := filepath.Join(dir, slugName(suite.Name)+".json")
	if err := os.WriteFile(path, []byte(text+"\n"), 0o600); err != nil {
		return "", mapError(err)
	}
	return path, nil
}

func (a *App) ImportTestSuiteFromProject(path string) (model.TestSuite, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return model.TestSuite{}, mapError(err)
	}
	suite, err := teststudio.ParseJSON(string(data))
	if err != nil {
		return model.TestSuite{}, mapError(err)
	}
	return a.SaveTestSuite(suite)
}

// --- Seed / test data generator ---

// PreviewSeed shows deterministic fake rows (Myanmar names) for a
// seed profile without inserting.
func (a *App) PreviewSeed(sessionID string, seed model.SeedProfile) (model.FakePreview, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.FakePreview{}, err
	}
	detail, err := s.schema.Describe(context.Background(), seed.Table)
	if err != nil {
		return model.FakePreview{}, mapError(err)
	}
	ctx, cancel := s.queryContext()
	defer cancel()
	preview, err := fakedata.Preview(ctx, s.db, s.dialect, detail, model.FakeRequest{
		SessionID: sessionID, Table: seed.Table, Count: seed.Count, Seed: seed.Seed,
	})
	return preview, mapError(err)
}

// InsertSeed inserts seed rows after the preview confirm. Read-only
// sessions are refused; the insert is audit-logged.
func (a *App) InsertSeed(sessionID string, seed model.SeedProfile, confirm bool) (model.FakeResult, error) {
	if !confirm {
		return model.FakeResult{}, model.NewError("confirm_required",
			"Preview the seed rows and confirm before inserting", "", false)
	}
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.FakeResult{}, err
	}
	if s.profile.ReadOnly {
		return model.FakeResult{}, model.NewError("read_only",
			"Connection "+s.profile.Name+" is read-only — seed insert refused", "", false)
	}
	detail, err := s.schema.Describe(context.Background(), seed.Table)
	if err != nil {
		return model.FakeResult{}, mapError(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	result, err := fakedata.Generate(ctx, s.db, s.dialect, detail, model.FakeRequest{
		SessionID: sessionID, Table: seed.Table, Count: seed.Count, Seed: seed.Seed,
	}, false, nil)
	if err != nil {
		return model.FakeResult{}, mapError(err)
	}
	if store, err := a.requireStore(); err == nil {
		_ = store.AddAudit(model.AuditEntry{
			ProfileID: s.profile.ID, ProfileName: s.profile.Name, Table: seed.Table,
			Kind: "seed-insert", Affected: int64(result.Inserted),
			SQLPreview: fmt.Sprintf("Seed profile %q inserted %d deterministic row(s) (seed %d)", seed.Name, result.Inserted, seed.Seed),
		})
	}
	return result, nil
}

// PickPipelineFile opens the native picker for a pipeline source file.
func (a *App) PickPipelineFile() (string, error) {
	if a.ctx == nil {
		return "", model.NewError("no_window", "File dialog unavailable", "", true)
	}
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Choose pipeline source file",
		Filters: []runtime.FileFilter{
			{DisplayName: "Data files (CSV, JSON, Parquet, SQL dump)", Pattern: "*.csv;*.json;*.ndjson;*.parquet;*.sql"},
		},
	})
}
