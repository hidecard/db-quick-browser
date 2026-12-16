package phase9

import (
	"context"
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

// Saved-query Git sync (Phase 9): a folder of .sql files versioned
// with the system git. Safety: exec with argument arrays (no shell),
// pull is --ff-only, push is never forced, and a dirty tree blocks
// pull. Conflicts and non-fast-forwards surface as errors with git's
// own output — nothing is silently overwritten.

const savedQueryHeader = "-- db-quick-browser saved query"

func validateSyncDir(dir string, mustExist bool) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "", model.NewError("validation", "Choose a sync folder", "", false)
	}
	if strings.ContainsAny(dir, "\n\r\x00") {
		return "", model.NewError("validation", "Invalid folder path", "", false)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if abs == string(filepath.Separator) {
		return "", model.NewError("validation", "Refusing to use the filesystem root as a sync folder", "", false)
	}
	if mustExist {
		info, err := os.Stat(abs)
		if err != nil {
			return "", model.NewError("not_found", "Sync folder does not exist: "+abs, "", false)
		}
		if !info.IsDir() {
			return "", model.NewError("validation", "Sync path is not a folder: "+abs, "", false)
		}
	}
	return abs, nil
}

// runGit executes git in dir with a timeout and no credential prompts.
func runGit(dir string, timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...) // #nosec G204 -- fixed binary, no shell, internal arg list
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if ctx.Err() == context.DeadlineExceeded {
		return text, model.NewError("git_timeout",
			"git "+args[0]+" timed out", text, true)
	}
	if err != nil {
		return text, model.NewError("git_failed",
			"git "+strings.Join(args, " ")+" failed", text, false)
	}
	return text, nil
}

func gitAvailable() error {
	if _, err := exec.LookPath("git"); err != nil {
		return model.NewError("git_unavailable",
			"git is not installed or not on PATH", "", false)
	}
	return nil
}

// gitOut runs git and returns stdout, or "" on any error (error text
// must never be mistaken for a value like a remote URL).
func gitOut(dir string, args ...string) string {
	out, err := runGit(dir, 15*time.Second, args...)
	if err != nil {
		return ""
	}
	return out
}

func isGitRepo(dir string) bool {
	out, err := runGit(dir, 15*time.Second, "rev-parse", "--is-inside-work-tree")
	return err == nil && out == "true"
}

// GitSyncStatus describes the sync folder (repo or not).
func GitSyncStatus(dir string) (model.GitSyncStatus, error) {
	abs, err := validateSyncDir(dir, true)
	if err != nil {
		return model.GitSyncStatus{}, err
	}
	status := model.GitSyncStatus{Dir: abs, ChangedFiles: []string{}}
	if entries, err := os.ReadDir(abs); err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".sql") {
				status.SQLFiles++
			}
		}
	}
	if err := gitAvailable(); err != nil {
		status.Detail = err.Error()
		return status, nil
	}
	if !isGitRepo(abs) {
		status.Detail = "Not a git repository yet — initialise to start syncing."
		return status, nil
	}
	status.IsRepo = true
	status.Branch = gitOut(abs, "branch", "--show-current")
	status.Remote = gitOut(abs, "remote", "get-url", "origin")
	if porcelain, err := runGit(abs, 15*time.Second, "status", "--porcelain"); err == nil && porcelain != "" {
		for _, line := range strings.Split(porcelain, "\n") {
			if len(line) > 3 {
				status.ChangedFiles = append(status.ChangedFiles, strings.TrimSpace(line[3:]))
			}
		}
		status.Dirty = len(status.ChangedFiles) > 0
	}
	if counts, err := runGit(abs, 15*time.Second,
		"rev-list", "--left-right", "--count", "HEAD...@{upstream}"); err == nil {
		fields := strings.Fields(counts)
		if len(fields) == 2 {
			status.Ahead, _ = strconv.Atoi(fields[0])
			status.Behind, _ = strconv.Atoi(fields[1])
		}
	}
	return status, nil
}

