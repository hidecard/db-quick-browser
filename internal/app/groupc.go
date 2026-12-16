package app

// Hardening Group C bound methods: schema snapshot/versioning and the
// advanced query workspace. Safety: snapshots capture schema metadata
// only (never row data, works on read-only sessions); diffs/migration
// previews reuse compare + power.GenerateMigration and are never
// executed; rendered parameterized SQL runs only through the normal
// guarded runner in the frontend.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"dbquickbrowser/internal/compare"
	"dbquickbrowser/internal/drivers"
	"dbquickbrowser/internal/explain"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/power"
	"dbquickbrowser/internal/workspace"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const snapshotExportFormat = "dbqb-schema-snapshot"
const snapshotExportVersion = 1

// CaptureSchemaSnapshot stores the live session's schema metadata as a
// named, timestamped, hashed snapshot for its profile.
func (a *App) CaptureSchemaSnapshot(sessionID, name string) (model.SchemaSnapshotMeta, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.SchemaSnapshotMeta{}, err
	}
	store, err := a.requireStore()
	if err != nil {
		return model.SchemaSnapshotMeta{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	tables, err := compare.Capture(ctx, s.schema)
	if err != nil {
		return model.SchemaSnapshotMeta{}, mapError(err)
	}
	if strings.TrimSpace(name) == "" {
		name = time.Now().UTC().Format("2006-01-02 15:04") + " snapshot"
	}
	meta, err := store.SaveSchemaSnapshot(model.SchemaSnapshot{
		Meta: model.SchemaSnapshotMeta{
			ProfileID:   s.profile.ID,
			ProfileName: s.profile.Name,
			Name:        strings.TrimSpace(name),
			Driver:      s.profile.Driver,
			Database:    s.profile.Database,
			Hash:        compare.HashDetails(tables),
		},
		Tables: tables,
	})
	return meta, mapError(err)
}

// ListSchemaSnapshots returns snapshot metadata, newest first
// (profileID 0 = every profile). This is the history timeline data.
func (a *App) ListSchemaSnapshots(profileID int64) ([]model.SchemaSnapshotMeta, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	out, err := store.ListSchemaSnapshots(profileID)
	return out, mapError(err)
}

func (a *App) GetSchemaSnapshot(id int64) (model.SchemaSnapshot, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.SchemaSnapshot{}, err
	}
	out, err := store.GetSchemaSnapshot(id)
	return out, mapError(err)
}

func (a *App) DeleteSchemaSnapshot(id int64) error {
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	return mapError(store.DeleteSchemaSnapshot(id))
}

func (a *App) RenameSchemaSnapshot(id int64, name string) error {
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	return mapError(store.RenameSchemaSnapshot(id, name))
}

// snapshotPair loads two snapshots and the target dialect (from the
// target snapshot's stored driver, so diffs work offline).
func (a *App) snapshotPair(sourceID, targetID int64) (model.SchemaSnapshot, model.SchemaSnapshot, drivers.Dialect, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.SchemaSnapshot{}, model.SchemaSnapshot{}, nil, err
	}
	source, err := store.GetSchemaSnapshot(sourceID)
	if err != nil {
		return model.SchemaSnapshot{}, model.SchemaSnapshot{}, nil, mapError(err)
	}
	target, err := store.GetSchemaSnapshot(targetID)
	if err != nil {
		return model.SchemaSnapshot{}, model.SchemaSnapshot{}, nil, mapError(err)
	}
	dialect, err := drivers.For(model.Profile{Driver: target.Meta.Driver})
	if err != nil {
		// Imported snapshots from an unknown driver still diff; quote
		// with SQLite rules and let the preview header warn.
		dialect, _ = drivers.For(model.Profile{Driver: "sqlite"})
	}
	return source, target, dialect, nil
}

// DiffSchemaSnapshots diffs two stored snapshots (A = desired/source,
// B = target) reusing the live schema-compare engine.
func (a *App) DiffSchemaSnapshots(sourceID, targetID int64) (model.SchemaDiff, error) {
	source, target, dialect, err := a.snapshotPair(sourceID, targetID)
	if err != nil {
		return model.SchemaDiff{}, err
	}
	return compare.DiffDetails(source.Tables, target.Tables, dialect), nil
}

