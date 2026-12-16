package app

// Database Engineering Studio Phase 12 bound methods: Projects —
// git-friendly folder workspaces (docs/STUDIO_SPEC.md §4.14).
// project.json carries connection references only; secrets stay in
// the OS keyring and secret-shaped config fields are rejected by
// internal/projects. Export writes schema snapshots, migration
// files, saved queries and ERD diagrams into the folder layout.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"dbquickbrowser/internal/compare"
	"dbquickbrowser/internal/migrations"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/projects"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// PickProjectFolder opens the native folder picker for a project.
func (a *App) PickProjectFolder() (string, error) {
	if a.ctx == nil {
		return "", model.NewError("no_window", "Folder dialog unavailable", "", true)
	}
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Choose project folder",
	})
}

func (a *App) touchRecent(info model.ProjectInfo) {
	if store, err := a.requireStore(); err == nil {
		_ = store.TouchRecentProject(info.Path, info.Config.Name)
	}
}

// CreateProject creates the folder layout + project.json with
// dev/staging/prod environment profiles (connection refs empty until
// mapped in the UI). The connected session, when given, is mapped to
// dev by name — reference only, never a secret.
func (a *App) CreateProject(dir, name, sessionID string) (model.ProjectInfo, error) {
	var envs []model.ProjectEnvironment
	if sessionID != "" {
		if s, err := a.getSession(sessionID); err == nil {
			envs = []model.ProjectEnvironment{
				{Name: "dev", Connection: model.ProjectConnectionRef{
					ProfileName: s.profile.Name, ProfileID: s.profile.ID,
					Driver: s.dialect.Name(),
				}},
				{Name: "staging"}, {Name: "prod"},
			}
		}
	}
	info, err := projects.Create(dir, name, envs)
	if err != nil {
		return model.ProjectInfo{}, mapError(err)
	}
	a.touchRecent(info)
	if store, err := a.requireStore(); err == nil {
		_ = store.AddAudit(model.AuditEntry{
			Table: "(project)", Kind: "project-create",
			SQLPreview: fmt.Sprintf("Created project %q at %s", info.Config.Name, info.Path),
		})
	}
	return info, nil
}

// OpenProject loads a project folder and records it as recent.
func (a *App) OpenProject(dir string) (model.ProjectInfo, error) {
	info, err := projects.Open(dir)
	if err != nil {
		return model.ProjectInfo{}, mapError(err)
	}
	a.touchRecent(info)
	return info, nil
}

// SaveProjectConfig writes project.json (environment profiles and
// connection references). Secret-shaped fields are rejected.
func (a *App) SaveProjectConfig(dir string, cfg model.ProjectConfig) (model.ProjectInfo, error) {
	info, err := projects.SaveConfig(dir, cfg)
	if err != nil {
		return model.ProjectInfo{}, mapError(err)
	}
	a.touchRecent(info)
	return info, nil
}

// ListRecentProjects returns recent project folders, newest first.
func (a *App) ListRecentProjects() ([]model.RecentProject, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	list, err := store.ListRecentProjects()
	if err != nil {
		return nil, mapError(err)
	}
	if list == nil {
		list = []model.RecentProject{}
	}
	return list, nil
}

func (a *App) ForgetRecentProject(path string) error {
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	return mapError(store.ForgetRecentProject(path))
}

// ProjectGitStatus refreshes the honest git state of a project.
func (a *App) ProjectGitStatus(dir string) (model.ProjectGitStatus, error) {
	abs, err := projects.ValidateDir(dir, true)
	if err != nil {
		return model.ProjectGitStatus{}, mapError(err)
	}
	return projects.GitStatus(abs), nil
}