// GitSyncInit creates the folder if needed, initialises a repo and
// sets the origin remote when given. Existing repos are left alone
// except for a missing origin.
func GitSyncInit(dir, remote string) (model.GitSyncResult, error) {
	if err := gitAvailable(); err != nil {
		return model.GitSyncResult{}, err
	}
	abs, err := validateSyncDir(dir, false)
	if err != nil {
		return model.GitSyncResult{}, err
	}
	remote = strings.TrimSpace(remote)
	if strings.ContainsAny(remote, "\n\r\x00") || strings.HasPrefix(remote, "-") {
		return model.GitSyncResult{}, model.NewError("validation", "Invalid remote URL", "", false)
	}
	if err := os.MkdirAll(abs, 0o750); err != nil {
		return model.GitSyncResult{}, err
	}
	if !isGitRepo(abs) {
		if _, err := runGit(abs, 30*time.Second, "init", "-b", "main"); err != nil {
			// Older git without -b.
			if _, err2 := runGit(abs, 30*time.Second, "init"); err2 != nil {
				return model.GitSyncResult{}, err
			}
		}
	}
	if remote != "" {
		existing := gitOut(abs, "remote", "get-url", "origin")
		switch {
		case existing == "":
			if _, err := runGit(abs, 15*time.Second, "remote", "add", "origin", remote); err != nil {
				return model.GitSyncResult{}, err
			}
		case existing != remote:
			return model.GitSyncResult{}, model.NewError("git_remote_mismatch",
				"origin already points to "+existing+" — change it with git directly", "", false)
		}
	}
	// Local identity so commits work on machines without global git
	// config; only set when unset, only inside this repo.
	if gitOut(abs, "config", "user.name") == "" {
		_, _ = runGit(abs, 15*time.Second, "config", "user.name", "Database Engineering Studio")
		_, _ = runGit(abs, 15*time.Second, "config", "user.email", "dbquickbrowser@localhost")
	}
	return model.GitSyncResult{OK: true,
		Message: "Sync folder ready at " + abs, Files: []string{}}, nil
}

// GitSyncPull fast-forwards from origin. A dirty tree or a diverged
// history is an error, never a merge or overwrite.
func GitSyncPull(dir string) (model.GitSyncResult, error) {
	if err := gitAvailable(); err != nil {
		return model.GitSyncResult{}, err
	}
	abs, err := validateSyncDir(dir, true)
	if err != nil {
		return model.GitSyncResult{}, err
	}
	if !isGitRepo(abs) {
		return model.GitSyncResult{}, model.NewError("git_not_repo",
			"Sync folder is not a git repository — initialise first", "", false)
	}
	status, err := GitSyncStatus(abs)
	if err != nil {
		return model.GitSyncResult{}, err
	}
	if status.Remote == "" {
		return model.GitSyncResult{}, model.NewError("git_no_remote",
			"No origin remote configured for the sync folder", "", false)
	}
	if status.Dirty {
		return model.GitSyncResult{}, model.NewError("git_dirty",
			"Sync folder has uncommitted changes — push or resolve them before pulling",
			strings.Join(status.ChangedFiles, ", "), false)
	}
	out, err := runGit(abs, 120*time.Second, "pull", "--ff-only", "origin", "HEAD")
	if err != nil {
		return model.GitSyncResult{}, err
	}
	return model.GitSyncResult{OK: true, Message: out, Files: []string{}}, nil
}

// GitSyncPush stages everything in the sync folder, commits when
// there are changes, and pushes (never --force). A rejected
// non-fast-forward push is reported; pull first, then push again.
func GitSyncPush(dir, message string) (model.GitSyncResult, error) {
	if err := gitAvailable(); err != nil {
		return model.GitSyncResult{}, err
	}
	abs, err := validateSyncDir(dir, true)
	if err != nil {
		return model.GitSyncResult{}, err
	}
	if !isGitRepo(abs) {
		return model.GitSyncResult{}, model.NewError("git_not_repo",
			"Sync folder is not a git repository — initialise first", "", false)
	}
	if _, err := runGit(abs, 30*time.Second, "add", "-A"); err != nil {
		return model.GitSyncResult{}, err
	}
	changed := gitOut(abs, "diff", "--cached", "--name-only")
	files := []string{}
	if changed != "" {
		files = strings.Split(changed, "\n")
	}
	if len(files) > 0 {
		if strings.TrimSpace(message) == "" {
			message = "Sync saved queries " + time.Now().Format("2006-01-02 15:04")
		}
		if _, err := runGit(abs, 30*time.Second, "commit", "-m", message); err != nil {
			return model.GitSyncResult{}, err
		}
	}
	status, err := GitSyncStatus(abs)
	if err != nil {
		return model.GitSyncResult{}, err
	}
	if status.Remote == "" {
		return model.GitSyncResult{OK: true, Files: files, Count: len(files),
			Message: "Committed locally. No origin remote configured, so nothing was pushed."}, nil
	}
	branch := status.Branch
	if branch == "" {
		branch = "main"
	}
	out, err := runGit(abs, 120*time.Second, "push", "-u", "origin", branch)
	if err != nil {
		return model.GitSyncResult{Files: files, Count: len(files)}, err
	}
	msg := "Pushed to origin/" + branch + "."
	if out != "" {
		msg += " " + out
	}
	return model.GitSyncResult{OK: true, Message: msg, Files: files, Count: len(files)}, nil
}

