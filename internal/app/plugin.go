package app

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"dbquickbrowser/internal/fakedata"
	"dbquickbrowser/internal/model"
	"dbquickbrowser/internal/plugin"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Plugin bound methods (v0.10 Group C). Plugins are declarative
// JSON manifests in <app data dir>/plugins, next to app.db — see
// internal/plugin for the security boundary (no code execution, no
// network, validated templates/patterns/colour tokens only).

func (a *App) pluginManager() (*plugin.Manager, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	return plugin.NewManager(filepath.Join(filepath.Dir(store.Path()), "plugins")), nil
}

// ListPlugins returns every installed plugin (invalid manifests
// included with their error) plus the plugins folder path.
func (a *App) ListPlugins() (model.PluginList, error) {
	mgr, err := a.pluginManager()
	if err != nil {
		return model.PluginList{}, err
	}
	return mgr.List(), nil
}

// InstallPlugin validates and installs a plugin from a folder or
// .zip path. Validation happens before anything is copied; the
// error says exactly what is wrong with the manifest/source.
func (a *App) InstallPlugin(sourcePath string) (model.PluginInfo, error) {
	mgr, err := a.pluginManager()
	if err != nil {
		return model.PluginInfo{}, err
	}
	sourcePath = strings.TrimSpace(sourcePath)
	if sourcePath == "" {
		return model.PluginInfo{}, model.NewError("plugin_install",
			"Choose a plugin folder or .zip file first", "", false)
	}
	info, err := mgr.Install(sourcePath)
	if err != nil {
		return model.PluginInfo{}, mapError(err)
	}
	return info, nil
}

// PickPluginZip asks for a .zip plugin file (desktop window only).
func (a *App) PickPluginZip() (string, error) {
	if a.ctx == nil {
		return "", model.NewError("no_window",
			"File dialog unavailable — type the .zip path instead", "", true)
	}
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Install plugin from zip",
		Filters: []runtime.FileFilter{
			{DisplayName: "Plugin zip (*.zip)", Pattern: "*.zip"},
			{DisplayName: "All files (*.*)", Pattern: "*.*"},
		},
	})
}

// PickPluginFolder asks for a plugin folder (desktop window only).
func (a *App) PickPluginFolder() (string, error) {
	if a.ctx == nil {
		return "", model.NewError("no_window",
			"Folder dialog unavailable — type the folder path instead", "", true)
	}
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Install plugin from folder",
	})
}

// SetPluginEnabled persists the enable/disable choice. Disabled
// plugins disappear from the export menu, fake-data locales and
// theme picker immediately (those lists read enabled plugins only).
func (a *App) SetPluginEnabled(id string, enabled bool) error {
	mgr, err := a.pluginManager()
	if err != nil {
		return err
	}
	if err := mgr.SetEnabled(id, enabled); err != nil {
		return mapError(err)
	}
	return nil
}

// RemovePlugin deletes an installed plugin folder.
func (a *App) RemovePlugin(id string) error {
	mgr, err := a.pluginManager()
	if err != nil {
		return err
	}
	if err := mgr.Remove(id); err != nil {
		return mapError(err)
	}
	return nil
}

// OpenPluginsFolder creates the plugins folder if needed and opens
// it in the OS file manager (desktop window). Returns the path so
// the UI can show it either way.
func (a *App) OpenPluginsFolder() (string, error) {
	mgr, err := a.pluginManager()
	if err != nil {
		return "", err
	}
	if err := mgr.EnsureDir(); err != nil {
		return "", mapError(err)
	}
	if a.ctx != nil {
		runtime.BrowserOpenURL(a.ctx,
			(&url.URL{Scheme: "file", Path: mgr.Dir}).String())
	}
	return mgr.Dir, nil
}

// resolveExporterPlugin resolves an export format of the form
// "plugin:<id>" to an enabled exporter manifest.
func (a *App) resolveExporterPlugin(format string) (plugin.Manifest, error) {
	id := strings.TrimPrefix(format, "plugin:")
	mgr, err := a.pluginManager()
	if err != nil {
		return plugin.Manifest{}, err
	}
	manifest, err := mgr.GetEnabled(id)
	if err != nil {
		return plugin.Manifest{}, err
	}
	if manifest.Type != plugin.TypeExporter || manifest.Exporter == nil {
		return plugin.Manifest{}, model.NewError("invalid_export",
			fmt.Sprintf("Plugin %q is a %s plugin, not an exporter", manifest.Name, manifest.Type),
			"", false)
	}
	return manifest, nil
}

// resolveFakerLocale resolves req.Locale to generator data: "" or
// "my-MM" is the built-in Myanmar locale (nil); anything else must
// match exactly one enabled faker plugin. Unknown, disabled or
// ambiguous locales are clear errors — never a silent fallback to
// Myanmar data the user did not ask for.
func (a *App) resolveFakerLocale(locale string) (*fakedata.LocaleData, error) {
	locale = strings.TrimSpace(locale)
	if locale == "" || locale == "my-MM" {
		return nil, nil
	}
	mgr, err := a.pluginManager()
	if err != nil {
		return nil, err
	}
	var matches []plugin.Loaded
	for _, loaded := range mgr.Enabled(plugin.TypeFaker) {
		if loaded.Manifest.Faker != nil &&
			loaded.Manifest.Faker.Locale == locale {
			matches = append(matches, loaded)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0].Manifest.LocaleData(), nil
	case 0:
		// Distinguish "installed but disabled" for a useful error.
		for _, info := range mgr.List().Plugins {
			if info.Type == plugin.TypeFaker && info.Locale == locale && !info.Enabled {
				return nil, model.NewError("plugin_disabled",
					fmt.Sprintf("Faker locale %s belongs to disabled plugin %q", locale, info.Name),
					"Enable it in Settings → Plugins", false)
			}
		}
		return nil, model.NewError("invalid_fake_request",
			fmt.Sprintf("No enabled faker plugin provides locale %q", locale),
			"Install one from Settings → Plugins, or use the built-in my-MM locale", false)
	default:
		names := make([]string, len(matches))
		for i, m := range matches {
			names[i] = m.Manifest.Name
		}
		return nil, model.NewError("invalid_fake_request",
			fmt.Sprintf("Locale %q is provided by %d enabled faker plugins (%s)",
				locale, len(matches), strings.Join(names, ", ")),
			"Disable all but one of them in Settings → Plugins", false)
	}
}
