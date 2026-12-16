package app

// Studio Phases 5/6 bound methods: Schema Comparison Studio and
// Migration Studio (docs/STUDIO_SPEC.md §4.7-§4.8).
//
// Safety model: comparison and plan generation are read-only.
// Execution requires a saved migration (checksum re-verified), a
// writable target session (read-only refused here, not just in the
// UI), typed confirmation of the target profile name (production
// targets included — no bypass), and writes audit + run history
// for every attempt, including failures.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"dbquickbrowser/internal/compare"
	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/migrations"
	"dbquickbrowser/internal/model"
)

type compareSideData struct {
	details   []model.TableDetail
	routines  []model.RoutineInfo
	label     string
	env       string
	driver    string
	profileID int64
	readOnly  bool
	session   *session // nil for snapshots
	note      string
}

func envOf(profile model.Profile) string {
	switch profile.Color {
	case "prod", "staging":
		return profile.Color
	default:
		return "local"
	}
}

// loadCompareSide resolves a session or snapshot side to schema
// details (+ routine inventory for live sessions).
func (a *App) loadCompareSide(side model.CompareSide) (compareSideData, error) {
	switch side.Kind {
	case "session":
		s, err := a.getSession(side.ID)
		if err != nil {
			return compareSideData{}, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		details, err := compare.Capture(ctx, s.schema)
		if err != nil {
			return compareSideData{}, mapError(err)
		}
		data := compareSideData{
			details: details, label: s.profile.Name, env: envOf(s.profile),
			driver: s.dialect.Name(), profileID: s.profile.ID,
			readOnly: s.profile.ReadOnly, session: s,
			routines: []model.RoutineInfo{},
		}
		if res, rerr := drivers.ListRoutines(ctx, s.dialect, s.db, s.profile.Schema); rerr == nil {
			data.routines = res.Routines
			data.note = res.Note
		} else {
			data.note = "Routine inventory unavailable for this connection."
		}
		return data, nil
	case "snapshot":
		id, err := strconv.ParseInt(side.ID, 10, 64)
		if err != nil {
			return compareSideData{}, model.NewError("invalid_snapshot", "Snapshot id is not a number", "", false)
		}
		store, err := a.requireStore()
		if err != nil {
			return compareSideData{}, err
		}
		snap, err := store.GetSchemaSnapshot(id)
		if err != nil {
			return compareSideData{}, mapError(err)
		}
		return compareSideData{
			details: snap.Tables, label: snap.Meta.Name + " (snapshot)",
			env: "snapshot", driver: snap.Meta.Driver, profileID: snap.Meta.ProfileID,
			routines: []model.RoutineInfo{},
			note:     "Snapshots store tables/views only; routines are not compared for snapshot sides.",
		}, nil
	default:
		return compareSideData{}, model.NewError("invalid_compare",
			"Compare side kind must be session or snapshot", "", false)
	}
}

func (a *App) comparePair(req model.StudioCompareRequest) (compareSideData, compareSideData, model.SchemaDiff, model.MigrationPlan, error) {
	source, err := a.loadCompareSide(req.Source)
	if err != nil {
		return source, compareSideData{}, model.SchemaDiff{}, model.MigrationPlan{}, err
	}
	target, err := a.loadCompareSide(req.Target)
	if err != nil {
		return source, target, model.SchemaDiff{}, model.MigrationPlan{}, err
	}
	dialect, err := drivers.For(model.Profile{Driver: target.driver})
	if err != nil {
		dialect, _ = drivers.For(model.Profile{Driver: "sqlite"})
	}
	diff := compare.DiffDetails(source.details, target.details, dialect)
	diff.RoutinesAdded, diff.RoutinesRemoved = compare.DiffRoutines(source.routines, target.routines)
	plan := migrations.Generate(source.details, target.details,
		diff.RoutinesAdded, diff.RoutinesRemoved, dialect, "preview", "preview", req.Ignored)
	return source, target, diff, plan, nil
}

// CompareStudio diffs source (desired) against target with routine
// inventory, environment labels and per-change ignore keys.
func (a *App) CompareStudio(req model.StudioCompareRequest) (model.StudioCompareResult, error) {
	source, target, diff, plan, err := a.comparePair(req)
	if err != nil {
		return model.StudioCompareResult{}, err
	}
	note := source.note
	if target.note != "" && target.note != note {
		note += " " + target.note
	}
	note += " Routine bodies and check constraints are not introspected; view definitions compare only where the driver exposes them."
	ignored := req.Ignored
	if ignored == nil {
		ignored = []string{}
	}
	return model.StudioCompareResult{
		Diff: diff, SourceLabel: source.label, TargetLabel: target.label,
		SourceEnv: source.env, TargetEnv: target.env,
		SourceDriver: source.driver, TargetDriver: target.driver,
		TargetReadOnly: target.readOnly, RoutinesNote: note,
		Changes: plan.Changes, Ignored: ignored,
	}, nil
}

// SaveComparison stores a comparison (diff + ignored keys) for
// reopening later.
func (a *App) SaveComparison(name string, req model.StudioCompareRequest) (model.SavedComparison, error) {
	source, target, diff, _, err := a.comparePair(req)
	if err != nil {
		return model.SavedComparison{}, err
	}
	store, err := a.requireStore()
	if err != nil {
		return model.SavedComparison{}, err
	}
	saved, err := store.SaveComparison(model.SavedComparison{
		Name: name, SourceLabel: source.label, TargetLabel: target.label,
		SourceEnv: source.env, TargetEnv: target.env,
		Ignored: req.Ignored, Diff: diff,
	})
	if err == nil {
		a.auditMigration(target, "comparison-save", 1, name+": "+source.label+" -> "+target.label)
	}
	return saved, mapError(err)
}

func (a *App) ListComparisons() ([]model.SavedComparison, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	out, err := store.ListComparisons()
	return out, mapError(err)
}

func (a *App) DeleteComparison(id int64) error {
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	return mapError(store.DeleteComparison(id))
}

// ComparisonReportHTML exports the HTML diff report (PDF via print).
func (a *App) ComparisonReportHTML(req model.StudioCompareRequest) (model.ComparisonReport, error) {
	source, target, diff, plan, err := a.comparePair(req)
	if err != nil {
		return model.ComparisonReport{}, err
	}
	html := migrations.ReportHTML(source.label, target.label, source.env, target.env,
		diff, plan.Changes, req.Ignored, time.Now())
	filename := "schema-compare-" + migrations.Slug(source.label) + "-to-" +
		migrations.Slug(target.label) + ".html"
	return model.ComparisonReport{Filename: filename, HTML: html}, nil
}

// GenerateMigrationPlan builds (but does not save) a versioned
// up/down plan from a comparison, honouring ignored changes.
func (a *App) GenerateMigrationPlan(req model.GeneratePlanRequest) (model.MigrationPlan, error) {
	source, target, diff, _, err := a.comparePair(model.StudioCompareRequest{
		Source: req.Source, Target: req.Target, Ignored: req.Ignored,
	})
	if err != nil {
		return model.MigrationPlan{}, err
	}
	dialect, err := drivers.For(model.Profile{Driver: target.driver})
	if err != nil {
		dialect, _ = drivers.For(model.Profile{Driver: "sqlite"})
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "sync " + target.label + " to " + source.label
	}
	plan := migrations.Generate(source.details, target.details,
		diff.RoutinesAdded, diff.RoutinesRemoved, dialect,
		name, migrations.Version(name, time.Now()), req.Ignored)
	plan.SourceLabel = source.label
	plan.TargetLabel = target.label
	return plan, nil
}

// SaveMigrationPlan regenerates the plan server-side (the frontend
// cannot smuggle edited SQL past the checksum) and stores it as a
// versioned migration. Duplicate version/checksum is refused.
func (a *App) SaveMigrationPlan(req model.GeneratePlanRequest) (model.SavedMigration, error) {
	source, target, diff, _, err := a.comparePair(model.StudioCompareRequest{
		Source: req.Source, Target: req.Target, Ignored: req.Ignored,
	})
	if err != nil {
		return model.SavedMigration{}, err
	}
	dialect, err := drivers.For(model.Profile{Driver: target.driver})
	if err != nil {
		dialect, _ = drivers.For(model.Profile{Driver: "sqlite"})
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "sync " + target.label + " to " + source.label
	}
	plan := migrations.Generate(source.details, target.details,
		diff.RoutinesAdded, diff.RoutinesRemoved, dialect,
		name, migrations.Version(name, time.Now()), req.Ignored)
	plan.SourceLabel = source.label
	plan.TargetLabel = target.label
	if len(plan.Changes) == 0 {
		return model.SavedMigration{}, model.NewError("empty_migration",
			"No changes to migrate — the target already matches the source (after ignored changes)", "", false)
	}
	store, err := a.requireStore()
	if err != nil {
		return model.SavedMigration{}, err
	}
	planJSON, _ := json.Marshal(plan)
	sourceJSON, _ := json.Marshal(source.details)
	targetJSON, _ := json.Marshal(target.details)
	saved, err := store.SaveMigration(model.SavedMigration{
		Version: plan.Version, Name: plan.Name,
		SourceLabel: source.label, TargetLabel: target.label,
		TargetProfileID: target.profileID, TargetDriver: target.driver,
		UpSQL: plan.UpSQL, DownSQL: plan.DownSQL, Checksum: plan.Checksum,
		Destructive: plan.Destructive, Irreversible: plan.Irreversible,
		Status: "pending", Ignored: plan.Ignored, Warnings: plan.Warnings,
		PlanJSON: string(planJSON), SourceSchemaJSON: string(sourceJSON),
		TargetSchemaJSON: string(targetJSON),
	})
	if err != nil {
		return model.SavedMigration{}, mapError(err)
	}
	saved.PlanJSON, saved.SourceSchemaJSON, saved.TargetSchemaJSON = "", "", ""
	a.auditMigration(target, "migration-save", 1,
		saved.Version+" "+saved.Name+" checksum "+saved.Checksum)
	return saved, nil
}

func (a *App) ListMigrations() ([]model.SavedMigration, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	out, err := store.ListMigrations()
	return out, mapError(err)
}

func (a *App) GetMigration(id int64) (model.SavedMigration, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.SavedMigration{}, err
	}
	out, err := store.GetMigration(id)
	out.PlanJSON, out.SourceSchemaJSON, out.TargetSchemaJSON = "", "", ""
	return out, mapError(err)
}

