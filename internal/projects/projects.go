// Package projects implements Database Engineering Studio Phase 12:
// a project is a git-friendly folder workspace (docs/STUDIO_SPEC.md
// §4.14):
//
//	my-project/
//	  project.json          name, environments, connection refs — no secrets
//	  database/schema/      schema snapshots (JSON)
//	  database/migrations/  versioned up/down SQL files + checksums
//	  database/seeds/       seed SQL
//	  queries/              .sql files / collections
//	  diagrams/             ERD layout JSON
//	  pipelines/            pipeline definitions
//	  tests/                test suites
//
// Connection references are profile names/ids only; secrets stay in
// the OS keyring. Config validation rejects password/secret-shaped
// fields anywhere in project.json, so a secret cannot be committed
// by accident through this app. Git status is read-only reporting
// (branch, dirty files, ahead/behind, last commit) via the system
// git with argument arrays — the app never commits or pushes a
// project without an explicit user action elsewhere.
package projects

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"dbquickbrowser/internal/model"
)

// Dirs is the canonical project layout.
var Dirs = []string{
	"database/schema",
	"database/migrations",
	"database/seeds",
	"queries",
	"diagrams",
	"pipelines",
	"tests",
}

const configName = "project.json"

// ValidateDir checks a project path (absolute, not filesystem root).
func ValidateDir(dir string, mustExist bool) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "", model.NewError("validation", "Choose a project folder", "", false)
	}
	if strings.ContainsAny(dir, "\n\r\x00") {
		return "", model.NewError("validation", "Invalid project path", "", false)
	}
	// Expand a leading ~/ for convenience.
	if strings.HasPrefix(dir, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			dir = filepath.Join(home, dir[2:])
		}
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if abs == string(filepath.Separator) {
		return "", model.NewError("validation",
			"Refusing to use the filesystem root as a project folder", "", false)
	}
	if mustExist {
		info, err := os.Stat(abs)
		if err != nil {
			return "", model.NewError("not_found", "Project folder does not exist: "+abs, "", false)
		}
		if !info.IsDir() {
			return "", model.NewError("validation", "Project path is not a folder: "+abs, "", false)
		}
	}
	return abs, nil
}

// secretKey reports whether a JSON key looks like a secret carrier.
func secretKey(key string) bool {
	k := strings.ToLower(key)
	for _, marker := range []string{
		"password", "passwd", "secret", "token", "apikey", "api_key",
		"privatekey", "private_key", "credential", "passphrase",
	} {
		if strings.Contains(k, marker) {
			return true
		}
	}
	return false
}

// scanForSecrets walks decoded JSON and rejects secret-shaped keys
// with non-empty values.
func scanForSecrets(value any, path string) error {
	switch v := value.(type) {
	case map[string]any:
		for key, child := range v {
			if secretKey(key) {
				if s, ok := child.(string); !ok || strings.TrimSpace(s) != "" {
					return model.NewError("secret_in_project",
						"project.json must not contain secrets — field "+path+key+
							" looks like a credential. Connection passwords stay in the OS keyring; reference the profile by name instead",
						"", false)
				}
			}
			if err := scanForSecrets(child, path+key+"."); err != nil {
				return err
			}
		}
	case []any:
		for i, child := range v {
			if err := scanForSecrets(child, fmt.Sprintf("%s%d.", path, i)); err != nil {
				return err
			}
		}
	}
	return nil
}

// ValidateConfig checks a config about to be written: name present,
// environment names sane, connection refs by name, and — via a JSON
// round-trip scan — no secret-shaped fields anywhere.
func ValidateConfig(cfg model.ProjectConfig) error {
	if strings.TrimSpace(cfg.Name) == "" {
		return model.NewError("validation", "Project name is required", "", false)
	}
	seen := map[string]bool{}
	for _, env := range cfg.Environments {
		name := strings.ToLower(strings.TrimSpace(env.Name))
		if name == "" {
			return model.NewError("validation", "Environment name is required", "", false)
		}
		if seen[name] {
			return model.NewError("validation", "Duplicate environment: "+env.Name, "", false)
		}
		seen[name] = true
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	return scanForSecrets(decoded, "")
}

func writeConfig(dir string, cfg model.ProjectConfig) error {
	if err := ValidateConfig(cfg); err != nil {
		return err
	}
	cfg.Format = "dbes-project"
	cfg.Version = 1
	cfg.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if cfg.Environments == nil {
		cfg.Environments = []model.ProjectEnvironment{}
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, configName), append(data, '\n'), 0o600)
}

