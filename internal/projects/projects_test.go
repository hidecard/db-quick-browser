package projects

// Studio Phase 12 tests: project roundtrip (create → layout → open →
// save config), connection refs without secrets, secret-shaped
// project.json rejected on load and save, artifact path traversal
// refused, honest git status (not-a-repo and real repo).

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"dbquickbrowser/internal/model"
)

func TestProjectRoundtrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shop-project")
	info, err := Create(dir, "Shop", []model.ProjectEnvironment{
		{Name: "dev", Connection: model.ProjectConnectionRef{
			ProfileName: "shop-local", ProfileID: 3, Driver: "sqlite"}},
		{Name: "staging"},
		{Name: "prod", Connection: model.ProjectConnectionRef{
			ProfileName: "shop-prod", Driver: "postgres"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if info.Config.Name != "Shop" || len(info.Config.Environments) != 3 {
		t.Fatalf("config = %+v", info.Config)
	}
	for _, d := range Dirs {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(d))); err != nil {
			t.Fatalf("missing layout dir %s: %v", d, err)
		}
	}
	kinds := map[string]bool{}
	for _, f := range info.Files {
		kinds[f.Kind] = true
	}
	if !kinds["config"] {
		t.Fatalf("file tree missing config: %+v", info.Files)
	}
	// Not a git repo yet — honest state.
	if info.Git.IsRepo || !strings.Contains(info.Git.Note, "Not a git repository") {
		t.Fatalf("git = %+v", info.Git)
	}
	// Re-create refused; open roundtrips.
	if _, err := Create(dir, "Again", nil); err == nil {
		t.Fatal("second create overwrote project")
	}
	opened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if opened.Config.Environments[0].Connection.ProfileName != "shop-local" {
		t.Fatalf("opened = %+v", opened.Config)
	}
	// Save config: rename + remap staging.
	cfg := opened.Config
	cfg.Name = "Shop v2"
	cfg.Environments[1].Connection = model.ProjectConnectionRef{ProfileName: "shop-staging"}
	saved, err := SaveConfig(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Config.Name != "Shop v2" ||
		saved.Config.Environments[1].Connection.ProfileName != "shop-staging" ||
		saved.Config.CreatedAt == "" {
		t.Fatalf("saved = %+v", saved.Config)
	}
	// Duplicate environment rejected.
	cfg.Environments = append(cfg.Environments, model.ProjectEnvironment{Name: "DEV"})
	if _, err := SaveConfig(dir, cfg); err == nil {
		t.Fatal("duplicate environment accepted")
	}
}

func TestProjectSecretsRejected(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "secret-project")
	if _, err := Create(dir, "S", nil); err != nil {
		t.Fatal(err)
	}
	// Hand-edited project.json with a password: refused on open.
	raw := `{"format":"dbes-project","version":1,"name":"S",
		"environments":[{"name":"prod","connection":{"profileName":"p","password":"hunter2"}}]}`
	if err := os.WriteFile(filepath.Join(dir, "project.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir); err == nil ||
		!strings.Contains(err.Error(), "must not contain secrets") {
		t.Fatalf("secret project.json opened: %v", err)
	}
	// The secret value itself is never echoed in the error.
	if _, err := Open(dir); err != nil && strings.Contains(err.Error(), "hunter2") {
		t.Fatal("secret value echoed in error")
	}
}

func TestWriteArtifactTraversalRefused(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "p")
	if _, err := Create(dir, "P", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteArtifact(dir, "queries/top.sql", "SELECT 1;\n"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"../escape.sql", "/etc/passwd", "project.json", "queries/../../escape.sql"} {
		if _, err := WriteArtifact(dir, bad, "x"); err == nil {
			t.Fatalf("artifact %q accepted", bad)
		}
	}
	info, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range info.Files {
		if f.Path == "queries/top.sql" && f.Kind == "query" {
			found = true
		}
	}
	if !found {
		t.Fatalf("artifact not in tree: %+v", info.Files)
	}
}

func TestGitStatusRealRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	dir := filepath.Join(t.TempDir(), "git-project")
	if _, err := Create(dir, "G", nil); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run("init", "-q")
	run("add", "-A")
	run("commit", "-qm", "initial project")
	status := GitStatus(dir)
	if !status.IsRepo || status.Branch == "" ||
		len(status.DirtyFiles) != 0 || !strings.Contains(status.LastCommit, "initial project") {
		t.Fatalf("clean git status = %+v", status)
	}
	if status.Ahead != -1 {
		t.Fatalf("ahead without upstream = %d, want -1 (honest unknown)", status.Ahead)
	}
	if err := os.WriteFile(filepath.Join(dir, "queries", "new.sql"), []byte("SELECT 2;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	status = GitStatus(dir)
	if len(status.DirtyFiles) != 1 {
		t.Fatalf("dirty git status = %+v", status)
	}
}