func (a *App) DeleteMigration(id int64) error {
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	return mapError(store.DeleteMigration(id))
}

func (a *App) ListMigrationRuns(migrationID int64) ([]model.MigrationRun, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	out, err := store.ListMigrationRuns(migrationID)
	return out, mapError(err)
}

// DriverSupportMatrix exposes the DDL-transaction matrix for the UI.
func (a *App) DriverSupportMatrix() []model.DriverSupport {
	return migrations.SupportMatrix()
}

// ExportMigrationFiles writes versioned up/down SQL files plus a
// checksum manifest into a folder the user chose.
func (a *App) ExportMigrationFiles(id int64, folder string) (model.MigrationExportResult, error) {
	folder = strings.TrimSpace(folder)
	if folder == "" {
		return model.MigrationExportResult{}, model.NewError("invalid_export",
			"Choose an export folder first", "", false)
	}
	store, err := a.requireStore()
	if err != nil {
		return model.MigrationExportResult{}, err
	}
	m, err := store.GetMigration(id)
	if err != nil {
		return model.MigrationExportResult{}, mapError(err)
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return model.MigrationExportResult{}, mapError(err)
	}
	files := []struct{ name, content string }{
		{m.Version + ".up.sql", m.UpSQL},
		{m.Version + ".down.sql", m.DownSQL},
		{m.Version + ".json", fmt.Sprintf(
			"{\n  \"version\": %q,\n  \"name\": %q,\n  \"checksumSha256\": %q,\n  \"targetDriver\": %q,\n  \"destructive\": %v,\n  \"irreversible\": %v\n}\n",
			m.Version, m.Name, m.Checksum, m.TargetDriver, m.Destructive, m.Irreversible)},
	}
	var written []string
	for _, f := range files {
		path := filepath.Join(folder, f.name)
		if err := os.WriteFile(path, []byte(f.content), 0o644); err != nil {
			return model.MigrationExportResult{}, mapError(err)
		}
		written = append(written, path)
	}
	a.auditMigration(compareSideData{profileID: m.TargetProfileID, label: m.TargetLabel},
		"migration-export", int64(len(written)), m.Version+" -> "+folder)
	return model.MigrationExportResult{Folder: folder, Files: written}, nil
}