func readConfig(dir string) (model.ProjectConfig, error) {
	data, err := os.ReadFile(filepath.Join(dir, configName))
	if err != nil {
		return model.ProjectConfig{}, model.NewError("not_a_project",
			"No project.json in this folder — create a project here or open an existing project folder",
			dir, false)
	}
	// Secret scan on the raw file too: a hand-edited project.json
	// with a password field is refused, not silently loaded.
	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil {
		return model.ProjectConfig{}, model.NewError("invalid_project",
			"project.json is not valid JSON", err.Error(), false)
	}
	if err := scanForSecrets(decoded, ""); err != nil {
		return model.ProjectConfig{}, err
	}
	var cfg model.ProjectConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return model.ProjectConfig{}, model.NewError("invalid_project",
			"project.json does not match the project format", err.Error(), false)
	}
	if cfg.Environments == nil {
		cfg.Environments = []model.ProjectEnvironment{}
	}
	return cfg, nil
}

const readmeText = `# %s

Database Engineering Studio project. Layout:

- ` + "`project.json`" + ` — name, environment profiles (dev/staging/prod) and
  connection *references* by profile name. **No secrets**: passwords
  stay in the OS keyring and are never written here.
- ` + "`database/schema/`" + ` — schema snapshots (JSON)
- ` + "`database/migrations/`" + ` — versioned up/down SQL + checksums
- ` + "`database/seeds/`" + ` — seed SQL
- ` + "`queries/`" + ` — saved SQL / collections
- ` + "`diagrams/`" + ` — ERD layout JSON
- ` + "`pipelines/`" + ` — pipeline definitions
- ` + "`tests/`" + ` — test suites

This folder is git-friendly: commit it like any other project.
`