// ExportProjectArtifacts writes the current session's schema snapshot,
// all saved migrations, saved queries and the session profile's ERD
// diagrams into the project layout. Schema metadata and SQL text
// only — never row data, never secrets.
func (a *App) ExportProjectArtifacts(dir, sessionID string) (model.ProjectExportResult, error) {
	info, err := projects.Open(dir)
	if err != nil {
		return model.ProjectExportResult{}, mapError(err)
	}
	store, err := a.requireStore()
	if err != nil {
		return model.ProjectExportResult{}, err
	}
	result := model.ProjectExportResult{
		Path: info.Path, Files: []string{},
		Note: "Schema metadata, migration SQL, saved queries and diagram layouts only — no row data, no secrets.",
	}
	write := func(rel, content string) error {
		written, err := projects.WriteArtifact(info.Path, rel, content)
		if err != nil {
			return err
		}
		result.Files = append(result.Files, written)
		return nil
	}

	// Schema snapshot of the connected session.
	var profileID int64
	if sessionID != "" {
		s, err := a.getSession(sessionID)
		if err != nil {
			return model.ProjectExportResult{}, err
		}
		profileID = s.profile.ID
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		tables, err := compare.Capture(ctx, s.schema)
		cancel()
		if err != nil {
			return model.ProjectExportResult{}, mapError(err)
		}
		cols := 0
		for _, t := range tables {
			cols += len(t.Columns)
		}
		snapshot := model.SchemaSnapshot{
			Meta: model.SchemaSnapshotMeta{
				ProfileID: s.profile.ID, ProfileName: s.profile.Name,
				Name:   time.Now().UTC().Format("2006-01-02 15:04") + " snapshot",
				Driver: s.dialect.Name(), Database: s.profile.Database,
				Hash: compare.HashDetails(tables), TableCount: len(tables),
				ColumnCount: cols, CreatedAt: time.Now().UTC().Format(time.RFC3339),
				ImportedFrom: "project export",
			},
			Tables: tables,
		}
		data, _ := json.MarshalIndent(snapshot, "", "  ")
		rel := fmt.Sprintf("database/schema/%s-%s.json",
			sanitizeFilename(s.profile.Name),
			time.Now().UTC().Format("20060102-150405"))
		if err := write(rel, string(data)+"\n"); err != nil {
			return model.ProjectExportResult{}, mapError(err)
		}
		result.Snapshots++
	}

	// Saved migrations as versioned up/down files with checksums.
	savedMigrations, err := store.ListMigrations()
	if err != nil {
		return model.ProjectExportResult{}, mapError(err)
	}
	for _, m := range savedMigrations {
		base := "database/migrations/" + m.Version + "_" + migrations.Slug(m.Name)
		header := fmt.Sprintf("-- Database Engineering Studio migration\n-- version: %s\n-- name: %s\n-- checksum: %s\n-- status: %s\n\n",
			m.Version, m.Name, m.Checksum, m.Status)
		if err := write(base+".up.sql", header+m.UpSQL+"\n"); err != nil {
			return model.ProjectExportResult{}, mapError(err)
		}
		if err := write(base+".down.sql", header+m.DownSQL+"\n"); err != nil {
			return model.ProjectExportResult{}, mapError(err)
		}
		result.Migrations++
	}

	// Saved queries as a .sql collection.
	queries, err := store.ListSavedQueries()
	if err != nil {
		return model.ProjectExportResult{}, mapError(err)
	}
	for _, q := range queries {
		rel := "queries/" + sanitizeFilename(q.Name) + ".sql"
		content := "-- " + q.Name + "\n" + q.SQL + "\n"
		if err := write(rel, content); err != nil {
			return model.ProjectExportResult{}, mapError(err)
		}
		result.Queries++
	}

	// ERD diagrams for the session profile (or all when disconnected
	// is not possible through ListDiagrams' profile filter; profile 0
	// lists unassigned diagrams only, stated in the note).
	diagrams, err := store.ListDiagrams(profileID)
	if err != nil {
		return model.ProjectExportResult{}, mapError(err)
	}
	for _, d := range diagrams {
		full, err := store.GetDiagram(d.ID)
		if err != nil {
			continue
		}
		data, _ := json.MarshalIndent(full, "", "  ")
		rel := "diagrams/" + sanitizeFilename(d.Name) + ".json"
		if err := write(rel, string(data)+"\n"); err != nil {
			return model.ProjectExportResult{}, mapError(err)
		}
		result.Diagrams++
	}
	if sessionID == "" {
		result.Note += " No session connected: schema snapshot skipped and only unassigned diagrams exported."
	}

	_ = store.AddAudit(model.AuditEntry{
		Table: "(project)", Kind: "project-export",
		Affected: int64(len(result.Files)),
		SQLPreview: fmt.Sprintf("Exported %d artifact file(s) to project %q (%s)",
			len(result.Files), info.Config.Name,
			strings.Join(result.Files, ", ")),
	})
	return result, nil
}