func planOf(m model.SavedMigration) (model.MigrationPlan, error) {
	var plan model.MigrationPlan
	if err := json.Unmarshal([]byte(m.PlanJSON), &plan); err != nil {
		return plan, model.NewError("invalid_migration", "Saved migration plan is corrupt", err.Error(), false)
	}
	return plan, nil
}

// ValidateMigration checks checksum, read-only, prod target,
// destructive/irreversible/manual changes and driver support
// before execution. It never modifies anything.
func (a *App) ValidateMigration(id int64, sessionID string) (model.MigrationValidation, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.MigrationValidation{}, err
	}
	m, err := store.GetMigration(id)
	if err != nil {
		return model.MigrationValidation{}, mapError(err)
	}
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.MigrationValidation{}, err
	}
	return validateMigration(m, s), nil
}

func validateMigration(m model.SavedMigration, s *session) model.MigrationValidation {
	support := migrations.SupportFor(s.dialect.Name())
	v := model.MigrationValidation{
		Errors: []string{}, Warnings: append([]string{}, m.Warnings...),
		Destructive: m.Destructive, Irreversible: m.Irreversible,
		ReadOnly: s.profile.ReadOnly, ProdTarget: envOf(s.profile) == "prod",
		Support: support.Mode, SupportNote: support.Note,
	}
	v.ChecksumOK = migrations.Checksum(m.Version, m.Name, m.UpSQL, m.DownSQL) == m.Checksum
	if !v.ChecksumOK {
		v.Errors = append(v.Errors, "Checksum mismatch — the saved migration content was modified after generation. Regenerate it; execution is refused.")
	}
	if s.profile.ReadOnly {
		v.Errors = append(v.Errors, "Target connection is read-only — migration execution is refused.")
	}
	if m.TargetDriver != "" && m.TargetDriver != s.dialect.Name() {
		v.Errors = append(v.Errors, fmt.Sprintf(
			"Migration was generated for %s but the target session is %s. Regenerate against this target.",
			m.TargetDriver, s.dialect.Name()))
	}
	if plan, err := planOf(m); err == nil {
		manual := 0
		for _, c := range plan.Changes {
			if c.Manual {
				manual++
			}
		}
		if manual > 0 {
			v.Warnings = append(v.Warnings, fmt.Sprintf(
				"%d manual change(s) will not be executed; the verify re-diff will still report them.", manual))
		}
		if len(migrations.Statements(plan, "up")) == 0 {
			v.Errors = append(v.Errors, "Migration has no executable statements (all changes are manual).")
		}
	}
	if v.Destructive {
		v.Warnings = append(v.Warnings, "Destructive changes included (drops / narrowing). Typed confirmation and a checkpoint are strongly recommended.")
	}
	if v.ProdTarget {
		v.Warnings = append(v.Warnings, "Production target: type the profile name exactly to confirm.")
	}
	v.OK = len(v.Errors) == 0
	return v
}

