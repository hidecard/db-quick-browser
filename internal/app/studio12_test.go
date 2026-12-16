package app

// Studio Phase 12 app tests: create/open/save project with the
// connected profile mapped to dev by reference, recent projects,
// artifact export (snapshot + migration + saved query + diagram),
// and the key safety property: a saved profile's password never
// appears anywhere in the project folder.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
)

func TestStudio12ProjectFlowAndNoSecrets(t *testing.T) {
	a := testApp(t)
	// Profile with a password in the secrets store.
	profile, err := a.SaveProfile(model.Profile{
		Name: "shop12", Driver: "sqlite",
		Path:     filepath.Join(t.TempDir(), "shop12.db"),
		Password: "super-secret-pw-123",
	})
	if err != nil {
		t.Fatal(err)
	}
	session, err := a.ConnectProfile(profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.RunQuery(session.ID,
		`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SaveSavedQuery(model.SavedQuery{
		Name: "top users", SQL: "SELECT * FROM users ORDER BY id LIMIT 10",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SaveDiagram(model.Diagram{
		ProfileID: profile.ID, Name: "shop erd", Driver: "sqlite",
	}); err != nil {
		t.Fatal(err)
	}
	// A saved migration to export.
	store, err := a.requireStore()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveMigration(model.SavedMigration{
		Version: "202612170001", Name: "add users",
		UpSQL:   "CREATE TABLE users (id INTEGER PRIMARY KEY);",
		DownSQL: "DROP TABLE users;", Checksum: "abc123",
		Status: "pending",
	}); err != nil {
		t.Fatal(err)
	}

	dir := filepath.Join(t.TempDir(), "shop-project")
	info, err := a.CreateProject(dir, "Shop Project", session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if info.Config.Environments[0].Name != "dev" ||
		info.Config.Environments[0].Connection.ProfileName != "shop12" {
		t.Fatalf("dev mapping = %+v", info.Config.Environments)
	}
	// Map staging/prod by reference and save.
	cfg := info.Config
	cfg.Environments[1].Connection = model.ProjectConnectionRef{ProfileName: "shop-staging", Driver: "postgres"}
	cfg.Environments[2].Connection = model.ProjectConnectionRef{ProfileName: "shop-prod", Driver: "postgres"}
	if _, err := a.SaveProjectConfig(dir, cfg); err != nil {
		t.Fatal(err)
	}

	// Export artifacts.
	result, err := a.ExportProjectArtifacts(dir, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if result.Snapshots != 1 || result.Migrations != 1 ||
		result.Queries != 1 || result.Diagrams != 1 {
		t.Fatalf("export = %+v", result)
	}
	opened, err := a.OpenProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	for _, f := range opened.Files {
		kinds[f.Kind]++
	}
	for _, want := range []string{"config", "snapshot", "migration", "query", "diagram"} {
		if kinds[want] == 0 {
			t.Fatalf("project tree missing %s: %+v", want, opened.Files)
		}
	}
	if kinds["migration"] != 2 {
		t.Fatalf("migration files = %d, want up+down", kinds["migration"])
	}

	// THE safety property: the profile password appears nowhere in
	// the project folder.
	err = filepath.Walk(dir, func(path string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() {
			return err
		}
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if strings.Contains(string(raw), "super-secret-pw-123") {
			t.Fatalf("password leaked into project file %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// Recent projects: listed, exists, forgettable.
	recents, err := a.ListRecentProjects()
	if err != nil || len(recents) != 1 || !recents[0].Exists ||
		recents[0].Name != "Shop Project" {
		t.Fatalf("recents = %+v err=%v", recents, err)
	}
	if err := a.ForgetRecentProject(dir); err != nil {
		t.Fatal(err)
	}
	recents, _ = a.ListRecentProjects()
	if len(recents) != 0 {
		t.Fatalf("recents after forget = %+v", recents)
	}

	// Git status honest: not a repo.
	git, err := a.ProjectGitStatus(dir)
	if err != nil {
		t.Fatal(err)
	}
	if git.IsRepo {
		t.Fatalf("git = %+v", git)
	}
}
