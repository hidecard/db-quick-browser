package plugin

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"dbquickbrowser/internal/model"
)

// Manager owns one plugins directory: <app data dir>/plugins, next
// to app.db. Layout:
//
//	plugins/
//	  state.json            {"disabled":["plugin-id",…]}
//	  <plugin-id>/manifest.json
//
// Only manifest.json is ever read from a plugin folder; any other
// files a user drops there are ignored (never executed, never
// loaded). Enable/disable persists in state.json; a plugin is
// enabled unless listed there.
type Manager struct {
	Dir string
}

// NewManager returns a manager for dir (created lazily on install /
// open-folder, not on list, so a fresh install stays clean until
// the user adds a plugin).
func NewManager(dir string) *Manager { return &Manager{Dir: dir} }

type state struct {
	Disabled []string `json:"disabled"`
}

func (m *Manager) statePath() string { return filepath.Join(m.Dir, "state.json") }

func (m *Manager) loadState() state {
	data, err := os.ReadFile(m.statePath()) // #nosec G304 -- app data dir path
	if err != nil {
		return state{}
	}
	var st state
	if json.Unmarshal(data, &st) != nil {
		// A corrupt state file must not break listing; everything
		// reads as enabled and the next toggle rewrites it.
		return state{}
	}
	return st
}

func (m *Manager) saveState(st state) error {
	if err := os.MkdirAll(m.Dir, 0o750); err != nil {
		return err
	}
	sort.Strings(st.Disabled)
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := m.statePath() + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.statePath())
}

func (st state) isDisabled(id string) bool {
	for _, d := range st.Disabled {
		if d == id {
			return true
		}
	}
	return false
}

// Loaded is one valid, parsed plugin plus its enabled flag.
type Loaded struct {
	Manifest Manifest
	Enabled  bool
}

// List returns every installed plugin for the manager UI. Invalid
// manifests are included with Error set (never silently dropped,
// never used). A missing plugins directory is an empty list.
func (m *Manager) List() model.PluginList {
	out := model.PluginList{Dir: m.Dir, Plugins: []model.PluginInfo{}}
	entries, err := os.ReadDir(m.Dir)
	if err != nil {
		return out
	}
	st := m.loadState()
	count := 0
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue // state.json, temp install folders, OS droppings
		}
		count++
		if count > MaxPlugins {
			out.Plugins = append(out.Plugins, model.PluginInfo{
				ID: entry.Name(), Name: entry.Name(),
				Error: fmt.Sprintf("More than %d plugin folders; the rest were not loaded", MaxPlugins),
			})
			break
		}
		manifest, err := m.readManifest(entry.Name())
		if err != nil {
			out.Plugins = append(out.Plugins, model.PluginInfo{
				ID: entry.Name(), Name: entry.Name(),
				Enabled: !st.isDisabled(entry.Name()),
				Error:   err.Error(),
			})
			continue
		}
		out.Plugins = append(out.Plugins,
			manifest.Info(!st.isDisabled(manifest.ID)))
	}
	sort.Slice(out.Plugins, func(i, j int) bool {
		if out.Plugins[i].Type != out.Plugins[j].Type {
			return out.Plugins[i].Type < out.Plugins[j].Type
		}
		return out.Plugins[i].Name < out.Plugins[j].Name
	})
	return out
}

// readManifest reads and validates plugins/<folder>/manifest.json.
// The folder name must equal the manifest id, so the id a plugin
// claims is always the folder it lives in (no two folders can
// claim one id, and remove/disable by id is unambiguous).
func (m *Manager) readManifest(folder string) (Manifest, error) {
	if !idRe.MatchString(folder) {
		return Manifest{}, invalid(
			"Plugin folder name %q is not a valid plugin id", folder)
	}
	manifestPath := filepath.Join(m.Dir, folder, "manifest.json")
	info, err := os.Lstat(manifestPath)
	if err != nil {
		return Manifest{}, invalid("Plugin %q has no manifest.json", folder)
	}
	if !info.Mode().IsRegular() {
		return Manifest{}, invalid(
			"Plugin %q manifest.json is not a regular file (symlinks are not followed)", folder)
	}
	if info.Size() > MaxManifestBytes {
		return Manifest{}, invalid(
			"Plugin %q manifest is %d bytes; the limit is %d", folder, info.Size(), MaxManifestBytes)
	}
	data, err := os.ReadFile(manifestPath) // #nosec G304 -- validated folder under plugins dir
	if err != nil {
		return Manifest{}, err
	}
	manifest, err := ParseManifest(data)
	if err != nil {
		return Manifest{}, err
	}
	if manifest.ID != folder {
		return Manifest{}, invalid(
			"Plugin manifest id %q does not match its folder name %q", manifest.ID, folder)
	}
	return manifest, nil
}