// Create makes a new project folder (layout + project.json + README).
// Refuses to overwrite an existing project.json.
func Create(dir, name string, envs []model.ProjectEnvironment) (model.ProjectInfo, error) {
	abs, err := ValidateDir(dir, false)
	if err != nil {
		return model.ProjectInfo{}, err
	}
	if strings.TrimSpace(name) == "" {
		name = filepath.Base(abs)
	}
	if _, err := os.Stat(filepath.Join(abs, configName)); err == nil {
		return model.ProjectInfo{}, model.NewError("validation",
			"A project already exists in this folder — open it instead", abs, false)
	}
	for _, d := range Dirs {
		if err := os.MkdirAll(filepath.Join(abs, filepath.FromSlash(d)), 0o750); err != nil {
			return model.ProjectInfo{}, err
		}
		// Keep empty folders in git.
		keep := filepath.Join(abs, filepath.FromSlash(d), ".gitkeep")
		if _, err := os.Stat(keep); os.IsNotExist(err) {
			_ = os.WriteFile(keep, []byte{}, 0o600)
		}
	}
	if len(envs) == 0 {
		envs = []model.ProjectEnvironment{
			{Name: "dev"}, {Name: "staging"}, {Name: "prod"},
		}
	}
	cfg := model.ProjectConfig{
		Name: name, Environments: envs,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if err := writeConfig(abs, cfg); err != nil {
		return model.ProjectInfo{}, err
	}
	readme := filepath.Join(abs, "README.md")
	if _, err := os.Stat(readme); os.IsNotExist(err) {
		_ = os.WriteFile(readme, []byte(fmt.Sprintf(readmeText, name)), 0o600)
	}
	return Open(abs)
}

// Open loads a project folder: config, file tree, git status.
func Open(dir string) (model.ProjectInfo, error) {
	abs, err := ValidateDir(dir, true)
	if err != nil {
		return model.ProjectInfo{}, err
	}
	cfg, err := readConfig(abs)
	if err != nil {
		return model.ProjectInfo{}, err
	}
	files, err := ListFiles(abs)
	if err != nil {
		return model.ProjectInfo{}, err
	}
	return model.ProjectInfo{
		Path: abs, Config: cfg, Files: files, Git: GitStatus(abs),
	}, nil
}

// SaveConfig validates and writes project.json, returning the
// reopened project.
func SaveConfig(dir string, cfg model.ProjectConfig) (model.ProjectInfo, error) {
	abs, err := ValidateDir(dir, true)
	if err != nil {
		return model.ProjectInfo{}, err
	}
	existing, err := readConfig(abs)
	if err != nil {
		return model.ProjectInfo{}, err
	}
	cfg.CreatedAt = existing.CreatedAt
	if err := writeConfig(abs, cfg); err != nil {
		return model.ProjectInfo{}, err
	}
	return Open(abs)
}

func fileKind(rel string) string {
	rel = filepath.ToSlash(rel)
	switch {
	case rel == configName:
		return "config"
	case strings.HasPrefix(rel, "database/schema/"):
		return "snapshot"
	case strings.HasPrefix(rel, "database/migrations/"):
		return "migration"
	case strings.HasPrefix(rel, "database/seeds/"):
		return "seed"
	case strings.HasPrefix(rel, "queries/"):
		return "query"
	case strings.HasPrefix(rel, "diagrams/"):
		return "diagram"
	case strings.HasPrefix(rel, "pipelines/"):
		return "pipeline"
	case strings.HasPrefix(rel, "tests/"):
		return "test"
	default:
		return "other"
	}
}

// ListFiles walks the project folder (skipping .git), capped.
func ListFiles(dir string) ([]model.ProjectFile, error) {
	files := []model.ProjectFile{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == ".gitkeep" {
			return nil
		}
		if len(files) >= 2000 {
			return filepath.SkipAll
		}
		rel, relErr := filepath.Rel(dir, path)
		if relErr != nil {
			return nil
		}
		info, infoErr := d.Info()
		var size int64
		if infoErr == nil {
			size = info.Size()
		}
		files = append(files, model.ProjectFile{
			Path: filepath.ToSlash(rel), Kind: fileKind(rel), Bytes: size,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, nil
}

// WriteArtifact writes one file inside the project (relative path,
// traversal refused) and returns the relative path written.
func WriteArtifact(dir, relPath, content string) (string, error) {
	abs, err := ValidateDir(dir, true)
	if err != nil {
		return "", err
	}
	clean := filepath.Clean(filepath.FromSlash(strings.TrimSpace(relPath)))
	if clean == "." || filepath.IsAbs(clean) ||
		clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", model.NewError("validation",
			"Artifact path must stay inside the project folder: "+relPath, "", false)
	}
	if clean == configName {
		return "", model.NewError("validation",
			"project.json is written through SaveConfig, not as an artifact", "", false)
	}
	full := filepath.Join(abs, clean)
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		return "", err
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
		return "", err
	}
	return filepath.ToSlash(clean), nil
}

// --- Git status (read-only) ---

func runGit(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...) // #nosec G204 -- fixed binary, no shell, internal arg list
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// GitStatus reports branch, dirty files, ahead/behind and the last
// commit. Not-a-repo and git-missing are honest states, not errors.
func GitStatus(dir string) model.ProjectGitStatus {
	status := model.ProjectGitStatus{
		DirtyFiles: []string{}, Ahead: -1, Behind: -1,
	}
	if _, err := exec.LookPath("git"); err != nil {
		status.Note = "git is not installed or not on PATH — git status unavailable."
		return status
	}
	out, err := runGit(dir, "rev-parse", "--is-inside-work-tree")
	if err != nil || out != "true" {
		status.Note = "Not a git repository yet — run `git init` in this folder to version the project. The app never commits without your action."
		return status
	}
	status.IsRepo = true
	if branch, err := runGit(dir, "rev-parse", "--abbrev-ref", "HEAD"); err == nil {
		status.Branch = branch
	}
	if porcelain, err := runGit(dir, "status", "--porcelain"); err == nil && porcelain != "" {
		for _, line := range strings.Split(porcelain, "\n") {
			if len(line) > 3 {
				status.DirtyFiles = append(status.DirtyFiles, strings.TrimSpace(line[3:]))
			}
		}
	}
	if counts, err := runGit(dir, "rev-list", "--left-right", "--count", "HEAD...@{upstream}"); err == nil {
		fields := strings.Fields(counts)
		if len(fields) == 2 {
			status.Ahead, _ = strconv.Atoi(fields[0])
			status.Behind, _ = strconv.Atoi(fields[1])
		}
	}
	if last, err := runGit(dir, "log", "-1", "--format=%h %s (%cr)"); err == nil {
		status.LastCommit = last
	}
	switch {
	case len(status.DirtyFiles) == 0 && status.Ahead <= 0:
		status.Note = "Clean working tree."
	case len(status.DirtyFiles) > 0:
		status.Note = fmt.Sprintf("%d changed file(s) not committed. The app never commits without your action.", len(status.DirtyFiles))
	default:
		status.Note = "Working tree clean; commits not pushed."
	}
	return status
}