// SnapshotMigration renders a migration preview between two snapshots
// reusing the migration generator. Preview only — never executed.
func (a *App) SnapshotMigration(req model.SnapshotMigrationRequest) (model.MigrationResult, error) {
	source, target, dialect, err := a.snapshotPair(req.SourceID, req.TargetID)
	if err != nil {
		return model.MigrationResult{}, err
	}
	diff := compare.DiffDetails(source.Tables, target.Tables, dialect)
	name := req.Name
	if strings.TrimSpace(name) == "" {
		name = fmt.Sprintf("snapshot %s to %s", target.Meta.Name, source.Meta.Name)
	}
	return power.GenerateMigration(diff, diff.MigrationSQL, dialect, req.Format, name, time.Now()), nil
}

// ExportSchemaSnapshot returns the portable JSON for one snapshot
// (the frontend saves it via SaveTextFile).
func (a *App) ExportSchemaSnapshot(id int64) (string, error) {
	snap, err := a.GetSchemaSnapshot(id)
	if err != nil {
		return "", err
	}
	encoded, err := json.MarshalIndent(model.SnapshotExport{
		Format:     snapshotExportFormat,
		Version:    snapshotExportVersion,
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		Snapshot:   snap,
	}, "", "  ")
	if err != nil {
		return "", mapError(err)
	}
	return string(encoded), nil
}

// importSnapshotJSON validates and stores an exported snapshot. The
// hash is recomputed from the tables (a mismatched stored hash is
// noted, not trusted); profile linkage is kept only when the caller
// passes a profile that exists — imports otherwise land unlinked
// (profile 0) with their original profile name preserved.
func (a *App) importSnapshotJSON(text string, profileID int64) (model.SchemaSnapshotMeta, error) {
	var exported model.SnapshotExport
	if err := json.Unmarshal([]byte(text), &exported); err != nil {
		return model.SchemaSnapshotMeta{}, model.NewError("invalid_snapshot_file",
			"That file is not a Database Engineering Studio schema snapshot JSON", err.Error(), false)
	}
	if exported.Format != snapshotExportFormat {
		return model.SchemaSnapshotMeta{}, model.NewError("invalid_snapshot_file",
			"That file is not a Database Engineering Studio schema snapshot (missing format marker)", "", false)
	}
	if exported.Version > snapshotExportVersion {
		return model.SchemaSnapshotMeta{}, model.NewError("invalid_snapshot_file",
			fmt.Sprintf("Snapshot format version %d is newer than this app understands (%d) — update the app first",
				exported.Version, snapshotExportVersion), "", false)
	}
	snap := exported.Snapshot
	if snap.Tables == nil {
		snap.Tables = []model.TableDetail{}
	}
	computed := compare.HashDetails(snap.Tables)
	note := "imported"
	if snap.Meta.Hash != "" && snap.Meta.Hash != computed {
		note = "imported (stored hash did not match contents; recomputed)"
	}
	snap.Meta.Hash = computed
	snap.Meta.ID = 0
	snap.Meta.ImportedFrom = note
	if profileID != 0 {
		snap.Meta.ProfileID = profileID
	} else {
		snap.Meta.ProfileID = 0
	}
	if strings.TrimSpace(snap.Meta.Name) == "" {
		snap.Meta.Name = "Imported snapshot " + time.Now().UTC().Format("2006-01-02 15:04")
	}
	// Keep the original capture time when present; it is history.
	store, err := a.requireStore()
	if err != nil {
		return model.SchemaSnapshotMeta{}, err
	}
	meta, err := store.SaveSchemaSnapshot(snap)
	return meta, mapError(err)
}

// ImportSchemaSnapshotJSON imports pasted snapshot JSON.
func (a *App) ImportSchemaSnapshotJSON(text string, profileID int64) (model.SchemaSnapshotMeta, error) {
	return a.importSnapshotJSON(text, profileID)
}

