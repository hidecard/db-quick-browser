package model

// Database Engineering Studio Phase 12 payloads: Projects — a
// git-friendly folder workspace (docs/STUDIO_SPEC.md §4.14).
//
// project.json holds connection *references* only (profile name/id,
// driver, environment). Secrets stay in the OS keyring; the backend
// rejects any config that carries password/secret-shaped fields, and
// a test proves a saved profile's password never lands in the file.

// ProjectConnectionRef references a saved connection profile by name
// (and id when known). Never a password, never a secret reference.
type ProjectConnectionRef struct {
	ProfileName string `json:"profileName"`
	ProfileID   int64  `json:"profileId,omitempty"`
	Driver      string `json:"driver,omitempty"`
}

// ProjectEnvironment maps a logical environment (dev/staging/prod)
// to a connection reference.
type ProjectEnvironment struct {
	Name       string               `json:"name"` // dev | staging | prod | custom
	Connection ProjectConnectionRef `json:"connection"`
}

// ProjectConfig is project.json.
type ProjectConfig struct {
	Format       string               `json:"format"` // dbes-project
	Version      int                  `json:"version"`
	Name         string               `json:"name"`
	Description  string               `json:"description,omitempty"`
	Environments []ProjectEnvironment `json:"environments"`
	CreatedAt    string               `json:"createdAt"`
	UpdatedAt    string               `json:"updatedAt"`
}

// ProjectFile is one entry in the project file tree.
type ProjectFile struct {
	Path  string `json:"path"` // relative, slash-separated
	Kind  string `json:"kind"` // config|schema|snapshot|migration|seed|query|diagram|pipeline|test|other
	Bytes int64  `json:"bytes"`
}

// ProjectGitStatus is the honest git state of the project folder.
// IsRepo false means no .git — stated, never faked. Ahead/Behind are
// -1 when there is no upstream to compare with.
type ProjectGitStatus struct {
	IsRepo     bool     `json:"isRepo"`
	Branch     string   `json:"branch"`
	DirtyFiles []string `json:"dirtyFiles"`
	Ahead      int      `json:"ahead"`
	Behind     int      `json:"behind"`
	LastCommit string   `json:"lastCommit"`
	Note       string   `json:"note"`
}

// ProjectInfo is an opened project: config, file tree, git status.
type ProjectInfo struct {
	Path   string           `json:"path"`
	Config ProjectConfig    `json:"config"`
	Files  []ProjectFile    `json:"files"`
	Git    ProjectGitStatus `json:"git"`
}

// RecentProject is one recent-projects entry (app.db).
type RecentProject struct {
	Path         string `json:"path"`
	Name         string `json:"name"`
	LastOpenedAt string `json:"lastOpenedAt"`
	Exists       bool   `json:"exists"`
}

// ProjectExportResult reports artifacts written into a project folder.
type ProjectExportResult struct {
	Path       string   `json:"path"`
	Files      []string `json:"files"`
	Snapshots  int      `json:"snapshots"`
	Migrations int      `json:"migrations"`
	Queries    int      `json:"queries"`
	Diagrams   int      `json:"diagrams"`
	Note       string   `json:"note"`
}