// Enabled returns the valid, enabled plugins of one type ("" = all).
// Invalid or disabled plugins are excluded — this is what the
// export menu, fake-data locales and theme picker consume, so a
// disabled plugin disappears from all three.
func (m *Manager) Enabled(pluginType string) []Loaded {
	st := m.loadState()
	entries, err := os.ReadDir(m.Dir)
	if err != nil {
		return nil
	}
	var out []Loaded
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") ||
			st.isDisabled(entry.Name()) {
			continue
		}
		manifest, err := m.readManifest(entry.Name())
		if err != nil {
			continue
		}
		if pluginType != "" && manifest.Type != pluginType {
			continue
		}
		out = append(out, Loaded{Manifest: manifest, Enabled: true})
		if len(out) >= MaxPlugins {
			break
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Manifest.Name < out[j].Manifest.Name
	})
	return out
}

// GetEnabled returns one enabled plugin by id, with a clear error
// distinguishing missing / disabled / invalid.
func (m *Manager) GetEnabled(id string) (Manifest, error) {
	if !idRe.MatchString(id) {
		return Manifest{}, invalid("Plugin id %q is invalid", id)
	}
	manifest, err := m.readManifest(id)
	if err != nil {
		if _, statErr := os.Stat(filepath.Join(m.Dir, id)); statErr != nil {
			return Manifest{}, model.NewError("plugin_not_found",
				fmt.Sprintf("Plugin %q is not installed", id),
				"Install it from Settings → Plugins", false)
		}
		return Manifest{}, err
	}
	if m.loadState().isDisabled(id) {
		return Manifest{}, model.NewError("plugin_disabled",
			fmt.Sprintf("Plugin %q (%s) is disabled", manifest.Name, id),
			"Enable it in Settings → Plugins", false)
	}
	return manifest, nil
}

// SetEnabled persists the enable/disable choice in state.json.
func (m *Manager) SetEnabled(id string, enabled bool) error {
	if _, err := m.readManifest(id); err != nil {
		return err
	}
	st := m.loadState()
	next := st.Disabled[:0]
	for _, d := range st.Disabled {
		if d != id {
			next = append(next, d)
		}
	}
	st.Disabled = next
	if !enabled {
		st.Disabled = append(st.Disabled, id)
	}
	return m.saveState(st)
}

// Remove deletes plugins/<id> and its disabled-state entry. The id
// is validated and the resolved path checked to stay inside the
// plugins directory before anything is removed.
func (m *Manager) Remove(id string) error {
	if !idRe.MatchString(id) {
		return invalid("Plugin id %q is invalid", id)
	}
	target := filepath.Join(m.Dir, id)
	if filepath.Dir(target) != filepath.Clean(m.Dir) {
		return invalid("Plugin path escapes the plugins folder")
	}
	if _, err := os.Stat(target); err != nil {
		return model.NewError("plugin_not_found",
			fmt.Sprintf("Plugin %q is not installed", id), "", false)
	}
	if err := os.RemoveAll(target); err != nil {
		return err
	}
	st := m.loadState()
	next := st.Disabled[:0]
	for _, d := range st.Disabled {
		if d != id {
			next = append(next, d)
		}
	}
	st.Disabled = next
	return m.saveState(st)
}

// EnsureDir creates the plugins directory (open-folder / install).
func (m *Manager) EnsureDir() error {
	return os.MkdirAll(m.Dir, 0o750)
}

// Install validates a plugin from a folder or a .zip file and, only
// if valid, copies its manifest.json into plugins/<id>/. Nothing is
// written before validation passes. Installing over an existing id
// is refused (remove it first) so an install can never silently
// replace a plugin the user already reviewed.
func (m *Manager) Install(sourcePath string) (model.PluginInfo, error) {
	data, err := readInstallSource(sourcePath)
	if err != nil {
		return model.PluginInfo{}, err
	}
	manifest, err := ParseManifest(data)
	if err != nil {
		return model.PluginInfo{}, err
	}
	if err := m.EnsureDir(); err != nil {
		return model.PluginInfo{}, err
	}
	target := filepath.Join(m.Dir, manifest.ID)
	if _, err := os.Stat(target); err == nil {
		return model.PluginInfo{}, model.NewError("plugin_exists",
			fmt.Sprintf("Plugin %q (%s) is already installed", manifest.Name, manifest.ID),
			"Remove it first if you want to install a different version", false)
	}
	// Write to a temp folder inside the plugins dir, then rename:
	// a crash mid-install never leaves a half-written plugin.
	tmp, err := os.MkdirTemp(m.Dir, ".install-*")
	if err != nil {
		return model.PluginInfo{}, err
	}
	defer os.RemoveAll(tmp)
	if err := os.WriteFile(filepath.Join(tmp, "manifest.json"), data, 0o600); err != nil {
		return model.PluginInfo{}, err
	}
	if err := os.Rename(tmp, target); err != nil {
		return model.PluginInfo{}, err
	}
	return manifest.Info(!m.loadState().isDisabled(manifest.ID)), nil
}