func (a *App) auditMigration(target compareSideData, kind string, affected int64, preview string) {
	if store, err := a.requireStore(); err == nil {
		_ = store.AddAudit(model.AuditEntry{
			ProfileID: target.profileID, ProfileName: target.label,
			Table: "migration studio", Kind: kind, Affected: affected,
			SQLPreview: preview,
		})
	}
}

// checkpoint captures a schema snapshot and, for SQLite file
// targets, a file-copy backup next to the database file.
func (a *App) checkpoint(sessionID string, s *session, version string) string {
	parts := []string{}
	if snap, err := a.CaptureSchemaSnapshot(sessionID,
		"Before migration "+version+" "+time.Now().UTC().Format("2006-01-02 15:04")); err == nil {
		parts = append(parts, fmt.Sprintf("schema snapshot #%d (%s)", snap.ID, snap.Name))
	}
	if s.dialect.Name() == "sqlite" && s.profile.Path != "" {
		dst := s.profile.Path + ".migration-backup-" + time.Now().UTC().Format("20060102150405")
		if err := copyFileBytes(s.profile.Path, dst); err == nil {
			parts = append(parts, "SQLite file backup "+dst)
		} else {
			parts = append(parts, "SQLite file backup FAILED: "+err.Error())
		}
	}
	if len(parts) == 0 {
		return "checkpoint requested but nothing could be captured"
	}
	return strings.Join(parts, "; ")
}