func savedQuerySlug(name string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			lastDash = false
		case !lastDash && b.Len() > 0:
			b.WriteByte('-')
			lastDash = true
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		slug = "query"
	}
	return slug
}

// ExportSavedQueriesToDir writes one .sql file per saved query with
// a metadata header, and removes stale files it previously wrote
// (identified by the header) that no longer have a query. Files
// without the header are never touched.
func ExportSavedQueriesToDir(dir string, queries []model.SavedQuery) (model.GitSyncResult, error) {
	abs, err := validateSyncDir(dir, false)
	if err != nil {
		return model.GitSyncResult{}, err
	}
	if err := os.MkdirAll(abs, 0o750); err != nil {
		return model.GitSyncResult{}, err
	}
	used := map[string]bool{}
	written := map[string]bool{}
	var files []string
	for _, q := range queries {
		slug := savedQuerySlug(q.Name)
		filename := slug + ".sql"
		for n := 2; used[filename]; n++ {
			filename = fmt.Sprintf("%s-%d.sql", slug, n)
		}
		used[filename] = true
		var b strings.Builder
		b.WriteString(savedQueryHeader + "\n")
		b.WriteString("-- name: " + strings.ReplaceAll(q.Name, "\n", " ") + "\n")
		if q.Pinned {
			b.WriteString("-- pinned: true\n")
		}
		b.WriteString("\n")
		b.WriteString(strings.TrimSpace(q.SQL))
		b.WriteString("\n")
		if err := os.WriteFile(filepath.Join(abs, filename), []byte(b.String()), 0o600); err != nil {
			return model.GitSyncResult{}, err
		}
		written[filename] = true
		files = append(files, filename)
	}
	// Remove stale exports (ours only).
	if entries, err := os.ReadDir(abs); err == nil {
		for _, e := range entries {
			if e.IsDir() || written[e.Name()] ||
				!strings.HasSuffix(strings.ToLower(e.Name()), ".sql") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(abs, e.Name()))
			if err == nil && strings.HasPrefix(string(data), savedQueryHeader) {
				_ = os.Remove(filepath.Join(abs, e.Name()))
			}
		}
	}
	sort.Strings(files)
	return model.GitSyncResult{OK: true, Files: files, Count: len(files),
		Message: fmt.Sprintf("Exported %d saved queries to %s", len(files), abs)}, nil
}

// ImportSavedQueriesFromDir reads .sql files back into saved queries.
// Name/pinned come from the export header when present, else the
// filename. Importing is additive in the app layer (existing queries
// with the same name are updated).
func ImportSavedQueriesFromDir(dir string) ([]model.SavedQuery, []string, error) {
	abs, err := validateSyncDir(dir, true)
	if err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil, nil, err
	}
	var queries []model.SavedQuery
	var files []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".sql") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(abs, e.Name()))
		if err != nil {
			return nil, nil, err
		}
		name := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		pinned := false
		body := string(data)
		lines := strings.Split(body, "\n")
		consumed := 0
		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			switch {
			case trimmed == savedQueryHeader:
				consumed++
			case strings.HasPrefix(trimmed, "-- name:"):
				name = strings.TrimSpace(strings.TrimPrefix(trimmed, "-- name:"))
				consumed++
			case strings.HasPrefix(trimmed, "-- pinned:"):
				pinned = strings.TrimSpace(strings.TrimPrefix(trimmed, "-- pinned:")) == "true"
				consumed++
			default:
				goto done
			}
		}
	done:
		sqlText := strings.TrimSpace(strings.Join(lines[consumed:], "\n"))
		if sqlText == "" || name == "" {
			continue
		}
		queries = append(queries, model.SavedQuery{Name: name, SQL: sqlText, Pinned: pinned})
		files = append(files, e.Name())
	}
	sort.Strings(files)
	return queries, files, nil
}