// readInstallSource extracts manifest.json bytes from a folder or
// .zip, enforcing every traversal/size rule before returning.
// Only manifest.json is ever taken; other files in the source are
// not copied (a plugin is declarative data, nothing else).
func readInstallSource(sourcePath string) ([]byte, error) {
	info, err := os.Stat(sourcePath)
	if err != nil {
		return nil, model.NewError("plugin_install",
			"Plugin source was not found: "+sourcePath, "", false)
	}
	if info.IsDir() {
		manifestPath := filepath.Join(sourcePath, "manifest.json")
		minfo, err := os.Lstat(manifestPath)
		if err != nil {
			return nil, invalid("That folder has no manifest.json")
		}
		if !minfo.Mode().IsRegular() {
			return nil, invalid("manifest.json is not a regular file (symlinks are not followed)")
		}
		if minfo.Size() > MaxManifestBytes {
			return nil, invalid("Plugin manifest is %d bytes; the limit is %d",
				minfo.Size(), MaxManifestBytes)
		}
		return os.ReadFile(manifestPath) // #nosec G304 -- user-chosen install source
	}
	if !strings.HasSuffix(strings.ToLower(sourcePath), ".zip") {
		return nil, invalid("Install from a plugin folder or a .zip file containing manifest.json")
	}
	if info.Size() > MaxZipBytes {
		return nil, invalid("Plugin zip is %d bytes; the limit is %d", info.Size(), MaxZipBytes)
	}
	return readZipManifest(sourcePath)
}

func readZipManifest(zipPath string) ([]byte, error) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, invalid("That file is not a readable .zip: %v", err)
	}
	defer r.Close()
	if len(r.File) > MaxZipEntries {
		return nil, invalid("Plugin zip has %d entries; the limit is %d",
			len(r.File), MaxZipEntries)
	}
	var manifestFile *zip.File
	var totalUncompressed uint64
	for _, f := range r.File {
		// Zip-slip / traversal: entry names must be clean relative
		// paths. Backslashes are rejected outright (Windows
		// separators in a crafted zip), as are absolute paths,
		// drive letters and any ".." segment.
		name := f.Name
		if strings.Contains(name, "\\") || strings.HasPrefix(name, "/") ||
			(len(name) > 1 && name[1] == ':') {
			return nil, invalid("Plugin zip contains an unsafe path: %q", name)
		}
		clean := path.Clean(name)
		if clean == ".." || strings.HasPrefix(clean, "../") {
			return nil, invalid("Plugin zip contains a path-traversal entry: %q", name)
		}
		if f.FileInfo().Mode()&os.ModeSymlink != 0 {
			return nil, invalid("Plugin zip contains a symlink entry: %q", name)
		}
		totalUncompressed += f.UncompressedSize64
		if totalUncompressed > MaxZipBytes {
			return nil, invalid("Plugin zip expands to more than %d bytes", MaxZipBytes)
		}
		if f.FileInfo().IsDir() {
			continue
		}
		// manifest.json at the zip root, or inside one top folder.
		base := path.Base(clean)
		depth := strings.Count(clean, "/")
		if base == "manifest.json" && depth <= 1 {
			if manifestFile != nil {
				return nil, invalid("Plugin zip contains more than one manifest.json")
			}
			manifestFile = f
		}
	}
	if manifestFile == nil {
		return nil, invalid("That zip has no manifest.json (at the root or in one top folder)")
	}
	if manifestFile.UncompressedSize64 > MaxManifestBytes {
		return nil, invalid("Plugin manifest is %d bytes; the limit is %d",
			manifestFile.UncompressedSize64, MaxManifestBytes)
	}
	rc, err := manifestFile.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	// LimitReader as a second line of defence against a lying header.
	data, err := io.ReadAll(io.LimitReader(rc, MaxManifestBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxManifestBytes {
		return nil, invalid("Plugin manifest is larger than %d bytes", MaxManifestBytes)
	}
	return data, nil
}