func copyFileBytes(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// ExecuteMigration runs or rolls back a saved migration with all
// gates, checkpoint, statement log, verify re-diff, history and
// audit. A failed run is recorded (not hidden behind an error):
// the returned run carries status, log and recovery guidance.
func (a *App) ExecuteMigration(req model.ExecuteMigrationRequest) (model.MigrationRun, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.MigrationRun{}, err
	}
	m, err := store.GetMigration(req.MigrationID)
	if err != nil {
		return model.MigrationRun{}, mapError(err)
	}
	s, err := a.getSession(req.SessionID)
	if err != nil {
		return model.MigrationRun{}, err
	}
	direction := req.Direction
	if direction != "down" {
		direction = "up"
	}
	// Gates (backend-enforced, mirrored in UI).
	if s.profile.ReadOnly {
		return model.MigrationRun{}, model.NewError("read_only",
			"This connection is read-only — migration execution is refused", "", false)
	}
	if strings.TrimSpace(req.ConfirmText) != s.profile.Name {
		extra := ""
		if envOf(s.profile) == "prod" {
			extra = " This is a PRODUCTION target."
		}
		return model.MigrationRun{}, model.NewError("confirm_required",
			"Type the target profile name ("+s.profile.Name+") to confirm."+extra, "", false)
	}
	if v := validateMigration(m, s); !v.OK {
		return model.MigrationRun{}, model.NewError("migration_invalid",
			strings.Join(v.Errors, " "), "", false)
	}
	plan, err := planOf(m)
	if err != nil {
		return model.MigrationRun{}, err
	}
	stmts := migrations.Statements(plan, direction)
	if direction == "down" && len(stmts) == 0 {
		return model.MigrationRun{}, model.NewError("irreversible",
			"This migration has no executable down statements — it cannot be rolled back automatically", "", false)
	}

	run := model.MigrationRun{
		MigrationID: m.ID, Version: m.Version, Name: m.Name,
		ProfileID: s.profile.ID, ProfileName: s.profile.Name,
		Direction: direction, Log: []model.MigrationLogEntry{},
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if req.Checkpoint {
		run.Checkpoint = a.checkpoint(req.SessionID, s, m.Version)
	}
	ctx, cancel := context.WithTimeout(context.Background(),
		effectiveTimeout(s.profile, a.settings()))
	defer cancel()
	log, transactional, execErr := migrations.Execute(ctx, s.db, s.dialect.Name(), stmts)
	run.Log = log
	run.Transactional = transactional
	run.FinishedAt = time.Now().UTC().Format(time.RFC3339)
	s.schema.Invalidate()
	a.clearStatsCache(req.SessionID)

	applied := 0
	for _, entry := range log {
		if entry.Status == "ok" {
			applied++
		}
	}
	target := compareSideData{profileID: s.profile.ID, label: s.profile.Name}
	if execErr != nil {
		run.Status = "failed"
		run.Error = execErr.Error()
		appliedCount := applied
		if transactional {
			appliedCount = 0 // rolled back
		}
		run.Recovery = migrations.RecoveryGuidance(s.dialect.Name(), appliedCount, len(stmts), run.Checkpoint)
		_ = store.SetMigrationStatus(m.ID, "failed")
		saved, serr := store.AddMigrationRun(run)
		a.auditMigration(target, "migration-failed", int64(applied),
			m.Version+" "+direction+" failed: "+run.Error)
		if serr != nil {
			return run, mapError(serr)
		}
		return saved, nil
	}

	// Verify: re-diff target against the desired schema (source for
	// up, pre-migration target for down), excluding ignored keys.
	desiredJSON := m.SourceSchemaJSON
	if direction == "down" {
		desiredJSON = m.TargetSchemaJSON
	}
	var desired []model.TableDetail
	_ = json.Unmarshal([]byte(desiredJSON), &desired)
	verifyCtx, verifyCancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer verifyCancel()
	current, cerr := compare.Capture(verifyCtx, s.schema)
	if cerr != nil {
		run.Verify = "Verify re-diff could not run: " + cerr.Error()
		run.Remaining = -1
	} else {
		verifyPlan := migrations.Generate(desired, current, nil, nil, s.dialect, "verify", "verify", m.Ignored)
		run.Remaining = len(verifyPlan.Changes)
		if run.Remaining == 0 {
			run.Verify = "Verified: target now matches the desired schema (ignored changes excluded)."
		} else {
			names := []string{}
			for _, c := range verifyPlan.Changes {
				names = append(names, c.Summary)
			}
			run.Verify = fmt.Sprintf("Verify re-diff: %d change(s) still differ: %s",
				run.Remaining, strings.Join(names, "; "))
		}
	}
	if direction == "down" {
		run.Status = "rolled-back"
		_ = store.SetMigrationStatus(m.ID, "rolled-back")
	} else {
		run.Status = "applied"
		_ = store.SetMigrationStatus(m.ID, "applied")
	}
	saved, serr := store.AddMigrationRun(run)
	a.auditMigration(target, "migration-"+run.Status, int64(applied),
		m.Version+" "+direction+": "+run.Verify)
	if serr != nil {
		return run, mapError(serr)
	}
	return saved, nil
}