// PickSnapshotFile opens the native picker for a snapshot JSON file.
func (a *App) PickSnapshotFile() (string, error) {
	if a.ctx == nil {
		return "", model.NewError("unavailable",
			"File picker is only available in the desktop window", "", true)
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Import schema snapshot",
		Filters: []runtime.FileFilter{
			{DisplayName: "Schema snapshot (*.json)", Pattern: "*.json"},
			{DisplayName: "All files (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil {
		return "", mapError(err)
	}
	return path, nil
}

// ImportSchemaSnapshotFile imports a snapshot JSON file by path
// (capped at 32 MiB — schema metadata, not data).
func (a *App) ImportSchemaSnapshotFile(path string, profileID int64) (model.SchemaSnapshotMeta, error) {
	info, err := os.Stat(path)
	if err != nil {
		return model.SchemaSnapshotMeta{}, mapError(err)
	}
	if info.Size() > 32<<20 {
		return model.SchemaSnapshotMeta{}, model.NewError("invalid_snapshot_file",
			"Snapshot file is larger than 32 MiB — schema snapshots hold metadata only", "", false)
	}
	content, err := os.ReadFile(path) // #nosec G304 -- user-picked local file, size-capped above
	if err != nil {
		return model.SchemaSnapshotMeta{}, mapError(err)
	}
	return a.importSnapshotJSON(string(content), profileID)
}

// --- Query workspace presets ---

func (a *App) ListQueryPresets() ([]model.QueryPreset, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	out, err := store.ListQueryPresets()
	return out, mapError(err)
}

func (a *App) SaveQueryPreset(preset model.QueryPreset) (model.QueryPreset, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.QueryPreset{}, err
	}
	out, err := store.SaveQueryPreset(preset)
	return out, mapError(err)
}

func (a *App) DeleteQueryPreset(id int64) error {
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	return mapError(store.DeleteQueryPreset(id))
}

// DetectQueryParameters lists the :name parameters in SQL (for the
// preset editor / prompt), skipping strings and comments.
func (a *App) DetectQueryParameters(sqlText string) []model.QueryParameter {
	return workspace.DetectParameters(sqlText, nil)
}

// RenderQueryPreset substitutes prompted values as escaped literals.
// The frontend shows the rendered SQL and runs it through RunQueryTab,
// so classifier/read-only/confirm rules still apply.
func (a *App) RenderQueryPreset(req model.RenderPresetRequest) (model.RenderedQuery, error) {
	out, err := workspace.Render(req)
	if err != nil {
		return model.RenderedQuery{}, model.NewError("invalid_parameters", err.Error(), "", false)
	}
	return out, nil
}

// CompareQueryPlans explains two statements on one session (plain
// EXPLAIN, never ANALYZE) and diffs the plan trees side by side.
func (a *App) CompareQueryPlans(sessionID, sqlA, sqlB string) (model.PlanComparison, error) {
	s, err := a.getSession(sessionID)
	if err != nil {
		return model.PlanComparison{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	planA, err := explain.Explain(ctx, s.db, s.dialect, sqlA, false, s.profile.ReadOnly)
	if err != nil {
		return model.PlanComparison{}, mapError(err)
	}
	planB, err := explain.Explain(ctx, s.db, s.dialect, sqlB, false, s.profile.ReadOnly)
	if err != nil {
		return model.PlanComparison{}, mapError(err)
	}
	if planA.Warnings == nil {
		planA.Warnings = []string{}
	}
	if planB.Warnings == nil {
		planB.Warnings = []string{}
	}
	return workspace.ComparePlans(planA, planB), nil
}

// ExecutionTimeline returns recent local history (chronological) with
// duration stats for the workspace chart. profileID 0 = all profiles.
func (a *App) ExecutionTimeline(profileID int64, limit int) (model.ExecutionTimeline, error) {
	store, err := a.requireStore()
	if err != nil {
		return model.ExecutionTimeline{}, err
	}
	entries, err := store.HistoryForTimeline(profileID, limit)
	if err != nil {
		return model.ExecutionTimeline{}, mapError(err)
	}
	return workspace.Timeline(entries), nil
}
